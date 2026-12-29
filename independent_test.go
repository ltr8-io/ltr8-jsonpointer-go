package jsonpointer_test

import (
	"encoding/json/jsontext"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	jsonpointer "ltr8.io/jsonpointer"
)

// The second reading. It is written from the hub's contract, and shares nothing with the library:
// its own decoder of UTF-8, from Table 3-7 of the Unicode Standard; regular expressions of the
// grammars of RFC 6901 section 3 and RFC 3986 section 3.5; its own percent-decoding; and the tokens
// by a replacement that reads from the left. It judges a text by no length, so a text here is
// short.

// tableWidth is the width of the well-formed sequence that begins at b[i], by Table 3-7, or 0.
func tableWidth(b string, i int) int {
	within := func(k int, lo, hi byte) bool { return i+k < len(b) && lo <= b[i+k] && b[i+k] <= hi }
	switch c := b[i]; {
	case c <= 0x7f:
		return 1
	case 0xc2 <= c && c <= 0xdf:
		if within(1, 0x80, 0xbf) {
			return 2
		}
	case c == 0xe0:
		if within(1, 0xa0, 0xbf) && within(2, 0x80, 0xbf) {
			return 3
		}
	case 0xe1 <= c && c <= 0xec || c == 0xee || c == 0xef:
		if within(1, 0x80, 0xbf) && within(2, 0x80, 0xbf) {
			return 3
		}
	case c == 0xed:
		if within(1, 0x80, 0x9f) && within(2, 0x80, 0xbf) {
			return 3
		}
	case c == 0xf0:
		if within(1, 0x90, 0xbf) && within(2, 0x80, 0xbf) && within(3, 0x80, 0xbf) {
			return 4
		}
	case 0xf1 <= c && c <= 0xf3:
		if within(1, 0x80, 0xbf) && within(2, 0x80, 0xbf) && within(3, 0x80, 0xbf) {
			return 4
		}
	case c == 0xf4:
		if within(1, 0x80, 0x8f) && within(2, 0x80, 0xbf) && within(3, 0x80, 0xbf) {
			return 4
		}
	}
	return 0
}

// firstIllFormed is the index of the first octet that is not part of a well-formed sequence, or -1.
func firstIllFormed(b string) int {
	for i := 0; i < len(b); {
		w := tableWidth(b, i)
		if w == 0 {
			return i
		}
		i += w
	}
	return -1
}

// maximalSubpart is the width of the ill-formed sequence that begins at b[i], by section 3.9 of the
// Unicode Standard: the longest run from there that begins a well-formed sequence, and one octet
// where none does. Each is one code point, as the one U+FFFD that stands for it is.
func maximalSubpart(b string, i int) int {
	var need int
	var lo, hi byte = 0x80, 0xbf
	switch c := b[i]; {
	case 0xc2 <= c && c <= 0xdf:
		need = 2
	case c == 0xe0:
		need, lo = 3, 0xa0
	case 0xe1 <= c && c <= 0xec || c == 0xee || c == 0xef:
		need = 3
	case c == 0xed:
		need, hi = 3, 0x9f
	case c == 0xf0:
		need, lo = 4, 0x90
	case 0xf1 <= c && c <= 0xf3:
		need = 4
	case c == 0xf4:
		need, hi = 4, 0x8f
	default:
		return 1
	}
	n := 1
	for n < need && i+n < len(b) {
		low, high := byte(0x80), byte(0xbf)
		if n == 1 {
			low, high = lo, hi
		}
		if b[i+n] < low || b[i+n] > high {
			break
		}
		n++
	}
	return n
}

// secondCodePoints is the length of a text as the library counts it, from the second reading's own
// table: one for each well-formed character and one for each maximal subpart of an ill-formed one.
func secondCodePoints(b string) int {
	n := 0
	for i := 0; i < len(b); n++ {
		w := tableWidth(b, i)
		if w == 0 {
			w = maximalSubpart(b, i)
		}
		i += w
	}
	return n
}

