package jsonpointer_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math/big"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	jsonpointer "ltr8.io/jsonpointer"
)

// A token that is octets and no UTF-8 is refused where a pointer is made, for ENCODING and with no
// index of a text, and nothing is written in its place: no U+FFFD, which the standard library's
// AppendToken writes. The first such token is the one named, at each place of the list.
func TestTokensThatAreNoUTF8(t *testing.T) {
	bad := []string{"\x80", "\xbf", "\xc0\x80", "\xc1\xbf", "\xc2", "\xc3\x28", "\xe0\x80\x80", "\xe0\x9f\xbf", "\xe1\x80",
		"\xed\xa0\x80", "\xed\xbf\xbf", "\xef\xbf", "\xf0\x8f\xbf\xbf", "\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\xf8\x88\x80\x80\x80",
		"\xff", "a\xff", "\xffa", "\xe3\x81", "ab\xe3\x81\x82\xe3"}
	for _, token := range bad {
		if firstIllFormed(token) < 0 {
			t.Fatalf("%q is UTF-8", token)
		}
		lists := [][]string{{token}, {"a", token}, {token, "a"}, {"a", "b", token}, {"a", token, "b", token}, {"", token},
			{"a", "b", "c", "d", token}, {"a", "b", "c", "d", "e", "f", token, "g"}}
		for _, list := range lists {
			pointer, err := jsonpointer.FromTokens(list...)
			refusal, ok := err.(*jsonpointer.TokenError)
			want := slices.Index(list, token)
			if !ok || refusal.Reason != jsonpointer.TokenReasonEncoding || refusal.Token != want || pointer != "" {
				t.Errorf("FromTokens %q: %q, %v, want a *TokenError at %d", list, pointer, err, want)
			}
		}
		pointer, err := jsonpointer.Child("/a", token)
		if refusal, ok := err.(*jsonpointer.TokenError); !ok || refusal.Reason != jsonpointer.TokenReasonEncoding || refusal.Token != -1 || pointer != "" {
			t.Errorf("Child %q: %q, %v", token, pointer, err)
		}
		// What AppendToken of the host does with it, and the library does not.
		if got := string(jsontext.Pointer("").AppendToken(token)); !strings.Contains(got, "\ufffd") {
			t.Errorf("the host's AppendToken of %q writes %q, with no U+FFFD", token, got)
		}
	}
	// A token of UTF-8 that is the encoded U+FFFD is written as itself.
	pointer, err := jsonpointer.FromTokens("\ufffd", "\xef\xbf\xbd")
	if err != nil || pointer != "/\ufffd/\ufffd" {
		t.Errorf("U+FFFD: %q, %v", pointer, err)
	}
}

// The refusal of a token is the second reading's, over every byte and every pair.
func TestEveryTokenOfTwoOctets(t *testing.T) {
	for a := range 256 {
		for b := range 256 {
			token := string([]byte{byte(a), byte(b)})
			pointer, err := jsonpointer.FromTokens(token)
			if (err != nil) != (firstIllFormed(token) >= 0) || (err == nil) != (pointer != "") {
				t.Fatalf("%q: %q, %v", token, pointer, err)
			}
			if err == nil && string(pointer) != secondWritePointer([]string{token}) {
				t.Fatalf("%q: %q", token, pointer)
			}
		}
	}
}

// The pointer is judged before the token, in Child, and a pointer longer than a read admits is
// made, extended and written in full.
func TestChild(t *testing.T) {
	if pointer, err := jsonpointer.Child("", ""); pointer != "/" || err != nil {
		t.Errorf("Child of the empty pointer: %q, %v", pointer, err)
	}
	if pointer, err := jsonpointer.Child("/a", "b/c~d"); pointer != "/a/b~1c~0d" || err != nil {
		t.Errorf("%q, %v", pointer, err)
	}
	_, err := jsonpointer.Child("a", "\xff")
	if refusal, ok := err.(*jsonpointer.SyntaxError); !ok || refusal.Reason != jsonpointer.ReasonStart {
		t.Errorf("a pointer that is none, and a token that is none: %v", err)
	}
	long := strings.Repeat("/abcdefgh", 2000) // 18,000 octets.
	if _, err := jsonpointer.Standard.Parse(long); err == nil {
		t.Fatal("the pointer is long enough to be refused by a read")
	}
	child, err := jsonpointer.Child(jsontext.Pointer(long), "x")
	if err != nil || string(child) != long+"/x" {
		t.Errorf("the child of a long pointer: %d octets, %v", len(child), err)
	}
	fragment, err := jsonpointer.Fragment(child)
	if err != nil || fragment != long+"/x" {
		t.Errorf("the fragment of a long pointer: %d octets, %v", len(fragment), err)
	}
	made, err := jsonpointer.FromTokens(slices.Repeat([]string{strings.Repeat("~", 100)}, 100)...)
	if err != nil || len(made) != 100*(1+200) {
		t.Errorf("a pointer of 20,100 octets from tokens: %d, %v", len(made), err)
	}
}

