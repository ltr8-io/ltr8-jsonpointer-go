package jsonpointer

import (
	"encoding/json/jsontext"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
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

// A Form is the text a [Format] reads and writes: a pointer's own text, or the URI fragment
// identifier that stands for one. The zero Form is a pointer's text, the standard's.
type Form uint8

const (
	// FormText is a pointer's text, RFC 6901 section 3: "/a~1b/0".
	FormText Form = iota
	// FormFragment is a URI fragment identifier that stands for a pointer, RFC 6901 section 6,
	// without the "#" that separates it from the rest of a URI: "/a~1b/%C3%A9".
	FormFragment
)

// Options are what a [Format] is made of: its form, the length of a text in code points, and the
// two refusals. The zero Options are the standard's reading of a pointer's text with the library's
// errors, which is [Standard]. A length is an option where it is not nil, since 0 is a number that
// a caller sets; a caller writes one as new(int64(64)).
type Options struct {
	// Form is the text read and written: FormText where it is not set.
	Form Form
	// MinLength admits a text of at least this many code points. It is 0 or more, and no more
	// than the maximum.
	MinLength *int64
	// MaxLength admits a text of at most this many code points, where 0 admits the empty text
	// alone. For a pointer it is 0 to 8,192 and 1,024 where it is not set. For a fragment it is 0
	// to 65,536 and 8,192 where it is not set.
	MaxLength *int64
	// ReadRefusal makes the error that a refused read returns. Where it is nil a read returns the
	// library's own, a [*SyntaxError] or a [*ConstraintError]. A nil pointer of a caller's type
	// held in it is no nil interface, and its methods are called.
	ReadRefusal ReadRefusal
	// WriteRefusal makes the error that a refused write returns. Where it is nil a write returns
	// the library's own, a [*SyntaxError], a [*ConstraintError] or a [*TokenError].
	WriteRefusal WriteRefusal
}

// A Format reads a pointer's text, or a fragment's, to a [jsontext.Pointer], and writes one, under
// the options it was made of. It is immutable and keeps nothing of what it reads or writes, so any
// number of goroutines may share one, as they may share its refusals: the library's own are safe.
//
// [NewFormat] makes one, and [Standard] and [StandardFragment] are those of no option but the form.
// The zero Format is none that a caller made, and panics where it is used. Two Formats cannot be
// compared with ==, which does not compile, since formats made from different options may admit the
// same texts; two *Format are equal where they are the same format.
type Format struct {
	// Formats made from different options may admit the same texts, and == would tell them apart.
	_ [0]func()

	made     bool
	fragment bool
	min, max int64
	read     ReadRefusal
	write    WriteRefusal
}

// Standard is the format of a pointer's text of no option: RFC 6901 section 3, a length of 1,024
// code points at most, and the library's errors.
var Standard = mustFormat(Options{})

// StandardFragment is the format of a URI fragment identifier of no other option: RFC 6901 section
// 6, a length of 8,192 code points at most, and the library's errors.
var StandardFragment = mustFormat(Options{Form: FormFragment})

func mustFormat(o Options) *Format {
	f, err := NewFormat(o)
	if err != nil {
		panic(err)
	}
	return f
}

// NewFormat makes the format of the options. It refuses options that admit no text, with an error
// that is neither of the errors of a text:
//
//   - a Form that is none of FormText and FormFragment;
//   - a length below 0;
//   - a MaxLength above 8,192 for a pointer, or 65,536 for a fragment;
//   - a MinLength above the MaxLength, which is 1,024 or 8,192 where it is not set.
//
// The format holds none of the caller's pointers. Beside an error it is nil.
func NewFormat(o Options) (*Format, error) {
	f := &Format{made: true, read: o.ReadRefusal, write: o.WriteRefusal}
	var defaultMax, upperBound int64
	switch o.Form {
	case FormText:
		defaultMax, upperBound = defaultPointerMax, pointerUpperBound
	case FormFragment:
		f.fragment, defaultMax, upperBound = true, defaultFragmentMax, fragmentUpperBound
	default:
		return nil, fmt.Errorf("jsonpointer: Form is %d, which is no form", o.Form)
	}
	for _, option := range []struct {
		name  string
		value *int64
	}{{"MinLength", o.MinLength}, {"MaxLength", o.MaxLength}} {
		switch {
		case option.value == nil:
		case *option.value < 0:
			return nil, fmt.Errorf("jsonpointer: %s is %d, below 0", option.name, *option.value)
		case option.name == "MaxLength" && *option.value > upperBound:
			return nil, fmt.Errorf("jsonpointer: MaxLength is %d, above %d", *option.value, upperBound)
		}
	}
	f.max = defaultMax
	if o.MinLength != nil {
		f.min = *o.MinLength
	}
	if o.MaxLength != nil {
		f.max = *o.MaxLength
	}
	switch {
	case f.min > f.max && o.MaxLength != nil:
		return nil, fmt.Errorf("jsonpointer: MinLength is %d, above MaxLength, %d", f.min, f.max)
	case f.min > f.max:
		return nil, fmt.Errorf(
			"jsonpointer: MinLength is %d, above the %d that a text may hold where MaxLength is not set",
			f.min, f.max)
	}
	return f, nil
}

// Form answers the form the format reads and writes.
func (f *Format) Form() Form {
	f.check()
	if f.fragment {
		return FormFragment
	}
	return FormText
}

// MinLength answers the least length of a text in code points, 0 where none was given.
func (f *Format) MinLength() int64 {
	f.check()
	return f.min
}

// MaxLength answers the greatest length of a text in code points: the one given, or the default of
// the form.
func (f *Format) MaxLength() int64 {
	f.check()
	return f.max
}

func (f *Format) check() {
	if !f.made {
		panic("jsonpointer: the zero Format reads and writes nothing; NewFormat makes one")
	}
}

// A ReadRefusal makes the error that a refused read of a [Format] returns, and the read returns it
// as it is. A format is made with one, or with nil for the library's own. A method is called only
// where a read refuses: never by a TryParse or a Valid. Each is handed the very string the read was
// given, the same string, and the range read; a read of a []byte hands the array up to the range's
// end as a new string, made for the call alone, whose every byte is the array's. Then the format
// that refused, and why. An error answered must not be nil: a nil one panics.
type ReadRefusal interface {
	// Syntax is the error for text[from:to], which is no pointer, or no fragment, of the format's
	// form: why, and where, as a byte index into text, counted from its start and not from from.
	Syntax(text string, from, to int, f *Format, reason Reason, index int) error
	// Length is the error for text[from:to], whose length in code points the constraint refuses.
	// It is judged before anything else of the text, which may be no pointer. The count is the
	// length of the range, counted for the call alone; the bound is the format's MinLength or
	// MaxLength, which the constraint names.
	Length(text string, from, to int, f *Format, constraint Constraint, count, bound int64) error
}

// A WriteRefusal makes the error that a refused write of a [Format] returns, and the write returns
// it as it is, with the destination unchanged. A format is made with one, or with nil for the
// library's own. A method is called only where a write refuses: never by a Writable. Each is handed
// text and never the value, then the format that refused, and why. An error answered must not be
// nil: a nil one panics.
type WriteRefusal interface {
	// Syntax is the error for text, which the format's read refuses for the reason at the byte
	// index into text. Of [Format.AppendString] it is the caller's own string. Of [Format.Append]
	// it is the text the write would have appended, made for the call alone: a [jsontext.Pointer]
	// is a string that a conversion makes of any text, and one that is no pointer is refused for
	// what its text is.
	Syntax(text string, f *Format, reason Reason, index int) error
	// Length is the error for a write whose text the constraint refuses, of any write. It is
	// handed no text: the count is the length in code points of the text the write would append,
	// and the bound the format's MinLength or MaxLength, which the constraint names.
	Length(f *Format, constraint Constraint, count, bound int64) error
	// Unwritable is the error for a write of tokens of which one has no text, for the reason: a
	// token that is no UTF-8, which no form spells. The token is its position among those given.
	// It is handed nothing of the value, and is judged before the length.
	Unwritable(f *Format, reason TokenReason, token int) error
}

// judged is why a text is refused, or nothing where it is read. Beside a constraint the index is
// nothing, and beside a reason it is into the text judged.
type judged struct {
	constraint Constraint
	reason     Reason
	index      int
}

func (j judged) ok() bool { return j.constraint == "" && j.reason == "" }

// judge says why a text is refused. The length comes first, in code points: ltr8-unicode-units
// reads no byte of a text that its size settles, and no more of another than the count needs. A
// caller that wants no index makes no error for one.
func judge[T text](f *Format, text T, wantIndex bool) judged {
	f.check()
	switch {
	case shorterThan(text, f.min):
		return judged{constraint: ConstraintMinLength}
	case longerThan(text, f.max):
		return judged{constraint: ConstraintMaxLength}
	}
	var reason Reason
	var index int
	if f.fragment {
		reason, index = scanFragment(text)
	} else {
		reason, index = scanPointer(text, wantIndex)
	}
	return judged{reason: reason, index: index}
}

func (f *Format) bound(c Constraint) int64 {
	if c == ConstraintMinLength {
		return f.min
	}
	return f.max
}

// refuseRead makes the error of a read refused. The library's own is made with nothing copied, and
// the text is counted only for a refusal of its length.
func refuseRead[T text](f *Format, text T, from, to int, j judged) error {
	if f.read == nil {
		if j.constraint != "" {
			return &ConstraintError{Constraint: j.constraint, Count: codePoints(part(text, from, to)),
				Bound: f.bound(j.constraint)}
		}
		return &SyntaxError{Reason: j.reason, Index: from + j.index}
	}
	// A string is handed as it is. Octets are copied to the range's end, and no further, so that
	// every index is one into the caller's array and a short range of a large one copies little.
	whole, ok := any(text).(string)
	if !ok {
		whole = string(any(text).([]byte)[:to])
	}
	var err error
	if j.constraint != "" {
		err = f.read.Length(whole, from, to, f, j.constraint, codePoints(part(text, from, to)), f.bound(j.constraint))
		return answered(err, "ReadRefusal", "Length")
	}
	err = f.read.Syntax(whole, from, to, f, j.reason, from+j.index)
	return answered(err, "ReadRefusal", "Syntax")
}

// part answers text[from:to], and panics where the range is out of the text: from below 0, to
// below from, or to past len(text). A []byte slice expression checks to against the capacity and
// not the length, so the check is made here, for a string and a []byte alike, before any octet is
// read: a read never reaches octets past the length that the caller passed.
func part[T text](text T, from, to int) T {
	if from < 0 || to < from || to > len(text) {
		panic("jsonpointer: the range [" + strconv.Itoa(from) + ":" + strconv.Itoa(to) +
			"] is out of a text of " + strconv.Itoa(len(text)) + " bytes")
	}
	return text[from:to]
}

func answered(err error, refusal, method string) error {
	if err == nil {
		panic("jsonpointer: the " + refusal + "'s " + method + " answered a nil error")
	}
	return err
}

// pointerText answers the text of the pointer that a text read stands for: the text itself, and a
// fragment decoded. A string is answered as it is; a []byte is copied once.
func pointerText[T text](f *Format, text T) string {
	if f.fragment {
		return decodeFragment(text)
	}
	if s, ok := any(text).(string); ok {
		return s
	}
	return string(any(text).([]byte))
}

func parse[T text](f *Format, text T, from, to int) (jsontext.Pointer, error) {
	part := part(text, from, to)
	if j := judge(f, part, true); !j.ok() {
		return "", refuseRead(f, text, from, to, j)
	}
	return jsontext.Pointer(pointerText(f, part)), nil
}

func tryParse[T text](f *Format, text T, from, to int) (jsontext.Pointer, bool) {
	part := part(text, from, to)
	if !judge(f, part, false).ok() {
		return "", false
	}
	return jsontext.Pointer(pointerText(f, part)), true
}

func stringOf[T text](text T) string {
	if s, ok := any(text).(string); ok {
		return s
	}
	return string(any(text).([]byte))
}

func parseString[T text](f *Format, text T, from, to int) (string, error) {
	part := part(text, from, to)
	if j := judge(f, part, true); !j.ok() {
		return "", refuseRead(f, text, from, to, j)
	}
	return stringOf(part), nil
}

func tryParseString[T text](f *Format, text T, from, to int) (string, bool) {
	part := part(text, from, to)
	if !judge(f, part, false).ok() {
		return "", false
	}
	return stringOf(part), true
}

// Parse reads text to the pointer it is, or that it stands for as a fragment. A text whose length
// breaks an option is refused first, before its form is judged; a text that is no pointer of the
// form is refused for the first fault of the lowest layer: a fragment's characters, then the
// encoding, then START and then ESCAPE. The refusal is the format's ReadRefusal's, by default a
// [*ConstraintError] or a [*SyntaxError], and the pointer beside it is the empty one.
//
// The pointer of a text is the text itself, as the string that it is, so one made from part of a
// larger text keeps the larger text in memory; [strings.Clone] frees it. The pointer of a fragment
// is the fragment itself where it holds no "%", and a new string otherwise.
func (f *Format) Parse(text string) (jsontext.Pointer, error) { return parse(f, text, 0, len(text)) }

// ParseRange reads text[from:to] as [Format.Parse] reads a text. An index of a refusal counts from
// the start of text, and not from from. A range out of the text panics: from below 0, to below
// from, or to past len(text).
func (f *Format) ParseRange(text string, from, to int) (jsontext.Pointer, error) {
	return parse(f, text, from, to)
}

// ParseBytes reads text[from:to], a pointer's UTF-8 or a fragment's ASCII, as [Format.Parse] reads
// a text. It judges the octets where they are, and copies them once into the pointer it answers.
// An index counts octets from the start of text. A range out of the array panics, and a to past
// len(text) is out of it, whatever the slice's capacity.
func (f *Format) ParseBytes(text []byte, from, to int) (jsontext.Pointer, error) {
	return parse(f, text, from, to)
}

// TryParse reads text as [Format.Parse] does, and answers false where Parse refuses, with the empty
// pointer. It calls no refusal and makes no error.
func (f *Format) TryParse(text string) (jsontext.Pointer, bool) {
	return tryParse(f, text, 0, len(text))
}

// TryParseRange reads text[from:to] as [Format.ParseRange] does, and answers false where it
// refuses.
func (f *Format) TryParseRange(text string, from, to int) (jsontext.Pointer, bool) {
	return tryParse(f, text, from, to)
}

// TryParseBytes reads text[from:to] as [Format.ParseBytes] does, and answers false where it
// refuses.
func (f *Format) TryParseBytes(text []byte, from, to int) (jsontext.Pointer, bool) {
	return tryParse(f, text, from, to)
}

// ParseString reads text as [Format.Parse] does, judged by every option alike, and answers the text
// as it was given, the same string: a fragment is not decoded.
func (f *Format) ParseString(text string) (string, error) {
	return parseString(f, text, 0, len(text))
}

// ParseStringRange reads text[from:to] as [Format.ParseString] does, and answers that slice of the
// text.
func (f *Format) ParseStringRange(text string, from, to int) (string, error) {
	return parseString(f, text, from, to)
}

// ParseStringBytes reads text[from:to] as [Format.ParseString] does, and answers its octets as a
// new string.
func (f *Format) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseString(f, text, from, to)
}

