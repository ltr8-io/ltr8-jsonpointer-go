package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

func Example() {
	pointer, err := jsonpointer.Standard.Parse("/a~1b/0")
	if err != nil {
		panic(err)
	}
	fmt.Printf("%q %q\n", slices.Collect(pointer.Tokens()), pointer.Parent())
	fragment, err := jsonpointer.StandardFragment.Append(nil, pointer)
	fmt.Println(string(fragment), err)
	// Output:
	// ["a/b" "0"] "/a~1b"
	// /a~1b/0 <nil>
}

func ExampleFormat_Parse() {
	_, err := jsonpointer.Standard.Parse("/a~2")
	if refusal, ok := errors.AsType[*jsonpointer.SyntaxError](err); ok {
		fmt.Println(refusal.Reason, refusal.Index)
	}
	_, err = jsonpointer.Standard.Parse("/" + strings.Repeat("a", 1024))
	fmt.Println(err)
	// Output:
	// ESCAPE 2
	// jsonpointer: the text is longer than MaxLength, 1024 code points
}

func ExampleFormat_Parse_fragment() {
	pointer, err := jsonpointer.StandardFragment.Parse("/c%25d/e%5Ef/%7E0")
	fmt.Printf("%q %v\n", slices.Collect(pointer.Tokens()), err)
	_, err = jsonpointer.StandardFragment.Parse("#/foo")
	fmt.Println(err)
	// Output:
	// ["c%d" "e^f" "~"] <nil>
	// jsonpointer: a character that a fragment does not admit, at byte 0
}

func ExampleFormat_ParseRange() {
	document := `{"$ref": "/a~2"}`
	_, err := jsonpointer.Standard.ParseRange(document, 10, 14)
	fmt.Println(err)
	_, ok := jsonpointer.Standard.TryParseRange(document, 10, 14)
	fmt.Println(ok)
	// Output:
	// jsonpointer: a ~ that 0 or 1 does not follow, at byte 12
	// false
}

func ExampleFormat_Valid() {
	fmt.Println(jsonpointer.Standard.Valid(""), jsonpointer.Standard.Valid("/a~0"),
		jsonpointer.Standard.Valid("a"), jsonpointer.Standard.Valid("/~"))
	// Output:
	// true true false false
}

func ExampleFromTokens() {
	pointer, err := jsonpointer.FromTokens("m~n", "a/b", "")
	fmt.Println(pointer, err)
	_, err = jsonpointer.FromTokens("a", "\xff")
	fmt.Println(err)
	// Output:
	// /m~0n/a~1b/ <nil>
	// jsonpointer: token 1 is not well-formed UTF-8
}

func ExampleChild() {
	parent, _ := jsonpointer.Standard.Parse("/foo")
	child, err := jsonpointer.Child(parent, "0")
	fmt.Println(child, err)
	_, err = jsonpointer.Child(jsontext.Pointer("foo"), "0") // A conversion judges nothing.
	fmt.Println(err)
	// Output:
	// /foo/0 <nil>
	// jsonpointer: a pointer that is not empty does not begin with /, at byte 0
}

func ExampleFormat_Append() {
	pointer, _ := jsonpointer.FromTokens("c%d", "e^f", "g|h", "\u00e9")
	fragment, err := jsonpointer.StandardFragment.Append(nil, pointer)
	fmt.Println(string(fragment), err)
	_, err = jsonpointer.Standard.Append(nil, jsontext.Pointer("/a~2")) // A conversion judges nothing.
	fmt.Println(err)
	// Output:
	// /c%25d/e%5Ef/g%7Ch/%C3%A9 <nil>
	// jsonpointer: a ~ that 0 or 1 does not follow, at byte 2
}

func ExampleFormat_AppendTokens() {
	text, err := jsonpointer.Standard.AppendTokens(nil, []string{"m~n", "a/b"})
	fmt.Println(string(text), err)
	fragment, err := jsonpointer.StandardFragment.AppendTokens([]byte("#"), []string{"a b", "\u00e9"})
	fmt.Println(string(fragment), err)
	_, err = jsonpointer.Standard.AppendTokens(nil, []string{"a", "\xff"})
	fmt.Println(err)
	// Output:
	// /m~0n/a~1b <nil>
	// #/a%20b/%C3%A9 <nil>
	// jsonpointer: token 1 is not well-formed UTF-8
}

func ExampleParseValue() {
	depth, err := jsonpointer.ParseValue(jsonpointer.StandardFragment, "/a/b%7E1c/0", 0,
		func(depth int, token string) int { return depth + 1 })
	fmt.Println(depth, err)
	names, err := jsonpointer.ParseValue(jsonpointer.Standard, "/a~1b/~0", []string(nil),
		func(names []string, token string) []string { return append(names, token) })
	fmt.Printf("%q %v\n", names, err)
	// Output:
	// 3 <nil>
	// ["a/b" "~"] <nil>
}

func ExampleNewFormat() {
	format, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8192))})
	if err != nil {
		panic(err)
	}
	long := "/" + strings.Repeat("a", 4000)
	_, err = jsonpointer.Standard.Parse(long) // Past the default of 1,024.
	fmt.Println(err)
	_, err = format.Parse(long)
	fmt.Println(err, format.MaxLength())
	_, err = jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8193))})
	fmt.Println(err)
	// Output:
	// jsonpointer: the text is longer than MaxLength, 1024 code points
	// <nil> 8192
	// jsonpointer: MaxLength is 8193, above 8192
}

// field is a caller's own refusal: its error names the field and quotes the text, which the
// library's errors never do.
type field string

func (name field) Syntax(text string, from, to int, f *jsonpointer.Format, reason jsonpointer.Reason, index int) error {
	return fmt.Errorf("%s: %q is no pointer: %s at %d", name, text[from:to], reason, index)
}

func (name field) Length(text string, from, to int, f *jsonpointer.Format, c jsonpointer.Constraint,
	count, bound int64) error {
	return fmt.Errorf("%s: %d code points, past %s %d", name, count, c, bound)
}

func ExampleReadRefusal() {
	format, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8)),
		ReadRefusal: field("$ref")})
	if err != nil {
		panic(err)
	}
	_, err = format.Parse("/a~2")
	fmt.Println(err)
	_, err = format.Parse("/abcdefghij")
	fmt.Println(err)
	// Output:
	// $ref: "/a~2" is no pointer: ESCAPE at 2
	// $ref: 11 code points, past MaxLength 8
}

func ExampleArrayIndex() {
	for _, token := range []string{"0", "007", "9007199254740991", "9007199254740992", "-"} {
		value, ok := jsonpointer.ArrayIndex(token)
		fmt.Println(token, jsonpointer.IsArrayIndex(token), value, ok, jsonpointer.IsAfterLast(token))
	}
	// Output:
	// 0 true 0 true false
	// 007 false 0 false false
	// 9007199254740991 true 9007199254740991 true false
	// 9007199254740992 true 0 false false
	// - false 0 false true
}

// The README's examples are these, which run: a block of the README that no example holds fails.
func TestReadmeExamplesAreRun(t *testing.T) {
	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(string(readme), -1)
	if len(blocks) < 4 {
		t.Errorf("the README has %d examples", len(blocks))
	}
	unindented := regexp.MustCompile(`(?m)^[\t ]+`)
	run := unindented.ReplaceAllString(string(source), "")
	for _, block := range blocks {
		if !strings.Contains(run, unindented.ReplaceAllString(block[1], "")) {
			t.Errorf("no example test has this of the README:\n%s", block[1])
		}
	}
}
