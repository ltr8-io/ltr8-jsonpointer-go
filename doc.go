// Package jsonpointer reads and writes the JSON Pointers of RFC 6901, and the URI fragment
// identifiers that stand for them (section 6).
//
// A pointer is the standard library's [jsontext.Pointer], which is a string. The package defines no
// type for one. A [Format] reads one from a text, strictly, and refuses what is no pointer with a
// [*SyntaxError], which says why and where, and writes one as text. [Standard] is the format of a
// pointer's text and [StandardFragment] that of a fragment, and [NewFormat] makes one of other
// options. [FromTokens] and [Child] make a pointer from reference tokens, and [Fragment] writes any
// pointer as a fragment. What [jsontext.Pointer] does rightly stays its own: its Tokens, LastToken,
// Parent and Contains answer for every pointer this package makes, and == is equality.
//
// A text is a string, which holds any bytes, and an index counts bytes from the start of the text
// given. A format reads a whole text, a range of one, and a range of a []byte, which it judges
// where it lies. A text that is no UTF-8 is refused for [ReasonEncoding], and nothing is read as
// another character in its place.
//
// A read holds the text to a length in code points: 1,024 for a pointer and 8,192 for a fragment,
// and a format of options raises them to 8,192 and 65,536 at most. The length is judged before the
// text's form is, by ltr8-unicode-units, which reads no more of the text than the answer needs, and
// a text past it is refused with a [*ConstraintError]. A format's write is held to its lengths as
// its read is; making a pointer from tokens, and [Fragment], are not limited.
//
// A conversion makes a [jsontext.Pointer] of any string, so a value may be no pointer. [Child],
// [Fragment] and a format's write judge their pointer by its form first, and refuse one that is
// none with a [*SyntaxError]. The methods of [jsontext.Pointer] refuse nothing: its Tokens of "abc"
// is the one token "abc". A value from a conversion or from encoding/json is judged by
// [Format.Valid] of its string before they are asked.
//
// This is the Go port of ltr8-jsonpointer, a library that answers alike in several languages:
// https://github.com/ltr8-io/ltr8-jsonpointer.
package jsonpointer