// TryParseString reads text as [Format.ParseString] does, and answers false where it refuses.
func (f *Format) TryParseString(text string) (string, bool) {
	return tryParseString(f, text, 0, len(text))
}

// TryParseStringRange reads text[from:to] as [Format.ParseStringRange] does, and answers false
// where it refuses.
func (f *Format) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseString(f, text, from, to)
}

// TryParseStringBytes reads text[from:to] as [Format.ParseStringBytes] does, and answers false
// where it refuses.
func (f *Format) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseString(f, text, from, to)
}

// Valid reports whether [Format.Parse] reads text. It makes nothing, allocates nothing, and calls
// no refusal.
func (f *Format) Valid(text string) bool { return judge(f, text, false).ok() }

// ValidRange reports whether [Format.ParseRange] reads text[from:to].
func (f *Format) ValidRange(text string, from, to int) bool {
	return judge(f, part(text, from, to), false).ok()
}

// ValidBytes reports whether [Format.ParseBytes] reads text[from:to].
func (f *Format) ValidBytes(text []byte, from, to int) bool {
	return judge(f, part(text, from, to), false).ok()
}

// fold reads a text that judge has passed, from start, by the function, once a reference token in
// order, each token decoded.
func fold[T text, V any](f *Format, text T, start V, token func(V, string) V) V {
	pointer := pointerText(f, text)
	value := start
	for i := 0; i < len(pointer); {
		end := strings.IndexByte(pointer[i+1:], '/')
		if end < 0 {
			end = len(pointer)
		} else {
			end += i + 1
		}
		value = token(value, unescape(pointer[i+1:end]))
		i = end
	}
	return value
}

