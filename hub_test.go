package jsonpointer_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

func formatOf(reasons ...string) suiteFormat {
	return suiteFormat{
		options:     []string{"min_length", "max_length"},
		reasons:     reasons,
		constraints: []string{"min_length", "max_length"},
		defaults:    []string{"max_length"},
		indexed:     true,
		writes:      true,
	}
}

var formats = map[string]suiteFormat{
	"pointer":     formatOf("ENCODING", "START", "ESCAPE"),
	"fragment":    formatOf("CHARACTER", "PERCENT", "ENCODING", "START", "ESCAPE"),
	"array-index": {},
}

// The cases of the suite at the commit that scripts/fetch-references.sh pins, by family and by
// format, as the hub's README counts them. A moved pin changes them, and shows here what it brings.
var wantCases = map[string]int{
	"array-index": 167, "beyond-ascii": 508, "choice-array-index-bound": 16, "choice-fragment-input": 16,
	"choice-length-limit": 185, "choice-lone-surrogates": 60, "escapes": 156, "first-fault": 176,
	"fragment-escapes": 156, "fragment-grammar": 282, "fragment-spellings": 192, "grammar": 424,
	"host-patterns": 48, "module-tables": 141, "octets": 421, "percent-utf8": 283, "rfc-examples": 50,
	"sampled": 300, "writes": 322,
}

var wantFormats = map[string]int{"pointer": 1827, "fragment": 1774, "array-index": 302}

const (
	wantCasesTotal = 3903
	// wantLoneSurrogates is the cases of the capability this port declares that it lacks: a Go
	// string is bytes, and a lone surrogate has none. The port also declares that it lacks
	// ENCODING, the reason of a token to write that holds one. Those 16 cases hold a lone
	// surrogate too, so the 122 are the cases skipped, and the 16 are among them.
	wantLoneSurrogates = 122
	wantEncoding       = 16
	// wantOctets is the cases of the capability this port has: a case that holds octets, which the
	// one read of a string serves, since a Go string holds any octets. They are run, and their
	// number is asserted.
	wantOctets = 522
	// wantNegative is the cases that state an option below 0, which this port's int holds, and
	// refuses: the contract's four, run and not skipped.
	wantNegative = 4
)

// The port's declarations of what it lacks, which docs/differences.md of the hub states.
var declared = []string{"lone_surrogates", "ENCODING"}

// The cases whose options an int of this platform cannot hold: none, since no number of the suite
// is beyond 8,193 and an int of 32 bits holds it. A type that could not hold one would refuse it,
// as the contract says, and the case would be run and not skipped.
const wantUnholdable = 0

type result struct {
	files, cases, run, passed, unholdable, negative, octets int
	skipped                                                 int
	marked                                                  map[string]int // Cases a capability marks.
	perFamily, perFormat                                    map[string]int
	failures                                                []string
	faults                                                  []string
}

// marks says which capabilities of the suite a case marks, by its content as the contract says.
func marks(c suiteCase) (names []string) {
	if c.ofOctets {
		names = append(names, "octets")
	}
	if c.loneSurrogate {
		names = append(names, "lone_surrogates")
	}
	if c.value != nil && c.reason == "ENCODING" {
		names = append(names, "ENCODING")
	}
	return names
}

// judgeHub asks the library every case of the suite of the hub checked out at hub.
func judgeHub(hub string) (*result, error) {
	cases, err := readSuite(hub, formats)
	res := &result{cases: len(cases), perFamily: map[string]int{}, perFormat: map[string]int{},
		marked: map[string]int{}}
	if err != nil {
		res.faults = strings.Split(err.Error(), "\n")
	}
	entries, dirErr := os.ReadDir(filepath.Join(hub, "conformance", "cases"))
	if dirErr != nil {
		return nil, dirErr
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			res.files++
		}
	}
	for _, c := range cases {
		family, _, _ := strings.Cut(c.id, ".")
		res.perFamily[family]++
		res.perFormat[c.format]++
		skip := false
		for _, name := range marks(c) {
			res.marked[name]++
			skip = skip || slices.Contains(declared, name)
		}
		if c.ofOctets {
			res.octets++
		}
		if skip {
			res.skipped++
			continue
		}
		res.run++
		unholdable, negative, err := ask(c)
		if unholdable {
			res.unholdable++
		}
		if negative {
			res.negative++
		}
		if err != nil {
			res.failures = append(res.failures, fmt.Sprintf("%s: %v", c.id, err))
			continue
		}
		res.passed++
	}
	return res, nil
}

