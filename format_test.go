package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	jsonpointer "ltr8.io/jsonpointer"
)

// handed records what a caller's refusal is handed, and answers an error of its own.
type handed struct {
	calls []string
}

var errOwn = errors.New("the caller's own")

func (h *handed) Syntax(text string, from, to int, f *jsonpointer.Format, r jsonpointer.Reason, i int) error {
	h.calls = append(h.calls, fmt.Sprintf("read Syntax %q %d %d %v %s %d", text, from, to, f.Form(), r, i))
	return errOwn
}

func (h *handed) Length(text string, from, to int, f *jsonpointer.Format, c jsonpointer.Constraint,
	count, bound int64) error {
	h.calls = append(h.calls, fmt.Sprintf("read Length %q %d %d %v %s %d %d", text, from, to, f.Form(), c, count, bound))
	return errOwn
}

// writes records what a caller's write refusal is handed.
type writes struct{ h *handed }

func (w writes) Syntax(text string, f *jsonpointer.Format, r jsonpointer.Reason, i int) error {
	w.h.calls = append(w.h.calls, fmt.Sprintf("write Syntax %q %v %s %d", text, f.Form(), r, i))
	return errOwn
}

func (w writes) Length(f *jsonpointer.Format, c jsonpointer.Constraint, count, bound int64) error {
	w.h.calls = append(w.h.calls, fmt.Sprintf("write Length %v %s %d %d", f.Form(), c, count, bound))
	return errOwn
}

func (w writes) Unwritable(f *jsonpointer.Format, r jsonpointer.TokenReason, token int) error {
	w.h.calls = append(w.h.calls, fmt.Sprintf("write Unwritable %v %s %d", f.Form(), r, token))
	return errOwn
}

func recording(t *testing.T, o jsonpointer.Options) (*jsonpointer.Format, *handed) {
	t.Helper()
	h := &handed{}
	o.ReadRefusal, o.WriteRefusal = h, writes{h}
	f, err := jsonpointer.NewFormat(o)
	if err != nil {
		t.Fatal(err)
	}
	return f, h
}

// A caller's refusal is handed what the shape says, and its error is what the read or the write
// returns, unwrapped: a read's the text given and its range, an index from the text's start, and
// the length's count and bound; a write's the text it would write, never the value, and no text
// for a length.
func TestACallersRefusalIsHandedWhatItSays(t *testing.T) {
	pointers, p := recording(t, jsonpointer.Options{MinLength: new(int64(2)), MaxLength: new(int64(6))})
	fragments, q := recording(t, jsonpointer.Options{Form: jsonpointer.FormFragment, MaxLength: new(int64(12))})
	for _, tc := range []struct {
		name string
		call func() error
		h    *handed
		want string
	}{
		{"Parse", func() error { _, err := pointers.Parse("/a~2"); return err }, p,
			`read Syntax "/a~2" 0 4 0 ESCAPE 2`},
		{"ParseRange", func() error { _, err := pointers.ParseRange("xx/a~2yy", 2, 6); return err }, p,
			`read Syntax "xx/a~2yy" 2 6 0 ESCAPE 4`},
		// A read of octets hands the array to the range's end, and no further.
		{"ParseBytes", func() error { _, err := pointers.ParseBytes([]byte("xx/a~2yy"), 2, 6); return err }, p,
			`read Syntax "xx/a~2" 2 6 0 ESCAPE 4`},
		{"ParseString, a length", func() error { _, err := pointers.ParseString("/\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9"); return err }, p,
			`read Length "/éééééé" 0 13 0 MaxLength 7 6`},
		{"ParseStringRange, a length", func() error { _, err := pointers.ParseStringRange("ab/cd", 2, 3); return err }, p,
			`read Length "ab/cd" 2 3 0 MinLength 1 2`},
		{"ParseValue", func() error {
			_, err := jsonpointer.ParseValue(fragments, "/a%7E2", 0, func(n int, _ string) int { return n })
			return err
		}, q, `read Syntax "/a%7E2" 0 6 1 ESCAPE 2`},
		{"Append of a fragment", func() error { _, err := fragments.Append(nil, "/\u00e9~"); return err }, q,
			`write Syntax "/%C3%A9~" 1 ESCAPE 7`},
		{"Append, a length", func() error { _, err := fragments.Append(nil, "/\u00e9\u00e9"); return err }, q,
			`write Length 1 MaxLength 13 12`},
		{"AppendString", func() error { _, err := pointers.AppendString(nil, "/~"); return err }, p,
			`write Syntax "/~" 0 ESCAPE 1`},
		{"AppendString, a length", func() error { _, err := pointers.AppendString(nil, "/abcdefgh"); return err }, p,
			`write Length 0 MaxLength 9 6`},
		{"AppendTokens", func() error { _, err := pointers.AppendTokens(nil, []string{"a", "b\xff", "\xff"}); return err }, p,
			`write Unwritable 0 ENCODING 1`},
		{"AppendTokens, a length", func() error { _, err := pointers.AppendTokens(nil, []string{"a/b~"}); return err }, p,
			`write Length 0 MaxLength 7 6`},
	} {
		tc.h.calls = nil
		if err := tc.call(); err != errOwn || len(tc.h.calls) != 1 || tc.h.calls[0] != tc.want {
			t.Errorf("%s: %v, handed %q, want %q", tc.name, err, tc.h.calls, tc.want)
		}
	}
}

