package jsonpointer

import (
	"encoding/json/jsontext"
	"fmt"

	units "ltr8.io/unicode-units"
)

const (
	// The default maximum lengths, in code points of the text as written. They are the library's,
	// and no standard's: RFC 6901 bounds no pointer and RFC 3986 no fragment.
	defaultPointerMax  = 1024
	defaultFragmentMax = 8192
	// The upper bounds, eight times the defaults.
	pointerUpperBound  = 8 * defaultPointerMax
	fragmentUpperBound = 8 * defaultFragmentMax
)

// What a Parser reads. The zero value is neither, so that the Parser beside an error reads nothing.
const (
	ofNothing = iota
	ofPointers
	ofFragments
)

// A ParserOptions holds the options of a [Parser]: the length of the text that it reads, in code
// points, a byte that is no UTF-8 counting one by itself as section 3.9 of the Unicode Standard
// counts it. Each is an option set where it is not nil, since 0 is a number that a caller sets, and
// a nil one is not set. A caller writes one as new(64).
type ParserOptions struct {
	// MinLength admits a text of at least this many code points. It is 0 or more, and no more
	// than the maximum.
	MinLength *int
	// MaxLength admits a text of at most this many code points, where 0 admits the empty text
	// alone. For a pointer it is 0 to 8,192 and 1,024 where it is not set. For a fragment it is 0
	// to 65,536 and 8,192 where it is not set.
	MaxLength *int
}

// A Parser reads a pointer's text, or a fragment's, as [Parse] and [ParseFragment] do, and holds
// the text to the lengths of its options. It holds nothing that a read changes, so any number of
// goroutines may use one. The zero Parser reads neither, and panics where it reads. Two Parsers
// cannot be compared with ==, which does not compile, since parsers made from different options
// may admit the same texts.
type Parser struct {
	// Parsers made from different options may admit the same texts, and == would tell them apart.
	_ [0]func()

	reads    int
	min, max int
}

// NewParser makes a parser of a pointer's text that admits the lengths that options allow. It
// refuses options that admit no text, with an error that is neither of the errors of a text:
//
//   - an option below 0;
//   - a MaxLength above 8,192;
//   - a MinLength above the MaxLength, which is 1,024 where it is not set.
//
// The parser holds none of the caller's pointers. The Parser beside an error is the zero one,
// which reads nothing and panics where it reads, so the error is never to be ignored.
func NewParser(options ParserOptions) (Parser, error) {
	return newParser(ofPointers, defaultPointerMax, pointerUpperBound, options)
}

// NewFragmentParser makes a parser of a URI fragment identifier, as [NewParser] makes one of a
// pointer's text. A MaxLength is 0 to 65,536, and 8,192 where it is not set. The Parser beside an
// error is the zero one.
func NewFragmentParser(options ParserOptions) (Parser, error) {
	return newParser(ofFragments, defaultFragmentMax, fragmentUpperBound, options)
}

func newParser(reads, defaultMax, upperBound int, options ParserOptions) (Parser, error) {
	for _, option := range []struct {
		name  string
		value *int
	}{{"MinLength", options.MinLength}, {"MaxLength", options.MaxLength}} {
		switch {
		case option.value == nil:
		case *option.value < 0:
			return Parser{}, fmt.Errorf("jsonpointer: %s is %d, below 0", option.name, *option.value)
		case option.name == "MaxLength" && *option.value > upperBound:
			return Parser{}, fmt.Errorf("jsonpointer: MaxLength is %d, above %d", *option.value, upperBound)
		}
	}
	p := Parser{reads: reads, max: defaultMax}
	if options.MinLength != nil {
		p.min = *options.MinLength
	}
	if options.MaxLength != nil {
		p.max = *options.MaxLength
	}
	switch {
	case p.min > p.max && options.MaxLength != nil:
		return Parser{}, fmt.Errorf("jsonpointer: MinLength is %d, above MaxLength, %d", p.min, p.max)
	case p.min > p.max:
		return Parser{}, fmt.Errorf(
			"jsonpointer: MinLength is %d, above the %d that a text may hold where MaxLength is not set",
			p.min, p.max)
	}
	return p, nil
}