func TestHub(t *testing.T) {
	hub := hubDirectory(t, "ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER")
	res, err := judgeHub(hub)
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range res.faults {
		t.Errorf("the suite is at fault: %s", fault)
	}
	for _, failure := range res.failures {
		t.Error(failure)
	}
	for _, problem := range countsFault(res) {
		t.Error(problem)
	}
	readme, err := os.ReadFile(filepath.Join(hub, "conformance", "cases", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	checkAgainstReadme(t, string(readme))
	t.Logf("%d files, %d cases: %d ran, %d passed, %d skipped for lone_surrogates (%d of them ENCODING)",
		res.files, res.cases, res.run, res.passed, res.skipped, res.marked["ENCODING"])
}

// countsFault says where the suite is not the one these counts are of: a moved pin, or a suite of
// which a file is gone.
func countsFault(res *result) (problems []string) {
	if !maps.Equal(res.perFamily, wantCases) {
		problems = append(problems, fmt.Sprintf("the cases by family:\n got %v\nwant %v", res.perFamily, wantCases))
	}
	if !maps.Equal(res.perFormat, wantFormats) {
		problems = append(problems, fmt.Sprintf("the cases by format:\n got %v\nwant %v", res.perFormat, wantFormats))
	}
	if want := map[string]int{"octets": wantOctets, "lone_surrogates": wantLoneSurrogates, "ENCODING": wantEncoding}; !maps.Equal(res.marked, want) {
		problems = append(problems, fmt.Sprintf("the cases a capability marks:\n got %v\nwant %v", res.marked, want))
	}
	// A declaration that marks no case fails the reader.
	for _, name := range declared {
		if res.marked[name] == 0 {
			problems = append(problems, "the declaration of "+name+" marks no case")
		}
	}
	if res.files != len(wantCases) {
		problems = append(problems, fmt.Sprintf("%d files, want %d", res.files, len(wantCases)))
	}
	if res.cases != wantCasesTotal {
		problems = append(problems, fmt.Sprintf("%d cases, want %d", res.cases, wantCasesTotal))
	}
	if res.skipped != wantLoneSurrogates {
		problems = append(problems, fmt.Sprintf("%d cases skipped, want %d", res.skipped, wantLoneSurrogates))
	}
	if res.run != wantCasesTotal-wantLoneSurrogates {
		problems = append(problems, fmt.Sprintf("%d cases ran, want %d", res.run, wantCasesTotal-wantLoneSurrogates))
	}
	if res.run != res.passed+len(res.failures) {
		problems = append(problems, fmt.Sprintf("%d ran, %d passed and %d failed", res.run, res.passed, len(res.failures)))
	}
	if res.unholdable != wantUnholdable {
		problems = append(problems, fmt.Sprintf("%d cases of an option no int holds, want %d", res.unholdable, wantUnholdable))
	}
	if res.octets != wantOctets {
		problems = append(problems, fmt.Sprintf("%d cases of octets, want %d", res.octets, wantOctets))
	}
	if res.negative != wantNegative {
		problems = append(problems, fmt.Sprintf("%d cases of an option below 0 ran, want %d", res.negative, wantNegative))
	}
	return problems
}

// The README of the hub counts what these constants count, so a moved pin that changes one and not
// the other is found.
func checkAgainstReadme(t *testing.T, readme string) {
	t.Helper()
	assertNoLimits(t, readme)
	families := map[string]int{}
	for _, m := range regexp.MustCompile("(?m)^\\| \\[`([^`]+)`\\]\\([^)]+\\) \\| ([0-9,]+) \\|").
		FindAllStringSubmatch(readme, -1) {
		families[m[1]], _ = strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
	}
	if !maps.Equal(families, wantCases) {
		t.Errorf("the README's families:\n got %v\nwant %v", families, wantCases)
	}
	if m := regexp.MustCompile(`(?m)^\| Total \| ([0-9,]+) \|`).FindStringSubmatch(readme); m == nil ||
		strings.ReplaceAll(m[1], ",", "") != strconv.Itoa(wantCasesTotal) {
		t.Errorf("the README's total is %v, want %d", m, wantCasesTotal)
	}
	capabilities := map[string]int{}
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| ([0-9]+) \\|").FindAllStringSubmatch(readme, -1) {
		capabilities[m[1]], _ = strconv.Atoi(m[2])
	}
	want := map[string]int{"octets": wantOctets, "lone_surrogates": wantLoneSurrogates, "ENCODING": wantEncoding}
	if !maps.Equal(capabilities, want) {
		t.Errorf("the README's capabilities:\n got %v\nwant %v", capabilities, want)
	}
}

// The suite is the commit that the script pins, unless a directory is named to try a change to the
// suite before it is pinned.
func TestTheSuiteIsAtItsPin(t *testing.T) {
	if os.Getenv("LTR8_HUB_JSONPOINTER") != "" {
		t.Log("another checkout of the hub is named, which the pin does not hold")
		return
	}
	script, err := os.ReadFile(filepath.Join("scripts", "fetch-references.sh"))
	if err != nil {
		t.Fatal(err)
	}
	pin := regexp.MustCompile(`(?m)^HUB_PIN="([0-9a-f]{40})"$`).FindSubmatch(script)
	if pin == nil {
		t.Fatal("the script pins no commit by its full SHA")
	}
	dir := hubDirectory(t, "ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER")
	head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("the suite is no checkout of the hub: %v", err)
	}
	if got := strings.TrimSpace(string(head)); got != string(pin[1]) {
		t.Errorf("the suite is at %s, and the script pins %s", got, pin[1])
	}
}

