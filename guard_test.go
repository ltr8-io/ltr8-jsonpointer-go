//go:build darwin || linux

package jsonpointer_test

import (
	"runtime/debug"
	"syscall"
	"testing"
	"unsafe"

	jsonpointer "ltr8.io/jsonpointer"
)

// sink keeps a read that the compiler would otherwise take out.
var (
	sink     byte
	sinkBool bool
)

// guardedText answers a text of n bytes, none of which can be read: they are in memory that a read
// faults on. A string's length is in its header, so a judgement by the length alone reads nothing.
func guardedText(t *testing.T, n int) string {
	t.Helper()
	page := syscall.Getpagesize()
	mem, err := syscall.Mmap(-1, 0, (n+page-1)/page*page, syscall.PROT_NONE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		// A skip is not seen in the log, and nothing else holds the rule.
		t.Fatalf("no memory to map: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(mem) })
	return unsafe.String(&mem[0], n)
}

// The length is judged before any byte of the text is read, where its size settles it. The limits
// count code points, and a character is one to four bytes: a text of more than four times a maximum
// in bytes is over it whatever its bytes are, and one of fewer than a least is under it. Every text
// here is of memory that faults, so a scan before the judgement, or a count that reads the text, is
// a failed test and no crash. A text between the two sizes is counted as far as it needs, and the
// units library's own tests hold that. Each is refused as the length says, for each entry point,
// in both forms, at the default, below a least and past a maximum that a caller sets and past the
// upper bound.
func TestNoTextThatTheOptionsRefuseIsRead(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	type entry struct {
		name  string
		parse func(string) (string, error)
		valid func(string) bool
	}
	parserOf := func(fragment bool, min, max *int) jsonpointer.Parser {
		make := jsonpointer.NewParser
		if fragment {
			make = jsonpointer.NewFragmentParser
		}
		parser, err := make(jsonpointer.ParserOptions{MinLength: min, MaxLength: max})
		if err != nil {
			t.Fatal(err)
		}
		return parser
	}
	for _, tc := range []struct {
		name       string
		fragment   bool
		n          int
		min, max   *int
		constraint jsonpointer.Constraint
	}{
		{"a pointer past the default", false, 4097, nil, nil, jsonpointer.ConstraintMaxLength},
		{"a pointer past a maximum", false, 257, nil, new(64), jsonpointer.ConstraintMaxLength},
		{"a pointer past the upper bound", false, 32769, nil, new(8192), jsonpointer.ConstraintMaxLength},
		{"a pointer of no maximum, past the default", false, 4097, new(8), nil, jsonpointer.ConstraintMaxLength},
		{"a pointer below a least", false, 7, new(8), new(64), jsonpointer.ConstraintMinLength},
		{"a pointer of 0 bytes below a least", false, 0, new(1), nil, jsonpointer.ConstraintMinLength},
		{"a fragment past the default", true, 32769, nil, nil, jsonpointer.ConstraintMaxLength},
		{"a fragment past a maximum", true, 257, nil, new(64), jsonpointer.ConstraintMaxLength},
		{"a fragment past the upper bound", true, 262145, nil, new(65536), jsonpointer.ConstraintMaxLength},
		{"a fragment below a least", true, 7, new(8), new(64), jsonpointer.ConstraintMinLength},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A fault is a panic of the goroutine that sets it so, and a subtest has a goroutine of
			// its own.
			debug.SetPanicOnFault(true)
			t.Cleanup(func() { debug.SetPanicOnFault(false) })
			text := ""
			if tc.n > 0 {
				text = guardedText(t, tc.n)
			}
			parser := parserOf(tc.fragment, tc.min, tc.max)
			entries := []entry{
				{"Parser.Parse", func(s string) (string, error) { p, err := parser.Parse(s); return string(p), err }, parser.Valid},
			}
			if tc.min == nil && tc.max == nil {
				parse, valid := jsonpointer.Parse, jsonpointer.Valid
				if tc.fragment {
					parse, valid = jsonpointer.ParseFragment, jsonpointer.ValidFragment
				}
				entries = append(entries, entry{"the function", func(s string) (string, error) { p, err := parse(s); return string(p), err }, valid})
			}
			for _, e := range entries {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Errorf("%s: the text was read: %v", e.name, r)
						}
					}()
					got, err := e.parse(text)
					if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != tc.constraint || got != "" {
						t.Errorf("%s: %q, %v, want a refusal by %s", e.name, got, err, tc.constraint)
					}
					if e.valid(text) {
						t.Errorf("%s: Valid", e.name)
					}
				}()
			}
		})
	}
}

// The guard holds: a read of any byte of the text faults, so that the test above can fail.
func TestTheGuardedTextFaultsWhereItIsRead(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	text := guardedText(t, 1<<20)
	for _, i := range []int{0, 1, len(text) / 2, len(text) - 1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("byte %d was readable", i)
				}
			}()
			sink = text[i]
		}()
	}
	// A read that does read the text faults too: the scan that the judgement must not make.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("Valid of the text, held by no limit, read none of it")
			}
		}()
		big, err := jsonpointer.NewFragmentParser(jsonpointer.ParserOptions{MaxLength: new(65536)})
		if err != nil {
			t.Fatal(err)
		}
		sinkBool = big.Valid(text[:65536])
	}()
}
