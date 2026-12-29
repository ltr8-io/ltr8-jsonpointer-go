package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

// Each message is compared whole, one for each reason, each constraint and each way that options
// admit nothing. A message names the place and quotes none of the text.
func TestMessages(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&jsonpointer.SyntaxError{Reason: jsonpointer.ReasonCharacter, Index: 7}, "jsonpointer: a character that a fragment does not admit, at byte 7"},
		{&jsonpointer.SyntaxError{Reason: jsonpointer.ReasonPercent, Index: 0}, "jsonpointer: a % that two hexadecimal digits do not follow, at byte 0"},
		{&jsonpointer.SyntaxError{Reason: jsonpointer.ReasonEncoding, Index: 12}, "jsonpointer: the text is not well-formed UTF-8, at byte 12"},
		{&jsonpointer.SyntaxError{Reason: jsonpointer.ReasonStart, Index: 0}, "jsonpointer: a pointer that is not empty does not begin with /, at byte 0"},
		{&jsonpointer.SyntaxError{Reason: jsonpointer.ReasonEscape, Index: 3}, "jsonpointer: a ~ that 0 or 1 does not follow, at byte 3"},
		{&jsonpointer.SyntaxError{Reason: "OTHER", Index: 5}, "jsonpointer: OTHER, at byte 5"},
		{&jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMinLength, Bound: -1}, "jsonpointer: the text is shorter than MinLength"},
		{&jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMaxLength, Bound: -1}, "jsonpointer: the text is longer than MaxLength"},
		{&jsonpointer.ConstraintError{Constraint: "Other", Bound: -1}, "jsonpointer: the text breaks Other"},
		{&jsonpointer.TokenError{Reason: jsonpointer.TokenReasonEncoding, Token: 2}, "jsonpointer: token 2 is not well-formed UTF-8"},
	} {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("message %q, want %q", got, tc.want)
		}
	}
}

// The refusals that the library makes carry the messages above, over texts that hold characters
// beyond ASCII before and after the fault, and the text is in none of them, nor in what a log of
// the whole error prints.
func TestErrorsHoldNoText(t *testing.T) {
	const secret = "s\u00e9cr\u20acT\U0001F600"
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"START", second(jsonpointer.Standard.Parse(secret + "/a")), "jsonpointer: a pointer that is not empty does not begin with /, at byte 0"},
		{"ESCAPE", second(jsonpointer.Standard.Parse("/" + secret + "~" + secret)), "jsonpointer: a ~ that 0 or 1 does not follow, at byte 14"},
		{"ENCODING", second(jsonpointer.Standard.Parse("/" + secret + "\xff" + secret)), "jsonpointer: the text is not well-formed UTF-8, at byte 14"},
		{"CHARACTER", second(jsonpointer.StandardFragment.Parse("/" + secret)), "jsonpointer: a character that a fragment does not admit, at byte 2"},
		{"PERCENT", second(jsonpointer.StandardFragment.Parse("/a%4")), "jsonpointer: a % that two hexadecimal digits do not follow, at byte 2"},
		{"MaxLength", second(jsonpointer.Standard.Parse("/" + strings.Repeat(secret, 1000))), "jsonpointer: the text is longer than MaxLength, 1024 code points"},
		{"MinLength", second(minimum(t, "/"+secret)), "jsonpointer: the text is shorter than MinLength, " + strconv.Itoa(len("/"+secret)+1) + " code points"},
		{"a token", second(jsonpointer.FromTokens(secret, "\xff"+secret)), "jsonpointer: token 1 is not well-formed UTF-8"},
		{"a token of Child", second(jsonpointer.Child("/"+secret, "\xff"+secret)), "jsonpointer: the token is not well-formed UTF-8"},
		{"a pointer of Child", second(jsonpointer.Child(jsontext.Pointer(secret), "a")), "jsonpointer: a pointer that is not empty does not begin with /, at byte 0"},
		{"a pointer of Fragment", func() error { _, err := jsonpointer.Fragment("/" + secret + "~"); return err }(),
			"jsonpointer: a ~ that 0 or 1 does not follow, at byte 14"},
		// The fragment written encodes the nine octets of the secret beyond ASCII, two bytes more
		// each, so its "~" is at 32.
		{"a pointer of a fragment's Append", second(jsonpointer.StandardFragment.Append(nil, jsontext.Pointer("/"+secret+"~"))),
			"jsonpointer: a ~ that 0 or 1 does not follow, at byte 32"},
		{"a pointer of Append", second(jsonpointer.Standard.Append(nil, jsontext.Pointer("/"+secret+"~"))),
			"jsonpointer: a ~ that 0 or 1 does not follow, at byte 14"},
		{"a text of AppendString", second(jsonpointer.Standard.AppendString(nil, "/"+secret+"~")),
			"jsonpointer: a ~ that 0 or 1 does not follow, at byte 14"},
		{"a token of AppendTokens", second(jsonpointer.StandardFragment.AppendTokens(nil, []string{secret, "\xff" + secret})),
			"jsonpointer: token 1 is not well-formed UTF-8"},
		{"a length of Append", second(jsonpointer.Standard.Append(nil, jsontext.Pointer("/"+strings.Repeat(secret, 1000)))),
			"jsonpointer: the text is longer than MaxLength, 1024 code points"},
	} {
		if tc.err == nil || tc.err.Error() != tc.want {
			t.Errorf("%s: %v, want %q", tc.name, tc.err, tc.want)
			continue
		}
		for _, shown := range []string{tc.err.Error(), fmt.Sprintf("%v %+v %#v %s %q", tc.err, tc.err, tc.err, tc.err, tc.err)} {
			for _, part := range []string{"s\u00e9cr", "cr\u20ac", "\U0001F600", "\xff", "secret", "s\\u00e9", "\\U0001f600"} {
				if strings.Contains(shown, part) {
					t.Errorf("%s: %q shows %q of the text", tc.name, shown, part)
				}
			}
		}
	}
}