func parseValue[T text, V any](f *Format, text T, from, to int, start V, token func(V, string) V) (V, error) {
	if token == nil {
		panic("jsonpointer: the token function is nil")
	}
	part := part(text, from, to)
	if j := judge(f, part, true); !j.ok() {
		var zero V
		return zero, refuseRead(f, text, from, to, j)
	}
	return fold(f, part, start, token), nil
}

func tryParseValue[T text, V any](f *Format, text T, from, to int, start V, token func(V, string) V) (V, bool) {
	if token == nil {
		panic("jsonpointer: the token function is nil")
	}
	part := part(text, from, to)
	if !judge(f, part, false).ok() {
		var zero V
		return zero, false
	}
	return fold(f, part, start, token), true
}

// ParseValue reads text as [Format.Parse] does, and folds its reference tokens into a value of the
// caller's, with no pointer made: from start, the function is handed the value and each token in
// order, decoded, and answers the next value. It is called only once the whole text is judged, and
// never for a text refused. The empty pointer answers start. Beside a refusal the value is V's
// zero. A token is a slice of text where it holds no escape, and a new string where it does or the
// text is a fragment that holds a "%". A nil function is the caller's fault, and panics, in every
// form of the read.
func ParseValue[V any](f *Format, text string, start V, token func(V, string) V) (V, error) {
	return parseValue(f, text, 0, len(text), start, token)
}