// The quiet reads and the checks call no refusal, and neither does a read or a write that
// succeeds.
func TestTheQuietReadsCallNoRefusal(t *testing.T) {
	f, h := recording(t, jsonpointer.Options{MaxLength: new(int64(4))})
	bad := []string{"a", "/~", "/abcde", "/\xff"}
	for _, text := range bad {
		f.TryParse(text)
		f.TryParseRange(text, 0, len(text))
		f.TryParseBytes([]byte(text), 0, len(text))
		f.TryParseString(text)
		f.TryParseStringRange(text, 0, len(text))
		f.TryParseStringBytes([]byte(text), 0, len(text))
		jsonpointer.TryParseValue(f, text, 0, func(n int, _ string) int { return n })
		jsonpointer.TryParseValueRange(f, text, 0, len(text), 0, func(n int, _ string) int { return n })
		jsonpointer.TryParseValueBytes(f, []byte(text), 0, len(text), 0, func(n int, _ string) int { return n })
		f.Valid(text)
		f.ValidRange(text, 0, len(text))
		f.ValidBytes([]byte(text), 0, len(text))
		f.Writable(jsontext.Pointer(text))
		f.WritableString(text)
		f.WritableTokens([]string{text})
	}
	if _, err := f.Parse("/a"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.AppendTokens(nil, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if len(h.calls) != 0 {
		t.Errorf("a refusal was called: %q", h.calls)
	}
}

// nilRefusal answers nil, which is the caller's fault.
type nilRefusal struct{}

func (nilRefusal) Syntax(string, int, int, *jsonpointer.Format, jsonpointer.Reason, int) error {
	return nil
}

func (nilRefusal) Length(string, int, int, *jsonpointer.Format, jsonpointer.Constraint, int64, int64) error {
	return nil
}

// A refusal that answers a nil error panics, naming its method: a nil error would be a success.
func TestARefusalThatAnswersNilPanics(t *testing.T) {
	f, err := jsonpointer.NewFormat(jsonpointer.Options{ReadRefusal: nilRefusal{}})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"a":                          "jsonpointer: the ReadRefusal's Syntax answered a nil error",
		strings.Repeat("/", 1025):    "jsonpointer: the ReadRefusal's Length answered a nil error",
		"/" + strings.Repeat("a", 5): "",
	} {
		func() {
			defer func() {
				if got := recover(); want != "" && fmt.Sprint(got) != want || want == "" && got != nil {
					t.Errorf("%.8q: %v, want %q", text, got, want)
				}
			}()
			f.Parse(text)
		}()
	}
}

// The accessors answer what holds in the format, the defaults among it, and a format made again
// from them reads and writes as the first does.
func TestTheAccessorsMakeTheFormatAgain(t *testing.T) {
	r := rand.New(rand.NewPCG(6901, 3986))
	for _, o := range []jsonpointer.Options{
		{}, {Form: jsonpointer.FormFragment}, {MinLength: new(int64(3))}, {MaxLength: new(int64(5))},
		{Form: jsonpointer.FormFragment, MinLength: new(int64(2)), MaxLength: new(int64(9))},
	} {
		f, err := jsonpointer.NewFormat(o)
		if err != nil {
			t.Fatal(err)
		}
		min, max := f.MinLength(), f.MaxLength()
		again, err := jsonpointer.NewFormat(jsonpointer.Options{Form: f.Form(), MinLength: &min, MaxLength: &max})
		if err != nil {
			t.Fatal(err)
		}
		for range 2000 {
			text := someText(r, 12)
			_, err1 := f.Parse(text)
			_, err2 := again.Parse(text)
			w1, werr1 := f.AppendString(nil, text)
			w2, werr2 := again.AppendString(nil, text)
			if fmt.Sprint(err1) != fmt.Sprint(err2) || string(w1) != string(w2) || fmt.Sprint(werr1) != fmt.Sprint(werr2) {
				t.Fatalf("%q: %v and %v", text, err1, err2)
			}
		}
	}
	if f := jsonpointer.StandardFragment; f.Form() != jsonpointer.FormFragment || f.MinLength() != 0 || f.MaxLength() != 8192 {
		t.Errorf("StandardFragment: %v %d %d", f.Form(), f.MinLength(), f.MaxLength())
	}
	if f := jsonpointer.Standard; f.Form() != jsonpointer.FormText || f.MinLength() != 0 || f.MaxLength() != 1024 {
		t.Errorf("Standard: %v %d %d", f.Form(), f.MinLength(), f.MaxLength())
	}
	if _, err := jsonpointer.NewFormat(jsonpointer.Options{Form: 2}); err == nil ||
		err.Error() != "jsonpointer: Form is 2, which is no form" {
		t.Errorf("a Form of 2: %v", err)
	}
}

func someText(r *rand.Rand, n int) string {
	units := []string{"/", "~", "0", "1", "a", "%", "7", "E", "2", "F", "#", "\u00e9", "\xff", "\xc3", " ", "%7E", "%2F", "%C3%A9"}
	var b strings.Builder
	for range r.IntN(n) {
		b.WriteString(units[r.IntN(len(units))])
	}
	return b.String()
}

// The write rule: what a format writes, its read reads back as the same pointer, and what its
// read would refuse of the text it would write, the write refuses for the same reason, at the same
// index, or for the same constraint and bound. A refused write leaves the destination as it was,
// to its capacity. A text is written exactly where it is read, as it is.
func TestTheWriteRule(t *testing.T) {
	r := rand.New(rand.NewPCG(6, 901))
	tokenUnits := []string{"a", "~", "/", "0", "%", " ", "\u00e9", "\U0001F600", "#", "\xff", "\xed\xa0\x80", ""}
	var formats []*jsonpointer.Format
	for _, o := range []jsonpointer.Options{
		{}, {Form: jsonpointer.FormFragment}, {MinLength: new(int64(4)), MaxLength: new(int64(10))},
		{Form: jsonpointer.FormFragment, MinLength: new(int64(4)), MaxLength: new(int64(20))},
	} {
		f, err := jsonpointer.NewFormat(o)
		if err != nil {
			t.Fatal(err)
		}
		formats = append(formats, f)
	}
	written, refused := 0, 0
	for range 50000 {
		tokens := make([]string, r.IntN(4))
		for i := range tokens {
			var b strings.Builder
			for range r.IntN(4) {
				b.WriteString(tokenUnits[r.IntN(len(tokenUnits))])
			}
			tokens[i] = b.String()
		}
		for _, f := range formats {
			dst := make([]byte, 2, 64)
			copy(dst, "ab")
			copy(dst[2:64], strings.Repeat("z", 62))
			out, err := f.AppendTokens(dst, tokens)
			if err != nil {
				refused++
				if string(out) != "ab" || len(out) != 2 || string(dst[:64][2:]) != strings.Repeat("z", 62) {
					t.Fatalf("%q: a refused write wrote %q", tokens, dst[:64])
				}
				if f.WritableTokens(tokens) {
					t.Fatalf("%q: refused, and writable", tokens)
				}
				if !slices.ContainsFunc(tokens, func(s string) bool { return !utf8.ValidString(s) }) {
					// The read of the text it would write refuses it alike.
					text, _ := jsonpointer.FromTokens(tokens...)
					spelled := string(text)
					if f.Form() == jsonpointer.FormFragment {
						spelled = secondWriteFragment(spelled)
					}
					if _, readErr := f.Parse(spelled); fmt.Sprint(readErr) != fmt.Sprint(err) {
						t.Fatalf("%q: the write refuses with %v, the read of %q with %v", tokens, err, spelled, readErr)
					}
				} else if _, ok := err.(*jsonpointer.TokenError); !ok {
					t.Fatalf("%q: %v, want a *TokenError", tokens, err)
				}
				continue
			}
			written++
			if !f.WritableTokens(tokens) {
				t.Fatalf("%q: written, and not writable", tokens)
			}
			text := string(out[2:])
			back, err := f.Parse(text)
			if err != nil || !slices.Equal(slices.Collect(back.Tokens()), tokens) && !(len(tokens) == 0 && back == "") {
				t.Fatalf("%q: written %q, read back %q, %v", tokens, text, back, err)
			}
			// The pointer read is written as the same text, and its text as itself.
			again, err := f.Append(nil, back)
			if err != nil || string(again) != text {
				t.Fatalf("%q: the pointer read writes %q, %v", text, again, err)
			}
			if same, err := f.AppendString(nil, text); err != nil || string(same) != text {
				t.Fatalf("%q: AppendString %q, %v", text, same, err)
			}
		}
	}
	if written < 10000 || refused < 10000 {
		t.Errorf("%d written and %d refused: the tokens ask too little", written, refused)
	}
}

// The one exception to the write rule is a bound on the text's length: a fragment read within its
// bounds may be written in fewer characters, and the write is then refused, though the text was
// read. AppendString of the text read is never refused.
func TestTheLengthIsTheWriteRulesOneException(t *testing.T) {
	f, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment, MinLength: new(int64(7))})
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.Parse("/%41%41")
	if err != nil || p != "/AA" {
		t.Fatalf("%q, %v", p, err)
	}
	_, err = f.Append(nil, p)
	if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != jsonpointer.ConstraintMinLength || refusal.Bound != 7 {
		t.Errorf("the write of /AA: %v", err)
	}
	if out, err := f.AppendString(nil, "/%41%41"); err != nil || string(out) != "/%41%41" {
		t.Errorf("AppendString: %q, %v", out, err)
	}
}

