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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	jsonpointer "ltr8.io/jsonpointer"
)

func formatOf(reasons ...string) suiteFormat {
	return suiteFormat{
		options:       []string{"min_length", "max_length"},
		reasons:       reasons,
		writerReasons: []string{"LONE_SURROGATE"},
		constraints:   []string{"min_length", "max_length"},
		lengths:       []string{"min_length", "max_length"},
		defaults:      []string{"max_length"},
		indexed:       true,
		writes:        true,
	}
}

var formats = map[string]suiteFormat{
	"pointer":     formatOf("ENCODING", "START", "ESCAPE"),
	"fragment":    formatOf("CHARACTER", "PERCENT", "ENCODING", "START", "ESCAPE"),
	"array-index": {},
}

// defaultMaximum is the bound of a refusal for max_length where the case does not set it: the
// hub's README's defaults, The length of a text.
var defaultMaximum = map[string]int64{"pointer": 1024, "fragment": 8192}

// The cases of the suite at the commit that scripts/fetch-references.sh pins, by family and by
// format, as the hub's README counts them. A moved pin changes them, and shows here what it brings.
var wantCases = map[string]int{
	"array-index": 167, "beyond-ascii": 508, "choice-array-index-bound": 16, "choice-fragment-input": 16,
	"choice-length-limit": 299, "choice-lone-surrogates": 74, "escapes": 156, "first-fault": 176,
	"fragment-escapes": 156, "fragment-grammar": 282, "fragment-spellings": 192, "grammar": 424,
	"host-patterns": 48, "module-tables": 141, "octets": 421, "percent-utf8": 283, "rfc-examples": 50,
	"sampled": 300, "writes": 322,
}

var wantFormats = map[string]int{"pointer": 1891, "fragment": 1838, "array-index": 302}

// wantMarked is the cases each capability marks, by their content, as the README's table of the
// capabilities counts them.
var wantMarked = map[string]int{
	"octets": 522, "lone_surrogates": 136, "LONE_SURROGATE": 30,
	"write_options": 108, "write_reasons": 85, "count": 148,
}

// wantRun is the cases run that each capability marks: all it marks, but those a declaration skips.
// Of those skipped, 30 are values refused for LONE_SURROGATE, which write_reasons marks, 12 of them
// under options, which write_options marks; and 8 are texts of a lone surrogate refused for a
// length, which count marks.
var wantRun = map[string]int{"octets": 522, "write_options": 96, "write_reasons": 55, "count": 140}

// The port's declarations of what it lacks, which docs/differences.md of the hub states. A Go
// string is octets, and a lone surrogate has none: so no text and no token of this port holds one,
// and it has no value that a write refuses for LONE_SURROGATE. Every case of LONE_SURROGATE holds a
// lone surrogate, so the two declarations skip the same 136 cases, the 30 among them. The port
// declares no capability of an answer: its write takes the options, and its refusals carry their
// reason, their constraint and their count as data.
var declared = []string{"lone_surrogates", "LONE_SURROGATE"}

const (
	wantCasesTotal = 4031
	wantSkipped    = 136
	// wantOctets is the cases of the capability this port has: a case that holds octets, which the
	// one read of a string serves, since a Go string holds any octets. They are run, and their
	// number is asserted.
	wantOctets = 522
	// wantNegative is the cases that state an option below 0, which this port's int64 holds, and
	// refuses: the contract's four, run and not skipped.
	wantNegative = 4
)

// The cases whose options an int of this platform cannot hold: none, since no number of the suite
// is beyond 65,537 and an int of 32 bits holds it. A type that could not hold one would refuse it,
// as the contract says, and the case would be run and not skipped.
const wantUnholdable = 0

