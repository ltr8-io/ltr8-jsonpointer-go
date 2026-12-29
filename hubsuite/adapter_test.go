package hubsuite_test

// The adapter of ltr8-jsonpointer: the one file of the reader that names the library, stating it
// as the shared files ask it (adapter.md of the reader's notes lists what an adapter states).

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"ltr8.io/jsonpointer"
)

// The commit of the hub the figures are of, which scripts/fetch-references.sh fetches.
const jpHubPin = "2c12baeca144dd31e583e82f239435b4dcd0ef36"

func jpIsInt(v any) bool  { _, ok := v.(int64); return ok }
func jpIsBool(v any) bool { _, ok := v.(bool); return ok }

// jpIsTokens is the value of a pointer: a list of tokens, each a text, or a Lone where it holds a
// lone surrogate.
func jpIsTokens(v any) bool {
	list, ok := v.([]any)
	if !ok {
		return false
	}
	for _, t := range list {
		switch t.(type) {
		case string, Lone:
		default:
			return false
		}
	}
	return true
}

// jpIsIndex is an answer of array-index: whether the token is an index, its value where it has
// one, and whether it is the element after the last.
func jpIsIndex(v any) bool {
	m, ok := v.(map[string]any)
	if !ok || !jpIsBool(m["array_index"]) || !jpIsBool(m["after_last"]) {
		return false
	}
	n, has := m["value"]
	return len(m) == 2 || (len(m) == 3 && has && jpIsInt(n))
}

var jpLengths = map[string]Shape{"min_length": jpIsInt, "max_length": jpIsInt}