// The library's own refusal of a length holds the text's count in code points beside the bound, of
// a read and of a write, whatever its size: a character beyond U+FFFF counts one, where it is four
// octets and two UTF-16 units, and a fragment counts as it is spelt, so "%F0%9F%98%80" counts 12. A
// text past four times the maximum in octets, refused unread by the judgement, is counted whole.
func TestALengthRefusalHoldsTheCount(t *testing.T) {
	astral := "\U0001F600"
	short, err := jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(8))})
	if err != nil {
		t.Fatal(err)
	}
	fragments, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment,
		MaxLength: new(int64(16))})
	if err != nil {
		t.Fatal(err)
	}
	long := "/" + strings.Repeat(astral, 1024)
	huge := "/" + strings.Repeat("a", 5000)
	for _, tc := range []struct {
		name         string
		call         func() error
		constraint   jsonpointer.Constraint
		count, bound int64
	}{
		{"a read past the maximum, of characters beyond U+FFFF", func() error {
			_, err := jsonpointer.Standard.Parse(long)
			return err
		}, jsonpointer.ConstraintMaxLength, 1025, 1024},
		{"a read of a range", func() error {
			_, err := jsonpointer.Standard.ParseRange("x"+long+"x", 1, 1+len(long))
			return err
		}, jsonpointer.ConstraintMaxLength, 1025, 1024},
		{"a read of octets", func() error {
			_, err := jsonpointer.Standard.ParseBytes([]byte(long), 0, len(long))
			return err
		}, jsonpointer.ConstraintMaxLength, 1025, 1024},
		{"a read refused unread", func() error {
			_, err := jsonpointer.Standard.Parse(huge)
			return err
		}, jsonpointer.ConstraintMaxLength, 5001, 1024},
		{"a read below the least", func() error {
			_, err := short.Parse("/" + astral + astral)
			return err
		}, jsonpointer.ConstraintMinLength, 3, 8},
		{"a fold", func() error {
			_, err := jsonpointer.ParseValue(jsonpointer.Standard, long, 0,
				func(n int, _ string) int { return n + 1 })
			return err
		}, jsonpointer.ConstraintMaxLength, 1025, 1024},
		{"a write of a pointer", func() error {
			_, err := jsonpointer.Standard.Append(nil, jsontext.Pointer(long))
			return err
		}, jsonpointer.ConstraintMaxLength, 1025, 1024},
		{"a write of a fragment, as it is spelt", func() error {
			_, err := fragments.Append(nil, jsontext.Pointer("/"+astral+astral))
			return err
		}, jsonpointer.ConstraintMaxLength, 25, 16},
		{"a write of tokens", func() error {
			_, err := fragments.AppendTokens(nil, []string{astral, "abc"})
			return err
		}, jsonpointer.ConstraintMaxLength, 17, 16},
		{"a write of a text", func() error {
			_, err := short.AppendString(nil, "/"+astral)
			return err
		}, jsonpointer.ConstraintMinLength, 2, 8},
	} {
		err := tc.call()
		refusal, ok := err.(*jsonpointer.ConstraintError)
		if !ok || refusal.Constraint != tc.constraint || refusal.Count != tc.count || refusal.Bound != tc.bound {
			t.Errorf("%s: %#v, want %s of count %d and bound %d", tc.name, err, tc.constraint, tc.count, tc.bound)
		}
	}
}