var (
	escapeFault = regexp.MustCompile(`~([^01]|$)`)
	escapeToken = regexp.MustCompile(`~[01]`)
	// RFC 3986 section 3.5's fragment, one unit at a time: a pct-encoded octet, or a character
	// of unreserved, sub-delims, ":", "@", "/" and "?".
	fragmentUnit = regexp.MustCompile(`^(%[0-9A-Fa-f]{2}|[A-Za-z0-9\-._~!$&'()*+,;=:@/?])`)
)

// secondPointer judges a pointer's text: the reason and the index, or no reason.
func secondPointer(text string) (reason string, index int) {
	if i := firstIllFormed(text); i >= 0 {
		return "ENCODING", i
	}
	if text != "" && text[0] != '/' {
		return "START", 0
	}
	if loc := escapeFault.FindStringIndex(text); loc != nil {
		return "ESCAPE", loc[0]
	}
	return "", 0
}

// secondFragment judges a fragment's text, and answers the pointer's text that it stands for.
func secondFragment(text string) (reason string, index int, pointer string) {
	type unit struct {
		at    int
		octet byte
	}
	var units []unit
	for i := 0; i < len(text); {
		m := fragmentUnit.FindString(text[i:])
		if m == "" {
			if text[i] == '%' {
				return "PERCENT", i, ""
			}
			return "CHARACTER", i, ""
		}
		octet := m[0]
		if len(m) == 3 {
			n, err := strconv.ParseUint(m[1:], 16, 8)
			if err != nil {
				panic(err)
			}
			octet = byte(n)
		}
		units = append(units, unit{i, octet})
		i += len(m)
	}
	octets := make([]byte, len(units))
	for k, u := range units {
		octets[k] = u.octet
	}
	pointer = string(octets)
	if k := firstIllFormed(pointer); k >= 0 {
		return "ENCODING", units[k].at, ""
	}
	if reason, k := secondPointer(pointer); reason != "" {
		if reason == "START" {
			return reason, 0, ""
		}
		return reason, units[k].at, ""
	}
	return "", 0, pointer
}

// secondTokens reads the tokens of a pointer's text that is well formed.
func secondTokens(pointer string) []string {
	tokens := []string{}
	if pointer == "" {
		return tokens
	}
	for token := range strings.SplitSeq(pointer[1:], "/") {
		tokens = append(tokens, escapeToken.ReplaceAllStringFunc(token, func(e string) string {
			return map[string]string{"~0": "~", "~1": "/"}[e]
		}))
	}
	return tokens
}

func secondWritePointer(tokens []string) string {
	var out strings.Builder
	for _, token := range tokens {
		out.WriteString("/")
		for _, r := range token {
			switch r {
			case '~':
				out.WriteString("~0")
			case '/':
				out.WriteString("~1")
			default:
				out.WriteRune(r)
			}
		}
	}
	return out.String()
}

