package jsonpointer_test

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

// The time of a read is measured and never asserted: no test reads a clock. "go test -bench ."
// runs these. A row of refusals checks the reason and the index of what it times before its clock
// starts, so that no row times another refusal, and the call alone is in the clock.

func parserOf(b *testing.B, fragment bool, max int) *jsonpointer.Format {
	b.Helper()
	options := jsonpointer.Options{MaxLength: new(int64(max))}
	parser, err := pointerFormat(options)
	if fragment {
		parser, err = fragmentFormat(options)
	}
	if err != nil {
		b.Fatal(err)
	}
	return parser
}

// ofLength is a text of n octets made of whole repeats of unit, then of filler.
func ofLength(n int, unit, filler string) string {
	text := strings.Repeat(unit, n/len(unit))
	return text + strings.Repeat(filler, n-len(text))
}

// BenchmarkParse reads a text of the greatest number of octets that each option admits, and of a
// short one beside it: the rate is of the text's bytes, so a step that costs more as the text grows
// shows as a lower rate.
func BenchmarkParse(b *testing.B) {
	for _, tc := range []struct {
		name     string
		fragment bool
		n        int
		unit     string
	}{
		{"pointer/32B", false, 32, "/member/0"}, {"pointer/1KiB", false, 1024, "/member/0"}, {"pointer/8KiB", false, 8192, "/member/0"},
		{"pointer escapes/8KiB", false, 8192, "/a~0b~1c"}, {"pointer beyond ASCII/8KiB", false, 8192, "/\u00e9\u20ac\U0001F600"},
		{"fragment/32B", true, 32, "/member/0"}, {"fragment/8KiB", true, 8192, "/member/0"}, {"fragment/64KiB", true, 65536, "/member/0"},
		{"fragment encoded/64KiB", true, 65536, "/%C3%A9%E2%82%AC"}, {"fragment escapes/64KiB", true, 65536, "/a%7E0b~1c"},
		{"fragment every octet encoded/64KiB", true, 65536, "%2F%41%42%43"},
	} {
		text := ofLength(tc.n, tc.unit, "a")
		parser := parserOf(b, tc.fragment, tc.n)
		if pointer, err := parser.Parse(text); err != nil || pointer == "" {
			b.Fatalf("%s: %v", tc.name, err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := parser.Parse(text); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(tc.name+"/Valid", func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				if !parser.Valid(text) {
					b.Fatal("not valid")
				}
			}
		})
	}
}