// A value that is no pointer, as docs/surface.md says of each function. A conversion judges
// nothing, and the host's methods refuse nothing.
func TestAValueThatIsNoPointer(t *testing.T) {
	for _, value := range []jsontext.Pointer{"abc", "a/b", "/~", "/~2", "/a~", "~0", " /a", "/\xff", "/\xff~", "\xff", "/a~/b~", "/\u00e9\xc3", "#/a"} {
		reason, index := secondPointer(string(value))
		if reason == "" {
			t.Fatalf("%q is a pointer", value)
		}
		for name, answer := range map[string]error{
			"Child":                second(jsonpointer.Child(value, "x")),
			"Fragment":             second(jsonpointer.Fragment(value)),
			"Parse":                second(jsonpointer.Standard.Parse(string(value))),
			"Append":               second(jsonpointer.Standard.Append(nil, value)),
			"Append of a fragment": second(jsonpointer.StandardFragment.Append(nil, value)),
			"ParseChild":           second(jsonpointer.Child(value, "\xff")), // The pointer is judged before the token.
		} {
			want := index
			if name == "Append of a fragment" {
				// The fault of the fragment that it would write.
				want = len(secondWriteFragment(string(value)[:index]))
			}
			refusal, ok := answer.(*jsonpointer.SyntaxError)
			if !ok || string(refusal.Reason) != reason || refusal.Index != want {
				t.Errorf("%s of %q: %v, want %s at %d", name, value, answer, reason, want)
			}
		}
		if jsonpointer.Standard.Valid(string(value)) {
			t.Errorf("Valid of %q", value)
		}
		// The host's methods refuse nothing and answer something.
		tokens := slices.Collect(value.Tokens())
		if len(tokens) == 0 && value != "" {
			t.Errorf("Tokens of %q gives none", value)
		}
	}
	if got := slices.Collect(jsontext.Pointer("abc").Tokens()); !slices.Equal(got, []string{"abc"}) {
		t.Errorf("Tokens of abc: %q", got)
	}
	if got := slices.Collect(jsontext.Pointer("/~2").Tokens()); !slices.Equal(got, []string{"~2"}) {
		t.Errorf("Tokens of /~2: %q", got)
	}
	if got := jsontext.Pointer("abc").AppendToken("x"); got != "abc/x" || jsonpointer.Standard.Valid(string(got)) {
		t.Errorf("AppendToken of abc: %q", got)
	}
	// The host's IsValid judges a pointer longer than the default valid, where Valid does not.
	long := strings.Repeat("/a", 600)
	if !jsontext.Pointer(long).IsValid() || jsonpointer.Standard.Valid(long) {
		t.Error("the host judges a pointer of 1,200 octets as the library does")
	}
}

// What a conversion makes of the empty string is the pointer of no token, and what the host answers
// of it is as the library says.
func TestThePointerOfNoToken(t *testing.T) {
	var zero jsontext.Pointer
	empty, err := jsonpointer.Standard.Parse("")
	fragment, ferr := jsonpointer.StandardFragment.Parse("")
	made, merr := jsonpointer.FromTokens()
	if empty != zero || fragment != zero || made != zero || err != nil || ferr != nil || merr != nil {
		t.Errorf("%q %q %q, %v %v %v", empty, fragment, made, err, ferr, merr)
	}
	if got := jsonpointer.Standard.Valid(""); !got || !jsonpointer.StandardFragment.Valid("") {
		t.Error("the empty text is a pointer")
	}
	if got := slices.Collect(zero.Tokens()); len(got) != 0 {
		t.Errorf("tokens %q", got)
	}
	if zero.Parent() != "" || zero.LastToken() != "" {
		t.Errorf("the parent %q and the last token %q of the pointer of no token", zero.Parent(), zero.LastToken())
	}
	if text, err := jsonpointer.Fragment(zero); text != "" || err != nil {
		t.Errorf("%q, %v", text, err)
	}
	// The pointer of one empty token is another.
	one, err := jsonpointer.FromTokens("")
	if err != nil || one != "/" || one == zero || slices.Collect(one.Tokens())[0] != "" || one.Parent() != "" {
		t.Errorf("%q, %v", one, err)
	}
}

