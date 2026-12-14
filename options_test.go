package jsonpointer_test

import (
	"fmt"
	"strings"
	"testing"

	jsonpointer "github.com/ltr8-io/ltr8-jsonpointer-go"
)

// Options that admit nothing make no parser, each message compared whole and each rule broken
// alone, for a pointer and for a fragment. The Parser beside the error is the zero one.
func TestOptions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fragment bool
		options  jsonpointer.ParserOptions
		want     string // "" where the options make a parser.
	}{
		{"nothing", false, jsonpointer.ParserOptions{}, ""},
		{"the least and the greatest", false, jsonpointer.ParserOptions{MinLength: new(0), MaxLength: new(8192)}, ""},
		{"a maximum of 0", false, jsonpointer.ParserOptions{MaxLength: new(0)}, ""},
		{"a least of the default maximum", false, jsonpointer.ParserOptions{MinLength: new(1024)}, ""},
		{"a least and a maximum that are equal", false, jsonpointer.ParserOptions{MinLength: new(5), MaxLength: new(5)}, ""},
		{"a minimum below 0", false, jsonpointer.ParserOptions{MinLength: new(-1)}, "jsonpointer: MinLength is -1, below 0"},
		{"a maximum below 0", false, jsonpointer.ParserOptions{MaxLength: new(-1)}, "jsonpointer: MaxLength is -1, below 0"},
		{"a maximum past the upper bound", false, jsonpointer.ParserOptions{MaxLength: new(8193)}, "jsonpointer: MaxLength is 8193, above 8192"},
		{"a minimum past the maximum", false, jsonpointer.ParserOptions{MinLength: new(3), MaxLength: new(2)},
			"jsonpointer: MinLength is 3, above MaxLength, 2"},
		{"a minimum past a maximum of 0", false, jsonpointer.ParserOptions{MinLength: new(1), MaxLength: new(0)},
			"jsonpointer: MinLength is 1, above MaxLength, 0"},
		{"a minimum past the default maximum", false, jsonpointer.ParserOptions{MinLength: new(1025)},
			"jsonpointer: MinLength is 1025, above the 1024 that a text may hold where MaxLength is not set"},
		{"both below 0, the minimum first", false, jsonpointer.ParserOptions{MinLength: new(-2), MaxLength: new(-1)},
			"jsonpointer: MinLength is -2, below 0"},
		{"a minimum below 0 and a maximum past the bound, the minimum first", false,
			jsonpointer.ParserOptions{MinLength: new(-1), MaxLength: new(9000)}, "jsonpointer: MinLength is -1, below 0"},
		{"a maximum past the bound and a minimum past it", false, jsonpointer.ParserOptions{MinLength: new(9000), MaxLength: new(9000)},
			"jsonpointer: MaxLength is 9000, above 8192"},
		{"a fragment of nothing", true, jsonpointer.ParserOptions{}, ""},
		{"a fragment of the greatest", true, jsonpointer.ParserOptions{MaxLength: new(65536)}, ""},
		{"a fragment's minimum of the default maximum", true, jsonpointer.ParserOptions{MinLength: new(8192)}, ""},
		{"a fragment's minimum below 0", true, jsonpointer.ParserOptions{MinLength: new(-1)}, "jsonpointer: MinLength is -1, below 0"},
		{"a fragment's maximum below 0", true, jsonpointer.ParserOptions{MaxLength: new(-1)}, "jsonpointer: MaxLength is -1, below 0"},
		{"a fragment's maximum past the bound", true, jsonpointer.ParserOptions{MaxLength: new(65537)},
			"jsonpointer: MaxLength is 65537, above 65536"},
		{"a pointer's bound is not a fragment's", true, jsonpointer.ParserOptions{MaxLength: new(8193)}, ""},
		{"a fragment's minimum past the maximum", true, jsonpointer.ParserOptions{MinLength: new(9), MaxLength: new(8)},
			"jsonpointer: MinLength is 9, above MaxLength, 8"},
		{"a fragment's minimum past the default maximum", true, jsonpointer.ParserOptions{MinLength: new(8193)},
			"jsonpointer: MinLength is 8193, above the 8192 that a text may hold where MaxLength is not set"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parser, err := newParser(map[bool]string{false: "pointer", true: "fragment"}[tc.fragment], tc.options)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("refused: %v", err)
			case tc.want != "" && (err == nil || err.Error() != tc.want):
				t.Errorf("got %v, want %q", err, tc.want)
			}
			if tc.want != "" && !isZeroParser(parser) {
				t.Error("the Parser beside the error is not the zero one")
			}
			if tc.want != "" {
				if _, ok := err.(*jsonpointer.ParseError); ok {
					t.Error("the refusal of options is a ParseError")
				}
				if _, ok := err.(*jsonpointer.ConstraintError); ok {
					t.Error("the refusal of options is a ConstraintError")
				}
			}
		})
	}
}