func secondWriteFragment(pointer string) string {
	var out strings.Builder
	for _, b := range []byte(pointer) {
		if fragmentUnit.MatchString(string([]byte{b})) && b != '%' {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

// compare holds the library to the second reading of one text, both as a pointer and as a fragment,
// through every entry point that takes a text.
func compare(text string) error {
	for _, fragment := range []bool{false, true} {
		var reason string
		var index int
		var pointer string
		if fragment {
			reason, index, pointer = secondFragment(text)
		} else {
			reason, index = secondPointer(text)
			pointer = text
		}
		parse, valid := jsonpointer.Standard.Parse, jsonpointer.Standard.Valid
		parser, err := jsonpointer.NewFormat(jsonpointer.Options{})
		if fragment {
			parse, valid = jsonpointer.StandardFragment.Parse, jsonpointer.StandardFragment.Valid
			parser, err = jsonpointer.NewFormat(jsonpointer.Options{Form: jsonpointer.FormFragment})
		}
		if err != nil {
			return err
		}
		over := secondCodePoints(text) > map[bool]int{false: 1024, true: 8192}[fragment]
		for by, read := range map[string]func(string) (jsontext.Pointer, error){"function": parse, "parser": parser.Parse} {
			got, err := read(text)
			if over {
				refusal, ok := err.(*jsonpointer.ConstraintError)
				if !ok || refusal.Constraint != jsonpointer.ConstraintMaxLength || got != "" {
					return fmt.Errorf("fragment %v, %s: %v, %q, want a refusal for length", fragment, by, err, got)
				}
				continue
			}
			if reason != "" {
				refusal, ok := err.(*jsonpointer.SyntaxError)
				if !ok || string(refusal.Reason) != reason || refusal.Index != index || got != "" {
					return fmt.Errorf("fragment %v, %s: %v, %q, want %s at %d", fragment, by, err, got, reason, index)
				}
				continue
			}
			if err != nil || string(got) != pointer {
				return fmt.Errorf("fragment %v, %s: %q, %v, want %q", fragment, by, got, err, pointer)
			}
		}
		if valid(text) != (reason == "" && !over) || parser.Valid(text) != (reason == "" && !over) {
			return fmt.Errorf("fragment %v: Valid answers %v, %v for %s", fragment, valid(text), parser.Valid(text), reason)
		}
		// The form of a pointer is judged by Child and Fragment as Parse judges a text, and with no
		// length.
		pointerReason, pointerIndex := secondPointer(pointer)
		if reason == "" || !fragment {
			if err := compareForm(jsontext.Pointer(pointer), pointerReason, pointerIndex); err != nil {
				return fmt.Errorf("fragment %v: %w", fragment, err)
			}
		}
		if reason != "" || over {
			continue
		}
		tokens := secondTokens(pointer)
		got, _ := parse(text)
		if has := slices.Collect(got.Tokens()); !slices.Equal(has, tokens) {
			return fmt.Errorf("fragment %v: tokens %q, want %q", fragment, has, tokens)
		}
		made, err := jsonpointer.FromTokens(tokens...)
		if want := secondWritePointer(tokens); err != nil || string(made) != want || want != pointer {
			return fmt.Errorf("FromTokens %q gives %q, %v, want %q", tokens, made, err, want)
		}
		written, err := jsonpointer.Fragment(made)
		if want := secondWriteFragment(pointer); err != nil || written != want {
			return fmt.Errorf("Fragment of %q is %q, %v, want %q", pointer, written, err, want)
		}
		if back, err := jsonpointer.StandardFragment.Parse(written); err != nil || back != made {
			return fmt.Errorf("the fragment %q reads back as %q, %v", written, back, err)
		}
	}
	return nil
}

// compareForm asks Child and Fragment of a value that may be no pointer.
func compareForm(pointer jsontext.Pointer, reason string, index int) error {
	child, childErr := jsonpointer.Child(pointer, "x")
	fragment, fragmentErr := jsonpointer.Fragment(pointer)
	if reason == "" {
		if childErr != nil || fragmentErr != nil || string(child) != string(pointer)+"/x" || fragment == "" && pointer != "" {
			return fmt.Errorf("Child and Fragment of the pointer %q: %q, %v, %q, %v", pointer, child, childErr, fragment, fragmentErr)
		}
		return nil
	}
	// The write of a format refuses at the fault of the text it would write: in a fragment, the
	// octets before the fault that it encodes take two bytes more each.
	// A fragment longer than the format's maximum is refused for its length before its form.
	_, appendErr := jsonpointer.StandardFragment.Append(nil, pointer)
	inFragment := len(secondWriteFragment(string(pointer)[:index]))
	checked := []error{childErr, fragmentErr, appendErr}
	if int64(len(secondWriteFragment(string(pointer)))) > jsonpointer.StandardFragment.MaxLength() {
		refusal, ok := appendErr.(*jsonpointer.ConstraintError)
		if !ok || refusal.Constraint != jsonpointer.ConstraintMaxLength {
			return fmt.Errorf("StandardFragment.Append of %d octets: %v, want MaxLength", len(pointer), appendErr)
		}
		checked = checked[:2]
	}
	for i, err := range checked {
		want := index
		if i == 2 {
			want = inFragment
		}
		refusal, ok := err.(*jsonpointer.SyntaxError)
		if !ok || string(refusal.Reason) != reason || refusal.Index != want {
			return fmt.Errorf("Child or Fragment of %q: %v, want %s at %d", pointer, err, reason, want)
		}
	}
	if child != "" || fragment != "" {
		return fmt.Errorf("a pointer beside a refusal: %q, %q", child, fragment)
	}
	return nil
}

// The second reading itself is right: its decoder is the host's over every sequence of up to
// four octets that its table can tell apart, and its answers are those of the contract's examples.
func TestTheSecondReadingsDecoderIsTheHosts(t *testing.T) {
	interesting := []byte{0x00, 0x41, 0x7f, 0x80, 0x8f, 0x90, 0x9f, 0xa0, 0xbf, 0xc0, 0xc1, 0xc2, 0xdf, 0xe0, 0xe1,
		0xec, 0xed, 0xee, 0xef, 0xf0, 0xf1, 0xf3, 0xf4, 0xf5, 0xff}
	check := func(b string) {
		want := -1
		for i := 0; i < len(b); {
			r, w := utf8.DecodeRuneInString(b[i:])
			if r == utf8.RuneError && w == 1 {
				want = i
				break
			}
			i += w
		}
		if got := firstIllFormed(b); got != want {
			t.Fatalf("% x: the table finds %d, the host %d", b, got, want)
		}
	}
	for c := range 256 {
		for d := range 256 {
			check(string([]byte{byte(c), byte(d)}))
			for _, e := range interesting {
				check(string([]byte{byte(c), byte(d), e}))
			}
		}
	}
	for _, a := range interesting {
		for _, b := range interesting {
			for _, c := range interesting {
				for _, d := range interesting {
					check(string([]byte{a, b, c, d}))
					check(string([]byte{0x41, a, b, c, d, 0x42}))
				}
			}
		}
	}
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if 0xd800 <= r && r <= 0xdfff {
			continue
		}
		if s := string(r); firstIllFormed(s) != -1 {
			t.Fatalf("%U is refused", r)
		}
	}
	for _, tc := range []struct {
		text   string
		reason string
		index  int
	}{{"/\U0001f600~", "ESCAPE", 5}, {"/~x\xed\xa0\x80", "ENCODING", 3}, {" \xff", "ENCODING", 1}, {"a~", "START", 0}} {
		if reason, index := secondPointer(tc.text); reason != tc.reason || index != tc.index {
			t.Errorf("%q: %s at %d, want %s at %d", tc.text, reason, index, tc.reason, tc.index)
		}
	}
	if reason, index, _ := secondFragment("/%7E%7E"); reason != "ESCAPE" || index != 1 {
		t.Errorf("/%%7E%%7E: %s at %d", reason, index)
	}
}

// Every byte, and every pair of bytes, as a pointer's text and as the octets of a fragment that
// encodes each of them, which is every leading octet from 0x80 with every second octet.
func TestEveryPairOfOctetsAgainstASecondReading(t *testing.T) {
	for c := range 256 {
		if err := compare(string([]byte{byte(c)})); err != nil {
			t.Fatalf("%02x: %v", c, err)
		}
		for d := range 256 {
			pair := []byte{'/', byte(c), byte(d)}
			if err := compare(string(pair)); err != nil {
				t.Fatalf("% x: %v", pair, err)
			}
			if err := compare(fmt.Sprintf("/%%%02X%%%02x", c, d)); err != nil {
				t.Fatalf("%%%02X%%%02x: %v", c, d, err)
			}
		}
	}
}

// Every leading octet with the octets at the ends of the ranges of its followers, as the cut
// ends of a text and before a fault of another layer, in a pointer and a fragment.
func TestUTF8SequencesAgainstASecondReading(t *testing.T) {
	follow := []byte{0x00, 0x7f, 0x80, 0x8f, 0x90, 0x9f, 0xa0, 0xbf, 0xc0}
	for lead := 0x80; lead < 256; lead++ {
		for _, a := range follow {
			for _, b := range follow {
				for _, c := range follow {
					seq := []byte{byte(lead), a, b, c}
					for n := 1; n <= 4; n++ {
						for _, tail := range []string{"", "~", "%"} {
							raw := string(seq[:n])
							var encoded strings.Builder
							for _, o := range seq[:n] {
								fmt.Fprintf(&encoded, "%%%02X", o)
							}
							for _, text := range []string{"/" + raw + tail, "/~" + raw + tail, "/" + encoded.String() + tail,
								"/~" + encoded.String() + tail} {
								if err := compare(text); err != nil {
									t.Fatalf("%q: %v", text, err)
								}
							}
						}
					}
				}
			}
		}
	}
}

// Every short text over an alphabet of pieces that make each layer's faults: the first of two
// faults at once is the lowest layer's, which the second reading says by the contract's own order.
func TestEveryShortTextAgainstASecondReading(t *testing.T) {
	alphabets := [][]string{
		{"/", "~", "0", "1", "a", "\xc3", "\xa9", "\xed", "%"},
		{"/", "~", "%", "7", "E", "3", "0", "C", "#"},
		{"/", "~", "%7E", "%2F", "%C3", "%A9", "%ED", "%A0", "%41", "%"},
	}
	for _, alphabet := range alphabets {
		var walk func(prefix string, depth int)
		walk = func(prefix string, depth int) {
			if err := compare(prefix); err != nil {
				t.Fatalf("%q: %v", prefix, err)
			}
			if depth == 0 {
				return
			}
			for _, piece := range alphabet {
				walk(prefix+piece, depth-1)
			}
		}
		walk("", 6)
	}
}

var randomPieces = []string{"/", "/", "/", "~", "~0", "~1", "0", "1", "a", "Z", "-", ".", " ", "#", "\n", "\x00", "%", "%7E", "%7e", "%2F",
	"%2f", "%25", "%41", "%C3%A9", "%c3%a9", "%80", "%ED%A0%80", "%F0%9F%98%80", "%F4%90%80%80", "7", "E", "G",
	"\u00e9", "\u20ac", "\U0001F600", "\xc3", "\xa9", "\x80", "\xed\xa0\x80", "\xf4\x90\x80\x80", "\xe3\x81", "\xff", "\ufffd",
	"'", "[", "\\", "?", "@", "=", "&"}

func randomText(r *rand.Rand, maxPieces int) string {
	var s strings.Builder
	for range r.IntN(maxPieces + 1) {
		s.WriteString(randomPieces[r.IntN(len(randomPieces))])
	}
	return s.String()
}

func TestRandomTextsAgainstASecondReading(t *testing.T) {
	r := rand.New(rand.NewPCG(6901, 3986))
	for range 300000 {
		text := randomText(r, 12)
		if err := compare(text); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
	}
}

// Tokens of every kind, written and read again, in both forms.
func TestRandomTokensWrittenAndReadBack(t *testing.T) {
	r := rand.New(rand.NewPCG(8259, 3629))
	validPieces := []string{"", "a", "~", "/", "~0", "~1", "%", "#", " ", "\u00e9", "\U0001F600", "\x00", "\ufffd", "0", "-", "\n"}
	for range 50000 {
		tokens := make([]string, r.IntN(5))
		for i := range tokens {
			for range r.IntN(5) {
				tokens[i] += validPieces[r.IntN(len(validPieces))]
			}
		}
		pointer, err := jsonpointer.FromTokens(tokens...)
		if err != nil {
			t.Fatalf("%q: %v", tokens, err)
		}
		if want := secondWritePointer(tokens); string(pointer) != want {
			t.Fatalf("%q written %q, want %q", tokens, pointer, want)
		}
		fragment, err := jsonpointer.Fragment(pointer)
		if err != nil || fragment != secondWriteFragment(string(pointer)) {
			t.Fatalf("%q: the fragment %q, %v", pointer, fragment, err)
		}
		back, err := jsonpointer.Standard.Parse(string(pointer))
		if err != nil || !slices.Equal(slices.Collect(back.Tokens()), tokens) && len(tokens) > 0 {
			t.Fatalf("%q reads back as %q, %v", pointer, slices.Collect(back.Tokens()), err)
		}
		fromFragment, err := jsonpointer.StandardFragment.Parse(fragment)
		if err != nil || fromFragment != pointer {
			t.Fatalf("%q reads back from %q as %q, %v", pointer, fragment, fromFragment, err)
		}
	}
}

// secondOptions says whether options make a parser and what each admits, from the contract's
// table: min_length at least 0 and no more than the maximum, max_length 0 to the upper bound.
func secondOptions(fragment bool, min, max *int64) (makes bool, lo, hi int) {
	hi, bound := 1024, 8192
	if fragment {
		hi, bound = 8192, 65536
	}
	if max != nil {
		hi = int(*max)
	}
	if min != nil {
		lo = int(*min)
	}
	return lo >= 0 && hi >= 0 && hi <= bound && lo <= hi, lo, hi
}

func TestRandomOptionsAgainstASecondReading(t *testing.T) {
	r := rand.New(rand.NewPCG(1024, 8192))
	pick := func(fragment bool) *int64 {
		bound := 8192
		if fragment {
			bound = 65536
		}
		switch r.IntN(8) {
		case 0:
			return nil
		case 1:
			return new(int64(-1 - r.IntN(2)))
		case 2:
			return new(int64(bound + r.IntN(3) - 1))
		case 3:
			return new(int64(bound + 1 + r.IntN(2)))
		}
		return new(int64(r.IntN(30)))
	}
	for range 100000 {
		fragment := r.IntN(2) == 0
		min, max := pick(fragment), pick(fragment)
		options := jsonpointer.Options{MinLength: min, MaxLength: max}
		parser, err := pointerFormat(options)
		if fragment {
			parser, err = fragmentFormat(options)
		}
		makes, lo, hi := secondOptions(fragment, min, max)
		if (err == nil) != makes {
			t.Fatalf("fragment %v, %s: %v", fragment, describe(min, max), err)
		}
		if err != nil {
			if !isZeroParser(parser) {
				t.Fatalf("fragment %v, %s: a parser beside an error", fragment, describe(min, max))
			}
			continue
		}
		text := randomText(r, 8)
		got, err := parser.Parse(text)
		var reason string
		var index int
		if fragment {
			reason, index, _ = secondFragment(text)
		} else {
			reason, index = secondPointer(text)
		}
		points := secondCodePoints(text)
		switch {
		case points < lo:
			if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != jsonpointer.ConstraintMinLength || got != "" {
				t.Fatalf("%q %s: %v, want MinLength", text, describe(min, max), err)
			}
		case points > hi:
			if refusal, ok := err.(*jsonpointer.ConstraintError); !ok || refusal.Constraint != jsonpointer.ConstraintMaxLength || got != "" {
				t.Fatalf("%q %s: %v, want MaxLength", text, describe(min, max), err)
			}
		case reason != "":
			if refusal, ok := err.(*jsonpointer.SyntaxError); !ok || string(refusal.Reason) != reason || refusal.Index != index {
				t.Fatalf("%q %s: %v, want %s at %d", text, describe(min, max), err, reason, index)
			}
		default:
			if err != nil {
				t.Fatalf("%q %s: %v", text, describe(min, max), err)
			}
		}
		if parser.Valid(text) != (err == nil) {
			t.Fatalf("%q %s: Valid disagrees with Parse", text, describe(min, max))
		}
	}
}

func describe(min, max *int64) string {
	show := func(n *int64) string {
		if n == nil {
			return "unset"
		}
		return strconv.FormatInt(*n, 10)
	}
	return "min " + show(min) + ", max " + show(max)
}