func jpReasons(names ...string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

func jpListing(reasons map[string]bool) Listing {
	return Listing{Options: jpLengths, Reasons: reasons, Constraints: []string{"max_length", "min_length"},
		Value: jpIsTokens, Defaults: []string{"max_length"}, Writes: true, WritesValue: true,
		TextConstraints: []string{"min_length", "max_length"}, WriterReasons: []string{"LONE_SURROGATE"}}
}

var jpListings = map[string]Listing{
	"pointer":     jpListing(jpReasons("ENCODING", "START", "ESCAPE")),
	"fragment":    jpListing(jpReasons("CHARACTER", "PERCENT", "ENCODING", "START", "ESCAPE")),
	"array-index": {Options: map[string]Shape{}, Reasons: map[string]bool{}, Value: jpIsIndex},
}

// ── the values ──────────────────────────────────────────────────────────────────────────────

// jpTokens is a case's tokens as texts; false where one holds a lone surrogate, which a Go string
// cannot hold.
func jpTokens(fields any) ([]string, bool) {
	list, _ := fields.([]any)
	out := make([]string, 0, len(list))
	for _, t := range list {
		s, ok := t.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func jpAsList(tokens []string) []any {
	out := make([]any, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, t)
	}
	return out
}

// jpValue is the pointer of a case's tokens, made by the library.
func jpValue(fields any) (any, error) {
	tokens, ok := jpTokens(fields)
	if !ok {
		return nil, errors.New("a token holds a lone surrogate, which a Go string cannot hold")
	}
	p, err := jsonpointer.FromTokens(tokens...)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// jpFields is a pointer's tokens, by the host's own reading of a jsontext.Pointer.
func jpFields(v any) (any, error) {
	p, ok := v.(jsontext.Pointer)
	if !ok {
		return nil, fmt.Errorf("a %T, and not a jsontext.Pointer", v)
	}
	return jpAsList(slices.Collect(p.Tokens())), nil
}

// ── the reads ───────────────────────────────────────────────────────────────────────────────

func jpThroughString(v any, _ *Calls) (any, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	return nil, fmt.Errorf("ParseString answered a %T", v)
}

func jpAsGiven(_ any, text string) any { return text }

// jpFold is the fold a value read is handed: from 0, each token recorded and the count answered,
// so that the answer holds that the fold was threaded through every call.
func jpFold(calls *Calls) []any {
	return []any{any(0), func(n any, token string) any {
		calls.Of = append(calls.Of, []any{token})
		return n.(int) + 1
	}}
}

func jpThroughFold(v any, calls *Calls) (any, error) {
	if n, ok := v.(int); !ok || n != len(calls.Of) {
		return nil, fmt.Errorf("the fold answered %v after %d tokens", v, len(calls.Of))
	}
	out := make([]any, 0, len(calls.Of))
	for _, c := range calls.Of {
		out = append(out, c[0])
	}
	return out, nil
}

var jpValueReads = [2][3]any{
	{jsonpointer.ParseValue[any], jsonpointer.ParseValueRange[any], jsonpointer.ParseValueBytes[any]},
	{jsonpointer.TryParseValue[any], jsonpointer.TryParseValueRange[any], jsonpointer.TryParseValueBytes[any]},
}

var jpReads = []Read{
	{Name: "Parse", Kind: Raising},
	{Name: "TryParse", Kind: Quiet},
	{Name: "Valid", Kind: Whether},
	{Name: "ParseString", Kind: Raising, Answer: jpThroughString, Expected: jpAsGiven},
	{Name: "TryParseString", Kind: Quiet, Answer: jpThroughString, Expected: jpAsGiven},
	{Name: "ParseValue", Func: jpValueReads[0], Kind: Raising, Extra: jpFold, Answer: jpThroughFold},
	{Name: "TryParseValue", Func: jpValueReads[1], Kind: Quiet, Extra: jpFold, Answer: jpThroughFold},
}

func jpBool(v any, _ *Calls) (any, error) {
	if b, ok := v.(bool); ok {
		return b, nil
	}
	return nil, fmt.Errorf("a %T, and not a bool", v)
}

func jpMember(name string) func(any, string) any {
	return func(accepted any, _ string) any { return accepted.(map[string]any)[name] }
}

var jpIndexReads = []Read{
	{Name: "IsArrayIndex", Func: [3]any{jsonpointer.IsArrayIndex}, Kind: Plain, Answer: jpBool, Expected: jpMember("array_index")},
	{Name: "IsAfterLast", Func: [3]any{jsonpointer.IsAfterLast}, Kind: Plain, Answer: jpBool, Expected: jpMember("after_last")},
}

// jpArrayIndex asks ArrayIndex of a token: the value, and whether it has one, as accepted states.
func jpArrayIndex(c *Case, ask *Asker) []string {
	m, _ := c.Accepted.(map[string]any)
	got, err := ask.Call(jsonpointer.ArrayIndex, string(c.Input))
	if err != nil {
		return []string{"ArrayIndex " + err.Error()}
	}
	want, has := m["value"].(int64)
	n, _ := got[0].(int64)
	ok, _ := got[1].(bool)
	if ok != has || n != want {
		return []string{fmt.Sprintf("ArrayIndex answered %d, %v, and not %d, %v", n, ok, want, has)}
	}
	return nil
}

// ── the writes ──────────────────────────────────────────────────────────────────────────────

func jpHeld(_, v any) ([]any, bool) { return []any{v}, v != nil }

func jpByTokens(fields, _ any) ([]any, bool) {
	tokens, ok := jpTokens(fields)
	return []any{tokens}, ok
}

func jpWrites() []Write {
	return []Write{{"Append", jpHeld, "Writable", nil}, {"AppendTokens", jpByTokens, "WritableTokens", nil}}
}

// jpAdmitted is whether a fragment writes an octet as itself: RFC 3986 section 3.5.
func jpAdmitted(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9' ||
		strings.IndexByte("-._~!$&'()*+,;=:@/?", b) >= 0
}

// jpSpelling is the text a write of tokens writes, spelled here from the README alone: a "/"
// before each token, "~" as "~0" and "/" as "~1"; and of a fragment, each octet the production
// does not admit as "%" and two upper-case hexadecimal digits.
func jpSpelling(fragment bool) func(c *Case, fields any) (string, bool) {
	return func(_ *Case, fields any) (string, bool) {
		tokens, ok := jpTokens(fields)
		if !ok {
			return "", false
		}
		var b strings.Builder
		for _, t := range tokens {
			b.WriteString("/" + strings.ReplaceAll(strings.ReplaceAll(t, "~", "~0"), "/", "~1"))
		}
		if !fragment {
			return b.String(), true
		}
		var f strings.Builder
		for _, o := range []byte(b.String()) {
			if jpAdmitted(o) {
				f.WriteByte(o)
			} else {
				fmt.Fprintf(&f, "%%%02X", o)
			}
		}
		return f.String(), true
	}
}

// jpMore asks the questions every accepted case of a pointer and a fragment asks (the README's
// The questions every accepted case asks), but the write of written, which the reader asks: the
// pointer of the accepted tokens answers them, its parent's child with the last token is it, the
// pointer of no tokens is the empty text, and of a fragment, the pointer read is that pointer.
func jpMore(fragment bool) func(c *Case, ask *Asker) []string {
	return func(c *Case, ask *Asker) []string {
		tokens, ok := jpTokens(c.Accepted)
		if !c.HasAccepted || !ok {
			return nil
		}
		var out []string
		fromTokens := func(ts []string) (jsontext.Pointer, bool) {
			p, err := jsonpointer.FromTokens(ts...)
			if err != nil {
				out = append(out, fmt.Sprintf("FromTokens of %q refused: %v", ts, err))
				return "", false
			}
			return p, true
		}
		// The pointer of the case's tokens is asked through the Asker, once a case; the parent's
		// and the empty pointer's are the adapter's own calls.
		args := make([]any, len(tokens))
		for i, t := range tokens {
			args[i] = t
		}
		got, err := ask.Call(jsonpointer.FromTokens, args...)
		if err != nil {
			return []string{"FromTokens " + err.Error()}
		}
		if err, _ := got[1].(error); err != nil {
			return []string{fmt.Sprintf("FromTokens of %q refused: %v", tokens, err)}
		}
		p, _ := got[0].(jsontext.Pointer)
		if got := slices.Collect(p.Tokens()); !slices.Equal(got, tokens) {
			out = append(out, fmt.Sprintf("the pointer of the tokens answers %q", got))
		}
		if fragment {
			read, err := jsonpointer.StandardFragment.Parse(string(c.Input))
			if err == nil && read != p {
				out = append(out, fmt.Sprintf("the pointer read is %q, and that of its tokens %q", read, p))
			}
		}
		if n := len(tokens); n > 0 {
			parent, ok := fromTokens(tokens[:n-1])
			if !ok {
				return out
			}
			if want := string(p)[:strings.LastIndexByte(string(p), '/')]; string(parent) != want {
				out = append(out, fmt.Sprintf("the parent's text is %q, and not %q", parent, want))
			}
			got, err := ask.Call(jsonpointer.Child, parent, tokens[n-1])
			if err != nil {
				return append(out, "Child "+err.Error())
			}
			if e, _ := got[1].(error); e != nil || got[0].(jsontext.Pointer) != p {
				out = append(out, fmt.Sprintf("the parent's child is %q, %v", got[0], e))
			}
		}
		if empty, ok := fromTokens(nil); ok && empty != "" {
			out = append(out, fmt.Sprintf("the pointer of no tokens is %q", empty))
		}
		return out
	}
}

func jpMoreAsked(c *Case) []string {
	tokens, ok := jpTokens(c.Accepted)
	if !c.HasAccepted || !ok {
		return nil
	}
	if len(tokens) == 0 {
		return []string{"FromTokens"}
	}
	return []string{"FromTokens", "Child"}
}

// ── the formats ─────────────────────────────────────────────────────────────────────────────

func jpOptions(fragment bool) func(map[string]any, *Callers) (any, error) {
	return func(options map[string]any, callers *Callers) (any, error) {
		o := jsonpointer.Options{}
		if fragment {
			o.Form = jsonpointer.FormFragment
		}
		if n, ok := options["min_length"].(int64); ok {
			o.MinLength = &n
		}
		if n, ok := options["max_length"].(int64); ok {
			o.MaxLength = &n
		}
		if callers != nil {
			if r, ok := callers.Read.(jsonpointer.ReadRefusal); ok {
				o.ReadRefusal = r
			}
			if w, ok := callers.Write.(jsonpointer.WriteRefusal); ok {
				o.WriteRefusal = w
			}
		}
		return o, nil
	}
}

func jpHanded(method string, h map[string]any) PortRefusal {
	p := PortRefusal{Index: -1, Count: -1}
	switch method {
	case "Syntax":
		index, _ := h["index"].(int)
		p.Kind, p.Name, p.Index = KindSyntax, fmt.Sprint(h["reason"]), index
	case "Length":
		count, _ := h["count"].(int64)
		p.Kind, p.Name, p.Count, p.Bound = KindConstraint, fmt.Sprint(h["constraint"]), count, h["bound"]
	case "Unwritable":
		p.Kind, p.Name = KindUnwritable, fmt.Sprint(h["reason"])
	default:
		p.Kind, p.Name = "no refusal of the library", method
	}
	return p
}

func jpRefusal(err error) (PortRefusal, bool) {
	switch e := err.(type) {
	case *jsonpointer.SyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *jsonpointer.ConstraintError:
		p := PortRefusal{Kind: KindConstraint, Name: string(e.Constraint), Index: -1, Count: e.Count}
		if e.Bound != -1 {
			p.Bound = e.Bound
		}
		return p, true
	case *jsonpointer.TokenError:
		return PortRefusal{Kind: KindUnwritable, Name: string(e.Reason), Index: -1, Count: -1}, true
	}
	return PortRefusal{}, false
}

var jpRefusalTypes = map[Kind]reflect.Type{
	KindSyntax:     reflect.TypeFor[*jsonpointer.SyntaxError](),
	KindConstraint: reflect.TypeFor[*jsonpointer.ConstraintError](),
	KindUnwritable: reflect.TypeFor[*jsonpointer.TokenError](),
}

type jpCallerRead struct{ c *Caller }

func (r jpCallerRead) Syntax(text string, from, to int, f *jsonpointer.Format, reason jsonpointer.Reason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r jpCallerRead) Length(text string, from, to int, f *jsonpointer.Format, constraint jsonpointer.Constraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

type jpCallerWrite struct{ c *Caller }

func (r jpCallerWrite) Syntax(text string, f *jsonpointer.Format, reason jsonpointer.Reason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r jpCallerWrite) Length(f *jsonpointer.Format, constraint jsonpointer.Constraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r jpCallerWrite) Unwritable(f *jsonpointer.Format, reason jsonpointer.TokenReason, token int) error {
	return r.c.Call("Unwritable", f, reason, token)
}

// jpWords is each run of ASCII letters and digits of a case's input, outside a fragment's
// percent-encodings: the names a pointer's tokens hold, a caller's keys, of which a refusal holds
// nothing whatever their length.
func jpWords(c *Case) []string {
	return jpWord.FindAllString(jpPercent.ReplaceAllString(string(c.Input), "%"), -1)
}

var (
	jpWord    = regexp.MustCompile(`[A-Za-z0-9]+`)
	jpPercent = regexp.MustCompile(`%[0-9A-Fa-f]{0,2}`)
)

func jpFormat(fragment bool) *FormatAdapter {
	name, standard, ceiling := "Standard", jsonpointer.Standard, int64(1024)
	if fragment {
		name, standard, ceiling = "StandardFragment", jsonpointer.StandardFragment, 8192
	}
	return &FormatAdapter{
		Listing:        jpListings[map[bool]string{false: "pointer", true: "fragment"}[fragment]],
		Factory:        jsonpointer.NewFormat,
		Options:        jpOptions(fragment),
		StandardName:   name,
		Standard:       standard,
		Reads:          jpReads,
		Writes:         jpWrites(),
		WriteText:      &WriteText{"AppendString", "WritableString"},
		Refusals:       [2]reflect.Type{reflect.TypeFor[jsonpointer.ReadRefusal](), reflect.TypeFor[jsonpointer.WriteRefusal]()},
		Callers:        func(r, w *Caller) (any, any) { return jpCallerRead{r}, jpCallerWrite{w} },
		Handed:         jpHanded,
		RefusalTypes:   jpRefusalTypes,
		OptionsRefusal: reflect.TypeOf(errors.New("")),
		Value:          jpValue,
		Fields:         jpFields,
		Around:         [2]string{"\U0001F40D\xff", "\xfe\U0001F980"},
		AroundOctets:   [2][]byte{[]byte("\xc2\xa7\xff"), []byte("\xfe\xe2\x80\xa0")},
		Continues:      [2]string{"a", "b"},
		Spelling:       jpSpelling(fragment),
		OptionDefault: func(option string) (int64, bool) {
			return ceiling, option == "max_length"
		},
		HiddenParts:  jpWords,
		More:         jpMore(fragment),
		MoreRequired: jpMoreAsked,
		Unasked: map[string]string{
			"Form":      "an accessor of an option, which the format the case's options make holds",
			"MinLength": "the same",
			"MaxLength": "the same",
		},
	}
}

func jpIndexFormat() *FormatAdapter {
	return &FormatAdapter{
		Listing:      jpListings["array-index"],
		Reads:        jpIndexReads,
		RefusalTypes: jpRefusalTypes,
		Value:        func(any) (any, error) { return nil, errors.New("array-index holds no value") },
		Fields:       func(v any) (any, error) { return nil, fmt.Errorf("array-index answers no %T", v) },
		Around:       [2]string{"\U0001F40D\xff", "\xfe\U0001F980"},
		AroundOctets: [2][]byte{[]byte("\xc2\xa7\xff"), []byte("\xfe\xe2\x80\xa0")},
		Continues:    [2]string{"0", "1"},
		More:         jpArrayIndex,
		MoreRequired: func(*Case) []string { return []string{"ArrayIndex"} },
	}
}

func portAdapter() *Adapter {
	return &Adapter{
		Hub: "ltr8-jsonpointer", Pin: jpHubPin, Root: "..", Fetched: ".references/hubs/ltr8-jsonpointer",
		Script: "../scripts/fetch-references.sh", Source: "..",
		Formats: map[string]*FormatAdapter{"pointer": jpFormat(false), "fragment": jpFormat(true),
			"array-index": jpIndexFormat()},
		Counts: jpCounts,
		SetAside: map[string]string{
			// The README's The formats: the value's own text, held to no length, which a reader
			// asks of no value case; as a write of a fragment format it would write what the
			// default max_length refuses.
			"Fragment": "the pointer's own fragment, of no format and no option; TestTheFragmentWritten",
		},
		Refusal: jpRefusal,
		Sections: map[string]Section{
			"The questions every accepted case asks": {Asks: map[string]int{"Child": 1077}},
			"The layers, and the refusal given":      {Why: "the order of the layers, asked through each case refused"},
			"The choices":                            {Why: "the choices within families, asked through their cases"},
			"Disputed cases":                         {Why: "no case is disputed, and the reader reads none"},
			"The tools":                              {Why: "the hub's tools, of which the shared tests run the plants"},
		},
		Declared: map[string]string{
			capLone: "a Go string is of bytes, and holds no lone surrogate; the port reads octets, and a " +
				"token that is no UTF-8 is its own refusal (TestTokensThatAreNoUTF8)",
			"LONE_SURROGATE": "a token of a Go string holds no lone surrogate, so the port has no value " +
				"to refuse for it, as the README's The writer's reasons says",
		},
	}
}

// The figures at the pin: the cases judged, those each declaration skips, and each entry point's
// questions over them.
var jpCounts = Counts{
	Run:     3895,
	Skipped: map[string]int{capLone: 136, "LONE_SURROGATE": 30},
	Asked: map[string]int{
		"Append(into a full slice)":                          6265,
		"Append(into room)":                                  6265,
		"AppendString(into a full slice)":                    10260,
		"AppendString(into room)":                            10260,
		"AppendTokens(into a full slice)":                    6265,
		"AppendTokens(into room)":                            6265,
		"ArrayIndex":                                         299,
		"by NewFormat":                                       213018,
		"by NewFormat with the reader's read refusal alone":  17340,
		"by NewFormat with the reader's refusals":            213018,
		"by NewFormat with the reader's write refusal alone": 195678,
		"by Standard":                                        101034,
		"by StandardFragment":                                104694,
		"by the package":                                     598,
		"Child":                                              1077,
		"FromTokens":                                         1120,
		"IsAfterLast(a string)":                              299,
		"IsArrayIndex(a string)":                             299,
		"NewFormat":                                          14,
		"NewFormat with the reader's read refusal alone":     14,
		"NewFormat with the reader's refusals":               14,
		"NewFormat with the reader's write refusal alone":    14,
		"Parse(a string)":                                    12324,
		"ParseBytes(among octets of no UTF-8)":               12324,
		"ParseBytes(among what it reads)":                    12324,
		"ParseBytes(cut at its end)":                         12324,
		"ParseBytes(whole)":                                  12324,
		"ParseBytes(with room past it)":                      12324,
		"ParseRange(among characters past U+FFFF)":           12324,
		"ParseRange(among no UTF-8)":                         12324,
		"ParseRange(among what it reads)":                    12324,
		"ParseString(a string)":                              12324,
		"ParseStringBytes(among octets of no UTF-8)":         12324,
		"ParseStringBytes(among what it reads)":              12324,
		"ParseStringBytes(cut at its end)":                   12324,
		"ParseStringBytes(whole)":                            12324,
		"ParseStringBytes(with room past it)":                12324,
		"ParseStringRange(among characters past U+FFFF)":     12324,
		"ParseStringRange(among no UTF-8)":                   12324,
		"ParseStringRange(among what it reads)":              12324,
		"ParseValue(a string)":                               12324,
		"ParseValueBytes(among octets of no UTF-8)":          12324,
		"ParseValueBytes(among what it reads)":               12324,
		"ParseValueBytes(cut at its end)":                    12324,
		"ParseValueBytes(whole)":                             12324,
		"ParseValueBytes(with room past it)":                 12324,
		"ParseValueRange(among characters past U+FFFF)":      12324,
		"ParseValueRange(among no UTF-8)":                    12324,
		"ParseValueRange(among what it reads)":               12324,
		"read back":                                          1120,
		"TryParse(a string)":                                 12324,
		"TryParseBytes(among octets of no UTF-8)":            12324,
		"TryParseBytes(among what it reads)":                 12324,
		"TryParseBytes(cut at its end)":                      12324,
		"TryParseBytes(whole)":                               12324,
		"TryParseBytes(with room past it)":                   12324,
		"TryParseRange(among characters past U+FFFF)":        12324,
		"TryParseRange(among no UTF-8)":                      12324,
		"TryParseRange(among what it reads)":                 12324,
		"TryParseString(a string)":                           12324,
		"TryParseStringBytes(among octets of no UTF-8)":      12324,
		"TryParseStringBytes(among what it reads)":           12324,
		"TryParseStringBytes(cut at its end)":                12324,
		"TryParseStringBytes(whole)":                         12324,
		"TryParseStringBytes(with room past it)":             12324,
		"TryParseStringRange(among characters past U+FFFF)":  12324,
		"TryParseStringRange(among no UTF-8)":                12324,
		"TryParseStringRange(among what it reads)":           12324,
		"TryParseValue(a string)":                            12324,
		"TryParseValueBytes(among octets of no UTF-8)":       12324,
		"TryParseValueBytes(among what it reads)":            12324,
		"TryParseValueBytes(cut at its end)":                 12324,
		"TryParseValueBytes(whole)":                          12324,
		"TryParseValueBytes(with room past it)":              12324,
		"TryParseValueRange(among characters past U+FFFF)":   12324,
		"TryParseValueRange(among no UTF-8)":                 12324,
		"TryParseValueRange(among what it reads)":            12324,
		"Valid(a string)":                                    12324,
		"ValidBytes(among octets of no UTF-8)":               12324,
		"ValidBytes(among what it reads)":                    12324,
		"ValidBytes(cut at its end)":                         12324,
		"ValidBytes(whole)":                                  12324,
		"ValidBytes(with room past it)":                      12324,
		"ValidRange(among characters past U+FFFF)":           12324,
		"ValidRange(among no UTF-8)":                         12324,
		"ValidRange(among what it reads)":                    12324,
		"Writable":                                           6265,
		"WritableString":                                     10260,
		"WritableTokens":                                     6265,
	},
}