// ParseValueRange reads text[from:to] as [ParseValue] reads a text.
func ParseValueRange[V any](f *Format, text string, from, to int, start V, token func(V, string) V) (V, error) {
	return parseValue(f, text, from, to, start, token)
}

// ParseValueBytes reads text[from:to] as [ParseValue] reads a text. The octets are copied once,
// into the string that the tokens are slices of.
func ParseValueBytes[V any](f *Format, text []byte, from, to int, start V, token func(V, string) V) (V, error) {
	return parseValue(f, text, from, to, start, token)
}

// TryParseValue reads text as [ParseValue] does, and answers false where it refuses, never calling
// the function then.
func TryParseValue[V any](f *Format, text string, start V, token func(V, string) V) (V, bool) {
	return tryParseValue(f, text, 0, len(text), start, token)
}

// TryParseValueRange reads text[from:to] as [ParseValueRange] does, and answers false where it
// refuses.
func TryParseValueRange[V any](f *Format, text string, from, to int, start V, token func(V, string) V) (V, bool) {
	return tryParseValue(f, text, from, to, start, token)
}

// TryParseValueBytes reads text[from:to] as [ParseValueBytes] does, and answers false where it
// refuses.
func TryParseValueBytes[V any](f *Format, text []byte, from, to int, start V, token func(V, string) V) (V, bool) {
	return tryParseValue(f, text, from, to, start, token)
}

