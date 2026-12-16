package jsonpointer_test

import (
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

// FuzzRead asks every read of any bytes, as a pointer and as a fragment, under options made of the
// bytes of the fuzzer too, and holds the answers to the second reading of the form and to each
// other.
func FuzzRead(f *testing.F) {
	for _, text := range []string{
		"", "/", "//", "/a/b", "/~0/~1", "/~", "/~2", "a", "/%", "/%7E", "/%7E0", "/%7e1", "/%C3%A9", "/%C3", "/%ED%A0%80",
		"/\xed\xa0\x80", "/\xc3", "/\xf0\x9f\x98\x80~", "#/a", "/a b", "%", "%4", "%41", "/~%30", "/~%2F", "/\xe3\x81~",
		"/%E3%81~", "~", "/ \xff", "/\u00e9", "/\ufffd", "/a\nb",
	} {
		f.Add(text, uint16(0), uint16(0), byte(0))
		f.Add(text, uint16(1), uint16(8), byte(3))
	}
	f.Fuzz(func(t *testing.T, text string, min, max uint16, set byte) {
		if err := compare(text); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		options := jsonpointer.ParserOptions{}
		var minP, maxP *int
		if set&1 != 0 {
			minP = new(int(min))
		}
		if set&2 != 0 {
			maxP = new(int(max))
		}
		options.MinLength, options.MaxLength = minP, maxP
		fragment := set&4 != 0
		parser, err := jsonpointer.NewParser(options)
		if fragment {
			parser, err = jsonpointer.NewFragmentParser(options)
		}
		makes, lo, hi := secondOptions(fragment, minP, maxP)
		if (err == nil) != makes {
			t.Fatalf("%s: %v", describe(minP, maxP), err)
		}
		if err != nil {
			return
		}
		got, err := parser.Parse(text)
		var reason string
		var index int
		if fragment {
			reason, index, _ = secondFragment(text)
		} else {
			reason, index = secondPointer(text)
		}
		points := secondCodePoints(text)
		switch {
		case points < lo:
			if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != jsonpointer.ConstraintMinLength {
				t.Fatalf("%q %s: %v", text, describe(minP, maxP), err)
			}
		case points > hi:
			if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != jsonpointer.ConstraintMaxLength {
				t.Fatalf("%q %s: %v", text, describe(minP, maxP), err)
			}
		case reason != "":
			if refusal, ok := err.(*jsonpointer.SyntaxError); !ok || string(refusal.Reason) != reason || refusal.Index != index {
				t.Fatalf("%q %s: %v, want %s at %d", text, describe(minP, maxP), err, reason, index)
			}
		case err != nil:
			t.Fatalf("%q %s: %v", text, describe(minP, maxP), err)
		}
		if err != nil && got != "" || parser.Valid(text) != (err == nil) {
			t.Fatalf("%q %s: %q, %v", text, describe(minP, maxP), got, err)
		}
	})
}
