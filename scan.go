package jsonpointer

import (
	"bytes"
	"strings"
	"unicode/utf8"

	units "ltr8.io/unicode-units"
)

// A text is what a scan reads: a string, or the octets of a read of a []byte, which are judged
// where they are and never copied to a string to be judged.
type text interface{ string | []byte }

func validUTF8[T text](t T) bool {
	if s, ok := any(t).(string); ok {
		return utf8.ValidString(s)
	}
	return utf8.Valid(any(t).([]byte))
}

func indexByte[T text](t T, c byte) int {
	if s, ok := any(t).(string); ok {
		return strings.IndexByte(s, c)
	}
	return bytes.IndexByte(any(t).([]byte), c)
}

func shorterThan[T text](t T, min int64) bool {
	if s, ok := any(t).(string); ok {
		return units.ShorterThanCodePoints(s, min)
	}
	return units.ShorterThanCodePointsBytes(any(t).([]byte), min)
}

func longerThan[T text](t T, max int64) bool {
	if s, ok := any(t).(string); ok {
		return units.LongerThanCodePoints(s, max)
	}
	return units.LongerThanCodePointsBytes(any(t).([]byte), max)
}

// codePoints counts a text as its length is judged, each maximal subpart of ill-formed UTF-8 one.
// Only a refusal handed to a caller's refusal counts the whole text.
func codePoints[T text](t T) int64 {
	if s, ok := any(t).(string); ok {
		return int64(units.CodePointsInString(s))
	}
	return int64(units.CodePoints(any(t).([]byte)))
}

// scanPointer judges the form of a pointer's text, which no length bounds. It answers the reason
// and the index of the first fault of the lowest layer that has one, or no reason. Layers: the
// encoding, then START, then ESCAPE. An encoding fault anywhere beats a START or an ESCAPE
// before it, so the whole text is judged for one first.
//
// The host judges the encoding, and ltr8-unicode-units finds the index of a fault, which only a
// caller that wants the index asks for: a verdict makes no error.
func scanPointer[T text](text T, wantIndex bool) (Reason, int) {
	if len(text) == 0 {
		return "", 0
	}
	if !validUTF8(text) {
		if !wantIndex {
			return ReasonEncoding, 0
		}
		return ReasonEncoding, encodingFault(text)
	}
	// The text is UTF-8, so no byte of a multi-byte character is a "~".
	escape := -1
	for i := 0; i < len(text); i++ {
		at := indexByte(text[i:], '~')
		if at < 0 {
			break
		}
		i += at
		if i+1 == len(text) || text[i+1] != '0' && text[i+1] != '1' {
			escape = i
			break
		}
	}
	switch {
	case text[0] != '/':
		return ReasonStart, 0
	case escape >= 0:
		return ReasonEscape, escape
	}
	return "", 0
}

// encodingFault is the index of the first sequence of the text that is no UTF-8, which the text is
// known to hold. ltr8-unicode-units' refusal holds the reason, the index and the length of it and
// nothing of the text, and none of it is kept.
func encodingFault[T text](text T) int {
	var err error
	if s, ok := any(text).(string); ok {
		err = units.CheckString(s)
	} else {
		err = units.Check(any(text).([]byte))
	}
	refusal, ok := err.(*units.SyntaxError)
	if !ok {
		panic("jsonpointer: a text that is no UTF-8 was found no refusal")
	}
	return refusal.Index
}

// A fragment's characters are RFC 3986's fragment production: pchar, "/" and "?", with the "%" of
// a percent-encoded octet apart.
const fragmentAdmits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~!$&'()*+,;=:@/?"

var admitted = func() (table [256]bool) {
	for i := range len(fragmentAdmits) {
		table[fragmentAdmits[i]] = true
	}
	return table
}()

// hexValue is the value of a hexadecimal digit of either case, and 0xff for any other byte.
var hexValue = func() (table [256]byte) {
	for i := range table {
		table[i] = 0xff
	}
	for i := range 10 {
		table['0'+i] = byte(i)
	}
	for i := range 6 {
		table['a'+i], table['A'+i] = byte(10+i), byte(10+i)
	}
	return table
}()

