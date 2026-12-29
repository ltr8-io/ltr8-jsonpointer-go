package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	jsonpointer "ltr8.io/jsonpointer"
)

// noUTF8 are texts whose octets are no UTF-8, one of each kind of Table 3-7's faults: an octet that
// begins no sequence, a sequence cut short, an overlong form, an encoded surrogate and a code point
// past U+10FFFF.
var noUTF8 = []string{"\xff", "\xc3", "\xe2\x82", "\xc0\xaf", "\xed\xa0\x80", "\xf4\x90\x80\x80"}

// formatsToTrust are the formats a caller's values are handed to: of no option, of bounds, and of a
// caller's refusals.
func formatsToTrust(t *testing.T) []*jsonpointer.Format {
	t.Helper()
	var formats []*jsonpointer.Format
	for _, o := range []jsonpointer.Options{
		{}, {Form: jsonpointer.FormFragment},
		{MinLength: new(int64(2)), MaxLength: new(int64(8))},
		{Form: jsonpointer.FormFragment, MinLength: new(int64(2)), MaxLength: new(int64(16))},
		{ReadRefusal: heldRead{}, WriteRefusal: heldWrite{}},
		{Form: jsonpointer.FormFragment, ReadRefusal: heldRead{}, WriteRefusal: heldWrite{}},
	} {
		f, err := jsonpointer.NewFormat(o)
		if err != nil {
			t.Fatal(err)
		}
		formats = append(formats, f)
	}
	return formats
}

// What a caller hands a write is not trusted. A jsontext.Pointer is a string that a conversion
// makes of any octets, the zero one among them, and a token or a text may be no UTF-8: each is
// written as the write rule says or refused as the read of its text refuses, and none panics or is
// written with another character in its place.
func TestWhatACallerHandsAWriteIsNotTrusted(t *testing.T) {
	var zero jsontext.Pointer
	values := []jsontext.Pointer{zero, "abc", "/a~", "/a~2", "~0", "/\U0001F600~", "a\xff"}
	for _, octets := range noUTF8 {
		values = append(values, jsontext.Pointer("/"+octets), jsontext.Pointer("/a/"+octets+"~"),
			jsontext.Pointer(octets))
	}
	for _, f := range formatsToTrust(t) {
		for _, p := range values {
			_, readErr := f.Parse(string(p))
			if f.Form() == jsonpointer.FormFragment {
				// The fragment it would write, read by the same format, is the judge.
				_, readErr = f.Parse(secondWriteFragment(string(p)))
			}
			out, err := f.Append([]byte("x"), p)
			switch {
			case fmt.Sprint(err) != fmt.Sprint(readErr):
				t.Errorf("%v Append(%q): %v, and the read of its text %v", f.Form(), p, err, readErr)
			case err != nil && string(out) != "x":
				t.Errorf("%v Append(%q): refused, and wrote %q", f.Form(), p, out)
			case err == nil && f.Form() == jsonpointer.FormText && string(out) != "x"+string(p):
				t.Errorf("%v Append(%q) wrote %q", f.Form(), p, out)
			}
			if f.Writable(p) != (err == nil) {
				t.Errorf("%v Writable(%q) is %v, and Append %v", f.Form(), p, f.Writable(p), err)
			}
			// A text that is no UTF-8 is refused as the read refuses it.
			written, err := f.AppendString(nil, string(p))
			if _, readErr := f.Parse(string(p)); fmt.Sprint(err) != fmt.Sprint(readErr) ||
				err == nil && string(written) != string(p) {
				t.Errorf("%v AppendString(%q): %q, %v, and the read %v", f.Form(), p, written, err, readErr)
			}
		}
		// A token that is no UTF-8 has no text: it is refused, at its place among the tokens, and
		// nothing is written in its place.
		for _, octets := range noUTF8 {
			for _, tokens := range [][]string{{octets}, {"a", "b" + octets}, {"", octets, "\xff"}} {
				out, err := f.AppendTokens([]byte("x"), tokens)
				want := slices.IndexFunc(tokens, func(s string) bool { return !utf8.ValidString(s) })
				var refusal *jsonpointer.TokenError
				if err == errHeld {
					// The caller's own error, whose Unwritable
					// TestACallersRefusalIsHandedWhatItSays holds to the token's place.
					if string(out) != "x" || f.WritableTokens(tokens) {
						t.Errorf("%v AppendTokens(%q): %q, %v", f.Form(), tokens, out, err)
					}
					continue
				}
				if !errors.As(err, &refusal) || refusal.Reason != jsonpointer.TokenReasonEncoding ||
					refusal.Token != want || string(out) != "x" || f.WritableTokens(tokens) {
					t.Errorf("%v AppendTokens(%q): %q, %v", f.Form(), tokens, out, err)
				}
			}
		}
		// No tokens, nil or empty, are the pointer of no token, written as the empty text where the
		// bounds admit it.
		for _, tokens := range [][]string{nil, {}} {
			out, err := f.AppendTokens(nil, tokens)
			if wantErr := f.MinLength() > 0; (err != nil) != wantErr || len(out) != 0 || f.WritableTokens(tokens) == wantErr {
				t.Errorf("%v AppendTokens(%#v): %q, %v", f.Form(), tokens, out, err)
			}
		}
	}
	for _, octets := range noUTF8 {
		if _, err := jsonpointer.FromTokens("a", octets); err == nil {
			t.Errorf("FromTokens of %q", octets)
		}
		if _, err := jsonpointer.Child("/a", octets); err == nil {
			t.Errorf("Child of %q", octets)
		}
	}
}