// Two pointers that are equal are one key of a map, whichever way they were made, and a caller who
// changes the tokens he gave, or those he was given, changes no pointer.
func TestEqualityAndWhatIsKept(t *testing.T) {
	tokens := []string{"a", "b/c", "~"}
	made, err := jsonpointer.FromTokens(tokens...)
	if err != nil {
		t.Fatal(err)
	}
	read, _ := jsonpointer.Standard.Parse("/a/b~1c/~0")
	fragment, _ := jsonpointer.StandardFragment.Parse("/a/b%7E1c/%7e0")
	child, _ := jsonpointer.Child("/a/b~1c", "~")
	counts := map[jsontext.Pointer]int{made: 1}
	counts[read]++
	counts[fragment]++
	counts[child]++
	if len(counts) != 1 || counts[made] != 4 {
		t.Errorf("one pointer, made four ways: %v", counts)
	}
	tokens[0], tokens[2] = "changed", "changed"
	if made != "/a/b~1c/~0" {
		t.Errorf("a change of the tokens given changed the pointer: %q", made)
	}
	got := slices.Collect(made.Tokens())
	got[0] = "changed"
	if again := slices.Collect(made.Tokens()); again[0] != "a" {
		t.Errorf("a change of the tokens given back changed the pointer: %q", again)
	}
	// What the library gives back is what the caller holds, and no other state.
	other, _ := jsonpointer.FromTokens("a", "b/c", "~")
	if other != made {
		t.Errorf("%q != %q", other, made)
	}
}

// A fragment is written with the fewest encodings: the admitted octets as themselves, every other
// as "%" and two upper-case digits. Each byte of ASCII is one row, from RFC 3986's lists.
func TestTheFragmentWritten(t *testing.T) {
	const admitted = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789" + "-._~" + "!$&'()*+,;=" + ":@" + "/?"
	for b := range 128 {
		token := string(rune(b))
		pointer, err := jsonpointer.FromTokens(token)
		if err != nil {
			t.Fatal(err)
		}
		text, err := jsonpointer.Fragment(pointer)
		want := "/" + token
		switch {
		case b == '~':
			want = "/~0"
		case b == '/':
			want = "/~1"
		case !strings.ContainsRune(admitted, rune(b)):
			want = fmt.Sprintf("/%%%02X", b)
		}
		if err != nil || text != want {
			t.Errorf("%q: %q, %v, want %q", token, text, err, want)
		}
	}
	for token, want := range map[string]string{"\u00e9": "/%C3%A9", "\u20ac": "/%E2%82%AC", "\U0001F600": "/%F0%9F%98%80", "%": "/%25", "": "/",
		"a b": "/a%20b", "#": "/%23", "\ufffd": "/%EF%BF%BD"} {
		pointer, _ := jsonpointer.FromTokens(token)
		if text, err := jsonpointer.Fragment(pointer); err != nil || text != want {
			t.Errorf("%q: %q, %v, want %q", token, text, err, want)
		}
	}
	// A fragment of another spelling reads as the same pointer.
	for spelled, want := range map[string][]string{"/%61": {"a"}, "/%7E0": {"~"}, "/%7e1": {"/"}, "/a%2fb": {"a", "b"},
		"/a%2Fb": {"a", "b"}, "/%C3%A9": {"\u00e9"}, "/%c3%a9": {"\u00e9"}, "/~%30": {"~"}} {
		pointer, err := jsonpointer.StandardFragment.Parse(spelled)
		if got := slices.Collect(pointer.Tokens()); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %q, %v, want %q", spelled, got, err, want)
		}
	}
}