// A suite that is not there is a failure and not a pass, and a failure and not a skip.
func TestAMissingSuiteFails(t *testing.T) {
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, "conformance", "cases"), 0o755); err != nil {
		t.Fatal(err)
	}
	if res, err := judgeHub(empty); err == nil && len(res.faults) == 0 {
		t.Error("a suite with no README passed")
	}
	readme := "The cases are written to version 2 of the case format.\n"
	if err := os.WriteFile(filepath.Join(empty, "conformance", "cases", "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := judgeHub(empty)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.faults) == 0 || len(countsFault(res)) == 0 {
		t.Error("a suite of no case passed")
	}
	// A directory with no checkout is an error, which hubDirectory fails the test with, and does
	// not skip it for.
	t.Setenv("LTR8_HUB_JSONPOINTER", "")
	t.Chdir(t.TempDir())
	if dir, err := findHub("ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER"); err == nil || dir != "" ||
		!strings.Contains(err.Error(), "fetch-references.sh fetches it") {
		t.Errorf("a suite that is not fetched is %q, %v", dir, err)
	}
	var seen recorder
	if got := hubDirectory(&seen, "ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER"); got != "" || seen.failed != 1 || seen.skipped != 0 {
		t.Errorf("hubDirectory gives %q, fails %d times and skips %d, want none, once and never",
			got, seen.failed, seen.skipped)
	}
	t.Setenv("LTR8_HUB_JSONPOINTER", empty)
	if dir, err := findHub("ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER"); err != nil || dir != empty {
		t.Errorf("a named checkout is %q, %v", dir, err)
	}
}

// recorder is a failer that keeps what it is told, so that a test can see that hubDirectory fails
// and does not skip.
type recorder struct{ failed, skipped int }

func (*recorder) Helper()        {}
func (r *recorder) Fatal(...any) { r.failed++ }
func (r *recorder) Skip(...any)  { r.skipped++ }

// optionsOf reads a case's options. A number that an int cannot hold is not made, and the case is
// then one whose parser cannot be asked for: the type refuses it.
func optionsOf(c suiteCase) (options jsonpointer.ParserOptions, unholdable, negative bool, err error) {
	for name, field := range map[string]**int{"min_length": &options.MinLength, "max_length": &options.MaxLength} {
		raw, ok := c.options[name]
		if !ok {
			continue
		}
		var n int64
		if err := json.Unmarshal(raw, &n); err != nil {
			return options, false, false, err
		}
		negative = negative || n < 0
		if int64(int(n)) != n {
			unholdable = true
			continue
		}
		*field = new(int(n))
	}
	return options, unholdable, negative, nil
}

// A reader is one entry point of the library for a format that a case is asked of.
type reader struct {
	by    string
	parse func(string) (jsontext.Pointer, error)
	valid func(string) bool
}

func newParser(format string, options jsonpointer.ParserOptions) (jsonpointer.Parser, error) {
	if format == "fragment" {
		return jsonpointer.NewFragmentParser(options)
	}
	return jsonpointer.NewParser(options)
}

