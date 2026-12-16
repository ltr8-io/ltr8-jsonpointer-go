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
	pointer, err := jsonpointer.Parse("/a~1b/0")
	if err != nil {
		panic(err)
	}
	fmt.Printf("%q %q\n", slices.Collect(pointer.Tokens()), pointer.Parent())
	fragment, err := jsonpointer.Fragment(pointer)
	fmt.Println(fragment, err)
	// Output:
	// ["a/b" "0"] "/a~1b"
	// /a~1b/0 <nil>
}

func ExampleParse() {
	_, err := jsonpointer.Parse("/a~2")
	if refusal, ok := errors.AsType[*jsonpointer.SyntaxError](err); ok {
		fmt.Println(refusal.Reason, refusal.Index)
	}
	_, err = jsonpointer.Parse("/" + strings.Repeat("a", 1024))
	fmt.Println(err)
	// Output:
	// ESCAPE 2
	// jsonpointer: the text is longer than MaxLength, 1024 code points
}

func ExampleParseFragment() {
	pointer, err := jsonpointer.ParseFragment("/c%25d/e%5Ef/%7E0")
	fmt.Printf("%q %v\n", slices.Collect(pointer.Tokens()), err)
	_, err = jsonpointer.ParseFragment("#/foo")
	fmt.Println(err)
	// Output:
	// ["c%d" "e^f" "~"] <nil>
	// jsonpointer: a character that a fragment does not admit, at byte 0
}

func ExampleValid() {
	fmt.Println(jsonpointer.Valid(""), jsonpointer.Valid("/a~0"), jsonpointer.Valid("a"), jsonpointer.Valid("/~"))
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
	parent, _ := jsonpointer.Parse("/foo")
	child, err := jsonpointer.Child(parent, "0")
	fmt.Println(child, err)
	_, err = jsonpointer.Child(jsontext.Pointer("foo"), "0") // A conversion judges nothing.
	fmt.Println(err)
	// Output:
	// /foo/0 <nil>
	// jsonpointer: a pointer that is not empty does not begin with /, at byte 0
}

func ExampleFragment() {
	pointer, _ := jsonpointer.FromTokens("c%d", "e^f", "g|h", "\u00e9")
	fragment, err := jsonpointer.Fragment(pointer)
	fmt.Println(fragment, err)
	// Output:
	// /c%25d/e%5Ef/g%7Ch/%C3%A9 <nil>
}

func ExampleNewParser() {
	parser, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(8192)})
	if err != nil {
		panic(err)
	}
	long := "/" + strings.Repeat("a", 4000)
	_, err = jsonpointer.Parse(long) // Past the default of 1,024.
	fmt.Println(err)
	_, err = parser.Parse(long)
	fmt.Println(err)
	_, err = jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(8193)})
	fmt.Println(err)
	// Output:
	// jsonpointer: the text is longer than MaxLength, 1024 code points
	// <nil>
	// jsonpointer: MaxLength is 8193, above 8192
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