// IsArrayIndex, ArrayIndex and IsAfterLast over each kind of token the contract names, and over
// numbers of digits to a thousand, against the arithmetic of math/big.
func TestTokens(t *testing.T) {
	for _, tc := range []struct {
		token string
		index bool
		value int64 // -1 where it has none.
	}{
		{"0", true, 0}, {"1", true, 1}, {"9", true, 9}, {"10", true, 10}, {"99", true, 99}, {"1000000", true, 1000000},
		{"9007199254740990", true, 9007199254740990}, {"9007199254740991", true, 9007199254740991},
		{"9007199254740992", true, -1}, {"9999999999999999", true, -1}, {"10000000000000000", true, -1},
		{"18446744073709551615", true, -1}, {"18446744073709551616", true, -1}, {strings.Repeat("9", 1000), true, -1},
		{"1" + strings.Repeat("0", 999), true, -1},
		{"", false, -1}, {"00", false, -1}, {"01", false, -1}, {"007", false, -1}, {"-", false, -1}, {"-0", false, -1},
		{"-1", false, -1}, {"+1", false, -1}, {"1.0", false, -1}, {"1e3", false, -1}, {"0x10", false, -1}, {"1_000", false, -1},
		{" 1", false, -1}, {"1 ", false, -1}, {"1\n", false, -1}, {"\n1", false, -1}, {"0\n", false, -1}, {"1\x00", false, -1},
		{"\u0661", false, -1}, {"\u0660", false, -1}, {"1\u0661", false, -1}, {"\uff11", false, -1}, {"a", false, -1},
		{"\xb1", false, -1}, {"1\xb1", false, -1}, {"/", false, -1}, {"~", false, -1},
	} {
		if got := jsonpointer.IsArrayIndex(tc.token); got != tc.index {
			t.Errorf("IsArrayIndex(%.30q) is %v", tc.token, got)
		}
		value, ok := jsonpointer.ArrayIndex(tc.token)
		if ok != (tc.value >= 0) || ok && value != tc.value || !ok && value != 0 {
			t.Errorf("ArrayIndex(%.30q) is %d, %v, want %d", tc.token, value, ok, tc.value)
		}
		if jsonpointer.IsAfterLast(tc.token) != (tc.token == "-") {
			t.Errorf("IsAfterLast(%.30q)", tc.token)
		}
	}
	for _, token := range []string{"--", "- ", " -", "-\n", "", "+", "\u2212"} {
		if jsonpointer.IsAfterLast(token) {
			t.Errorf("IsAfterLast(%q)", token)
		}
	}
	limit := big.NewInt(1<<53 - 1)
	r := rand.New(rand.NewPCG(53, 9007199254740991))
	for range 100000 {
		n := 1 + r.IntN(20)
		digits := make([]byte, n)
		for i := range digits {
			digits[i] = byte('0' + r.IntN(10))
		}
		if r.IntN(3) == 0 {
			// Close to the bound, the digits of 2^53 - 1 changed in one place.
			digits = []byte(strconv.FormatInt(1<<53-1, 10))
			digits[r.IntN(len(digits))] = byte('0' + r.IntN(10))
		}
		token := string(digits)
		isIndex := token == "0" || token[0] != '0'
		value, ok := jsonpointer.ArrayIndex(token)
		number, _ := new(big.Int).SetString(token, 10)
		want := isIndex && number.Cmp(limit) <= 0
		if jsonpointer.IsArrayIndex(token) != isIndex || ok != want || ok && big.NewInt(value).Cmp(number) != 0 || !ok && value != 0 {
			t.Fatalf("%s: %v, %d, %v", token, jsonpointer.IsArrayIndex(token), value, ok)
		}
	}
}

// What a Unicode digit, a line end and a sign are to the host's parsers, and to this one: no
// array index, the reads that the README names as lax are lax.
func TestWhatTheHostTakes(t *testing.T) {
	for _, token := range []string{"\u0661", "+1", "007", "1_0", "0x1", "1\n", "\uff11"} {
		if jsonpointer.IsArrayIndex(token) {
			t.Errorf("%q", token)
		}
	}
	if n, err := strconv.Atoi("+1"); n != 1 || err != nil {
		t.Errorf("strconv.Atoi of +1: %d, %v", n, err)
	}
	if n, err := strconv.ParseInt("007", 10, 64); n != 7 || err != nil {
		t.Errorf("strconv.ParseInt of 007: %d, %v", n, err)
	}
	if n, err := strconv.ParseInt("1_0", 0, 64); n != 10 || err != nil {
		t.Errorf("strconv.ParseInt of 1_0 in base 0: %d, %v", n, err)
	}
	if !utf8.ValidString("\u0661") {
		t.Error("the Arabic-Indic digit is UTF-8")
	}
}