// encodedOctets counts the octets of a pointer's text that a fragment writes as "%" and two digits.
func encodedOctets(text string) int64 {
	var n int64
	for i := 0; i < len(text); i++ {
		if !admitted[text[i]] {
			n++
		}
	}
	return n
}

// spelledLength is the length in code points of the text that a pointer's text is written as in
// the format's form, and whether it is within the format's lengths. A fragment is ASCII, so its
// length is its octets. The length is -1 where the judgement did not count it.
func (f *Format) spelledLength(text string) (Constraint, int64) {
	if f.fragment {
		// Every octet is spelt as one character at least, so a text of more octets than the
		// maximum is past it unread; the error counts it then.
		if int64(len(text)) > f.max {
			return ConstraintMaxLength, -1
		}
		n := int64(len(text)) + 2*encodedOctets(text)
		switch {
		case n < f.min:
			return ConstraintMinLength, n
		case n > f.max:
			return ConstraintMaxLength, n
		}
		return "", n
	}
	switch {
	case shorterThan(text, f.min):
		return ConstraintMinLength, -1
	case longerThan(text, f.max):
		return ConstraintMaxLength, -1
	}
	return "", -1
}

// judgeWrite says why the write of a pointer's text is refused, or nothing: its length as it is
// written, then its form. The index is into the text written. A caller that wants no index makes
// no error for one, as judge's does.
func (f *Format) judgeWrite(text string, wantIndex bool) judged {
	if c, _ := f.spelledLength(text); c != "" {
		return judged{constraint: c}
	}
	reason, index := scanPointer(text, wantIndex)
	if reason != "" && f.fragment && wantIndex {
		// The octets before the fault that the fragment encodes each take two bytes more.
		index += 2 * int(encodedOctets(text[:index]))
	}
	return judged{reason: reason, index: index}
}