// The zero Format is no format that a caller made, and every method of it panics with the
// library's message, as the shape says, found by reflection so that no method is left out; a nil
// *Format panics as Go does, with a runtime error.
func TestEveryMethodOfTheZeroFormatPanics(t *testing.T) {
	const want = "jsonpointer: the zero Format reads and writes nothing; NewFormat makes one"
	fold := func(n int, _ string) int { return n }
	for _, receiver := range []*jsonpointer.Format{new(jsonpointer.Format), nil} {
		calls := map[string]func(){
			"ParseValue":         func() { _, _ = jsonpointer.ParseValue(receiver, "/a", 0, fold) },
			"ParseValueRange":    func() { _, _ = jsonpointer.ParseValueRange(receiver, "/a", 0, 2, 0, fold) },
			"ParseValueBytes":    func() { _, _ = jsonpointer.ParseValueBytes(receiver, []byte("/a"), 0, 2, 0, fold) },
			"TryParseValue":      func() { _, _ = jsonpointer.TryParseValue(receiver, "/a", 0, fold) },
			"TryParseValueRange": func() { _, _ = jsonpointer.TryParseValueRange(receiver, "/a", 0, 2, 0, fold) },
			"TryParseValueBytes": func() { _, _ = jsonpointer.TryParseValueBytes(receiver, []byte("/a"), 0, 2, 0, fold) },
		}
		value := reflect.ValueOf(receiver)
		for i := range value.NumMethod() {
			method := value.Type().Method(i)
			calls[method.Name] = func() {
				args := []reflect.Value{value}
				for j := 1; j < method.Type.NumIn(); j++ {
					args = append(args, reflect.Zero(method.Type.In(j)))
				}
				method.Func.Call(args)
			}
		}
		// The 15 reads, the 3 accessors, and the 3 writes with their 3 checks.
		if len(calls) != 6+value.NumMethod() || value.NumMethod() != 24 {
			t.Fatalf("%d methods", value.NumMethod())
		}
		for name, call := range calls {
			func() {
				defer func() {
					got := recover()
					if receiver == nil {
						if _, ok := got.(runtime.Error); !ok {
							t.Errorf("%s of a nil *Format: %v", name, got)
						}
					} else if fmt.Sprint(got) != want {
						t.Errorf("%s of the zero Format: %v", name, got)
					}
				}()
				call()
			}()
		}
	}
}

// typedNil is a refusal of the caller's whose methods ask nothing of their receiver.
type typedNil struct{}

var errTypedNil = errors.New("a typed nil's")

func (*typedNil) Syntax(string, int, int, *jsonpointer.Format, jsonpointer.Reason, int) error {
	return errTypedNil
}

func (*typedNil) Length(string, int, int, *jsonpointer.Format, jsonpointer.Constraint, int64, int64) error {
	return errTypedNil
}

// A typed nil in an interface is no nil interface: a refusal of the caller's that holds one is the
// caller's, and its methods are called, as Go calls any method of a nil pointer.
func TestATypedNilRefusalIsTheCallers(t *testing.T) {
	var refusal *typedNil
	f, err := jsonpointer.NewFormat(jsonpointer.Options{ReadRefusal: refusal})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Parse("a"); err != errTypedNil {
		t.Errorf("Parse: %v", err)
	}
	if _, err := f.Parse(strings.Repeat("/", 1025)); err != errTypedNil {
		t.Errorf("Parse, a length: %v", err)
	}
}

