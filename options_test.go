package jsonpointer_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	jsonpointer "ltr8.io/jsonpointer"
)

// Options that admit nothing make no parser, each message compared whole and each rule broken
// alone, for a pointer and for a fragment. The Parser beside the error is the zero one.
func TestOptions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fragment bool
		options  jsonpointer.Options
		want     string // "" where the options make a parser.
	}{
		{"nothing", false, jsonpointer.Options{}, ""},
		{"the least and the greatest", false, jsonpointer.Options{MinLength: new(int64(0)), MaxLength: new(int64(8192))}, ""},
		{"a maximum of 0", false, jsonpointer.Options{MaxLength: new(int64(0))}, ""},
		{"a least of the default maximum", false, jsonpointer.Options{MinLength: new(int64(1024))}, ""},
		{"a least and a maximum that are equal", false, jsonpointer.Options{MinLength: new(int64(5)), MaxLength: new(int64(5))}, ""},
		{"a minimum below 0", false, jsonpointer.Options{MinLength: new(int64(-1))}, "jsonpointer: MinLength is -1, below 0"},
		{"a maximum below 0", false, jsonpointer.Options{MaxLength: new(int64(-1))}, "jsonpointer: MaxLength is -1, below 0"},
		{"a maximum past the upper bound", false, jsonpointer.Options{MaxLength: new(int64(8193))}, "jsonpointer: MaxLength is 8193, above 8192"},
		{"a minimum past the maximum", false, jsonpointer.Options{MinLength: new(int64(3)), MaxLength: new(int64(2))},
			"jsonpointer: MinLength is 3, above MaxLength, 2"},
		{"a minimum past a maximum of 0", false, jsonpointer.Options{MinLength: new(int64(1)), MaxLength: new(int64(0))},
			"jsonpointer: MinLength is 1, above MaxLength, 0"},
		{"a minimum past the default maximum", false, jsonpointer.Options{MinLength: new(int64(1025))},
			"jsonpointer: MinLength is 1025, above the 1024 that a text may hold where MaxLength is not set"},
		{"both below 0, the minimum first", false, jsonpointer.Options{MinLength: new(int64(-2)), MaxLength: new(int64(-1))},
			"jsonpointer: MinLength is -2, below 0"},
		{"a minimum below 0 and a maximum past the bound, the minimum first", false,
			jsonpointer.Options{MinLength: new(int64(-1)), MaxLength: new(int64(9000))}, "jsonpointer: MinLength is -1, below 0"},
		{"a maximum past the bound and a minimum past it", false, jsonpointer.Options{MinLength: new(int64(9000)), MaxLength: new(int64(9000))},
			"jsonpointer: MaxLength is 9000, above 8192"},
		{"a fragment of nothing", true, jsonpointer.Options{}, ""},
		{"a fragment of the greatest", true, jsonpointer.Options{MaxLength: new(int64(65536))}, ""},
		{"a fragment's minimum of the default maximum", true, jsonpointer.Options{MinLength: new(int64(8192))}, ""},
		{"a fragment's minimum below 0", true, jsonpointer.Options{MinLength: new(int64(-1))}, "jsonpointer: MinLength is -1, below 0"},
		{"a fragment's maximum below 0", true, jsonpointer.Options{MaxLength: new(int64(-1))}, "jsonpointer: MaxLength is -1, below 0"},
		{"a fragment's maximum past the bound", true, jsonpointer.Options{MaxLength: new(int64(65537))},
			"jsonpointer: MaxLength is 65537, above 65536"},
		{"a pointer's bound is not a fragment's", true, jsonpointer.Options{MaxLength: new(int64(8193))}, ""},
		{"a fragment's minimum past the maximum", true, jsonpointer.Options{MinLength: new(int64(9)), MaxLength: new(int64(8))},
			"jsonpointer: MinLength is 9, above MaxLength, 8"},
		{"a fragment's minimum past the default maximum", true, jsonpointer.Options{MinLength: new(int64(8193))},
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
			if tc.want != "" && parser != nil {
				t.Error("the Parser beside the error is not the zero one")
			}
			if tc.want != "" {
				if _, ok := err.(*jsonpointer.SyntaxError); ok {
					t.Error("the refusal of options is a SyntaxError")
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
		read, valid := jsonpointer.Standard.Parse, jsonpointer.Standard.Valid
		if tc.fragment {
			read, valid = jsonpointer.StandardFragment.Parse, jsonpointer.StandardFragment.Valid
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
			jsonpointer.Options{MaxLength: new(int64(tc.upperMax))})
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
			jsonpointer.Options{MinLength: new(int64(1))})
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

// constraintOf is the constraint that a read is refused for, "" where it is read, and the reason's
// name in brackets where it is refused for the text's form.
func constraintOf(err error) string {
	switch refusal := err.(type) {
	case nil:
		return ""
	case *jsonpointer.ConstraintError:
		return string(refusal.Constraint)
	case *jsonpointer.SyntaxError:
		return "[" + string(refusal.Reason) + "]"
	}
	return err.Error()
}

// The length is of code points, as the text is written: a character of one to four octets counts
// one, "~0" counts two, "%C3%A9" six, and each maximal subpart of ill-formed octets one. A text of
// the limit is read, one under it too, and one over it is refused, whatever the octets.
func TestTheLengthIsOfCodePointsAsWritten(t *testing.T) {
	parser, err := jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(64)), MaxLength: new(int64(64))})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, unit string }{
		{"one octet", "a"},
		{"two octets", "\u00e9"},
		{"three octets", "\u20ac"},
		{"four octets", "\U0001f600"},
		{"a truncated sequence of two octets, one subpart", "\xe2\x82"},
		{"a truncated sequence of three octets, one subpart", "\xf0\x9f\x98"},
		{"a continuation octet with no lead, one subpart", "\x80"},
		{"an octet that begins nothing, one subpart", "\xff"},
	} {
		ill := !utf8.ValidString(tc.unit)
		want := ""
		if ill {
			want = "[ENCODING]"
		}
		at := func(n int) string { return "/" + strings.Repeat(tc.unit, n) }
		for _, c := range []struct {
			points int
			want   string
		}{{62, "MinLength"}, {63, want}, {64, "MaxLength"}} {
			// "/" is one: n units are n+1 code points.
			_, err := parser.Parse(at(c.points))
			if got := constraintOf(err); got != c.want {
				t.Errorf("%s, %d of them and the slash, a pointer of 64: %q, want %q", tc.name, c.points, got, c.want)
			}
		}
		// The default maximum, 1,024, with the same text.
		for _, c := range []struct {
			points int
			want   string
		}{{1023, want}, {1024, "MaxLength"}} {
			_, err := jsonpointer.Standard.Parse(at(c.points))
			if got := constraintOf(err); got != c.want {
				t.Errorf("%s, %d of them: %q, want %q", tc.name, c.points, got, c.want)
			}
			if valid := jsonpointer.Standard.Valid(at(c.points)); valid != (c.want == "" && !ill) {
				t.Errorf("%s, %d of them: Valid %v", tc.name, c.points, valid)
			}
		}
	}
	// A lead that its follower leaves is a subpart, and the follower another: ED A0 80 is three.
	for max, want := range map[int]string{2: "MaxLength", 3: "MaxLength", 4: "[ENCODING]"} {
		parser, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(max))})
		if err != nil {
			t.Fatal(err)
		}
		_, err = parser.Parse("/\xed\xa0\x80")
		if got := constraintOf(err); got != want {
			t.Errorf("ED A0 80 and a slash, a maximum of %d: %q, want %q", max, got, want)
		}
	}
	// A refusal by length is by the length alone, whatever else is wrong with the text.
	_, err = jsonpointer.Standard.Parse("x" + strings.Repeat("\xff~", 600))
	if _, ok := err.(*jsonpointer.ConstraintError); !ok {
		t.Errorf("a long text of faults: %v", err)
	}
	// And a text that is short in code points and long in octets is read.
	wide := "/" + strings.Repeat("\U0001f600", 1023) // 4,093 octets.
	if _, err := jsonpointer.Standard.Parse(wide); err != nil {
		t.Errorf("1,024 code points of four octets: %v", err)
	}
	escapes := "/" + strings.Repeat("~0", 511) + "ab" // 1 + 1022 + 2 = 1025.
	if _, err := jsonpointer.Standard.Parse(escapes); err == nil {
		t.Errorf("an escape counts two code points: %d", len(escapes))
	}
	if _, err := jsonpointer.Standard.Parse(escapes[:len(escapes)-1]); err != nil {
		t.Error(err)
	}
	percents := "/" + strings.Repeat("%C3%A9", 1365) // 1 + 8190 = 8191 code points.
	if _, err := jsonpointer.StandardFragment.Parse(percents); err != nil {
		t.Errorf("1,365 encoded characters of a fragment: %v", err)
	}
	if _, err := jsonpointer.StandardFragment.Parse(percents + "%C3%A9"); err == nil {
		t.Error("a fragment of 8,197 code points as written is read")
	}
	// The pointer that a long fragment stands for is not bound by a pointer's maximum.
	long, err := newParser("fragment", jsonpointer.Options{MaxLength: new(int64(65536))})
	if err != nil {
		t.Fatal(err)
	}
	pointer, err := long.Parse("/" + strings.Repeat("a", 9000))
	if err != nil || len(pointer) != 9001 {
		t.Errorf("a pointer of 9,001 bytes from a fragment: %d, %v", len(pointer), err)
	}
}

