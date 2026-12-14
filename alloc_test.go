package jsonpointer_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	jsonpointer "github.com/ltr8-io/ltr8-jsonpointer-go"
)

var (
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
	parser, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(2000)})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		call func()
		want float64
	}{
		"Parse":                  {func() { sinkPointer, sinkError = jsonpointer.Parse(long) }, 0},
		"Valid":                  {func() { _ = jsonpointer.Valid(long) }, 0},
		"Parser.Parse":           {func() { sinkPointer, sinkError = parser.Parse(long) }, 0},
		"Parser.Valid":           {func() { _ = parser.Valid(long) }, 0},
		"ParseFragment, no %":    {func() { sinkPointer, sinkError = jsonpointer.ParseFragment(plain) }, 0},
		"ParseFragment":          {func() { sinkPointer, sinkError = jsonpointer.ParseFragment(encoded) }, 1},
		"ValidFragment":          {func() { _ = jsonpointer.ValidFragment(encoded) }, 0},
		"ArrayIndex":             {func() { _, _ = jsonpointer.ArrayIndex("9007199254740991") }, 0},
		"IsArrayIndex":           {func() { _ = jsonpointer.IsArrayIndex("9007199254740991") }, 0},
		"IsAfterLast":            {func() { _ = jsonpointer.IsAfterLast("-") }, 0},
		"FromTokens":             {func() { sinkPointer, sinkError = jsonpointer.FromTokens("a", "b~", "c/") }, 1},
		"FromTokens of none":     {func() { sinkPointer, sinkError = jsonpointer.FromTokens() }, 0},
		"Child":                  {func() { sinkPointer, sinkError = jsonpointer.Child("/a/b", "c~") }, 1},
		"Fragment, to encode":    {func() { sinkString, sinkError = jsonpointer.Fragment("/a/\u00e9") }, 1},
		"Fragment, nothing to":   {func() { sinkString, sinkError = jsonpointer.Fragment("/a/b~0") }, 0},
		"Parse, a refusal":       {func() { sinkPointer, sinkError = jsonpointer.Parse(bad) }, 1},
		"ParseFragment, refused": {func() { sinkPointer, sinkError = jsonpointer.ParseFragment(badEncoded) }, 1},
	} {
		if got := allocs(tc.call); got != tc.want {
			t.Errorf("%s allocates %v times, want %v", name, got, tc.want)
		}
	}
}

// A refusal allocates its error alone, whatever the length of the text and wherever the fault is.
func TestARefusalOverALongTextAllocatesItsErrorAlone(t *testing.T) {
	big, err := jsonpointer.NewFragmentParser(jsonpointer.ParserOptions{MaxLength: new(65536)})
	if err != nil {
		t.Fatal(err)
	}
	pointers, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(8192)})
	if err != nil {
		t.Fatal(err)
	}
	a8k, e8k := strings.Repeat("a%C3%A9", 8000), strings.Repeat("a\u00e9", 2000)
	for _, tc := range []struct {
		name   string
		parser jsonpointer.Parser
		text   string
	}{
		{"a pointer, ESCAPE at the end", pointers, "/" + strings.Repeat("a", 8189) + "~"},
		{"a pointer, ENCODING at the end", pointers, "/" + e8k + "\xe3\x81"},
		{"a fragment, ENCODING at the end", big, "/" + a8k + "%E3%81"},
		{"a fragment, ESCAPE at the end", big, "/" + a8k + "~"},
		{"a fragment, CHARACTER at the end", big, "/" + a8k + "#"},
		{"a fragment, PERCENT at the end", big, "/" + a8k + "%"},
	} {
		if _, err := tc.parser.Parse(tc.text); err == nil {
			t.Fatalf("%s: read", tc.name)
		}
		if got := allocs(func() { sinkPointer, sinkError = tc.parser.Parse(tc.text) }); got != 1 || sinkError == nil {
			t.Errorf("%s: %v allocations, %v", tc.name, got, sinkError)
		}
	}
}