// octetAt answers the octet that a fragment's text stands for at the byte i, and how many bytes
// write it: 1, or 3 for a "%" and two digits. The text has passed scanGrammar.
func octetAt[T text](text T, i int) (octet byte, width int) {
	if text[i] == '%' {
		return hexValue[text[i+1]]<<4 | hexValue[text[i+2]], 3
	}
	return text[i], 1
}

// scanGrammar judges a fragment's characters: layer 1.
func scanGrammar[T text](text T) (Reason, int) {
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case admitted[c]:
		case c != '%':
			return ReasonCharacter, i
		case i+2 >= len(text) || hexValue[text[i+1]] == 0xff || hexValue[text[i+2]] == 0xff:
			return ReasonPercent, i
		default:
			i += 2
		}
	}
	return "", 0
}

// scanFragment judges a fragment's text as scanPointer judges a pointer's, by the three layers: the
// grammar, the encoding of the octets that the text stands for, and the pointer. An index is of the
// text, so a fault in an octet is at the byte that writes it, the "%" where it is encoded. It
// decodes nothing and allocates nothing.
func scanFragment[T text](text T) (Reason, int) {
	if reason, index := scanGrammar(text); reason != "" {
		return reason, index
	}
	start := false
	escape, pending := -1, -1 // pending is a "~" whose next octet has not come.
	for i := 0; i < len(text); {
		octet, width := octetAt(text, i)
		if i == 0 {
			start = octet != '/'
		}
		if pending >= 0 {
			if escape < 0 && octet != '0' && octet != '1' {
				escape = pending
			}
			pending = -1
		}
		switch {
		case octet == '~':
			pending = i
			i += width
		case octet < utf8.RuneSelf:
			i += width
		default:
			// The octets of a character, at most four, which the host's decoder judges. The octets
			// after the first may come to nothing that is a character, and are read again.
			var octets [utf8.UTFMax]byte
			var after [utf8.UTFMax]int // The byte after each octet's.
			n := 0
			for j := i; j < len(text) && n < utf8.UTFMax; n++ {
				o, w := octetAt(text, j)
				octets[n] = o
				j += w
				after[n] = j
			}
			r, size := utf8.DecodeRune(octets[:n])
			if r == utf8.RuneError && size == 1 {
				return ReasonEncoding, i
			}
			i = after[size-1]
		}
	}
	switch {
	case start:
		return ReasonStart, 0
	case pending >= 0 && escape < 0:
		return ReasonEscape, pending
	case escape >= 0:
		return ReasonEscape, escape
	}
	return "", 0
}

// decodeFragment answers the pointer's text that a fragment stands for, which scanFragment has
// passed. A string with no "%" stands for itself. Another, and every []byte, makes the string
// once, of the size that it needs.
func decodeFragment[T text](text T) string {
	percents := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '%' {
			percents++
		}
	}
	if s, ok := any(text).(string); ok && percents == 0 {
		return s
	}
	var out strings.Builder
	out.Grow(len(text) - 2*percents)
	for i := 0; i < len(text); {
		octet, width := octetAt(text, i)
		out.WriteByte(octet)
		i += width
	}
	return out.String()
}

// unescape answers a reference token of a pointer's text, decoded: "~0" is "~" and "~1" is "/".
// The text has passed scanPointer. A string token with no "~" is itself, a slice of the text.
func unescape(token string) string {
	if strings.IndexByte(token, '~') < 0 {
		return token
	}
	var out strings.Builder
	out.Grow(len(token))
	for i := 0; i < len(token); i++ {
		if token[i] == '~' {
			i++
			if token[i] == '0' {
				out.WriteByte('~')
			} else {
				out.WriteByte('/')
			}
			continue
		}
		out.WriteByte(token[i])
	}
	return out.String()
}