func second[T any](_ T, err error) error { return err }

// A refusal of a text of the characters its own words hold, "~", "/" and "%", holds no run of
// three of them, which a check of a secret's characters alone would not see.
func TestNoErrorHoldsARunOfThePunctuation(t *testing.T) {
	for _, text := range []string{"/~~~", "/~/~x", "~~~/", "/a~~~b", "/%%%", "/%%~", "/~%%%", "///~~"} {
		var errs []error
		for _, f := range []*jsonpointer.Format{jsonpointer.Standard, jsonpointer.StandardFragment} {
			errs = append(errs, second(f.Parse(text)), second(f.ParseString(text)),
				second(f.AppendString(nil, text)), second(f.Append(nil, jsontext.Pointer(text))))
		}
		errs = append(errs, second(jsonpointer.Fragment(jsontext.Pointer(text))),
			second(jsonpointer.Child(jsontext.Pointer(text), "a")))
		if !slices.ContainsFunc(errs, func(err error) bool { return err != nil }) {
			t.Errorf("%q is refused by none", text)
		}
		runes := []rune(text)
		for i, err := range errs {
			if err == nil {
				continue
			}
			shown := fmt.Sprintf("%s %v %+v %#v %q", err.Error(), err, err, err, err)
			for at := 0; at+3 <= len(runes); at++ {
				if run := string(runes[at : at+3]); strings.Contains(shown, run) {
					t.Errorf("%q, refusal %d: %q shows %q of the text", text, i, shown, run)
				}
			}
		}
	}
}

// A parser's refusal states its bound, and 0 is a bound like another: a MaxLength of 0 is stated as
// 0, and is the Bound. An error that a caller builds with a Bound of -1 states none.
func TestAConstraintErrorStatesItsLimit(t *testing.T) {
	zero, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(0))})
	if err != nil {
		t.Fatal(err)
	}
	_, err = zero.Parse("/")
	if got, want := fmt.Sprint(err), "jsonpointer: the text is longer than MaxLength, 0 code points"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	four, err := jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(4))})
	if err != nil {
		t.Fatal(err)
	}
	_, err = four.Parse("/\u00e9")
	if got, want := fmt.Sprint(err), "jsonpointer: the text is shorter than MinLength, 4 code points"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	var held *jsonpointer.ConstraintError
	if !errors.As(second(four.Parse("/")), &held) || held.Bound != 4 {
		t.Errorf("Bound is %v", held)
	}
	built := &jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMaxLength, Bound: -1}
	if got, want := built.Error(), "jsonpointer: the text is longer than MaxLength"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