// Nothing of the caller's is kept or changed. A read of octets keeps no reference into the array:
// what it answered stays as it was when the array changes. A write changes nothing of dst below its
// length, and of the tokens it is given.
func TestNothingOfTheCallersIsKeptOrChanged(t *testing.T) {
	for _, f := range []*jsonpointer.Format{jsonpointer.Standard, jsonpointer.StandardFragment} {
		for _, text := range []string{"/ab/cd", "/a%2Fb/c", "/a~0b/c"} {
			if !f.Valid(text) {
				continue
			}
			octets := []byte("xx" + text + "yy")
			from, to := 2, 2+len(text)
			pointer, err := f.ParseBytes(octets, from, to)
			quiet, ok := f.TryParseBytes(octets, from, to)
			given, serr := f.ParseStringBytes(octets, from, to)
			quietGiven, qok := f.TryParseStringBytes(octets, from, to)
			tokens, verr := jsonpointer.ParseValueBytes(f, octets, from, to, []string(nil),
				func(ts []string, token string) []string { return append(ts, token) })
			quietTokens, vok := jsonpointer.TryParseValueBytes(f, octets, from, to, []string(nil),
				func(ts []string, token string) []string { return append(ts, token) })
			if err != nil || serr != nil || verr != nil || !ok || !qok || !vok {
				t.Fatalf("%q: %v %v %v", text, err, serr, verr)
			}
			before := fmt.Sprint(pointer, quiet, given, quietGiven, tokens, quietTokens)
			for i := range octets {
				octets[i] = 'Z'
			}
			if after := fmt.Sprint(pointer, quiet, given, quietGiven, tokens, quietTokens); after != before {
				t.Errorf("%v %q: the answers changed with the array, %s to %s", f.Form(), text, before, after)
			}
		}
		// A write appends after len(dst), in the array where it has room, and changes nothing
		// before it.
		for name, write := range map[string]func([]byte) ([]byte, error){
			"Append":       func(d []byte) ([]byte, error) { return f.Append(d, "/a~1b/\u00e9") },
			"AppendTokens": func(d []byte) ([]byte, error) { return f.AppendTokens(d, []string{"a/b", "\u00e9"}) },
			"AppendString": func(d []byte) ([]byte, error) { return f.AppendString(d, "/a~1b") },
		} {
			dst := append(make([]byte, 0, 64), "abc"...)
			out, err := write(dst)
			if err != nil || string(out[:3]) != "abc" || string(dst) != "abc" || &out[0] != &dst[0] {
				t.Errorf("%v %s: %q, %v", f.Form(), name, out, err)
			}
		}
		tokens := []string{"a/b", "~", "\u00e9"}
		if _, err := f.AppendTokens(nil, tokens); err != nil || !slices.Equal(tokens, []string{"a/b", "~", "\u00e9"}) {
			t.Errorf("%v AppendTokens changed the tokens: %q, %v", f.Form(), tokens, err)
		}
	}
}