// BenchmarkRefused reads a text of the greatest size that is refused at its last character, which
// is where a refusal costs most, and one refused by its length. The rate is of the text's bytes.
func BenchmarkRefused(b *testing.B) {
	const pointerSize, fragmentSize = 8192, 65536
	pointers, fragments := parserOf(b, false, pointerSize), parserOf(b, true, fragmentSize)
	pointer := ofLength(pointerSize-1, "/member/0", "a")
	multi := ofLength(pointerSize-7, "/\u00e9\u20ac\U0001F600", "a")
	fragment := ofLength(fragmentSize-3, "/member/0", "a")
	encoded := ofLength(fragmentSize-12, "/%C3%A9%E2%82%AC", "a")
	for _, tc := range []struct {
		name   string
		parser *jsonpointer.Format
		text   string
		reason jsonpointer.Reason // "" for a refusal by length.
		index  int
	}{
		{"pointer, ESCAPE at the end", pointers, pointer + "~", jsonpointer.ReasonEscape, len(pointer)},
		{"pointer, ENCODING at the end", pointers, pointer + "\xff", jsonpointer.ReasonEncoding, len(pointer)},
		{"pointer, a character cut at the end", pointers, multi + "\xf0\x9f\x98", jsonpointer.ReasonEncoding, len(multi)},
		{"pointer, ENCODING after an ESCAPE and a START", pointers, "~" + pointer[1:] + "\xff", jsonpointer.ReasonEncoding, len(pointer)},
		{"pointer, by length", pointers, pointer + "abcdefgh", "", 0},
		{"fragment, CHARACTER at the end", fragments, fragment + "#", jsonpointer.ReasonCharacter, len(fragment)},
		{"fragment, PERCENT at the end", fragments, fragment + "%4", jsonpointer.ReasonPercent, len(fragment)},
		{"fragment, ENCODING at the end", fragments, encoded + "%E3%81", jsonpointer.ReasonEncoding, len(encoded)},
		{"fragment, ESCAPE at the end", fragments, fragment + "~", jsonpointer.ReasonEscape, len(fragment)},
		{"fragment, ESCAPE of a %7E at the end", fragments, encoded + "%7E", jsonpointer.ReasonEscape, len(encoded)},
		{"fragment, START after a long text", fragments, "a" + fragment[1:], jsonpointer.ReasonStart, 0},
		{"fragment, by length", fragments, fragment + "abcdefgh", "", 0},
	} {
		// The refusal is the one that the row names, so that no row times another.
		_, err := tc.parser.Parse(tc.text)
		switch refusal := err.(type) {
		case *jsonpointer.SyntaxError:
			if refusal.Reason != tc.reason || refusal.Index != tc.index {
				b.Fatalf("%s: %v, want %s at %d", tc.name, err, tc.reason, tc.index)
			}
		case *jsonpointer.ConstraintError:
			if tc.reason != "" {
				b.Fatalf("%s: %v", tc.name, err)
			}
		default:
			b.Fatalf("%s: %v", tc.name, err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(tc.text)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tc.parser.Parse(tc.text); err == nil {
					b.Fatal("read")
				}
			}
		})
	}
}

// BenchmarkWrite makes pointers and fragments, which are not limited.
func BenchmarkWrite(b *testing.B) {
	for _, n := range []int{8, 1024, 8192} {
		tokens := make([]string, n/8)
		for i := range tokens {
			tokens[i] = "a~b/\u00e9"
		}
		pointer, err := jsonpointer.FromTokens(tokens...)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("FromTokens/%d", n), func(b *testing.B) {
			b.SetBytes(int64(len(pointer)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := jsonpointer.FromTokens(tokens...); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("Fragment/%d", n), func(b *testing.B) {
			b.SetBytes(int64(len(pointer)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := jsonpointer.Fragment(pointer); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("Child/%d", n), func(b *testing.B) {
			b.SetBytes(int64(len(pointer)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := jsonpointer.Child(pointer, "x"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// The writes of a format into a buffer that holds them, which allocate nothing, and the read of
// octets beside the read of the same text.
func BenchmarkFormatWrites(b *testing.B) {
	pointers, fragments := parserOf(b, false, 8192), parserOf(b, true, 65536)
	pointer := jsontext.Pointer(ofLength(8192, "/ab~0\u00e9", "a"))
	tokens := slices.Collect(pointer.Tokens())
	buffer := make([]byte, 0, 1<<17)
	for _, tc := range []struct {
		name  string
		write func() ([]byte, error)
	}{
		{"Append of a pointer, 8,192 octets", func() ([]byte, error) { return pointers.Append(buffer[:0], pointer) }},
		{"Append of its fragment", func() ([]byte, error) { return fragments.Append(buffer[:0], pointer) }},
		{"AppendTokens of a pointer", func() ([]byte, error) { return pointers.AppendTokens(buffer[:0], tokens) }},
		{"AppendTokens of a fragment", func() ([]byte, error) { return fragments.AppendTokens(buffer[:0], tokens) }},
		{"AppendString of a pointer", func() ([]byte, error) { return pointers.AppendString(buffer[:0], string(pointer)) }},
	} {
		if _, err := tc.write(); err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tc.write(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	octets := []byte(pointer)
	b.Run("ParseBytes of a pointer, 8,192 octets", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := pointers.ParseBytes(octets, 0, len(octets)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