// Parse reads text as [Parse] does for a pointer and as [ParseFragment] does for a fragment, under
// the options. A text whose length breaks one is refused first, from its length and before any
// byte is read, with a [*ConstraintError]; a text that is no pointer is refused with a
// [*ParseError]. The pointer beside either is the empty one. The zero Parser panics.
func (p Parser) Parse(text string) (jsontext.Pointer, error) {
	return p.read(text)
}

// Valid reports whether text is one that [Parser.Parse] reads. It makes nothing and allocates
// nothing. The zero Parser panics.
func (p Parser) Valid(text string) bool {
	constraint, reason, _ := p.judge(text, false)
	return constraint == "" && reason == ""
}

func (p Parser) read(text string) (jsontext.Pointer, error) {
	constraint, reason, index := p.judge(text, true)
	switch {
	case constraint != "":
		return "", &ConstraintError{Constraint: constraint, limit: index, stated: true}
	case reason != "":
		return "", &ParseError{Reason: reason, Index: index}
	}
	if p.reads == ofFragments {
		return jsontext.Pointer(decodeFragment(text)), nil
	}
	return jsontext.Pointer(text), nil
}

// judge says why a text is refused, or nothing where it is read. The length comes first, in code
// points: ltr8-unicode-units reads no byte of a text that its size settles, and no more of another
// than the count needs. A caller that wants no index makes no error for one. Beside a constraint,
// the number is its limit, and beside a reason it is the index.
func (p Parser) judge(text string, wantIndex bool) (Constraint, Reason, int) {
	switch {
	case p.reads == ofNothing:
		panic("jsonpointer: the zero Parser reads nothing; NewParser and NewFragmentParser make one")
	case units.ShorterThanCodePoints(text, int64(p.min)):
		return ConstraintMinLength, "", p.min
	case units.LongerThanCodePoints(text, int64(p.max)):
		return ConstraintMaxLength, "", p.max
	}
	var reason Reason
	var index int
	if p.reads == ofFragments {
		reason, index = scanFragment(text)
	} else {
		reason, index = scanPointer(text, wantIndex)
	}
	return "", reason, index
}

var (
	pointerParser  = Parser{reads: ofPointers, max: defaultPointerMax}
	fragmentParser = Parser{reads: ofFragments, max: defaultFragmentMax}
)

// Parse reads the text of a JSON Pointer, RFC 6901 section 3: the empty text, or each reference
// token after a "/", where "~0" stands for "~" and "~1" for "/". Every other character stands for
// itself, a control character, a space, "%", "#" and any beyond ASCII among them. A text that is
// no UTF-8 is refused, and so is one past 1,024 code points, which [NewParser] raises to 8,192.
//
// The pointer is the text itself, as the string that it is, so one made from part of a larger text
// keeps the larger text in memory. [strings.Clone] frees it. A refusal is a [*ParseError] or a
// [*ConstraintError], and the pointer beside it is the empty one, which is the pointer of no token.
func Parse(text string) (jsontext.Pointer, error) {
	return pointerParser.read(text)
}

// Valid reports whether [Parse] reads text. It makes no pointer and allocates nothing.
func Valid(text string) bool {
	return pointerParser.Valid(text)
}

// ParseFragment reads a URI fragment identifier that stands for a pointer, RFC 6901 section 6. The
// text is the fragment of RFC 3986 section 3.5 without the "#" that separates it from the rest of a
// URI, as a URI parser hands it back: a "#" is refused like any other character the grammar does
// not admit, and so is any character beyond ASCII. Any octet may be percent-encoded, with a digit
// of either case. The octets that the text stands for are the pointer's text, which [Parse] reads.
// A text past 8,192 code points is refused, which [NewFragmentParser] raises to 65,536.
//
// The pointer is the text decoded: the fragment itself where it holds no "%", which a larger text
// then stays in memory for, and a new string otherwise. A refusal is as [Parse]'s, and its index is
// in the fragment: a fault of an octet is at the byte that writes it.
func ParseFragment(text string) (jsontext.Pointer, error) {
	return fragmentParser.read(text)
}

// ValidFragment reports whether [ParseFragment] reads text. It makes no pointer and allocates
// nothing.
func ValidFragment(text string) bool {
	return fragmentParser.Valid(text)
}