// A check does no refusal's work: Valid and the Writable checks answer exactly where the read or
// the write succeeds, over generated texts, values and tokens, which are refused for every reason
// and every length and written, and make no error and allocate nothing.
func TestAChecksAnswerIsTheReadsAndTheWrites(t *testing.T) {
	r := rand.New(rand.NewPCG(2026, 1229))
	tokenUnits := []string{"a", "~", "/", "0", "%", " ", "\u00e9", "\U0001F600", "#", "\xff", "\xed\xa0\x80", "\xe2\x82", ""}
	asked, accepted, refused, measured := 0, 0, 0, 0
	for _, f := range formatsToTrust(t) {
		for i := range 4000 {
			text := someText(r, 14)
			padded := "\u00e9" + text + "\U0001F600"
			from, to := len("\u00e9"), len("\u00e9")+len(text)
			_, err := f.Parse(text)
			read := err == nil
			_, rangeErr := f.ParseRange(padded, from, to)
			_, bytesErr := f.ParseBytes([]byte(padded), from, to)
			_, ok1 := f.TryParse(text)
			_, ok2 := f.TryParseRange(padded, from, to)
			_, ok3 := f.TryParseBytes([]byte(padded), from, to)
			_, ok4 := f.TryParseString(text)
			if f.Valid(text) != read || f.ValidRange(padded, from, to) != read ||
				f.ValidBytes([]byte(padded), from, to) != read || (rangeErr == nil) != read ||
				(bytesErr == nil) != read || ok1 != read || ok2 != read || ok3 != read || ok4 != read {
				t.Fatalf("%v %q: the checks and the quiet reads part from Parse, %v", f.Form(), text, err)
			}
			_, appendErr := f.Append(nil, jsontext.Pointer(text))
			_, stringErr := f.AppendString(nil, text)
			if f.Writable(jsontext.Pointer(text)) != (appendErr == nil) || f.WritableString(text) != (stringErr == nil) {
				t.Fatalf("%v %q: a check of a write parts from its write, %v %v", f.Form(), text, appendErr, stringErr)
			}
			tokens := make([]string, r.IntN(4))
			for j := range tokens {
				var b strings.Builder
				for range r.IntN(5) {
					b.WriteString(tokenUnits[r.IntN(len(tokenUnits))])
				}
				tokens[j] = b.String()
			}
			_, tokensErr := f.AppendTokens(nil, tokens)
			if f.WritableTokens(tokens) != (tokensErr == nil) {
				t.Fatalf("%v %q: WritableTokens parts from AppendTokens, %v", f.Form(), tokens, tokensErr)
			}
			asked++
			if read {
				accepted++
			} else {
				refused++
			}
			if i%20 != 0 {
				continue
			}
			measured++
			octets := []byte(padded)
			pointer := jsontext.Pointer(text)
			if n := testing.AllocsPerRun(5, func() {
				_ = f.Valid(text)
				_ = f.ValidRange(padded, from, to)
				_ = f.ValidBytes(octets, from, to)
				_ = f.Writable(pointer)
				_ = f.WritableString(text)
				_ = f.WritableTokens(tokens)
			}); n != 0 {
				t.Fatalf("%v %q %q: the checks allocate %v", f.Form(), text, tokens, n)
			}
		}
	}
	if accepted < asked/20 || refused < asked/4 {
		t.Errorf("%d of %d read and %d refused: the texts ask too little", accepted, asked, refused)
	}
	t.Logf("%d texts, values and token lists; %d read, %d refused; %d measured", asked, accepted, refused, measured)
}

// An index counts octets of the text given, from its start, and a count code points, exactly: a
// character beyond U+FFFF before the fault is one code point and four octets, a part that is no
// UTF-8 one code point a maximal subpart, and a range's index counts from the larger text's start.
func TestAnIndexAndACountAreExact(t *testing.T) {
	astral := "\U0001F600"
	short, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	shortFragments, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment,
		MaxLength: new(int64(12))})
	if err != nil {
		t.Fatal(err)
	}
	pad := "\u00e9" + astral // Six octets, two code points.
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"ESCAPE after a character beyond U+FFFF", second(jsonpointer.Standard.Parse("/" + astral + "~")), "ESCAPE 5"},
		{"the same, of a range", second(jsonpointer.Standard.ParseRange(pad+"/"+astral+"~"+pad, 6, 12)), "ESCAPE 11"},
		{"the same, of octets", second(jsonpointer.Standard.ParseBytes([]byte(pad+"/"+astral+"~"+pad), 6, 12)), "ESCAPE 11"},
		{"ENCODING after a character beyond U+FFFF", second(jsonpointer.Standard.Parse("/" + astral + "\xe2\x82")), "ENCODING 5"},
		{"a fragment's CHARACTER after an encoding that is no UTF-8", second(jsonpointer.StandardFragment.Parse("/%FF%E2%82 ")), "CHARACTER 10"},
		{"a fragment's ENCODING at the % of its octet", second(jsonpointer.StandardFragment.Parse("/%F0%9F%98%80%FF")), "ENCODING 13"},
		{"a write of a text", second(jsonpointer.Standard.AppendString(nil, "/"+astral+"~")), "ESCAPE 5"},
		{"a write of a fragment, in the text it would write", second(jsonpointer.StandardFragment.Append(nil, jsontext.Pointer("/"+astral+"~"))), "ESCAPE 13"},
		{"a count of code points, a maximal subpart one", second(short.Parse("/" + astral + "\xff\xe2\x82")), "MaxLength 4 3"},
		{"the same, of a range", second(short.ParseRange(pad+"/"+astral+"\xff\xe2\x82"+pad, 6, 14)), "MaxLength 4 3"},
		{"the same, of octets", second(short.ParseBytes([]byte(pad+"/"+astral+"\xff\xe2\x82"+pad), 6, 14)), "MaxLength 4 3"},
		{"the same, of a write of a text", second(short.AppendString(nil, "/"+astral+"\xff\xe2\x82")), "MaxLength 4 3"},
		{"a write of a fragment, counted as it is spelt", second(shortFragments.Append(nil, jsontext.Pointer("/"+astral))), "MaxLength 13 12"},
		// The hub's choice-length-limit.fragment.write-wide.4 and pointer.write-wide.12.
		{"write-wide.4 as a fragment", second(must(jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MaxLength: new(int64(2))})).AppendTokens(nil, []string{astral})), "MaxLength 13 2"},
		{"write-wide.12 as a pointer", second(must(jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(7))})).AppendTokens(nil, []string{"\u00e9"})), "MinLength 2 7"},
		// The hub's choice-length-limit.fragment.as-written.6: read, and its write refused for
		// min_length with the code points of what it would write.
		{"as-written.6", second(must(jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MinLength: new(int64(13))})).Append(nil, "/AA\u00e9")), "MinLength 9 13"},
	} {
		var got string
		var syntax *jsonpointer.SyntaxError
		var constraint *jsonpointer.ConstraintError
		switch {
		case errors.As(tc.err, &syntax):
			got = fmt.Sprintf("%s %d", syntax.Reason, syntax.Index)
		case errors.As(tc.err, &constraint):
			got = fmt.Sprintf("%s %d %d", constraint.Constraint, constraint.Count, constraint.Bound)
		default:
			got = fmt.Sprint(tc.err)
		}
		if got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	// write-wide.4 as a pointer, and write-wide.12 as a fragment, are written; as-written.6 is
	// read.
	if out, err := must(jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(2))})).AppendTokens(nil, []string{astral}); err != nil || string(out) != "/"+astral {
		t.Errorf("write-wide.4 as a pointer: %q, %v", out, err)
	}
	if out, err := must(jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MinLength: new(int64(7))})).AppendTokens(nil, []string{"\u00e9"}); err != nil || string(out) != "/%C3%A9" {
		t.Errorf("write-wide.12 as a fragment: %q, %v", out, err)
	}
	if p, err := must(jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MinLength: new(int64(13))})).Parse("/%41%41%C3%A9"); err != nil || p != "/AA\u00e9" {
		t.Errorf("as-written.6: %q, %v", p, err)
	}
}

