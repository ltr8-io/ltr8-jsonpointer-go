//go:build darwin || linux

package jsonpointer_test

import (
	"encoding/json/jsontext"
	"runtime/debug"
	"strings"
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
// units library's own tests hold that. Each is refused as the length says, by the quiet read and
// the check, in both forms, at the default, below a least and past a maximum that a caller sets and
// past the upper bound. A read that makes an error counts the text whole, since the error holds the
// count: TestALengthRefusalHoldsTheCount.
func TestNoTextThatTheOptionsRefuseIsRead(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	type entry struct {
		name  string
		parse func(string) (string, bool)
		valid func(string) bool
	}
	parserOf := func(fragment bool, min, max *int64) *jsonpointer.Format {
		make := pointerFormat
		if fragment {
			make = fragmentFormat
		}
		parser, err := make(jsonpointer.Options{MinLength: min, MaxLength: max})
		if err != nil {
			t.Fatal(err)
		}
		return parser
	}
	for _, tc := range []struct {
		name       string
		fragment   bool
		n          int
		min, max   *int64
		constraint jsonpointer.Constraint
	}{
		{"a pointer past the default", false, 4097, nil, nil, jsonpointer.ConstraintMaxLength},
		{"a pointer past a maximum", false, 257, nil, new(int64(64)), jsonpointer.ConstraintMaxLength},
		{"a pointer past the upper bound", false, 32769, nil, new(int64(8192)), jsonpointer.ConstraintMaxLength},
		{"a pointer of no maximum, past the default", false, 4097, new(int64(8)), nil, jsonpointer.ConstraintMaxLength},
		{"a pointer below a least", false, 7, new(int64(8)), new(int64(64)), jsonpointer.ConstraintMinLength},
		{"a pointer of 0 bytes below a least", false, 0, new(int64(1)), nil, jsonpointer.ConstraintMinLength},
		{"a fragment past the default", true, 32769, nil, nil, jsonpointer.ConstraintMaxLength},
		{"a fragment past a maximum", true, 257, nil, new(int64(64)), jsonpointer.ConstraintMaxLength},
		{"a fragment past the upper bound", true, 262145, nil, new(int64(65536)), jsonpointer.ConstraintMaxLength},
		{"a fragment below a least", true, 7, new(int64(8)), new(int64(64)), jsonpointer.ConstraintMinLength},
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
				{"Format.TryParse", func(s string) (string, bool) { p, ok := parser.TryParse(s); return string(p), ok }, parser.Valid},
			}
			if tc.min == nil && tc.max == nil {
				parse, valid := jsonpointer.Standard.TryParse, jsonpointer.Standard.Valid
				if tc.fragment {
					parse, valid = jsonpointer.StandardFragment.TryParse, jsonpointer.StandardFragment.Valid
				}
				entries = append(entries, entry{"the standard format", func(s string) (string, bool) { p, ok := parse(s); return string(p), ok }, valid})
			}
			for _, e := range entries {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Errorf("%s: the text was read: %v", e.name, r)
						}
					}()
					if got, ok := e.parse(text); ok || got != "" {
						t.Errorf("%s: %q, %v, want a refusal by %s", e.name, got, ok, tc.constraint)
					}
					if e.valid(text) {
						t.Errorf("%s: Valid", e.name)
					}
				}()
			}
			// The checks of a write stop there too. A fragment's write below a least is the one
			// that reads its text, since its encodings lengthen it: each octet that a fragment
			// encodes is three characters.
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("a check of a write: the text was read: %v", r)
					}
				}()
				if parser.WritableString(text) {
					t.Error("WritableString")
				}
				if !(tc.fragment && tc.constraint == jsonpointer.ConstraintMinLength) &&
					parser.Writable(jsontext.Pointer(text)) {
					t.Error("Writable")
				}
			}()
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
		big, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MaxLength: new(int64(65536))})
		if err != nil {
			t.Fatal(err)
		}
		sinkBool = big.Valid(text[:65536])
	}()
}

// sameText is a read refusal that keeps where the text it is handed lies.
type sameText struct{ data *byte }

func (s *sameText) Syntax(text string, _, _ int, _ *jsonpointer.Format, _ jsonpointer.Reason, _ int) error {
	s.data = unsafe.StringData(text)
	return errSame
}

func (s *sameText) Length(text string, _, _ int, _ *jsonpointer.Format, _ jsonpointer.Constraint, _, _ int64) error {
	s.data = unsafe.StringData(text)
	return errSame
}

// sameWrite is a write refusal that keeps where the text it is handed lies.
type sameWrite struct{ data *byte }

func (s *sameWrite) Syntax(text string, _ *jsonpointer.Format, _ jsonpointer.Reason, _ int) error {
	s.data = unsafe.StringData(text)
	return errSame
}

func (s *sameWrite) Length(*jsonpointer.Format, jsonpointer.Constraint, int64, int64) error {
	return errSame
}

func (s *sameWrite) Unwritable(*jsonpointer.Format, jsonpointer.TokenReason, int) error {
	return errSame
}

var errSame = errSameText("refused")

type errSameText string

func (e errSameText) Error() string { return string(e) }

// A read's refusal is handed the very string the read was given, the same bytes in memory and no
// copy, by each read of a string, whole or a range; a read of a []byte hands a string of its own.
// A write of a text hands the caller's own string.
func TestARefusalIsHandedTheVeryText(t *testing.T) {
	read, write := &sameText{}, &sameWrite{}
	f, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(6)), ReadRefusal: read, WriteRefusal: write})
	if err != nil {
		t.Fatal(err)
	}
	given := strings.Repeat("x", 3) + "/a~2" + strings.Repeat("y", 3)
	long := strings.Repeat("/", 10)
	for name, call := range map[string]func() (string, error){
		"Parse":       func() (string, error) { _, err := f.Parse(given); return given, err },
		"ParseRange":  func() (string, error) { _, err := f.ParseRange(given, 3, 7); return given, err },
		"ParseString": func() (string, error) { _, err := f.ParseStringRange(given, 3, 7); return given, err },
		"a length":    func() (string, error) { _, err := f.Parse(long); return long, err },
		"ParseValue": func() (string, error) {
			_, err := jsonpointer.ParseValueRange(f, given, 3, 7, 0, func(n int, _ string) int { return n })
			return given, err
		},
	} {
		read.data = nil
		text, err := call()
		if err != errSame || read.data != unsafe.StringData(text) {
			t.Errorf("%s: %v, handed another string", name, err)
		}
	}
	octets := []byte(given)
	read.data = nil
	if _, err := f.ParseBytes(octets, 3, 7); err != errSame || read.data == nil || read.data == &octets[0] {
		t.Error("ParseBytes hands the array's own memory, or nothing")
	}
	text := "/a~2"
	if _, err := f.AppendString(nil, text); err != errSame || write.data != unsafe.StringData(text) {
		t.Error("AppendString hands another string")
	}
}
