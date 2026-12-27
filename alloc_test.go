package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

// heldRead and heldWrite answer a held error, so that a refusal through them allocates nothing.
type (
	heldRead  struct{}
	heldWrite struct{}
)

var errHeld = errors.New("held")

func (heldRead) Syntax(string, int, int, *jsonpointer.Format, jsonpointer.Reason, int) error {
	return errHeld
}

func (heldRead) Length(string, int, int, *jsonpointer.Format, jsonpointer.Constraint, int64, int64) error {
	return errHeld
}

func (heldWrite) Syntax(string, *jsonpointer.Format, jsonpointer.Reason, int) error { return errHeld }

func (heldWrite) Length(*jsonpointer.Format, jsonpointer.Constraint, int64, int64) error {
	return errHeld
}

func (heldWrite) Unwritable(*jsonpointer.Format, jsonpointer.TokenReason, int) error { return errHeld }

var (
	sinkBytes   []byte
	sinkInt     int
	sinkPointer jsontext.Pointer
	sinkString  string
	sinkError   error
)

// allocs counts the allocations of one call, over many.
func allocs(f func()) float64 { return testing.AllocsPerRun(200, f) }

// A read allocates only what it answers. Valid and the reads of a pointer allocate nothing, and
// neither does the read of a fragment that holds no "%", which is the text itself; a fragment that
// does makes its pointer once.
func TestNoReadAllocatesWhereItNeedNot(t *testing.T) {
	long := "/" + strings.Repeat("ab~0~1\u00e9", 120) // 961 octets.
	if len(long) > 1024 {
		t.Fatal(len(long))
	}
	plain, bad, badEncoded := "/"+strings.Repeat("ab~0~1", 100), long+"~", "/"+strings.Repeat("a%7E0%C3%A9", 400)+"%"
	encoded := "/" + strings.Repeat("a%7E0%C3%A9", 400)
	parser, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(2000))})
	if err != nil {
		t.Fatal(err)
	}
	held, err := jsonpointer.NewFormat(jsonpointer.Options{ReadRefusal: heldRead{}, WriteRefusal: heldWrite{}})
	if err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 0, 4096)
	tokens := []string{"a/b", "\u00e9 ~", "0"}
	octets, badOctets := []byte(long), []byte(bad)
	count := func(n int, _ string) int { return n + 1 }
	for name, tc := range map[string]struct {
		call func()
		want float64
	}{
		"Parse":                           {func() { sinkPointer, sinkError = jsonpointer.Standard.Parse(long) }, 0},
		"Valid":                           {func() { _ = jsonpointer.Standard.Valid(long) }, 0},
		"Format.Parse":                    {func() { sinkPointer, sinkError = parser.Parse(long) }, 0},
		"Format.Valid":                    {func() { _ = parser.Valid(long) }, 0},
		"StandardFragment.Parse, no %":    {func() { sinkPointer, sinkError = jsonpointer.StandardFragment.Parse(plain) }, 0},
		"StandardFragment.Parse":          {func() { sinkPointer, sinkError = jsonpointer.StandardFragment.Parse(encoded) }, 1},
		"StandardFragment.Valid":          {func() { _ = jsonpointer.StandardFragment.Valid(encoded) }, 0},
		"ArrayIndex":                      {func() { _, _ = jsonpointer.ArrayIndex("9007199254740991") }, 0},
		"IsArrayIndex":                    {func() { _ = jsonpointer.IsArrayIndex("9007199254740991") }, 0},
		"IsAfterLast":                     {func() { _ = jsonpointer.IsAfterLast("-") }, 0},
		"FromTokens":                      {func() { sinkPointer, sinkError = jsonpointer.FromTokens("a", "b~", "c/") }, 1},
		"FromTokens of none":              {func() { sinkPointer, sinkError = jsonpointer.FromTokens() }, 0},
		"Child":                           {func() { sinkPointer, sinkError = jsonpointer.Child("/a/b", "c~") }, 1},
		"Append of a fragment":            {func() { sinkBytes, sinkError = jsonpointer.StandardFragment.Append(buffer[:0], "/a/\u00e9") }, 0},
		"Append of a pointer":             {func() { sinkBytes, sinkError = jsonpointer.Standard.Append(buffer[:0], "/a/b~0") }, 0},
		"AppendTokens":                    {func() { sinkBytes, sinkError = jsonpointer.StandardFragment.AppendTokens(buffer[:0], tokens) }, 0},
		"AppendString":                    {func() { sinkBytes, sinkError = jsonpointer.Standard.AppendString(buffer[:0], long) }, 0},
		"Writable":                        {func() { _ = jsonpointer.StandardFragment.Writable("/a/\u00e9") }, 0},
		"WritableTokens":                  {func() { _ = jsonpointer.Standard.WritableTokens(tokens) }, 0},
		"TryParse, a refusal":             {func() { sinkPointer, _ = jsonpointer.Standard.TryParse(bad) }, 0},
		"ParseBytes":                      {func() { sinkPointer, sinkError = jsonpointer.Standard.ParseBytes(octets, 0, len(octets)) }, 1},
		"ValidBytes":                      {func() { _ = jsonpointer.Standard.ValidBytes(octets, 0, len(octets)) }, 0},
		"TryParseBytes, refused":          {func() { sinkPointer, _ = jsonpointer.Standard.TryParseBytes(badOctets, 0, len(badOctets)) }, 0},
		"ParseString":                     {func() { sinkString, sinkError = jsonpointer.Standard.ParseString(long) }, 0},
		"ParseValue":                      {func() { sinkInt, sinkError = jsonpointer.ParseValue(jsonpointer.Standard, "/a/b/c", 0, count) }, 0},
		"ParseValue, escaped":             {func() { sinkInt, sinkError = jsonpointer.ParseValue(jsonpointer.Standard, plain, 0, count) }, 1},
		"Append, refused":                 {func() { sinkBytes, sinkError = jsonpointer.Standard.Append(buffer[:0], "/a~2") }, 1},
		"Append, held refusal":            {func() { sinkBytes, sinkError = held.Append(buffer[:0], "/a~2") }, 0},
		"Parse, held refusal":             {func() { sinkPointer, sinkError = held.Parse(bad) }, 0},
		"Parse, a refusal":                {func() { sinkPointer, sinkError = jsonpointer.Standard.Parse(bad) }, 1},
		"StandardFragment.Parse, refused": {func() { sinkPointer, sinkError = jsonpointer.StandardFragment.Parse(badEncoded) }, 1},
	} {
		if got := allocs(tc.call); got != tc.want {
			t.Errorf("%s allocates %v times, want %v", name, got, tc.want)
		}
	}
}