// The three writers have no limit: what a read of the text would refuse for its length, they write,
// FromTokens and Child make a pointer of any length, which no read admits, and a format's write is
// held to the format's lengths as its read is: the fragment of that pointer is refused by the
// format of the greatest length a fragment may have, with the count of the fragment it would write.
func TestTheValueFunctionsHaveNoLimitAndTheWritesHaveTheFormats(t *testing.T) {
	tokens := []string{strings.Repeat("a~/", 30000), strings.Repeat("\u00e9", 40000)}
	made, err := jsonpointer.FromTokens(tokens...)
	if want := secondWritePointer(tokens); err != nil || string(made) != want || len(made) <= 65536*2 {
		t.Fatalf("FromTokens: %d octets, %v, want %d", len(made), err, len(want))
	}
	if _, err := jsonpointer.Standard.Parse(string(made)); err == nil {
		t.Error("Parse reads what no option admits")
	}
	if got := slices.Collect(made.Tokens()); !slices.Equal(got, tokens) {
		t.Error("the tokens of the pointer made are not those given")
	}
	child, err := jsonpointer.Child(made, strings.Repeat("~", 40000))
	if want := string(made) + "/" + strings.Repeat("~0", 40000); err != nil || string(child) != want {
		t.Errorf("Child: %d octets, %v, want %d", len(child), err, len(want))
	}
	want := secondWriteFragment(string(made))
	if text, err := jsonpointer.Fragment(made); err != nil || text != want {
		t.Errorf("Fragment: %d octets, %v, want %d", len(text), err, len(want))
	}
	var handed []int64
	refusal := lengthsOf(func(c jsonpointer.Constraint, count, bound int64) { handed = []int64{count, bound} })
	wide, err := jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment,
		MaxLength: new(int64(65536)), WriteRefusal: refusal})
	if err != nil {
		t.Fatal(err)
	}
	dst := []byte("#")
	got, err := wide.Append(dst, made)
	if string(got) != "#" || err != errLength || !slices.Equal(handed, []int64{int64(len(want)), 65536}) {
		t.Errorf("the fragment's write: %d octets, %v, handed %v, want the count %d", len(got), err, handed, len(want))
	}
	if wide.Writable(made) || wide.WritableTokens(tokens) {
		t.Error("a pointer past the greatest length is writable")
	}
	if _, err := jsonpointer.Standard.Append(nil, made); err == nil {
		t.Error("Standard writes a pointer past its MaxLength")
	}
}

var errLength = errors.New("a length")

// lengthsOf is a write refusal that hands its caller the figures of a length.
type lengthsOf func(c jsonpointer.Constraint, count, bound int64)

func (l lengthsOf) Syntax(string, *jsonpointer.Format, jsonpointer.Reason, int) error {
	return errors.New("a syntax")
}

func (l lengthsOf) Length(_ *jsonpointer.Format, c jsonpointer.Constraint, count, bound int64) error {
	l(c, count, bound)
	return errLength
}

func (l lengthsOf) Unwritable(*jsonpointer.Format, jsonpointer.TokenReason, int) error {
	return errors.New("unwritable")
}

// An index of more than 32 bits has its value whole, and one of more than 2^53 - 1 has none, on
// a platform where an int has 32 bits as on one where it has 64: the length is judged before any
// digit is read, and no digit is converted to an int.
func TestAnArrayIndexBeyond32Bits(t *testing.T) {
	for token, want := range map[string]int64{
		"4294967295": 4294967295, "4294967296": 4294967296, "4294967297": 4294967297,
		"9007199254740991": 9007199254740991,
	} {
		if got, ok := jsonpointer.ArrayIndex(token); !ok || got != want {
			t.Errorf("%s: %d, %v", token, got, ok)
		}
	}
	for _, token := range []string{"9007199254740992", "18446744073709551616", "99999999999999999999999999", strings.Repeat("9", 5000)} {
		if got, ok := jsonpointer.ArrayIndex(token); ok || got != 0 {
			t.Errorf("%.20s: %d, %v", token, got, ok)
		}
		if !jsonpointer.IsArrayIndex(token) {
			t.Errorf("%.20s is an array index", token)
		}
	}
}

// pointerFormat and fragmentFormat make the format of a form from the options of lengths.
func pointerFormat(o jsonpointer.Options) (*jsonpointer.Format, error) {
	o.Form = jsonpointer.FormText
	return jsonpointer.NewFormat(o)
}

func fragmentFormat(o jsonpointer.Options) (*jsonpointer.Format, error) {
	o.Form = jsonpointer.FormFragment
	return jsonpointer.NewFormat(o)
}