type result struct {
	files, cases, run, passed, unholdable, negative, octets int
	skipped                                                 int
	marked                                                  map[string]int // Cases a capability marks.
	skippedFor                                              map[string]int // Cases skipped that a declaration marks.
	ranFor                                                  map[string]int // Cases run that a capability marks.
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
	if c.value != nil {
		if slices.Contains(formats[c.format].writerReasons, c.reason) {
			names = append(names, c.reason)
		}
		// No option of this library is a writer's, so a value under any marks write_options.
		if len(c.options) > 0 {
			names = append(names, "write_options")
		}
		if c.reason != "" || c.constraint != "" {
			names = append(names, "write_reasons")
		}
	}
	if c.count >= 0 {
		names = append(names, "count")
	}
	return names
}

// judgeHub asks the library every case of the suite of the hub checked out at hub.
func judgeHub(hub string) (*result, error) {
	cases, err := readSuite(hub, formats)
	entries, dirErr := os.ReadDir(filepath.Join(hub, "conformance", "cases"))
	if dirErr != nil {
		return nil, dirErr
	}
	res := judgeCases(cases)
	if err != nil {
		res.faults = strings.Split(err.Error(), "\n")
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			res.files++
		}
	}
	return res, nil
}

// judgeCases asks the library each case, but those a declaration marks, and tallies them.
func judgeCases(cases []suiteCase) *result {
	res := &result{cases: len(cases), perFamily: map[string]int{}, perFormat: map[string]int{},
		marked: map[string]int{}, skippedFor: map[string]int{}, ranFor: map[string]int{}}
	for _, c := range cases {
		family, _, _ := strings.Cut(c.id, ".")
		res.perFamily[family]++
		res.perFormat[c.format]++
		var skippedFor []string
		for _, name := range marks(c) {
			res.marked[name]++
			if slices.Contains(declared, name) {
				skippedFor = append(skippedFor, name)
			}
		}
		if c.ofOctets {
			res.octets++
		}
		if len(skippedFor) > 0 {
			res.skipped++
			for _, name := range skippedFor {
				res.skippedFor[name]++
			}
			continue
		}
		res.run++
		for _, name := range marks(c) {
			res.ranFor[name]++
		}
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
	return res
}

// A reporter is what runHub tells: a test, or a recorder that a test of the reader reads.
type reporter interface {
	Helper()
	Error(args ...any)
	Errorf(format string, args ...any)
	Logf(format string, args ...any)
}

func TestHub(t *testing.T) {
	runHub(t, hubDirectory(t, "ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER"))
}

// runHub is the reader: it judges the suite of the hub at hub, holds the tallies to the README's
// and to this port's counts, and reports every failure, fault and count that differs. TestHub runs
// it on the suite, and the tests of the reader on planted copies.
func runHub(t reporter, hub string) *result {
	t.Helper()
	res, err := judgeHub(hub)
	if err != nil {
		t.Errorf("the suite is not read: %v", err)
		return nil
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
		t.Errorf("the README is not read: %v", err)
		return res
	}
	checkAgainstReadme(t, string(readme))
	t.Logf("%d files, %d cases: %d ran, %d passed, %d failed; %d skipped, %d for lone_surrogates and %d "+
		"for LONE_SURROGATE, those among these; run, of the cases a capability this port does not "+
		"declare marks: octets %d, write_options %d, write_reasons %d, count %d",
		res.files, res.cases, res.run, res.passed, len(res.failures), res.skipped,
		res.skippedFor["lone_surrogates"], res.skippedFor["LONE_SURROGATE"], res.ranFor["octets"],
		res.ranFor["write_options"], res.ranFor["write_reasons"], res.ranFor["count"])
	return res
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
	if !maps.Equal(res.marked, wantMarked) {
		problems = append(problems, fmt.Sprintf("the cases a capability marks:\n got %v\nwant %v", res.marked, wantMarked))
	}
	// A declaration that marks no case fails the reader, and so does a skip that none marks.
	for _, name := range declared {
		if res.marked[name] == 0 {
			problems = append(problems, "the declaration of "+name+" marks no case")
		}
	}
	if want := map[string]int{"lone_surrogates": wantSkipped, "LONE_SURROGATE": wantMarked["LONE_SURROGATE"]}; !maps.Equal(res.skippedFor, want) {
		problems = append(problems, fmt.Sprintf("the cases skipped by declaration:\n got %v\nwant %v", res.skippedFor, want))
	}
	if !maps.Equal(res.ranFor, wantRun) {
		problems = append(problems, fmt.Sprintf("the cases run that a capability marks:\n got %v\nwant %v", res.ranFor, wantRun))
	}
	if res.files != len(wantCases) {
		problems = append(problems, fmt.Sprintf("%d files, want %d", res.files, len(wantCases)))
	}
	if res.cases != wantCasesTotal {
		problems = append(problems, fmt.Sprintf("%d cases, want %d", res.cases, wantCasesTotal))
	}
	if res.skipped != wantSkipped {
		problems = append(problems, fmt.Sprintf("%d cases skipped, want %d", res.skipped, wantSkipped))
	}
	if res.run != wantCasesTotal-wantSkipped {
		problems = append(problems, fmt.Sprintf("%d cases ran, want %d", res.run, wantCasesTotal-wantSkipped))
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
func checkAgainstReadme(t reporter, readme string) {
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
	_, section, _ := strings.Cut(readme, "\n## The capabilities\n")
	section, _, _ = strings.Cut(section, "\n## ")
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| ([0-9,]+) \\|").FindAllStringSubmatch(section, -1) {
		capabilities[m[1]], _ = strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
	}
	if !maps.Equal(capabilities, wantMarked) {
		t.Errorf("the README's capabilities:\n got %v\nwant %v", capabilities, wantMarked)
	}
	// The writer's reasons this reader knows are the README's table of them, of each format.
	writers := map[string][]string{}
	_, section, _ = strings.Cut(readme, "\n## The writer's reasons\n")
	section, _, _ = strings.Cut(section, "\n## ")
	for _, m := range regexp.MustCompile("(?m)^\\| `([A-Z_]+)` \\| ([^|]+) \\|").FindAllStringSubmatch(section, -1) {
		for _, f := range regexp.MustCompile("`([a-z-]+)`").FindAllStringSubmatch(m[2], -1) {
			writers[f[1]] = append(writers[f[1]], m[1])
		}
	}
	for name, f := range formats {
		if !slices.Equal(writers[name], f.writerReasons) {
			t.Errorf("the README's writer's reasons of %s are %v, and this reader's %v", name, writers[name], f.writerReasons)
		}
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
	readme := "The cases are written to version 3 of the case format.\n"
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
func optionsOf(c suiteCase) (options jsonpointer.Options, unholdable, negative bool, err error) {
	for name, field := range map[string]**int64{"min_length": &options.MinLength, "max_length": &options.MaxLength} {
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
		*field = new(int64(n))
	}
	return options, unholdable, negative, nil
}

// A planting is a wrong answer of one kind, put by a test of the reader in place of what one entry
// point of the port answered, so that the test sees the reader fail it: the contract's A reader's
// own tests. Where it names a format, Standard or the format of the options, it is put only in what
// that format answered. The zero planting changes nothing, and only the tests of the reader set
// one.
type planting struct{ entry, kind, format string }

var planted planting

// asking is the format the reader is asking, by the name its failures give it.
var asking string

// at says whether the planting is put in what the entry point answers now.
func (p planting) at(entry string) bool {
	return p.entry == entry && (p.format == "" || p.format == asking)
}

// refusalOf is what an entry point answered as its error, through the planting.
func refusalOf(entry string, err error) error {
	if !planted.at(entry) {
		return err
	}
	syntax, isSyntax := err.(*jsonpointer.SyntaxError)
	constraint, isConstraint := err.(*jsonpointer.ConstraintError)
	switch {
	case planted.kind == "refuse" && err == nil:
		return &jsonpointer.SyntaxError{Reason: jsonpointer.ReasonStart}
	case planted.kind == "accept" && err != nil:
		return nil
	case planted.kind == "reason" && isSyntax:
		wrong := *syntax
		wrong.Reason = map[bool]jsonpointer.Reason{true: jsonpointer.ReasonEscape, false: jsonpointer.ReasonStart}[syntax.Reason == jsonpointer.ReasonStart]
		return &wrong
	case planted.kind == "index" && isSyntax:
		wrong := *syntax
		wrong.Index++
		return &wrong
	case planted.kind == "kind-reason" && isSyntax:
		return &jsonpointer.ConstraintError{Constraint: jsonpointer.ConstraintMaxLength}
	case planted.kind == "kind-constraint" && isConstraint:
		return &jsonpointer.SyntaxError{Reason: jsonpointer.ReasonStart}
	case planted.kind == "constraint" && isConstraint:
		wrong := *constraint
		wrong.Constraint = map[bool]jsonpointer.Constraint{true: jsonpointer.ConstraintMinLength, false: jsonpointer.ConstraintMaxLength}[constraint.Constraint == jsonpointer.ConstraintMaxLength]
		return &wrong
	case planted.kind == "count" && isConstraint:
		wrong := *constraint
		wrong.Count++
		return &wrong
	case planted.kind == "bound" && isConstraint:
		wrong := *constraint
		wrong.Bound++
		return &wrong
	}
	return err
}

// verdictOf is what a quiet read or a check answered, through the planting.
func verdictOf(entry string, ok bool) bool {
	if planted.at(entry) && (planted.kind == "refuse" && ok || planted.kind == "accept" && !ok) {
		return !ok
	}
	return ok
}

// pointerOf is the pointer, or the text, that a read answered, through the planting: a value
// changed where the read accepted, and one put beside a refusal where it refused.
func pointerOf[T jsontext.Pointer | string](entry string, read T, accepted bool) T {
	if planted.at(entry) && planted.kind == map[bool]string{true: "value", false: "beside"}[accepted] {
		return read + "/planted"
	}
	return read
}

// writtenOf is what a write answered, through the planting: the text it wrote, its refusal, and
// what it did to the destination it was given.
func writtenOf(entry string, dst, out []byte, err error) ([]byte, error) {
	if !planted.at(entry) {
		return out, err
	}
	switch planted.kind {
	case "grown":
		// A refusal beside a text it did write, in a destination of its own.
		if err != nil {
			return append(dst[:len(dst):len(dst)], "/planted"...), err
		}
	case "text":
		if err == nil {
			out = append(out, 'x')
		}
	case "sink":
		if err != nil && cap(dst) > len(dst) {
			dst[:len(dst)+1][len(dst)] = '!'
		}
	case "refuse":
		if err == nil {
			return dst, refusalOf(entry, nil)
		}
	case "accept":
		if err != nil {
			return append(dst, "/planted"...), nil
		}
	default:
		err = refusalOf(entry, err)
	}
	return out, err
}

// An answer is what a case states of one question: the text read, or written, or a refusal.
type answer struct {
	refused      bool
	reason       string
	index        int // -1 where none is compared.
	writerReason bool
	constraint   string
	count        int64 // -1 where none is compared.
	bound        int64
}

// answerOf is what a case states of its read, and of a write of a text.
func answerOf(c suiteCase) answer {
	refused := c.reason != "" || c.constraint != ""
	a := answer{refused: refused, reason: c.reason, index: c.index, constraint: c.constraint, count: c.count}
	a.writerReason = slices.Contains(formats[c.format].writerReasons, c.reason)
	if c.constraint != "" {
		a.bound = boundOf(c, c.constraint)
	}
	return a
}

// boundOf is the bound of a length the case holds a text to: the option as the case sets it, or
// its default. A case that sets min_length, and refuses for it, sets it.
func boundOf(c suiteCase, constraint string) int64 {
	if raw, ok := c.options[constraint]; ok {
		var n int64
		if err := json.Unmarshal(raw, &n); err == nil {
			return n
		}
	}
	if constraint == "max_length" {
		return defaultMaximum[c.format]
	}
	return 0
}

// compare holds an entry point's error to the answer. Of a read, shift is where the case's text
// begins in the text read, which an index counts from; a write's index is never compared.
func (a answer) compare(entry string, err error, shift int) error {
	if !a.refused {
		if err != nil {
			return fmt.Errorf("%s refused: %v", entry, err)
		}
		return nil
	}
	switch {
	case a.constraint != "":
		refusal, ok := err.(*jsonpointer.ConstraintError)
		switch {
		case !ok:
			return fmt.Errorf("%s: %T %v, want a *ConstraintError of %s", entry, err, err, camel(a.constraint))
		case string(refusal.Constraint) != camel(a.constraint):
			return fmt.Errorf("%s: refused by %s, want %s", entry, refusal.Constraint, camel(a.constraint))
		case a.count >= 0 && refusal.Count != a.count:
			return fmt.Errorf("%s: the count is %d, want %d", entry, refusal.Count, a.count)
		case refusal.Bound != a.bound:
			return fmt.Errorf("%s: the bound is %d, want %d", entry, refusal.Bound, a.bound)
		}
	case a.writerReason:
		// Every writer's reason of the suite is one this port declares it lacks, and its cases are
		// skipped: one asked is the reader's fault.
		return fmt.Errorf("%s: a writer's reason, %s, that this port declares it lacks, is asked", entry, a.reason)
	default:
		refusal, ok := err.(*jsonpointer.SyntaxError)
		switch {
		case !ok:
			return fmt.Errorf("%s: %T %v, want a *SyntaxError of %s", entry, err, err, a.reason)
		case string(refusal.Reason) != a.reason:
			return fmt.Errorf("%s: refused for %s, want %s", entry, refusal.Reason, a.reason)
		case a.index >= 0 && refusal.Index != a.index+shift:
			return fmt.Errorf("%s: refused at %d, want %d", entry, refusal.Index, a.index+shift)
		}
	}
	return nil
}

// pad is put before and after a case's text for the reads of a range, so that an index counted
// from the range and not from the whole text is caught.
const pad = "\u00e9~%"

// sentinel is the spare capacity of every destination a write is given, which a refused write
// leaves as it was.
const sentinel = 0xAA

// destination is a destination of one byte with spare capacity of the sentinel.
func destination() []byte {
	dst := make([]byte, 1, 64)
	for i := range dst[:cap(dst)] {
		dst[:cap(dst)][i] = sentinel
	}
	return dst
}

// compareWrite holds one write to the answer and to the text it should write: a written text
// after what dst held, or a refusal that leaves dst, its spare capacity among it, as it was.
func compareWrite(entry string, a answer, want string, dst, out []byte, err error) error {
	out, err = writtenOf(entry, dst, out, err)
	if err := a.compare(entry, err, 0); err != nil {
		return err
	}
	if len(out) < len(dst) || out[0] != sentinel {
		return fmt.Errorf("%s wrote over what the destination held", entry)
	}
	if a.refused {
		if len(out) != len(dst) {
			return fmt.Errorf("%s refused, and wrote %q", entry, out[len(dst):])
		}
		for i, b := range dst[:cap(dst)] {
			if b != sentinel {
				return fmt.Errorf("%s refused, and wrote byte %d of the spare capacity", entry, i)
			}
		}
		return nil
	}
	if got := string(out[len(dst):]); got != want {
		return fmt.Errorf("%s wrote %q, want %q", entry, got, want)
	}
	return nil
}

// compareCheck holds the check of a write to the write's verdict.
func compareCheck(entry string, a answer, ok bool) error {
	if verdictOf(entry, ok) == a.refused {
		return fmt.Errorf("%s answers %v", entry, !a.refused)
	}
	return nil
}

// formatsOf are the formats a case is asked of: the format made with its options, and, where it
// holds none, the format of no option the library makes, Standard or StandardFragment.
func formatsOf(c suiteCase, options jsonpointer.Options) (map[string]*jsonpointer.Format, error) {
	parser, err := newParser(c.format, options)
	if err != nil {
		return nil, fmt.Errorf("the options are refused: %w", err)
	}
	fs := map[string]*jsonpointer.Format{"the format of the options": parser}
	if len(c.options) == 0 {
		fs["Standard"] = jsonpointer.Standard
		if c.format == "fragment" {
			fs["Standard"] = jsonpointer.StandardFragment
		}
	}
	return fs, nil
}

func newParser(format string, options jsonpointer.Options) (*jsonpointer.Format, error) {
	if format == "fragment" {
		return fragmentFormat(options)
	}
	return pointerFormat(options)
}

func isZeroParser(p *jsonpointer.Format) bool { return p == nil }

// ask asks the library one case through every entry point it has. It says whether the case states
// an option that an int of this platform cannot hold, which the type refuses, and whether it states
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
	}
	fs, err := formatsOf(c, options)
	if err != nil {
		return false, negative, err
	}
	for by, f := range fs {
		asking = by
		if c.value != nil {
			err = askValue(c, f)
		} else {
			err = askText(c, f)
		}
		if err != nil {
			return false, negative, fmt.Errorf("%s: %w", by, err)
		}
	}
	if c.value == nil && c.accepted != nil {
		return false, negative, askAccepted(c, options)
	}
	return false, negative, nil
}

// askText asks every read of a format of the case's text, and its write of a text and that write's
// check: of the whole text, of a range of a larger text, and of a range of octets.
func askText(c suiteCase, f *jsonpointer.Format) error {
	a := answerOf(c)
	text := c.text
	whole, from, to := pad+text+pad, len(pad), len(pad)+len(text)
	octets := []byte(whole)
	var tokens []string
	if !a.refused {
		var err error
		if tokens, err = tokensOf(c.accepted); err != nil {
			return fmt.Errorf("accepted: %w", err)
		}
	}
	appendToken := func(tokens []string, token string) []string { return append(tokens, token) }
	pointers := []struct {
		entry string
		shift int
		read  func() (jsontext.Pointer, error)
	}{
		{"Parse", 0, func() (jsontext.Pointer, error) { return f.Parse(text) }},
		{"ParseRange", from, func() (jsontext.Pointer, error) { return f.ParseRange(whole, from, to) }},
		{"ParseBytes", from, func() (jsontext.Pointer, error) { return f.ParseBytes(octets, from, to) }},
		{"ParseValue", 0, func() (jsontext.Pointer, error) {
			return folded(jsonpointer.ParseValue(f, text, []string{}, appendToken))
		}},
		{"ParseValueRange", from, func() (jsontext.Pointer, error) {
			return folded(jsonpointer.ParseValueRange(f, whole, from, to, []string{}, appendToken))
		}},
		{"ParseValueBytes", from, func() (jsontext.Pointer, error) {
			return folded(jsonpointer.ParseValueBytes(f, octets, from, to, []string{}, appendToken))
		}},
	}
	for _, r := range pointers {
		got, err := r.read()
		got, err = pointerOf(r.entry, got, err == nil), refusalOf(r.entry, err)
		if err := a.compare(r.entry, err, r.shift); err != nil {
			return err
		}
		if err := compareTokens(r.entry, a, tokens, got); err != nil {
			return err
		}
	}
	quiet := []struct {
		entry string
		read  func() (jsontext.Pointer, bool)
	}{
		{"TryParse", func() (jsontext.Pointer, bool) { return f.TryParse(text) }},
		{"TryParseRange", func() (jsontext.Pointer, bool) { return f.TryParseRange(whole, from, to) }},
		{"TryParseBytes", func() (jsontext.Pointer, bool) { return f.TryParseBytes(octets, from, to) }},
		{"TryParseValue", func() (jsontext.Pointer, bool) {
			return foldedQuietly(jsonpointer.TryParseValue(f, text, []string{}, appendToken))
		}},
		{"TryParseValueRange", func() (jsontext.Pointer, bool) {
			return foldedQuietly(jsonpointer.TryParseValueRange(f, whole, from, to, []string{}, appendToken))
		}},
		{"TryParseValueBytes", func() (jsontext.Pointer, bool) {
			return foldedQuietly(jsonpointer.TryParseValueBytes(f, octets, from, to, []string{}, appendToken))
		}},
	}
	for _, r := range quiet {
		got, ok := r.read()
		got, ok = pointerOf(r.entry, got, ok), verdictOf(r.entry, ok)
		if ok == a.refused {
			return fmt.Errorf("%s answers %v", r.entry, ok)
		}
		if err := compareTokens(r.entry, a, tokens, got); err != nil {
			return err
		}
	}
	texts := []struct {
		entry string
		shift int
		read  func() (string, error)
	}{
		{"ParseString", 0, func() (string, error) { return f.ParseString(text) }},
		{"ParseStringRange", from, func() (string, error) { return f.ParseStringRange(whole, from, to) }},
		{"ParseStringBytes", from, func() (string, error) { return f.ParseStringBytes(octets, from, to) }},
	}
	for _, r := range texts {
		got, err := r.read()
		got, err = pointerOf(r.entry, got, err == nil), refusalOf(r.entry, err)
		if err := a.compare(r.entry, err, r.shift); err != nil {
			return err
		}
		if want := map[bool]string{false: text}[a.refused]; got != want {
			return fmt.Errorf("%s answers %q, want %q", r.entry, got, want)
		}
	}
	quietTexts := []struct {
		entry string
		read  func() (string, bool)
	}{
		{"TryParseString", func() (string, bool) { return f.TryParseString(text) }},
		{"TryParseStringRange", func() (string, bool) { return f.TryParseStringRange(whole, from, to) }},
		{"TryParseStringBytes", func() (string, bool) { return f.TryParseStringBytes(octets, from, to) }},
	}
	for _, r := range quietTexts {
		got, ok := r.read()
		got, ok = pointerOf(r.entry, got, ok), verdictOf(r.entry, ok)
		if want := map[bool]string{false: text}[a.refused]; ok == a.refused || got != want {
			return fmt.Errorf("%s answers %q, %v", r.entry, got, ok)
		}
	}
	for entry, ok := range map[string]bool{
		"Valid":      f.Valid(text),
		"ValidRange": f.ValidRange(whole, from, to),
		"ValidBytes": f.ValidBytes(octets, from, to),
	} {
		if verdictOf(entry, ok) == a.refused {
			return fmt.Errorf("%s answers %v", entry, !a.refused)
		}
	}
	// The write of a text writes the text as it was given, or refuses as the read refuses it.
	dst := destination()
	out, err := f.AppendString(dst, text)
	if err := compareWrite("AppendString", a, text, dst, out, err); err != nil {
		return err
	}
	return compareCheck("WritableString", a, f.WritableString(text))
}

// folded makes a pointer of the tokens that a fold gathered, so that it is compared as a read's.
func folded(tokens []string, err error) (jsontext.Pointer, error) {
	if err != nil {
		return "", err
	}
	return jsonpointer.FromTokens(tokens...)
}

func foldedQuietly(tokens []string, ok bool) (jsontext.Pointer, bool) {
	if !ok {
		return "", false
	}
	p, err := jsonpointer.FromTokens(tokens...)
	return p, err == nil
}

// compareTokens holds the pointer a read answered to the tokens accepted: the empty pointer beside
// a refusal.
func compareTokens(entry string, a answer, tokens []string, got jsontext.Pointer) error {
	if a.refused {
		if got != "" {
			return fmt.Errorf("%s answers %q beside a refusal", entry, got)
		}
		return nil
	}
	if has := slices.Collect(got.Tokens()); !slices.Equal(has, tokens) || len(has) != len(tokens) || !got.IsValid() {
		return fmt.Errorf("%s: tokens %q, want %q", entry, has, tokens)
	}
	return nil
}

// askWrites asks every write of a format of a pointer and of its tokens, and their checks, and
// holds them to one answer: the text written, or the refusal.
func askWrites(f *jsonpointer.Format, pointer jsontext.Pointer, tokens []string, a answer, want string) error {
	dst := destination()
	out, err := f.Append(dst, pointer)
	if err := compareWrite("Append", a, want, dst, out, err); err != nil {
		return err
	}
	dst = destination()
	out, err = f.AppendTokens(dst, tokens)
	if err := compareWrite("AppendTokens", a, want, dst, out, err); err != nil {
		return err
	}
	if err := compareCheck("Writable", a, f.Writable(pointer)); err != nil {
		return err
	}
	return compareCheck("WritableTokens", a, f.WritableTokens(tokens))
}

// askValue asks of the tokens of a case every write of a format: each writes exactly written, or
// each refuses as the case states.
func askValue(c suiteCase, f *jsonpointer.Format) error {
	tokens, err := tokensOf(c.value)
	if err != nil {
		return err
	}
	pointer, err := jsonpointer.FromTokens(tokens...)
	if err != nil {
		return fmt.Errorf("FromTokens refused: %w", err)
	}
	a := answerOf(c)
	a.index = -1 // A value has no position.
	want := ""
	if c.written != nil {
		want = *c.written
	}
	return askWrites(f, pointer, tokens, a, want)
}

// outOfBounds says which length of the case the text written breaks, a spelling out of bounds of
// the contract: a fragment's spelling with the fewest encodings may be shorter than the text read.
func outOfBounds(c suiteCase, written string) (constraint string) {
	n := int64(utf8.RuneCountInString(written))
	if _, ok := c.options["min_length"]; ok && n < boundOf(c, "min_length") {
		return "min_length"
	}
	if n > boundOf(c, "max_length") {
		return "max_length"
	}
	return ""
}

// askAccepted asks the questions every accepted case asks beside the reads: the writes of the
// pointer read by every format the case is asked of, the text written read again, and the
// pointer's tokens, parent and child.
func askAccepted(c suiteCase, options jsonpointer.Options) error {
	tokens, err := tokensOf(c.accepted)
	if err != nil {
		return fmt.Errorf("accepted: %w", err)
	}
	if c.written == nil {
		return errors.New("an accepted case that holds no written")
	}
	written := *c.written
	parser, err := newParser(c.format, options)
	if err != nil {
		return err
	}
	got, err := parser.Parse(c.text)
	if err != nil {
		return fmt.Errorf("refused: %w", err)
	}
	made, err := jsonpointer.FromTokens(tokens...)
	if err != nil || made != got {
		return fmt.Errorf("the pointer made of the tokens is %q, %v, and the one read %q", made, err, got)
	}
	fs, err := formatsOf(c, options)
	if err != nil {
		return err
	}
	a := answer{index: -1, count: -1}
	if broken := outOfBounds(c, written); broken != "" {
		// The write of the value read is refused for the length that written breaks, with written's
		// code points as its count; the format of the case's options but that one writes it.
		a = answer{refused: true, index: -1, constraint: broken,
			count: int64(utf8.RuneCountInString(written)), bound: boundOf(c, broken)}
		if _, set := c.options[broken]; set {
			lifted := options
			if broken == "min_length" {
				lifted.MinLength = nil
			} else {
				lifted.MaxLength = nil
			}
			f, err := newParser(c.format, lifted)
			if err != nil {
				return err
			}
			asking = "the format of the options but " + broken
			if err := askWrites(f, got, tokens, answer{index: -1, count: -1}, written); err != nil {
				return fmt.Errorf("the format of the options but %s: %w", broken, err)
			}
		}
	}
	for by, f := range fs {
		asking = by
		if err := askWrites(f, got, tokens, a, written); err != nil {
			return fmt.Errorf("%s: %w", by, err)
		}
	}
	// What is written is read again, under the case's maximum and no minimum, as the same pointer.
	options.MinLength = nil
	again, err := newParser(c.format, options)
	if err != nil {
		return err
	}
	if back, err := again.Parse(written); err != nil || back != got {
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

// What is skipped is what is declared: the cases that hold a lone surrogate, which this port's
// text, of octets, cannot hold. The cases of LONE_SURROGATE hold one, so the skips are of the one
// capability, which the 136 count.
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