// A zero is a number that a caller sets, and a nil is no option: a maximum of 0 admits the empty
// text alone, and a minimum of 0 admits every.
func TestAZeroIsSet(t *testing.T) {
	parser, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(0))})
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
	if parser, err = jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(0))}); err != nil || !parser.Valid("") {
		t.Errorf("a minimum of 0: %v", err)
	}
	if parser, err = jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MinLength: new(int64(1))}); err != nil || parser.Valid("") || !parser.Valid("/") {
		t.Errorf("a minimum of 1 of a fragment: %v", err)
	}
}

// A parser keeps none of the caller's pointers, and options are not changed by it.
func TestNothingOfTheCallerIsKept(t *testing.T) {
	min, max := int64(2), int64(4)
	options := jsonpointer.Options{MinLength: &min, MaxLength: &max}
	parser, err := pointerFormat(options)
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
	other, err := pointerFormat(options)
	if err == nil {
		t.Errorf("a maximum past the bound makes a parser: %v", other)
	}
}

// The zero Format reads and writes nothing and panics, with a message that is compared, in each of
// its methods: it is no format that a caller made. A Format beside an error is nil.
func TestZeroValues(t *testing.T) {
	const want = "jsonpointer: the zero Format reads and writes nothing; NewFormat makes one"
	for name, use := range map[string]func(p *jsonpointer.Format){
		"Parse":        func(p *jsonpointer.Format) { _, _ = p.Parse("") },
		"Valid":        func(p *jsonpointer.Format) { p.Valid("") },
		"Parse, long":  func(p *jsonpointer.Format) { _, _ = p.Parse(strings.Repeat("a", 5000)) },
		"Valid, short": func(p *jsonpointer.Format) { p.Valid("/a") },
		"TryParse":     func(p *jsonpointer.Format) { _, _ = p.TryParse("/a") },
		"ParseString":  func(p *jsonpointer.Format) { _, _ = p.ParseString("/a") },
		"ParseBytes":   func(p *jsonpointer.Format) { _, _ = p.ParseBytes([]byte("/a"), 0, 2) },
		"ParseValue": func(p *jsonpointer.Format) {
			_, _ = jsonpointer.ParseValue(p, "/a", 0, func(n int, _ string) int { return n })
		},
		"Append":       func(p *jsonpointer.Format) { _, _ = p.Append(nil, "/a") },
		"AppendTokens": func(p *jsonpointer.Format) { _, _ = p.AppendTokens(nil, []string{"a"}) },
		"AppendString": func(p *jsonpointer.Format) { _, _ = p.AppendString(nil, "/a") },
		"Writable":     func(p *jsonpointer.Format) { p.Writable("/a") },
		"MaxLength":    func(p *jsonpointer.Format) { p.MaxLength() },
		"Form":         func(p *jsonpointer.Format) { p.Form() },
	} {
		func() {
			defer func() {
				if got := fmt.Sprint(recover()); got != want {
					t.Errorf("%s of the zero Format: %q", name, got)
				}
			}()
			use(new(jsonpointer.Format))
		}()
	}
	// The zero Options are no option: the default.
	parser, err := jsonpointer.NewFormat(jsonpointer.Options{})
	if err != nil || !parser.Valid("/"+strings.Repeat("a", 1023)) || parser.Valid("/"+strings.Repeat("a", 1024)) {
		t.Errorf("the zero options: %v", err)
	}
}

// newParser is the format of a form by its name in the hub's suite, made with the options.
func newParser(format string, options jsonpointer.Options) (*jsonpointer.Format, error) {
	if format == "fragment" {
		return fragmentFormat(options)
	}
	return pointerFormat(options)
}