// The defaults and the upper bounds of each form, and one byte more is refused: a pointer 1,024
// raised to 8,192, a fragment 8,192 raised to 65,536.
func TestTheDefaultAndTheUpperBound(t *testing.T) {
	for _, tc := range []struct {
		fragment             bool
		defaultMax, upperMax int
	}{{false, 1024, 8192}, {true, 8192, 65536}} {
		text := func(n int) string { return "/" + strings.Repeat("a", n-1) }
		read, valid := jsonpointer.Parse, jsonpointer.Valid
		if tc.fragment {
			read, valid = jsonpointer.ParseFragment, jsonpointer.ValidFragment
		}
		for _, n := range []int{tc.defaultMax - 1, tc.defaultMax} {
			if _, err := read(text(n)); err != nil || !valid(text(n)) {
				t.Errorf("fragment %v: %d bytes: %v", tc.fragment, n, err)
			}
		}
		_, err := read(text(tc.defaultMax + 1))
		if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != jsonpointer.ConstraintMaxLength || valid(text(tc.defaultMax+1)) {
			t.Errorf("fragment %v: %d bytes: %v", tc.fragment, tc.defaultMax+1, err)
		}
		raised, err := newParser(map[bool]string{false: "pointer", true: "fragment"}[tc.fragment],
			jsonpointer.ParserOptions{MaxLength: new(tc.upperMax)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := raised.Parse(text(tc.upperMax)); err != nil {
			t.Errorf("fragment %v: %d bytes at the upper bound: %v", tc.fragment, tc.upperMax, err)
		}
		if _, err := raised.Parse(text(tc.upperMax + 1)); err == nil {
			t.Errorf("fragment %v: %d bytes past the upper bound", tc.fragment, tc.upperMax+1)
		}
		// The default of a parser made of no maximum is the same, and a minimum alone changes none.
		plain, err := newParser(map[bool]string{false: "pointer", true: "fragment"}[tc.fragment],
			jsonpointer.ParserOptions{MinLength: new(1)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := plain.Parse(text(tc.defaultMax)); err != nil {
			t.Errorf("fragment %v: a minimum alone: %v", tc.fragment, err)
		}
		if _, err := plain.Parse(text(tc.defaultMax + 1)); err == nil {
			t.Errorf("fragment %v: a minimum alone raises the maximum", tc.fragment)
		}
	}
}

// The length is of octets, as the text is written: "~0" counts two, "%C3%A9" six, and 341
// characters of three octets after a "/" are a pointer of 1,024 and read by default.
func TestTheLengthIsOfOctetsAsWritten(t *testing.T) {
	euro := strings.Repeat("\u20ac", 341)
	if _, err := jsonpointer.Parse("/" + euro); err != nil {
		t.Errorf("341 characters of three octets: %v", err)
	}
	if _, err := jsonpointer.Parse("/" + euro + "\u20ac"); err == nil {
		t.Error("342 characters of three octets are refused by length")
	} else if _, ok := err.(*jsonpointer.ConstraintError); !ok {
		t.Errorf("342 characters: %v", err)
	}
	// A refusal by length is by the length alone, whatever else is wrong with the text.
	_, err := jsonpointer.Parse("x" + strings.Repeat("\xff~", 600))
	if _, ok := err.(*jsonpointer.ConstraintError); !ok {
		t.Errorf("a long text of faults: %v", err)
	}
	escapes := "/" + strings.Repeat("~0", 511) + "ab" // 1 + 1022 + 2 = 1025.
	if _, err := jsonpointer.Parse(escapes); err == nil {
		t.Errorf("an escape counts two octets: %d", len(escapes))
	}
	if _, err := jsonpointer.Parse(escapes[:len(escapes)-1]); err != nil {
		t.Error(err)
	}
	percents := "/" + strings.Repeat("%C3%A9", 1365) // 1 + 8190 = 8191.
	if _, err := jsonpointer.ParseFragment(percents); err != nil {
		t.Errorf("1,365 encoded characters of a fragment: %v", err)
	}
	if _, err := jsonpointer.ParseFragment(percents + "%C3%A9"); err == nil {
		t.Error("a fragment of 8,197 octets as written is read")
	}
	// The pointer that a long fragment stands for is not bound by a pointer's maximum.
	long, err := newParser("fragment", jsonpointer.ParserOptions{MaxLength: new(65536)})
	if err != nil {
		t.Fatal(err)
	}
	pointer, err := long.Parse("/" + strings.Repeat("a", 9000))
	if err != nil || len(pointer) != 9001 {
		t.Errorf("a pointer of 9,001 octets from a fragment: %d, %v", len(pointer), err)
	}
}

// A zero is a number that a caller sets, and a nil is no option: a maximum of 0 admits the empty
// text alone, and a minimum of 0 admits every.
func TestAZeroIsSet(t *testing.T) {
	parser, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(0)})
	if err != nil {
		t.Fatal(err)
	}
	if pointer, err := parser.Parse(""); pointer != "" || err != nil {
		t.Errorf("the empty text: %q, %v", pointer, err)
	}
	if _, err := parser.Parse("/"); err == nil {
		t.Error("a maximum of 0 admits more than the empty text")
	}
	if !parser.Valid("") || parser.Valid("/") {
		t.Error("Valid of a maximum of 0")
	}
	if parser, err = jsonpointer.NewParser(jsonpointer.ParserOptions{MinLength: new(0)}); err != nil || !parser.Valid("") {
		t.Errorf("a minimum of 0: %v", err)
	}
	if parser, err = jsonpointer.NewFragmentParser(jsonpointer.ParserOptions{MinLength: new(1)}); err != nil || parser.Valid("") || !parser.Valid("/") {
		t.Errorf("a minimum of 1 of a fragment: %v", err)
	}
}

// A parser keeps none of the caller's pointers, and options are not changed by it.
func TestNothingOfTheCallerIsKept(t *testing.T) {
	min, max := 2, 4
	options := jsonpointer.ParserOptions{MinLength: &min, MaxLength: &max}
	parser, err := jsonpointer.NewParser(options)
	if err != nil {
		t.Fatal(err)
	}
	min, max = 0, 1<<20
	if options.MinLength != &min || options.MaxLength != &max {
		t.Error("the options were changed")
	}
	if !parser.Valid("/a") || parser.Valid("") || parser.Valid("/abcd") {
		t.Error("a parser follows the caller's variables")
	}
	// The same options, once more with other numbers, give another parser.
	other, err := jsonpointer.NewParser(options)
	if err == nil {
		t.Errorf("a maximum past the bound makes a parser: %v", other)
	}
}

// The zero Parser reads nothing and panics, with a message that is compared, in each of its
// methods. A caller who ignores the error of NewParser meets it where the parser is used.
func TestZeroValues(t *testing.T) {
	const want = "jsonpointer: the zero Parser reads nothing; NewParser and NewFragmentParser make one"
	for name, use := range map[string]func(p jsonpointer.Parser){
		"Parse":        func(p jsonpointer.Parser) { _, _ = p.Parse("") },
		"Valid":        func(p jsonpointer.Parser) { p.Valid("") },
		"Parse, long":  func(p jsonpointer.Parser) { _, _ = p.Parse(strings.Repeat("a", 5000)) },
		"Valid, short": func(p jsonpointer.Parser) { p.Valid("/a") },
	} {
		func() {
			defer func() {
				if got := fmt.Sprint(recover()); got != want {
					t.Errorf("%s of the zero Parser: %q", name, got)
				}
			}()
			use(jsonpointer.Parser{})
		}()
	}
	// The zero ParserOptions are no option: the default.
	parser, err := jsonpointer.NewParser(jsonpointer.ParserOptions{})
	if err != nil || !parser.Valid("/"+strings.Repeat("a", 1023)) || parser.Valid("/"+strings.Repeat("a", 1024)) {
		t.Errorf("the zero options: %v", err)
	}
}