// No error holds a string, a slice, a pointer or anything that could hold the text: each is a name
// of a reason or a constraint, and numbers.
func TestNoErrorHoldsTheText(t *testing.T) {
	for _, value := range []any{jsonpointer.SyntaxError{}, jsonpointer.ConstraintError{}, jsonpointer.TokenError{}} {
		typ := reflect.TypeOf(value)
		for i := range typ.NumField() {
			field := typ.Field(i)
			switch field.Type {
			case reflect.TypeFor[jsonpointer.Reason](), reflect.TypeFor[jsonpointer.Constraint](),
				reflect.TypeFor[jsonpointer.TokenReason](), reflect.TypeFor[int](), reflect.TypeFor[int64](),
				reflect.TypeFor[bool]():
			default:
				t.Errorf("%v holds a %v, %s", typ, field.Type, field.Name)
			}
		}
	}
}

// A refusal is the *SyntaxError, the *ConstraintError or the *TokenError itself and never wrapped
// in another, which errors.As finds as well.
func TestErrorsAreFoundByType(t *testing.T) {
	_, err := jsonpointer.Standard.Parse("a")
	if refusal, ok := err.(*jsonpointer.SyntaxError); !ok || refusal.Reason != jsonpointer.ReasonStart {
		t.Errorf("Parse answers a %T", err)
	}
	if refusal, ok := errors.AsType[*jsonpointer.SyntaxError](fmt.Errorf("wrapped: %w", err)); !ok || refusal.Index != 0 {
		t.Errorf("errors.As does not find the refusal: %v", refusal)
	}
	_, err = jsonpointer.Standard.Parse(strings.Repeat("/", 1025))
	if _, ok := err.(*jsonpointer.ConstraintError); !ok {
		t.Errorf("Parse answers a %T", err)
	}
	if _, ok := errors.AsType[*jsonpointer.SyntaxError](err); ok {
		t.Error("a ConstraintError is a SyntaxError")
	}
	_, err = jsonpointer.FromTokens("\xff")
	if _, ok := err.(*jsonpointer.TokenError); !ok {
		t.Errorf("FromTokens answers a %T", err)
	}
	if _, ok := errors.AsType[*jsonpointer.SyntaxError](err); ok {
		t.Error("a TokenError is a SyntaxError")
	}
}

func minimum(t *testing.T, text string) (string, error) {
	t.Helper()
	parser, err := jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(len(text) + 1))})
	if err != nil {
		t.Fatal(err)
	}
	pointer, err := parser.Parse(text)
	return string(pointer), err
}

// The reasons and the constraints are named as the suite and the hub's surface name them.
func TestTheNamesAreTheSuites(t *testing.T) {
	for got, want := range map[jsonpointer.Reason]string{
		jsonpointer.ReasonCharacter: "CHARACTER", jsonpointer.ReasonPercent: "PERCENT", jsonpointer.ReasonEncoding: "ENCODING",
		jsonpointer.ReasonStart: "START", jsonpointer.ReasonEscape: "ESCAPE",
	} {
		if string(got) != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if jsonpointer.ConstraintMinLength != "MinLength" || jsonpointer.ConstraintMaxLength != "MaxLength" {
		t.Error("a constraint is named as the field of the options is")
	}
}

// A ParserError is a *SyntaxError or a *ConstraintError, and errors.As finds either by it.
func TestParserError(t *testing.T) {
	parser, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]any{"/abcd": &jsonpointer.ConstraintError{}, "a": &jsonpointer.SyntaxError{}} {
		var pe jsonpointer.ParserError
		if !errors.As(second(parser.Parse(text)), &pe) {
			t.Fatalf("%q is no ParserError", text)
		}
		if fmt.Sprintf("%T", pe) != fmt.Sprintf("%T", want) {
			t.Errorf("%q: a %T", text, pe)
		}
	}
}