func (f *Format) refuseWrite(text string, j judged) error {
	if j.constraint != "" {
		count := codePoints(text)
		if f.fragment {
			count = int64(len(text)) + 2*encodedOctets(text)
		}
		if f.write == nil {
			return &ConstraintError{Constraint: j.constraint, Count: count, Bound: f.bound(j.constraint)}
		}
		return answered(f.write.Length(f, j.constraint, count, f.bound(j.constraint)), "WriteRefusal", "Length")
	}
	if f.write == nil {
		return &SyntaxError{Reason: j.reason, Index: j.index}
	}
	spelled := text
	if f.fragment {
		spelled = string(appendFragment(nil, text))
	}
	return answered(f.write.Syntax(spelled, f, j.reason, j.index), "WriteRefusal", "Syntax")
}

// Append appends the pointer's text in the format's form to dst, and answers the longer slice: the
// pointer's text as it is, or the fragment of fewest encodings, each octet that RFC 3986 section
// 3.5 admits as itself and every other as "%" and two upper-case hexadecimal digits. The text
// written is held to the format's lengths, as a read is. A [jsontext.Pointer] is a string that a
// conversion makes of any text, so the pointer is judged as the format's read would judge the text
// written, and one that is no pointer is refused through the WriteRefusal's Syntax, at the index of
// the fault in the text it would write. A refused write answers dst unchanged, with nothing written
// past its length either, and the refusal's error.
func (f *Format) Append(dst []byte, p jsontext.Pointer) ([]byte, error) {
	f.check()
	text := string(p)
	if j := f.judgeWrite(text, true); !j.ok() {
		return dst, f.refuseWrite(text, j)
	}
	if f.fragment {
		return appendFragment(dst, text), nil
	}
	return append(dst, text...), nil
}