// A range out of the text panics with the library's message, before any octet is read, in every
// form of every read. Of a []byte the text is len(b) long whatever its capacity: a slice with spare
// capacity that holds more text past its length is never read past it.
func TestARangeOutOfTheTextPanics(t *testing.T) {
	backing := []byte("/a/b~0/octets-the-caller-never-passed")
	b := backing[:4]
	s := "/a/b"
	fold := func(n int, _ string) int { return n + 1 }
	for _, f := range []*jsonpointer.Format{jsonpointer.Standard, jsonpointer.StandardFragment} {
		for _, r := range []struct{ from, to int }{{0, 8}, {0, cap(b)}, {2, 5}, {-1, 2}, {3, 2}} {
			want := "jsonpointer: the range [" + strconv.Itoa(r.from) + ":" + strconv.Itoa(r.to) +
				"] is out of a text of 4 bytes"
			for name, call := range map[string]func() any{
				"ParseBytes":          func() any { p, err := f.ParseBytes(b, r.from, r.to); return fmt.Sprint(p, err) },
				"TryParseBytes":       func() any { p, ok := f.TryParseBytes(b, r.from, r.to); return fmt.Sprint(p, ok) },
				"ParseStringBytes":    func() any { p, err := f.ParseStringBytes(b, r.from, r.to); return fmt.Sprint(p, err) },
				"TryParseStringBytes": func() any { p, ok := f.TryParseStringBytes(b, r.from, r.to); return fmt.Sprint(p, ok) },
				"ValidBytes":          func() any { return f.ValidBytes(b, r.from, r.to) },
				"ParseValueBytes": func() any {
					n, err := jsonpointer.ParseValueBytes(f, b, r.from, r.to, 0, fold)
					return fmt.Sprint(n, err)
				},
				"TryParseValueBytes": func() any {
					n, ok := jsonpointer.TryParseValueBytes(f, b, r.from, r.to, 0, fold)
					return fmt.Sprint(n, ok)
				},
				"ParseRange":          func() any { p, err := f.ParseRange(s, r.from, r.to); return fmt.Sprint(p, err) },
				"TryParseRange":       func() any { p, ok := f.TryParseRange(s, r.from, r.to); return fmt.Sprint(p, ok) },
				"ParseStringRange":    func() any { p, err := f.ParseStringRange(s, r.from, r.to); return fmt.Sprint(p, err) },
				"TryParseStringRange": func() any { p, ok := f.TryParseStringRange(s, r.from, r.to); return fmt.Sprint(p, ok) },
				"ValidRange":          func() any { return f.ValidRange(s, r.from, r.to) },
				"ParseValueRange": func() any {
					n, err := jsonpointer.ParseValueRange(f, s, r.from, r.to, 0, fold)
					return fmt.Sprint(n, err)
				},
				"TryParseValueRange": func() any {
					n, ok := jsonpointer.TryParseValueRange(f, s, r.from, r.to, 0, fold)
					return fmt.Sprint(n, ok)
				},
			} {
				func() {
					defer func() {
						if got := recover(); got != want {
							t.Errorf("%s(%d, %d): panicked with %v, want %q", name, r.from, r.to, got, want)
						}
					}()
					answer := call()
					t.Errorf("%s(%d, %d) answered %v", name, r.from, r.to, answer)
				}()
			}
		}
	}
	// A caller's refusal of a range within the length is handed the octets to the range's end.
	f, refused := recording(t, jsonpointer.Options{})
	_, _ = f.ParseBytes([]byte("/a~2/b~2/c")[:6], 0, 4)
	if len(refused.calls) != 1 || refused.calls[0] != `read Syntax "/a~2" 0 4 0 ESCAPE 2` {
		t.Errorf("handed %q", refused.calls)
	}
}