func must(f *jsonpointer.Format, err error) *jsonpointer.Format {
	if err != nil {
		panic(err)
	}
	return f
}

// A format is immutable and safe for concurrent use: goroutines that read and write through one
// format at once, of no option, of bounds and of a caller's refusals, each answer what the format
// answers alone. go test -race runs it in CI.
func TestOneFormatInManyGoroutines(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 6901))
	texts := make([]string, 400)
	for i := range texts {
		texts[i] = someText(r, 12)
	}
	formats := formatsToTrust(t)
	answer := func(f *jsonpointer.Format, text string) string {
		p, err := f.Parse(text)
		q, perr := f.ParseBytes([]byte(text), 0, len(text))
		n, verr := jsonpointer.ParseValue(f, text, 0, func(n int, _ string) int { return n + 1 })
		w, werr := f.Append(nil, jsontext.Pointer(text))
		s, serr := f.AppendString(nil, text)
		k, kerr := f.AppendTokens(nil, []string{text})
		return fmt.Sprint(p, err, q, perr, n, verr, string(w), werr, string(s), serr, string(k), kerr,
			f.Valid(text), f.Writable(jsontext.Pointer(text)))
	}
	want := make([][]string, len(formats))
	for i, f := range formats {
		for _, text := range texts {
			want[i] = append(want[i], answer(f, text))
		}
	}
	var wg sync.WaitGroup
	failures := make(chan string, 8)
	for g := range 8 {
		wg.Go(func() {
			for round := range 3 {
				for i, f := range formats {
					for j := range texts {
						j := (j + g*37 + round) % len(texts)
						if got := answer(f, texts[j]); got != want[i][j] {
							select {
							case failures <- fmt.Sprintf("%q: %s, alone %s", texts[j], got, want[i][j]):
							default:
							}
							return
						}
					}
				}
			}
		})
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}

// Two formats of the same options are two formats: a *Format is equal to itself alone, and a Format
// is no comparable type, so == of two does not compile.
func TestTwoFormatsOfTheSameOptions(t *testing.T) {
	one, err1 := jsonpointer.NewFormat(jsonpointer.Options{})
	two, err2 := jsonpointer.NewFormat(jsonpointer.Options{})
	if err1 != nil || err2 != nil || one == two || one == jsonpointer.Standard {
		t.Errorf("two formats of no option compare equal, or one does not equal itself")
	}
	if reflect.TypeFor[jsonpointer.Format]().Comparable() {
		t.Error("a Format is comparable")
	}
}
