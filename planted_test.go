package jsonpointer_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// plantedHub makes a copy of the hub's cases, edits it, and judges it as the suite is judged: by
// judgeHub, which is the function that runs the suite.
func plantedHub(t *testing.T, edit func(dir string)) *result {
	t.Helper()
	src := filepath.Join(hubDirectory(t, "ltr8-jsonpointer", "LTR8_HUB_JSONPOINTER"), "conformance", "cases")
	hub := t.TempDir()
	dir := filepath.Join(hub, "conformance", "cases")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(src, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit(dir)
	res, err := judgeHub(hub)
	if err != nil {
		t.Fatalf("the planted suite is not read: %v", err)
	}
	return res
}

// inCase replaces the first old of the line of the case id with replacement. It fails where the
// case or the old text is not there, so that a plant that changes nothing is no plant.
func inCase(t *testing.T, dir, id, old, replacement string) {
	t.Helper()
	family, _, _ := strings.Cut(id, ".")
	path := filepath.Join(dir, family+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	found := false
	for i, line := range lines {
		if !strings.HasPrefix(line, `{"id": "`+id+`", `) {
			continue
		}
		if !strings.Contains(line, old) || old == replacement {
			t.Fatalf("%s holds no %q to change to %q: %s", id, old, replacement, line)
		}
		lines[i] = strings.Replace(line, old, replacement, 1)
		found = true
	}
	if !found {
		t.Fatalf("no case %s", id)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

type plant struct{ name, id, old, replacement string }

// A reader that passed a wrong answer would hold the library to nothing. Each plant is a wrong
// answer in a copy of the cases, in a case that nothing else would refuse, and each member that a
// case can state has one: the format, the options, the input, the octets, the value, the reason,
// the index, the constraint, the verdict, the accepted tokens, first and last, the members of a
// token's answer, and the written text. The reader is judgeHub, as it is for the suite, and
// it must fail the very case, and read the copy without a fault.
func TestAPlantedWrongAnswerFailsTheReader(t *testing.T) {
	control := plantedHub(t, func(string) {})
	if len(control.failures) != 0 || len(control.faults) != 0 || len(countsFault(control)) != 0 {
		t.Fatalf("the copy fails before anything is planted: %v %v %v", control.failures, control.faults, countsFault(control))
	}
	for _, p := range []plant{
		{"an index of a pointer", "first-fault.text.1", `"index": 4`, `"index": 3`},
		{"an index, one more", "first-fault.text.1", `"index": 4`, `"index": 5`},
		{"an index of a fragment, at a %", "fragment-escapes.length-1.2", `"index": 1`, `"index": 2`},
		{"an index of the encoding in octets", "octets.pointer.2", `"index": 2`, `"index": 3`},
		{"an index at the end", "escapes.length-1.1", `"index": 1`, `"index": 2`},
		{"a reason", "first-fault.text.1", `"reason": "ESCAPE"`, `"reason": "ENCODING"`},
		{"a reason of a fragment", "fragment-grammar.in-token.38", `"reason": "PERCENT"`, `"reason": "CHARACTER"`},
		{"a verdict, accepted for refused", "first-fault.text.1", `"refused": {"reason": "ESCAPE", "index": 4}`,
			`"accepted": ["xy", "~2z"], "written": "/xy/~02z"`},
		{"a verdict, refused for accepted", "grammar.productions.5", `"accepted": ["a"], "written": "/a"`,
			`"refused": {"reason": "START", "index": 0}`},
		{"a verdict of a fragment", "percent-utf8.well-formed.2", `"accepted": ["\u0080"], "written": "/%C2%80"`,
			`"refused": {"reason": "ENCODING", "index": 1}`},
		{"a constraint", "choice-length-limit.pointer.set.1", `"constraint": "min_length"`, `"constraint": "max_length"`},
		{"a constraint of a fragment", "choice-length-limit.fragment.set.1", `"constraint": "min_length"`,
			`"constraint": "max_length"`},
		{"an option that is the first of two", "choice-length-limit.pointer.set.1", `"max_length": 12`, `"max_length": 11`},
		{"an option that is the last of two", "choice-length-limit.pointer.set.1", `"min_length": 12`, `"min_length": 11`},
		{"options that make a parser", "choice-length-limit.pointer.refused.4", `"min_length": 3`, `"min_length": 2`},
		{"options that break nothing", "choice-length-limit.pointer.upper-bound.9", `"max_length": 8192`, `"max_length": 8193`},
		{"an accepted that is the first token", "rfc-examples.section-5.9", `"accepted": ["i\\j"]`, `"accepted": ["i\\k"]`},
		{"an accepted that is the last token of three", "escapes.length-3.44", `"accepted": ["0", "", ""]`,
			`"accepted": ["0", "", "x"]`},
		{"an accepted that is the middle token", "escapes.length-3.44", `"accepted": ["0", "", ""]`,
			`"accepted": ["0", "x", ""]`},
		{"an accepted with a token more", "escapes.length-3.44", `"accepted": ["0", "", ""]`,
			`"accepted": ["0", "", "", ""]`},
		{"an accepted with a token less", "escapes.length-3.44", `"accepted": ["0", "", ""]`, `"accepted": ["0", ""]`},
		{"an accepted of the pointer of no token", "grammar.productions.1", `"accepted": []`, `"accepted": [""]`},
		{"an accepted that is the empty token", "rfc-examples.section-5.4", `"accepted": [""]`, `"accepted": []`},
		{"an accepted of a fragment, last of two", "fragment-escapes.length-2.20", `"accepted": ["1", ""]`,
			`"accepted": ["1", "x"]`},
		{"an accepted that is no list of strings", "grammar.productions.5", `"accepted": ["a"]`, `"accepted": [1]`},
		{"a written that is the last character", "escapes.length-3.44", `"written": "/0//"`, `"written": "/0//x"`},
		{"a written that is another spelling", "percent-utf8.well-formed.2", `"written": "/%C2%80"`,
			`"written": "/%c2%80"`},
		{"a written that is what was read", "percent-utf8.well-formed.2", `"written": "/%C2%80"`,
			`"written": "/%c2%80"`},
		{"a written of a value", "writes.pointer-character.40", `"written": "/'"`, `"written": "/%27"`},
		{"a written of a fragment value", "writes.fragment-character.1", `"written": "/%00"`, `"written": "/%0"`},
		{"a value, its token", "writes.pointer-character.40", `"value": ["'"]`, `"value": ["\""]`},
		{"an input", "first-fault.text.1", `"input": "/xy/~2z"`, `"input": "/xy/~0z"`},
		{"an input of octets", "octets.pointer.2", `"octets": "2f618062"`, `"octets": "2f616162"`},
		{"a format, fragment for pointer", "percent-utf8.well-formed.2", `"format": "fragment"`, `"format": "pointer"`},
		{"a token's array_index", "array-index.character.60", `"array_index": false`, `"array_index": true`},
		{"a token's after_last", "array-index.character.60", `"after_last": false`, `"after_last": true`},
		{"a token's value", "choice-array-index-bound.bound.3", `"value": 9007199254740991`, `"value": 9007199254740990`},
		{"a token's value dropped", "choice-array-index-bound.bound.14", `, "value": 4294967295`, ``},
		{"a token's value added", "choice-array-index-bound.bound.13", `"array_index": true`,
			`"array_index": true, "value": 1`},
		{"a token's value of 0 dropped", "array-index.character.49", `, "value": 0`, ``},
		{"a token's value of 0 added", "array-index.character.60", `"array_index": false`,
			`"array_index": false, "value": 0`},
		{"a token's after_last, beside the others", "choice-array-index-bound.bound.3", `"after_last": false`,
			`"after_last": true`},
	} {
		t.Run("failure/"+p.name, func(t *testing.T) {
			res := plantedHub(t, func(dir string) { inCase(t, dir, p.id, p.old, p.replacement) })
			if len(res.faults) != 0 {
				t.Errorf("the plant is a fault of the suite and no wrong answer: %v", res.faults)
			}
			if !slices.ContainsFunc(res.failures, func(f string) bool { return strings.HasPrefix(f, p.id+": ") }) {
				t.Errorf("the reader passed a wrong answer; failures %v", res.failures)
			}
			if len(res.failures) != 1 {
				t.Errorf("%d cases failed, want the one: %v", len(res.failures), res.failures)
			}
		})
	}
	for _, p := range []plant{
		{"a byte past ASCII", "grammar.productions.1", `"input": ""`, "\"input\": \"\u00e9\""},
		{"a null", "grammar.productions.1", `"accepted": []`, `"accepted": null`},
		{"a key the contract does not name", "grammar.productions.5", `"written"`, `"planted": 1, "written"`},
		{"a key of another case", "grammar.productions.5", `"written"`, `"Written"`},
		{"a format the hub does not list", "grammar.productions.5", `"format": "pointer"`, `"format": "uri"`},
		{"an id of another family", "grammar.productions.5", `{"id": "grammar.`, `{"id": "escapes.`},
		{"an id not of the form", "grammar.productions.5", `"grammar.productions.5"`, `"grammar.Productions.5"`},
		{"an index outside the text", "first-fault.text.1", `"index": 4`, `"index": 99`},
		{"an index below 0", "first-fault.text.1", `"index": 4`, `"index": -1`},
		{"an index that is no integer", "first-fault.text.1", `"index": 4`, `"index": 4.0`},
		{"an index past 2^53 - 1", "first-fault.text.1", `"index": 4`, `"index": 9007199254740992`},
		{"an index with an exponent", "first-fault.text.1", `"index": 4`, `"index": 4e0`},
		{"a reason the hub does not list", "first-fault.text.1", `"reason": "ESCAPE"`, `"reason": "END"`},
		{"a reason that the format does not list", "first-fault.text.1", `"reason": "ESCAPE"`, `"reason": "CHARACTER"`},
		{"a reason of the array index", "array-index.character.60", `"accepted": {"after_last": false, "array_index": false}`,
			`"refused": {"reason": "ESCAPE", "index": 0}`},
		{"a refusal with no index", "first-fault.text.1", `, "index": 4`, ``},
		{"a refusal of a value with an index", "choice-lone-surrogates.pointer-value.1", `"reason": "ENCODING"`,
			`"reason": "ENCODING", "index": 0`},
		{"an option the hub does not list", "choice-length-limit.pointer.set.1", `"max_length": 12`, `"length": 12`},
		{"an option that is no integer", "choice-length-limit.pointer.set.1", `"max_length": 12`, `"max_length": 12.5`},
		{"options of the array index", "array-index.character.60", `"format": "array-index"`,
			`"format": "array-index", "options": {"max_length": 1}`},
		{"a constraint no option sets", "choice-length-limit.pointer.set.1", `"options": {"max_length": 12, "min_length": 12}`,
			`"options": {"max_length": 12}`},
		{"a constraint of another format", "array-index.character.60", `"accepted": {"after_last": false, "array_index": false}`,
			`"refused": {"constraint": "max_length"}`},
		{"a refusal that is two", "first-fault.text.1", `"refused": {"reason": "ESCAPE", "index": 4}`,
			`"refused": {"reason": "ESCAPE", "index": 4, "constraint": "max_length"}`},
		{"a refusal of nothing", "first-fault.text.1", `"refused": {"reason": "ESCAPE", "index": 4}`, `"refused": {}`},
		{"options refused beside a text", "choice-length-limit.pointer.set.1", `"refused": {"constraint": "min_length"}`,
			`"refused": {"options": true}`},
		{"options refused as false", "choice-length-limit.pointer.refused.4", `"options": true`, `"options": false`},
		{"an array that holds no lone surrogate", "grammar.productions.5", `"input": "/a"`, `"input": [47, 97]`},
		{"a string that holds a lone surrogate", "grammar.productions.5", `"input": "/a"`, `"input": "/\ud800"`},
		{"an array that holds a surrogate pair", "choice-lone-surrogates.one.2", `"input": [47, 55296]`,
			`"input": [47, 55296, 56320]`},
		{"a code point past U+10FFFF", "choice-lone-surrogates.one.2", `"input": [47, 55296]`,
			`"input": [1114112, 55296]`},
		{"octets that are not lower-case base16", "octets.pointer.2", `"octets": "2f618062"`, `"octets": "2F618062"`},
		{"octets that are no base16", "octets.pointer.2", `"octets": "2f618062"`, `"octets": "2f61806"`},
		{"two of input and octets", "octets.pointer.2", `"octets"`, `"input": "/", "octets"`},
		{"two of refused and accepted", "grammar.productions.5", `"accepted": ["a"]`,
			`"refused": {"reason": "START", "index": 0}, "accepted": ["a"]`},
		{"a written beside a refusal", "first-fault.text.1", `"refused"`, `"written": "/", "refused"`},
		{"an accepted beside a value", "writes.pointer-character.40", `"written"`, `"accepted": ["'"], "written"`},
		{"no id", "grammar.productions.5", `{"id": "grammar.productions.5", `, `{`},
		{"no format", "grammar.productions.5", `"format": "pointer", `, ``},
		{"a format that lists no reason", "first-fault.text.1", `"format": "pointer"`, `"format": "array-index"`},
		{"a written where the format writes nothing", "array-index.character.60", `}}`, `}, "written": "0"}`},
		{"an accepted text with no written", "grammar.productions.5", `, "written": "/a"`, ``},
		{"an id twice", "grammar.productions.5", `"grammar.productions.5"`, `"grammar.productions.4"`},
	} {
		t.Run("fault/"+p.name, func(t *testing.T) {
			res := plantedHub(t, func(dir string) { inCase(t, dir, p.id, p.old, p.replacement) })
			if len(res.faults) == 0 {
				t.Errorf("the reader passed a fault of the suite; failures %v", res.failures)
			}
		})
	}
}

// A fault of the directory or the file as a whole, and a suite that is not the one that was pinned.
func TestAPlantedFaultOfTheSuiteFailsTheReader(t *testing.T) {
	cases := func(dir string) string { return filepath.Join(dir, "grammar.json") }
	for name, edit := range map[string]func(t *testing.T, dir string){
		"a family that is not the file's": func(t *testing.T, dir string) {
			rewrite(t, cases(dir), `{"family": "grammar"`, `{"family": "grammer"`)
		},
		"a key of the file that the contract does not name": func(t *testing.T, dir string) {
			rewrite(t, cases(dir), `{"family": "grammar"`, `{"planted": 1, "family": "grammar"`)
		},
		"a file that lacks its cases": func(t *testing.T, dir string) {
			rewrite(t, cases(dir), `"cases"`, `"kases"`)
		},
		"a directory whose name ends in .json": func(t *testing.T, dir string) {
			if err := os.Mkdir(filepath.Join(dir, "planted.json"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"a link whose name ends in .json": func(t *testing.T, dir string) {
			if err := os.Symlink("grammar.json", filepath.Join(dir, "planted.json")); err != nil {
				t.Skip("no link here:", err) // Windows, which CI does not run.
			}
		},
		"a byte order mark": func(t *testing.T, dir string) {
			raw, err := os.ReadFile(cases(dir))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cases(dir), append([]byte("\xef\xbb\xbf"), raw...), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"a version of the case format that is not read": func(t *testing.T, dir string) {
			rewrite(t, filepath.Join(dir, "README.md"), "version 2 of the case format.", "version 3 of the case format.")
		},
		"a README that states no version": func(t *testing.T, dir string) {
			rewrite(t, filepath.Join(dir, "README.md"), "The cases are written to version 2", "The cases are written for 2")
		},
	} {
		t.Run(name, func(t *testing.T) {
			var res *result
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("the reader panicked: %v", r)
					}
				}()
				res = plantedHub(t, func(dir string) { edit(t, dir) })
			}()
			if len(res.faults) == 0 {
				t.Errorf("the reader passed a fault of the suite")
			}
		})
	}
	t.Run("count/a file of no case", func(t *testing.T) {
		res := plantedHub(t, func(dir string) {
			raw := `{"family": "planted", "about": "Nothing.", "cases": [` + "\n]}\n"
			if err := os.WriteFile(filepath.Join(dir, "planted.json"), []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if len(res.faults) != 0 || len(countsFault(res)) == 0 {
			t.Errorf("a file of no case: faults %v, counts %v", res.faults, countsFault(res))
		}
	})
	t.Run("count/a file gone", func(t *testing.T) {
		res := plantedHub(t, func(dir string) {
			if err := os.Remove(filepath.Join(dir, "grammar.json")); err != nil {
				t.Fatal(err)
			}
		})
		if len(countsFault(res)) == 0 {
			t.Error("a suite without a family passed")
		}
	})
	t.Run("count/a case gone", func(t *testing.T) {
		res := plantedHub(t, func(dir string) {
			raw, err := os.ReadFile(cases(dir))
			if err != nil {
				t.Fatal(err)
			}
			lines := slices.Delete(strings.Split(string(raw), "\n"), 2, 3)
			if err := os.WriteFile(cases(dir), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if len(countsFault(res)) == 0 {
			t.Error("a suite with a case less passed")
		}
	})
	t.Run("count/the last case gone", func(t *testing.T) {
		res := plantedHub(t, func(dir string) {
			raw, err := os.ReadFile(filepath.Join(dir, "writes.json"))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(raw), "\n")
			last := len(lines) - 3 // Before the closing "]}" and the line feed.
			lines[last-1] = strings.TrimSuffix(lines[last-1], ",")
			lines = slices.Delete(lines, last, last+1)
			if err := os.WriteFile(filepath.Join(dir, "writes.json"), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if len(res.faults) != 0 || len(countsFault(res)) == 0 {
			t.Errorf("a suite with its last case gone: faults %v, counts %v", res.faults, countsFault(res))
		}
	})
	t.Run("count/a case of a lone surrogate gone, which the declaration marks", func(t *testing.T) {
		res := plantedHub(t, func(dir string) {
			raw, err := os.ReadFile(filepath.Join(dir, "choice-lone-surrogates.json"))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(raw), "\n")
			lines = slices.DeleteFunc(lines, func(line string) bool { return strings.Contains(line, `"id": "choice-lone-surrogates.pointer-value.`) })
			if err := os.WriteFile(filepath.Join(dir, "choice-lone-surrogates.json"), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if len(countsFault(res)) == 0 {
			t.Error("a suite of no case that the ENCODING declaration marks passed")
		}
	})
}

func rewrite(t *testing.T, path, old, replacement string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("%s holds no %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