// A refused write answers dst as it was, and writes nothing into its spare capacity either, by
// every write, under the library's refusals and a caller's.
func TestARefusedWriteLeavesTheSpareCapacity(t *testing.T) {
	short, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	shortFragments, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment,
		MaxLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	caller, _ := recording(t, jsonpointer.Options{MaxLength: new(int64(3))})
	for _, f := range []*jsonpointer.Format{short, shortFragments, caller} {
		for name, write := range map[string]func([]byte) ([]byte, error){
			"Append, a length":       func(d []byte) ([]byte, error) { return f.Append(d, "/abcd") },
			"Append, no pointer":     func(d []byte) ([]byte, error) { return f.Append(d, "/~2") },
			"AppendTokens, a length": func(d []byte) ([]byte, error) { return f.AppendTokens(d, []string{"abcd"}) },
			"AppendTokens, a token":  func(d []byte) ([]byte, error) { return f.AppendTokens(d, []string{"\xff"}) },
			"AppendString, a length": func(d []byte) ([]byte, error) { return f.AppendString(d, "/abcd") },
			"AppendString, a fault":  func(d []byte) ([]byte, error) { return f.AppendString(d, "/~2") },
		} {
			dst := make([]byte, 1, 64)
			full := dst[:cap(dst)]
			for i := range full {
				full[i] = 0xAA
			}
			got, err := write(dst)
			if err == nil {
				t.Errorf("%s: written", name)
				continue
			}
			if len(got) != 1 || &got[0] != &dst[0] {
				t.Errorf("%s: answered a destination of %d bytes, not dst", name, len(got))
			}
			for i, c := range full {
				if c != 0xAA {
					t.Errorf("%s: byte %d of the spare capacity was written", name, i)
					break
				}
			}
		}
	}
}