func isZeroParser(p jsonpointer.Parser) bool { return reflect.DeepEqual(p, jsonpointer.Parser{}) }

// ask asks the library one case through every read it has. It says whether the case states an
// option that an int of this platform cannot hold, which the type refuses, and whether it states
// one below 0.
func ask(c suiteCase) (unholdable, negative bool, err error) {
	options, unholdable, negative, err := optionsOf(c)
	if err != nil {
		return false, false, err
	}
	switch {
	case c.refusesOption:
		if unholdable {
			return true, negative, nil
		}
		parser, err := newParser(c.format, options)
		if err == nil {
			return false, negative, errors.New("the options make a parser, and the case refuses them")
		}
		if _, ok := err.(*jsonpointer.SyntaxError); ok {
			return false, negative, fmt.Errorf("the refusal of options is a SyntaxError: %w", err)
		}
		if _, ok := err.(*jsonpointer.ConstraintError); ok {
			return false, negative, fmt.Errorf("the refusal of options is a ConstraintError: %w", err)
		}
		if !isZeroParser(parser) {
			return false, negative, errors.New("a parser beside the refusal of options is not the zero one")
		}
		return false, negative, nil
	case unholdable:
		return true, negative, errors.New("a case of an option no int holds does not refuse the options")
	case c.format == "array-index":
		return false, negative, askToken(c)
	case c.value != nil:
		return false, negative, askValue(c)
	}
	parser, err := newParser(c.format, options)
	if err != nil {
		return false, negative, fmt.Errorf("the options are refused: %w", err)
	}
	var reads []reader
	if len(c.options) == 0 {
		parse, valid := jsonpointer.Parse, jsonpointer.Valid
		if c.format == "fragment" {
			parse, valid = jsonpointer.ParseFragment, jsonpointer.ValidFragment
		}
		reads = append(reads, reader{"the function", parse, valid})
	}
	reads = append(reads, reader{"the parser", parser.Parse, parser.Valid})
	for _, r := range reads {
		got, err := r.parse(c.text)
		if err := judge(c, r, got, err); err != nil {
			return false, negative, fmt.Errorf("%s: %w", r.by, err)
		}
		if valid := r.valid(c.text); valid != (c.accepted != nil) {
			return false, negative, fmt.Errorf("%s.Valid answers %v", r.by, valid)
		}
	}
	return false, negative, nil
}

// judge holds one read of a text to the case.
func judge(c suiteCase, r reader, got jsontext.Pointer, err error) error {
	switch {
	case c.reason != "":
		refusal, ok := err.(*jsonpointer.SyntaxError)
		if !ok {
			return fmt.Errorf("got %T %v, want a *SyntaxError for %s", err, err, c.reason)
		}
		if string(refusal.Reason) != c.reason || refusal.Index != c.index {
			return fmt.Errorf("refused for %s at %d, want %s at %d", refusal.Reason, refusal.Index, c.reason, c.index)
		}
	case c.constraint != "":
		refusal, ok := err.(*jsonpointer.ConstraintError)
		if !ok {
			return fmt.Errorf("got %T %v, want a *ConstraintError for %s", err, err, c.constraint)
		}
		if string(refusal.Constraint) != camel(c.constraint) {
			return fmt.Errorf("refused by %s, want %s", refusal.Constraint, camel(c.constraint))
		}
	default:
		if err != nil {
			return fmt.Errorf("refused: %w", err)
		}
		return judgeAccepted(c, r, got)
	}
	if got != "" {
		return errors.New("a pointer beside a refusal")
	}
	return nil
}

// camel names an option as the contract spells it, and the port in its own casing.
func camel(name string) string {
	var out strings.Builder
	for part := range strings.SplitSeq(name, "_") {
		out.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return out.String()
}

// tokensOf reads the tokens of an accepted or a value: a list of strings.
func tokensOf(raw json.RawMessage) (tokens []string, err error) {
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	tokens = []string{}
	for _, item := range list {
		points, err := readText(item)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, string(points))
	}
	return tokens, nil
}

// writeBy writes a pointer as the format of the case does.
func writeBy(format string, pointer jsontext.Pointer) (string, error) {
	if format == "fragment" {
		return jsonpointer.Fragment(pointer)
	}
	return string(pointer), nil
}

