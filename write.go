package jsonpointer

import (
	"encoding/json/jsontext"
	"strings"
	"unicode/utf8"
)

// FromTokens makes the pointer of reference tokens, decoded: a "/" before each, "~" written as
// "~0" and "/" as "~1", and every other character as itself. No token is a pointer's text, so
// "~0" is the two characters "~" and "0", and no tokens make the empty pointer. A token that is no
// UTF-8 is refused with a [*TokenError] that names the first, since any pointer made of one would
// hold another character in its place. The pointer is new: a caller who changes the tokens
// afterwards changes none. The length is not limited, as a read's is, so the text may be longer
// than [Parse] admits; on a 32-bit platform a text whose written form is over 2 GiB panics or runs
// out of memory. The pointer beside an error is the empty one.
func FromTokens(tokens ...string) (jsontext.Pointer, error) {
	size := 0
	for i, token := range tokens {
		if !utf8.ValidString(token) {
			return "", &TokenError{Reason: ReasonEncoding, Token: i}
		}
		size += 1 + escapedSize(token)
	}
	var out strings.Builder
	out.Grow(size)
	for _, token := range tokens {
		out.WriteByte('/')
		writeToken(&out, token)
	}
	return jsontext.Pointer(out.String()), nil
}

// Child makes the pointer with one more token, as [FromTokens] does. The pointer given is judged
// by its form first, as [Parse] judges a text, but for its length, and refused with the same
// [*SyntaxError] where it is none: a [jsontext.Pointer] is a string that a conversion makes of any
// text. A token that is no UTF-8 is refused with a [*TokenError] whose Token is -1. The length is
// not limited; on a 32-bit platform a text whose written form is over 2 GiB panics or runs out of
// memory. The pointer beside an error is the empty one.
func Child(pointer jsontext.Pointer, token string) (jsontext.Pointer, error) {
	if reason, index := scanPointer(string(pointer), true); reason != "" {
		return "", &SyntaxError{Reason: reason, Index: index}
	}
	if !utf8.ValidString(token) {
		return "", &TokenError{Reason: ReasonEncoding, Token: -1}
	}
	var out strings.Builder
	out.Grow(len(pointer) + 1 + escapedSize(token))
	out.WriteString(string(pointer))
	out.WriteByte('/')
	writeToken(&out, token)
	return jsontext.Pointer(out.String()), nil
}

// escapedSize is the bytes that a token takes in a pointer's text.
func escapedSize(token string) int {
	return len(token) + strings.Count(token, "~") + strings.Count(token, "/")
}

func writeToken(out *strings.Builder, token string) {
	for len(token) > 0 {
		i := strings.IndexAny(token, "~/")
		if i < 0 {
			out.WriteString(token)
			return
		}
		out.WriteString(token[:i])
		if token[i] == '~' {
			out.WriteString("~0")
		} else {
			out.WriteString("~1")
		}
		token = token[i+1:]
	}
}

const upperHex = "0123456789ABCDEF"

// Fragment writes the pointer as a URI fragment identifier, without the "#": RFC 6901 section 6.
// The text is the pointer's, in UTF-8, each octet that RFC 3986 section 3.5 admits as itself and
// every other as "%" and two upper-case hexadecimal digits, the spelling of fewest encodings. So
// "%" is "%25" and U+00E9 is "%C3%A9". The pointer given is judged by its form first, as [Child]
// judges it, and refused with the same [*SyntaxError] where it is none. The length is not limited;
// on a 32-bit platform a text whose written form is over 2 GiB panics or runs out of memory. A
// pointer that has nothing to encode is its own fragment, the string itself.
func Fragment(pointer jsontext.Pointer) (string, error) {
	text := string(pointer)
	if reason, index := scanPointer(text, true); reason != "" {
		return "", &SyntaxError{Reason: reason, Index: index}
	}
	encoded := 0
	for i := 0; i < len(text); i++ {
		if !admitted[text[i]] {
			encoded++
		}
	}
	if encoded == 0 {
		return text, nil
	}
	var out strings.Builder
	out.Grow(len(text) + 2*encoded)
	for i := 0; i < len(text); i++ {
		if c := text[i]; admitted[c] {
			out.WriteByte(c)
		} else {
			out.WriteByte('%')
			out.WriteByte(upperHex[c>>4])
			out.WriteByte(upperHex[c&15])
		}
	}
	return out.String(), nil
}