// A refusal allocates its error alone, whatever the length of the text and wherever the fault is.
// A pointer refused for its encoding is the one that makes two: ltr8-unicode-units' refusal, which
// gives the index of the fault and is not kept, and the error.
func TestARefusalOverALongTextAllocatesItsErrorAlone(t *testing.T) {
	big, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MaxLength: new(int64(65536))})
	if err != nil {
		t.Fatal(err)
	}
	pointers, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	a8k, e8k := strings.Repeat("a%C3%A9", 8000), strings.Repeat("a\u00e9", 2000)
	for _, tc := range []struct {
		name   string
		parser *jsonpointer.Format
		text   string
		want   float64
	}{
		{"a pointer, ESCAPE at the end", pointers, "/" + strings.Repeat("a", 8189) + "~", 1},
		{"a pointer, ENCODING at the end", pointers, "/" + e8k + "\xe3\x81", 2},
		{"a fragment, ENCODING at the end", big, "/" + a8k + "%E3%81", 1},
		{"a fragment, ESCAPE at the end", big, "/" + a8k + "~", 1},
		{"a fragment, CHARACTER at the end", big, "/" + a8k + "#", 1},
		{"a fragment, PERCENT at the end", big, "/" + a8k + "%", 1},
	} {
		if _, err := tc.parser.Parse(tc.text); err == nil {
			t.Fatalf("%s: read", tc.name)
		}
		if got := allocs(func() { sinkPointer, sinkError = tc.parser.Parse(tc.text) }); got != tc.want || sinkError == nil {
			t.Errorf("%s: %v allocations, %v", tc.name, got, sinkError)
		}
	}
}

var sinkValid bool