func judgeAccepted(c suiteCase, r reader, got jsontext.Pointer) error {
	tokens, err := tokensOf(c.accepted)
	if err != nil {
		return fmt.Errorf("accepted: %w", err)
	}
	if c.written == nil {
		return errors.New("an accepted case that holds no written")
	}
	if has := slices.Collect(got.Tokens()); !slices.Equal(has, tokens) || len(has) != len(tokens) {
		return fmt.Errorf("tokens %q, want %q", has, tokens)
	}
	made, err := jsonpointer.FromTokens(tokens...)
	if err != nil || made != got {
		return fmt.Errorf("the pointer made of the tokens is %q, %v, and the one read %q", made, err, got)
	}
	if text, err := writeBy(c.format, got); err != nil || text != *c.written {
		return fmt.Errorf("written %q, %v, want %q", text, err, *c.written)
	}
	// What is written is read again, under the case's maximum and no minimum, as the same pointer.
	options, _, _, _ := optionsOf(c)
	options.MinLength = nil
	again, err := newParser(c.format, options)
	if err != nil {
		return err
	}
	if back, err := again.Parse(*c.written); err != nil || back != got {
		return fmt.Errorf("the text written reads again as %q, %v", back, err)
	}
	if len(tokens) == 0 {
		if got != "" || made != "" {
			return errors.New("the pointer of no token is not the empty one")
		}
		return nil
	}
	last := tokens[len(tokens)-1]
	parent, err := jsonpointer.FromTokens(tokens[:len(tokens)-1]...)
	if err != nil {
		return err
	}
	if got.Parent() != parent || got.LastToken() != last {
		return fmt.Errorf("the parent is %q and its last token %q, want %q and %q", got.Parent(), got.LastToken(), parent, last)
	}
	if child, err := jsonpointer.Child(parent, last); err != nil || child != got {
		return fmt.Errorf("the child of the parent is %q, %v, want %q", child, err, got)
	}
	return nil
}

// askValue asks of the tokens of a case what the library writes.
func askValue(c suiteCase) error {
	if c.written == nil {
		return fmt.Errorf("a value case that is refused, which this port does not ask: %q", c.reason)
	}
	tokens, err := tokensOf(c.value)
	if err != nil {
		return err
	}
	pointer, err := jsonpointer.FromTokens(tokens...)
	if err != nil {
		return fmt.Errorf("FromTokens refused: %w", err)
	}
	if text, err := writeBy(c.format, pointer); err != nil || text != *c.written {
		return fmt.Errorf("written %q, %v, want %q", text, err, *c.written)
	}
	return nil
}

// askToken asks the questions of a token, which an array-index case states as three members.
func askToken(c suiteCase) error {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(c.accepted, &members); err != nil {
		return err
	}
	var isIndex, afterLast bool
	if err := errors.Join(json.Unmarshal(members["array_index"], &isIndex),
		json.Unmarshal(members["after_last"], &afterLast)); err != nil {
		return err
	}
	rawValue, hasValue := members["value"]
	if len(members) != 2+map[bool]int{false: 0, true: 1}[hasValue] || hasValue && !isIndex {
		return fmt.Errorf("the members of an accepted token: %v", slices.Sorted(maps.Keys(members)))
	}
	var value int64
	if hasValue {
		if err := json.Unmarshal(rawValue, &value); err != nil {
			return err
		}
	}
	if got := jsonpointer.IsArrayIndex(c.text); got != isIndex {
		return fmt.Errorf("IsArrayIndex answers %v", got)
	}
	if got, ok := jsonpointer.ArrayIndex(c.text); ok != hasValue || got != value {
		return fmt.Errorf("ArrayIndex answers %d, %v, want %d, %v", got, ok, value, hasValue)
	}
	if got := jsonpointer.IsAfterLast(c.text); got != afterLast {
		return fmt.Errorf("IsAfterLast answers %v", got)
	}
	return nil
}

// The cases of a lone surrogate and of a token to write that holds one are not asked of this port,
// whose text is bytes, and which has none. The cases of ENCODING hold one, so that the skips are
// the cases of the one capability, which the 122 count.
func TestWhatIsSkippedIsWhatIsDeclared(t *testing.T) {
	hub := hubDirectory(t, "ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER")
	cases, err := readSuite(hub, formats)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		skipped := slices.ContainsFunc(marks(c), func(name string) bool { return slices.Contains(declared, name) })
		if skipped != c.loneSurrogate {
			t.Errorf("%s: skipped %v, and holds a lone surrogate %v", c.id, skipped, c.loneSurrogate)
		}
	}
}
