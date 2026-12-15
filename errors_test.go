package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"reflect"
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
		{&jsonpointer.ParseError{Reason: jsonpointer.ReasonCharacter, Index: 7}, "jsonpointer: a character that a fragment does not admit, at byte 7"},
		{&jsonpointer.ParseError{Reason: jsonpointer.ReasonPercent, Index: 0}, "jsonpointer: a % that two hexadecimal digits do not follow, at byte 0"},
		{&jsonpointer.ParseError{Reason: jsonpointer.ReasonEncoding, Index: 12}, "jsonpointer: the text is not well-formed UTF-8, at byte 12"},
		{&jsonpointer.ParseError{Reason: jsonpointer.ReasonStart, Index: 0}, "jsonpointer: a pointer that is not empty does not begin with /, at byte 0"},
		{&jsonpointer.ParseError{Reason: jsonpointer.ReasonEscape, Index: 3}, "jsonpointer: a ~ that 0 or 1 does not follow, at byte 3"},
		{&jsonpointer.ParseError{Reason: "OTHER", Index: 5}, "jsonpointer: OTHER, at byte 5"},
		{&jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMinLength}, "jsonpointer: the text is shorter than MinLength"},
		{&jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMaxLength}, "jsonpointer: the text is longer than MaxLength"},
		{&jsonpointer.ConstraintError{Constraint: "Other"}, "jsonpointer: the text breaks Other"},
		{&jsonpointer.TokenError{Reason: jsonpointer.ReasonEncoding, Token: 2}, "jsonpointer: token 2 is not well-formed UTF-8"},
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
		{"START", second(jsonpointer.Parse(secret + "/a")), "jsonpointer: a pointer that is not empty does not begin with /, at byte 0"},
		{"ESCAPE", second(jsonpointer.Parse("/" + secret + "~" + secret)), "jsonpointer: a ~ that 0 or 1 does not follow, at byte 14"},
		{"ENCODING", second(jsonpointer.Parse("/" + secret + "\xff" + secret)), "jsonpointer: the text is not well-formed UTF-8, at byte 14"},
		{"CHARACTER", second(jsonpointer.ParseFragment("/" + secret)), "jsonpointer: a character that a fragment does not admit, at byte 2"},
		{"PERCENT", second(jsonpointer.ParseFragment("/a%4")), "jsonpointer: a % that two hexadecimal digits do not follow, at byte 2"},
		{"MaxLength", second(jsonpointer.Parse("/" + strings.Repeat(secret, 1000))), "jsonpointer: the text is longer than MaxLength, 1024 code points"},
		{"MinLength", second(minimum(t, "/"+secret)), "jsonpointer: the text is shorter than MinLength, " + strconv.Itoa(len("/"+secret)+1) + " code points"},
		{"a token", second(jsonpointer.FromTokens(secret, "\xff"+secret)), "jsonpointer: token 1 is not well-formed UTF-8"},
		{"a token of Child", second(jsonpointer.Child("/"+secret, "\xff"+secret)), "jsonpointer: the token is not well-formed UTF-8"},
		{"a pointer of Child", second(jsonpointer.Child(jsontext.Pointer(secret), "a")), "jsonpointer: a pointer that is not empty does not begin with /, at byte 0"},
		{"a pointer of Fragment", func() error { _, err := jsonpointer.Fragment("/" + secret + "~"); return err }(),
			"jsonpointer: a ~ that 0 or 1 does not follow, at byte 14"},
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

// A parser's refusal states its limit, and 0 is a limit like another: a MaxLength of 0 is stated as
// 0. An error that a caller builds states none, whatever its fields, since the limit is private and
// the caller cannot set it.
func TestAConstraintErrorStatesItsLimit(t *testing.T) {
	zero, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(0)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = zero.Parse("/")
	if got, want := fmt.Sprint(err), "jsonpointer: the text is longer than MaxLength, 0 code points"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	four, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MinLength: new(4)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = four.Parse("/\u00e9")
	if got, want := fmt.Sprint(err), "jsonpointer: the text is shorter than MinLength, 4 code points"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	built := &jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMaxLength}
	if got, want := built.Error(), "jsonpointer: the text is longer than MaxLength"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

// No error holds a string, a slice, a pointer or anything that could hold the text: each is a name
// of a reason or a constraint, and numbers.
func TestNoErrorHoldsTheText(t *testing.T) {
	for _, value := range []any{jsonpointer.ParseError{}, jsonpointer.ConstraintError{}, jsonpointer.TokenError{}} {
		typ := reflect.TypeOf(value)
		for i := range typ.NumField() {
			field := typ.Field(i)
			switch field.Type {
			case reflect.TypeFor[jsonpointer.Reason](), reflect.TypeFor[jsonpointer.Constraint](), reflect.TypeFor[int](), reflect.TypeFor[bool]():
			default:
				t.Errorf("%v holds a %v, %s", typ, field.Type, field.Name)
			}
		}
	}
}

// A refusal is the *ParseError, the *ConstraintError or the *TokenError itself and never wrapped in
// another, which errors.As finds as well.
func TestErrorsAreFoundByType(t *testing.T) {
	_, err := jsonpointer.Parse("a")
	if refusal, ok := err.(*jsonpointer.ParseError); !ok || refusal.Reason != jsonpointer.ReasonStart {
		t.Errorf("Parse answers a %T", err)
	}
	if refusal, ok := errors.AsType[*jsonpointer.ParseError](fmt.Errorf("wrapped: %w", err)); !ok || refusal.Index != 0 {
		t.Errorf("errors.As does not find the refusal: %v", refusal)
	}
	_, err = jsonpointer.Parse(strings.Repeat("/", 1025))
	if _, ok := err.(*jsonpointer.ConstraintError); !ok {
		t.Errorf("Parse answers a %T", err)
	}
	if _, ok := errors.AsType[*jsonpointer.ParseError](err); ok {
		t.Error("a ConstraintError is a ParseError")
	}
	_, err = jsonpointer.FromTokens("\xff")
	if _, ok := err.(*jsonpointer.TokenError); !ok {
		t.Errorf("FromTokens answers a %T", err)
	}
	if _, ok := errors.AsType[*jsonpointer.ParseError](err); ok {
		t.Error("a TokenError is a ParseError")
	}
}

func minimum(t *testing.T, text string) (string, error) {
	t.Helper()
	parser, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MinLength: new(len(text) + 1)})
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