// Writable reports whether [Format.Append] writes the pointer. It makes nothing and calls no
// refusal.
func (f *Format) Writable(p jsontext.Pointer) bool {
	f.check()
	return f.judgeWrite(string(p), false).ok()
}

// tokensLength is the length in code points of the text that the tokens are written as in the
// format's form, or the position of the first token that is no UTF-8.
func (f *Format) tokensLength(tokens []string) (length int64, unwritable int) {
	for i, token := range tokens {
		if !utf8.ValidString(token) {
			return 0, i
		}
		length++ // The "/".
		if f.fragment {
			for j := 0; j < len(token); j++ {
				switch c := token[j]; {
				case c == '~' || c == '/':
					length += 2
				case admitted[c]:
					length++
				default:
					length += 3
				}
			}
			continue
		}
		length += int64(utf8.RuneCountInString(token)) +
			int64(strings.Count(token, "~")+strings.Count(token, "/"))
	}
	return length, -1
}

// AppendTokens appends the pointer of the reference tokens, decoded, in the format's form, as
// [Format.Append] writes a pointer: a "/" before each, "~" written as "~0" and "/" as "~1". A token
// that is no UTF-8 is refused first, through the WriteRefusal's Unwritable, since no form spells
// it; then a text past the format's lengths. A refused write answers dst unchanged.
func (f *Format) AppendTokens(dst []byte, tokens []string) ([]byte, error) {
	f.check()
	length, unwritable := f.tokensLength(tokens)
	if unwritable >= 0 {
		if f.write == nil {
			return dst, &TokenError{Reason: TokenReasonEncoding, Token: unwritable}
		}
		return dst, answered(f.write.Unwritable(f, TokenReasonEncoding, unwritable), "WriteRefusal", "Unwritable")
	}
	if c := f.lengthBroken(length); c != "" {
		if f.write == nil {
			return dst, &ConstraintError{Constraint: c, Count: length, Bound: f.bound(c)}
		}
		return dst, answered(f.write.Length(f, c, length, f.bound(c)), "WriteRefusal", "Length")
	}
	for _, token := range tokens {
		if f.fragment {
			dst = appendFragment(dst, "/")
			dst = appendFragmentToken(dst, token)
			continue
		}
		dst = append(dst, '/')
		dst = appendToken(dst, token)
	}
	return dst, nil
}

func (f *Format) lengthBroken(length int64) Constraint {
	switch {
	case length < f.min:
		return ConstraintMinLength
	case length > f.max:
		return ConstraintMaxLength
	}
	return ""
}

// WritableTokens reports whether [Format.AppendTokens] writes the tokens. It makes nothing and
// calls no refusal.
func (f *Format) WritableTokens(tokens []string) bool {
	f.check()
	length, unwritable := f.tokensLength(tokens)
	return unwritable < 0 && f.lengthBroken(length) == ""
}

// AppendString appends text as it is to dst, where [Format.ParseString] reads it, and refuses it
// where that read does, through the WriteRefusal: its Length, handed no text, or its Syntax, handed
// the caller's own string. A refused write answers dst unchanged.
func (f *Format) AppendString(dst []byte, text string) ([]byte, error) {
	j := judge(f, text, true)
	if j.ok() {
		return append(dst, text...), nil
	}
	if f.write == nil {
		if j.constraint != "" {
			return dst, &ConstraintError{Constraint: j.constraint, Count: codePoints(text),
				Bound: f.bound(j.constraint)}
		}
		return dst, &SyntaxError{Reason: j.reason, Index: j.index}
	}
	if j.constraint != "" {
		return dst, answered(f.write.Length(f, j.constraint, codePoints(text), f.bound(j.constraint)),
			"WriteRefusal", "Length")
	}
	return dst, answered(f.write.Syntax(text, f, j.reason, j.index), "WriteRefusal", "Syntax")
}

// WritableString reports whether [Format.AppendString] writes text, which is where
// [Format.Valid] reads it.
func (f *Format) WritableString(text string) bool { return f.Valid(text) }
