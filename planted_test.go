package httpfield_test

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
	src := filepath.Join(hubDirectory(t, hubName, hubVariable), "conformance", "cases")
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
// case can state has one: the format, the options, the input, the octets, the type, the subtype,
// the suffix, the first, a middle and the last parameter's name and value, the written text, the
// reason, a reason that names no index, the index, the constraint, and the verdict of each format.
// The reader is judgeHub, as it is for the suite, and it must fail the very case, and read the copy
// without a fault.
func TestAPlantedWrongAnswerFailsTheReader(t *testing.T) {
	control := plantedHub(t, func(string) {})
	if len(control.failures) != 0 || len(control.faults) != 0 || len(countsFault(control)) != 0 {
		t.Fatalf("the copy fails before anything is planted: %v %v %v", control.failures, control.faults, countsFault(control))
	}
	const three = "rfc-examples.example.25"
	for _, p := range []plant{
		{"a type", three, `"type": "message"`, `"type": "messagf"`},
		{"a type that is not in lower case", "rfc-examples.example.2", `"type": "text"`, `"type": "Text"`},
		{"a subtype", three, `"subtype": "partial"`, `"subtype": "partiam"`},
		{"a suffix", "rfc-examples.example.44", `"suffix": "json"`, `"suffix": "jsom"`},
		{"a suffix that is absent", "rfc-examples.example.44", `"suffix": "json", `, ``},
		{"a suffix that is added", "rfc-examples.example.4", `"subtype": "html"`, `"subtype": "html", "suffix": ""`},
		{"the first parameter's name", three, `"id": "ABC@host.com", "number"`, `"ie": "ABC@host.com", "number"`},
		{"the first parameter's value", three, `"id": "ABC@host.com"`, `"id": "ABC@host.cod"`},
		{"a middle parameter's name", three, `"number": "1"`, `"numbes": "1"`},
		{"a middle parameter's value", three, `"number": "1"`, `"number": "2"`},
		{"the last parameter's name", three, `"total": "2"}`, `"totam": "2"}`},
		{"the last parameter's value", three, `"total": "2"}`, `"total": "3"}`},
		{"a parameter more", three, `"total": "2"}`, `"total": "2", "z": "1"}`},
		{"a parameter less", three, `"id": "ABC@host.com", `, ``},
		{"a name not in lower case", three, `"id": "ABC@host.com"`, `"Id": "ABC@host.com"`},
		{"a value read from a quoted pair", "quoted.pair.10", `"a": "x\ty"`, `"a": "x\\ty"`},
		{"a charset value that is not in lower case", "rfc-examples.example.4", `"charset": "utf-8"`, `"charset": "UTF-8"`},
		{"a written that is the last parameter", three, `;total=2"`, `;total=3"`},
		{"a written that is the first character", three, `"written": "message`, `"written": "Message`},
		{"a written that is another order", "rfc-examples.example.4", `"written": "text/html;charset=utf-8"`,
			`"written": "text/html; charset=utf-8"`},
		{"a written that is quoted", "quoted.pair.10", `"written": "text/plain;a=\"x\ty\""`,
			`"written": "text/plain;a=\"x\\ty\""`},
		{"an input", three, `total=2`, `total=3`},
		{"an input of octets", "no-utf8.added.2", `"octets": "61bf`, `"octets": "6161`},
		{"an accepted with a member the hub does not list", "rfc-examples.example.4", `"type": "text"}`, `"type": "text", "q": 1}`},
		{"a verdict, accepted for refused", "rfc-examples.example.4",
			`"accepted": {"parameters": {"charset": "utf-8"}, "subtype": "html", "type": "text"}, "written": "text/html;charset=utf-8"`,
			`"refused": {"reason": "TYPE_LENGTH", "index": 0}`},
		{"a verdict, refused for accepted", "no-utf8.alone.1", `"refused": {"reason": "NO_SLASH"}`,
			`"accepted": {"parameters": {}, "subtype": "b", "type": "a"}, "written": "a/b"`},
		{"a verdict of a name, false for true", "restricted-names.later.34", `"accepted": true`, `"accepted": false`},
		{"options refused that make a parser, a list", "host-patterns.refused.1", `["te\u017ft"]`, `["text"]`},
		{"options refused that make a parser, a length", "choice-length-limit.refused.3", `"max_length": 0`, `"max_length": 1`},
		{"a verdict of a name, true for a name that is none", "restricted-names.later.30", `"accepted": false`, `"accepted": true`},
		{"a verdict of a name, true for false", "names.no-slash.2", `"refused": {"reason": "NO_SLASH"}`,
			`"accepted": {"parameters": {}, "subtype": "b", "type": "a"}, "written": "a/b"`},
		{"a reason", "no-utf8.added.2", `"reason": "TYPE_CHARACTER"`, `"reason": "SUBTYPE_CHARACTER"`},
		{"a reason that is the first of two faults", "first-fault.order.22", `"reason": "NO_SLASH"`, `"reason": "PARAMETER_NAME"`},
		{"a reason of the last in the list", "parameters.repeated-among-many.5", `"reason": "DUPLICATE_PARAMETER"`,
			`"reason": "NO_VALUE"`},
		{"a reason that names no index, given one", "no-utf8.alone.1", `"reason": "NO_SLASH"`,
			`"reason": "NO_SLASH", "index": 0`},
		{"a reason that names an index, given none", "no-utf8.added.2", `, "index": 1`, ``},
		{"an index of octets", "no-utf8.added.3", `"index": 2`, `"index": 3`},
		{"an index, one less", "no-utf8.added.3", `"index": 2`, `"index": 1`},
		{"an index at the end of the text", "parameters.repeated-among-many.5", `"index": 251`, `"index": 250`},
		{"an index at the end of a text beyond ASCII, in code points", "beyond-ascii.where.30", `"index": 14`, `"index": 15`},
		{"a constraint", "choice-length-limit.set.1", `"constraint": "min_length"`, `"constraint": "max_length"`},
		{"a constraint of a value, types for suffixes", "options.admits.105", `"constraint": "suffixes"`, `"constraint": "types"`},
		{"a constraint of a value, suffixes for types", "options.admits.97", `"constraint": "types"`, `"constraint": "suffixes"`},
		{"a constraint of a value, types for allow_parameters", "options.admits.98", `"constraint": "allow_parameters"`,
			`"constraint": "types"`},
		{"an option that is the first of two", "choice-length-limit.set.1", `"max_length": 13`, `"max_length": 12`},
		{"an option that is the last of two", "choice-length-limit.set.1", `"min_length": 13`, `"min_length": 14`},
		{"an option allow_parameters", "options.admits.12", `"allow_parameters": false`, `"allow_parameters": true`},
		{"a list of types, its first", "options.admits.38", `["Text", "image"]`, `["application", "image"]`},
		{"a list of types, its last", "options.admits.38", `["Text", "image"]`, `["Text", "application"]`},
		{"a list of suffixes", "options.admits.71", `["JSON"]`, `["XML"]`},
		{"a verdict of a tchar", "tchars.ascii.34", `"accepted": true`, `"accepted": false`},
		{"a verdict of an ows-char", "ows-chars.ascii.1", `"accepted": false`, `"accepted": true`},
		{"a verdict of a token", "tokens.token-first.34", `"accepted": true`, `"accepted": false`},
		{"the end of a token", "token-runs.end-later.1", `"accepted": 2`, `"accepted": 3`},
		{"the start of a token", "token-runs.start-later.1", `"accepted": 3`, `"accepted": 2`},
		{"the start of whitespace", "ows-runs.start-later.1", `"accepted": 3`, `"accepted": 4`},
		{"a quoted string's text", "quoted-strings.alone.10", `"accepted": "\t"`, `"accepted": " "`},
		{"a quoted string's index", "quoted-strings.inside.1", `"index": 2`, `"index": 1`},
		{"a field value's reason", "field-values.later.1", `"reason": "CR_LF_OR_NUL"`, `"reason": "CONTROL"`},
		{"a field value's text", "field-values.later.10", `"accepted": "x\tx"`, `"accepted": "x x"`},
		{"a token or quoted string written", "token-or-quoted-strings.inside.10", `"written": "\"x\ty\""`,
			`"written": "x\ty"`},
		{"a value no quoted string writes, written", "token-or-quoted-strings.inside.1",
			`"refused": {"reason": "QUOTED_CHARACTER"}`, `"written": "\"x\u0000y\""`},
		{"a list element's end", "list-elements.rfc.3", `{"from": 7, "to": 10}`, `{"from": 7, "to": 9}`},
		{"a list element more", "list-elements.rfc.1", `{"from": 4, "to": 7}]`, `{"from": 4, "to": 7}, {"from": 7, "to": 7}]`},
		{"a range's weight", "accept-lists.rfc.1", `"weight": 200`, `"weight": 20`},
		{"a range's parameter", "accept-lists.rfc.3", `{"format": "flowed"}`, `{"format": "Flowed"}`},
		{"a range's type", "ranges-alone.forms.1", `"type": "*"`, `"type": "a"`},
		{"a range's reason", "ranges-alone.reasons.3", `"reason": "TYPE_LENGTH"`, `"reason": "NO_SLASH"`},
		{"a field's reason's index", "accept-qvalues.every.1", `"index": 6`, `"index": 5`},
		{"a field's length", "choice-accept-length.set.13", `"min_length": 13`, `"min_length": 12`},
		{"a field's canonical text", "choice-accept-text.spelling.1", `"accepted": "text/html"`, `"accepted": "TEXT/HTML"`},
		{"a field's weight of a type", "accept-weights.rfc.2", `"written": "200"`, `"written": "1000"`},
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
		{"a format, restricted-name for media-type", "rfc-examples.example.4", `"format": "media-type"`,
			`"format": "restricted-name"`},
		{"a format, media-type for restricted-name", "restricted-names.later.34", `"format": "restricted-name"`,
			`"format": "media-type"`},
		{"a byte past ASCII", "rfc-examples.example.4", `"input": "text`, "\"input\": \"t\u00e9xt"},
		{"a null", "rfc-examples.example.4", `"parameters": {"charset"`, `"parameters": null, "x": {"charset"`},
		{"a key the contract does not name", "rfc-examples.example.4", `"written"`, `"planted": 1, "written"`},
		{"a key of another case", "rfc-examples.example.4", `"written"`, `"Written"`},
		{"a format the hub does not list", "rfc-examples.example.4", `"format": "media-type"`, `"format": "uri"`},
		{"an id of another family", "rfc-examples.example.4", `{"id": "rfc-examples.`, `{"id": "quoted.`},
		{"an id not of the form", "rfc-examples.example.4", `"rfc-examples.example.4"`, `"rfc-examples.Example.4"`},
		{"an index outside the text", "no-utf8.added.3", `"index": 2`, `"index": 99`},
		{"an index of octets past the end", "no-utf8.added.3", `"index": 2`, `"index": 21`},
		{"an index of code points past the end, in octets", "beyond-ascii.where.30", `"index": 14`, `"index": 16`},
		{"an index below 0", "no-utf8.added.3", `"index": 2`, `"index": -1`},
		{"an index that is no integer", "no-utf8.added.3", `"index": 2`, `"index": 2.0`},
		{"an index past 2^53 - 1", "no-utf8.added.3", `"index": 2`, `"index": 9007199254740992`},
		{"an index with an exponent", "no-utf8.added.3", `"index": 2`, `"index": 2e0`},
		{"a reason the hub does not list", "no-utf8.added.3", `"reason": "SUBTYPE_CHARACTER"`, `"reason": "SUBTYPE_END"`},
		{"a reason of the restricted-name", "restricted-names.later.34", `"accepted": true`,
			`"refused": {"reason": "TYPE_LENGTH", "index": 0}`},
		{"an option the hub does not list", "choice-length-limit.set.1", `"max_length": 13`, `"length": 13`},
		{"an option that is no integer", "choice-length-limit.set.1", `"max_length": 13`, `"max_length": 13.5`},
		{"an option of the restricted-name", "restricted-names.later.34", `"format": "restricted-name"`,
			`"format": "restricted-name", "options": {"max_length": 1}`},
		{"a constraint no option sets", "choice-length-limit.set.1", `"options": {"max_length": 13, "min_length": 13}`,
			`"options": {"max_length": 13}`},
		{"a refusal that is two", "no-utf8.added.3", `"refused": {"reason": "SUBTYPE_CHARACTER", "index": 2}`,
			`"refused": {"reason": "SUBTYPE_CHARACTER", "index": 2, "constraint": "max_length"}`},
		{"a refusal of nothing", "no-utf8.added.3", `"refused": {"reason": "SUBTYPE_CHARACTER", "index": 2}`, `"refused": {}`},
		{"options refused beside a text", "choice-length-limit.set.1", `"refused": {"constraint": "min_length"}`,
			`"refused": {"options": true}`},
		{"options refused where they make a parser", "options.admits.12", `"refused": {"constraint": "allow_parameters"}`,
			`"refused": {"options": true}`},
		{"options refused as false", "choice-length-limit.refused.1", `"options": true`, `"options": false`},
		{"an array that holds no lone surrogate", "rfc-examples.example.4", `"input": "text/html;charset=UTF-8"`,
			`"input": [116]`},
		{"a string that holds a lone surrogate", "rfc-examples.example.4", `"input": "text`, `"input": "\ud800text`},
		{"a code point past U+10FFFF", "choice-length-limit.lone-surrogate.1", `55296`, `1114112`},
		{"octets that are not lower-case base16", "no-utf8.added.2", `"octets": "61bf`, `"octets": "61BF`},
		{"octets that are no base16", "no-utf8.added.2", `"octets": "61bf2f622b633b20643d65203b663d22675c6822"`,
			`"octets": "61bf2f622b633b20643d65203b663d22675c682"`},
		{"two of input and octets", "no-utf8.added.2", `"octets"`, `"input": "/", "octets"`},
		{"two of refused and accepted", "rfc-examples.example.4", `"accepted"`,
			`"refused": {"reason": "NO_SLASH"}, "accepted"`},
		{"a written beside a refusal", "no-utf8.added.2", `"refused"`, `"written": "/", "refused"`},
		{"an accepted beside a value", "rfc-examples.example.4", `"input": "text/html;charset=UTF-8"`,
			`"value": {"type": "a"}`},
		{"no id", "rfc-examples.example.4", `{"id": "rfc-examples.example.4", `, `{`},
		{"no format", "rfc-examples.example.4", `"format": "media-type", `, ``},
		{"a written where the format writes nothing", "restricted-names.later.34", `"accepted": true`,
			`"accepted": true, "written": "x!"`},
		{"an accepted media type with no written", "rfc-examples.example.4", `, "written": "text/html;charset=utf-8"`, ``},
		{"an id twice", "rfc-examples.example.4", `"rfc-examples.example.4"`, `"rfc-examples.example.3"`},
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
	cases := func(dir string) string { return filepath.Join(dir, "rfc-examples.json") }
	for name, edit := range map[string]func(t *testing.T, dir string){
		"a family that is not the file's": func(t *testing.T, dir string) {
			rewrite(t, cases(dir), `{"family": "rfc-examples"`, `{"family": "rfc-exampl3s"`)
		},
		"a key of the file that the contract does not name": func(t *testing.T, dir string) {
			rewrite(t, cases(dir), `{"family": "rfc-examples"`, `{"planted": 1, "family": "rfc-examples"`)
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
			if err := os.Symlink("rfc-examples.json", filepath.Join(dir, "planted.json")); err != nil {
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
			if err := os.Remove(filepath.Join(dir, "rfc-examples.json")); err != nil {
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
			raw, err := os.ReadFile(filepath.Join(dir, "rfc-examples.json"))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(raw), "\n")
			last := len(lines) - 3 // Before the closing "]}" and the line feed.
			lines[last-1] = strings.TrimSuffix(lines[last-1], ",")
			lines = slices.Delete(lines, last, last+1)
			if err := os.WriteFile(filepath.Join(dir, "rfc-examples.json"), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if len(res.faults) != 0 || len(countsFault(res)) == 0 {
			t.Errorf("a suite with its last case gone: faults %v, counts %v", res.faults, countsFault(res))
		}
	})
	t.Run("count/a case of a lone surrogate gone, which the declaration marks", func(t *testing.T) {
		res := plantedHub(t, func(dir string) {
			raw, err := os.ReadFile(filepath.Join(dir, "choice-length-limit.json"))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(raw), "\n")
			lines = slices.DeleteFunc(lines, func(line string) bool { return strings.Contains(line, `"id": "choice-length-limit.lone-surrogate.`) })
			if err := os.WriteFile(filepath.Join(dir, "choice-length-limit.json"), []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		if len(countsFault(res)) == 0 {
			t.Error("a suite of no case that the lone_surrogates declaration marks passed")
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