// Valid answers a bool and allocates nothing, whatever the text is refused for: not the error that
// a read of it would make. A text of each reason, and one of each length that is refused, is asked
// of Valid, StandardFragment.Valid and the Valid of a Format of each.
func TestValidOfARefusalAllocatesNothing(t *testing.T) {
	options := jsonpointer.Options{MinLength: new(int64(2)), MaxLength: new(int64(64))}
	pointers, err := pointerFormat(options)
	if err != nil {
		t.Fatal(err)
	}
	fragments, err := fragmentFormat(options)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		pointer, fragment string // "" where the reason is not one of that form.
	}{
		{"MinLength", "/", "/"},
		{"MaxLength", "/" + strings.Repeat("a", 64), "/" + strings.Repeat("a", 64)},
		{"START", "ab", "ab"},
		{"ESCAPE", "/a~2", "/a~2"},
		{"ENCODING", "/a\xff", "/a%FF"},
		{"CHARACTER", "", "/a#"},
		{"PERCENT", "", "/a%"},
	} {
		calls := map[string]func() bool{}
		if tc.pointer != "" {
			calls["Format.Valid of pointers"] = func() bool { return pointers.Valid(tc.pointer) }
		}
		if tc.pointer != "" && tc.name != "MinLength" && tc.name != "MaxLength" {
			calls["Valid"] = func() bool { return jsonpointer.Standard.Valid(tc.pointer) }
		}
		if tc.name == "MaxLength" {
			long := tc.pointer + strings.Repeat("a", 1024)
			calls["Valid, too long"] = func() bool { return jsonpointer.Standard.Valid(long) }
			longFragment := tc.fragment + strings.Repeat("a", 8192)
			calls["StandardFragment.Valid, too long"] = func() bool { return jsonpointer.StandardFragment.Valid(longFragment) }
		}
		if tc.name != "MinLength" && tc.name != "MaxLength" {
			calls["StandardFragment.Valid"] = func() bool { return jsonpointer.StandardFragment.Valid(tc.fragment) }
		}
		calls["Format.Valid of fragments"] = func() bool { return fragments.Valid(tc.fragment) }
		for name, call := range calls {
			if call() {
				t.Errorf("%s of a text refused for %s: valid", name, tc.name)
			}
			if got := allocs(func() { sinkValid = call() }); got != 0 {
				t.Errorf("%s of a text refused for %s allocates %v times", name, tc.name, got)
			}
		}
	}
}

// bytesOf is the bytes that one call allocates, on average over n calls. It reads the allocator's
// own count of what has been allocated in all, so it is no test to run beside another.
func bytesOf(n int, call func()) float64 {
	var before, after runtime.MemStats
	call()
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range n {
		call()
	}
	runtime.ReadMemStats(&after)
	return float64(after.TotalAlloc-before.TotalAlloc) / float64(n)
}

// What a read makes is measured in bytes as well as in calls, since one call may make a great deal.
// A read of a pointer, of the largest text its options admit, allocates no byte. A fragment makes
// the octets that it stands for and no more but what the allocator rounds up, a page at most. A
// refusal makes its error, a constraint or a reason and an index, and nothing of
// the text, at the greatest size.
func TestTheBytesThatAReadMakes(t *testing.T) {
	pointers, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	fragments, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MaxLength: new(int64(65536))})
	if err != nil {
		t.Fatal(err)
	}
	pointer := "/" + strings.Repeat("a~0\u00e9", 1638) // 8,191 octets.
	pointer += "a"
	encoded := "/" + strings.Repeat("%61", 21845) // 65,536 octets, 21,846 decoded.
	plain := "/" + strings.Repeat("a", 65535)
	badPointer, badFragment, longPointer := pointer[:8191]+"~", encoded[:65535]+"#", "/"+strings.Repeat("a", 8192)
	mixed := strings.Repeat("/a%7E0b~1c", 6553) + "/aaaaa"
	if len(pointer) != 8192 || len(mixed) != 65536 || len(encoded) != 65536 {
		t.Fatal(len(pointer), len(mixed), len(encoded))
	}
	// The errors are the size of their fields, which an int of 32 bits makes smaller, and the
	// allocator rounds up to 8 bytes at least.
	parseError := float64(reflect.TypeFor[jsonpointer.SyntaxError]().Size())
	constraintError := float64(reflect.TypeFor[jsonpointer.ConstraintError]().Size())
	for _, tc := range []struct {
		name        string
		call        func()
		least, most float64 // The bytes allocated by a call.
	}{
		{"Parse at 8,192 octets", func() { sinkPointer, sinkError = pointers.Parse(pointer) }, 0, 0},
		{"Valid at 8,192 octets", func() { sinkValid = pointers.Valid(pointer) }, 0, 0},
		{"StandardFragment.Parse of no %, at 65,536 octets", func() { sinkPointer, sinkError = fragments.Parse(plain) }, 0, 0},
		{"StandardFragment.Parse, every octet encoded", func() { sinkPointer, sinkError = fragments.Parse(encoded) }, 21846, 21846 + 8192},
		{"StandardFragment.Parse, a mix", func() { sinkPointer, sinkError = fragments.Parse(mixed) }, 52430, 52430 + 8192},
		{"Parse refused at its last octet", func() { sinkPointer, sinkError = pointers.Parse(badPointer) }, parseError, parseError + 8},
		{"StandardFragment.Parse refused at its last octet", func() { sinkPointer, sinkError = fragments.Parse(badFragment) }, parseError, parseError + 8},
		{"Parse refused for its length", func() { sinkPointer, sinkError = pointers.Parse(longPointer) }, constraintError, constraintError + 8},
	} {
		got := bytesOf(200, tc.call)
		if got < tc.least-1 || got > tc.most+1 { // A byte of slack, for the runtime's own.
			t.Errorf("%s allocates %.1f bytes a call, want %v to %v", tc.name, got, tc.least, tc.most)
		}
	}
}
