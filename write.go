package jsonpointer

import (
	"encoding/json/jsontext"
	"strings"
	"unicode/utf8"
)

// FromTokens makes the pointer of reference tokens, decoded: a "/" before each, "~" written as "~0"
// and "/" as "~1", and every other character as itself. No token is a pointer's text, so "~0" is
// the two characters "~" and "0", and no tokens make the empty pointer. A token that is no UTF-8 is
// refused with a [*TokenError] that names the first, since any pointer made of one would hold
// another character in its place. The pointer is new: a caller who changes the tokens afterwards
// changes none. The length is not limited, as a read's is, so the text may be longer than
// [Standard] admits; on a 32-bit platform a text whose written form is over 2 GiB panics or runs
// out of memory. The pointer beside an error is the empty one.
func FromTokens(tokens ...string) (jsontext.Pointer, error) {
	size := 0
	for i, token := range tokens {
		if !utf8.ValidString(token) {
			return "", &TokenError{Reason: TokenReasonEncoding, Token: i}
		}
		size += 1 + escapedSize(token)
	}
	out := make([]byte, 0, size)
	for _, token := range tokens {
		out = append(out, '/')
		out = appendToken(out, token)
	}
	return jsontext.Pointer(out), nil
}

// Child makes the pointer with one more token, as [FromTokens] does. The pointer given is judged
// by its form first, as [Format.Parse] judges a text, but for its length, and refused with the same
// [*SyntaxError] where it is none: a [jsontext.Pointer] is a string that a conversion makes of any
// text. A token that is no UTF-8 is refused with a [*TokenError] whose Token is -1. The length is
// not limited; on a 32-bit platform a text whose written form is over 2 GiB panics or runs out of
// memory. The pointer beside an error is the empty one.
func Child(pointer jsontext.Pointer, token string) (jsontext.Pointer, error) {
	if reason, index := scanPointer(string(pointer), true); reason != "" {
		return "", &SyntaxError{Reason: reason, Index: index}
	}
	if !utf8.ValidString(token) {
		return "", &TokenError{Reason: TokenReasonEncoding, Token: -1}
	}
	out := make([]byte, 0, len(pointer)+1+escapedSize(token))
	out = append(out, pointer...)
	out = append(out, '/')
	out = appendToken(out, token)
	return jsontext.Pointer(out), nil
}

// escapedSize is the bytes that a token takes in a pointer's text.
func escapedSize(token string) int {
	return len(token) + strings.Count(token, "~") + strings.Count(token, "/")
}

const upperHex = "0123456789ABCDEF"

// appendToken appends a reference token to a pointer's text, "~" written as "~0" and "/" as "~1".
func appendToken(dst []byte, token string) []byte {
	for len(token) > 0 {
		i := strings.IndexAny(token, "~/")
		if i < 0 {
			return append(dst, token...)
		}
		dst = append(dst, token[:i]...)
		if token[i] == '~' {
			dst = append(dst, "~0"...)
		} else {
			dst = append(dst, "~1"...)
		}
		token = token[i+1:]
	}
	return dst
}

// appendFragmentToken appends a reference token to a fragment, escaped as a pointer's text escapes
// it and then encoded as appendFragment encodes it. "~0" and "~1" need no encoding.
func appendFragmentToken(dst []byte, token string) []byte {
	for i := 0; i < len(token); i++ {
		switch c := token[i]; {
		case c == '~':
			dst = append(dst, "~0"...)
		case c == '/':
			dst = append(dst, "~1"...)
		case admitted[c]:
			dst = append(dst, c)
		default:
			dst = append(dst, '%', upperHex[c>>4], upperHex[c&15])
		}
	}
	return dst
}

// appendFragment appends a pointer's text as a URI fragment identifier, without the "#": RFC 6901
// section 6. Each octet that RFC 3986 section 3.5 admits is written as itself and every other as
// "%" and two upper-case hexadecimal digits, the spelling of fewest encodings. So "%" is "%25" and
// U+00E9 is "%C3%A9".
func appendFragment(dst []byte, text string) []byte {
	for i := 0; i < len(text); i++ {
		if c := text[i]; admitted[c] {
			dst = append(dst, c)
		} else {
			dst = append(dst, '%', upperHex[c>>4], upperHex[c&15])
		}
	}
	return dst
}

// Fragment writes the pointer as a URI fragment identifier, without the "#": RFC 6901 section 6,
// as [StandardFragment] writes it, and with no length bound, as [FromTokens] and [Child] have none:
// it writes the fragment of any pointer that they make. The pointer given is judged by its form
// first, as [Child] judges it, and refused with the same [*SyntaxError] at the same index of the
// pointer's text where it is none. On a 32-bit platform a text whose written form is over 2 GiB
// panics or runs out of memory. A pointer that has nothing to encode is its own fragment, the
// string itself.
func Fragment(pointer jsontext.Pointer) (string, error) {
	text := string(pointer)
	if reason, index := scanPointer(text, true); reason != "" {
		return "", &SyntaxError{Reason: reason, Index: index}
	}
	if encodedOctets(text) == 0 {
		return text, nil
	}
	return string(appendFragment(make([]byte, 0, len(text)+2*int(encodedOctets(text))), text)), nil
}
