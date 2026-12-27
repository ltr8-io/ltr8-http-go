package httpfield_test

import (
	"encoding/json"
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

	httpfield "ltr8.io/http"
)

const hubName = "ltr8-http"
const hubVariable = "LTR8_HUB_HTTP"

var mediaTypeReasons = []string{"NO_SLASH", "MEDIA_RANGE", "TYPE_LENGTH", "TYPE_CHARACTER", "SUBTYPE_LENGTH",
	"SUBTYPE_CHARACTER", "TRAILING_WHITESPACE", "SEPARATOR", "PARAMETER_NAME", "UNCLOSED_QUOTE", "QUOTED_PAIR",
	"QUOTED_CHARACTER", "NO_VALUE", "DUPLICATE_PARAMETER"}

var formats = map[string]suiteFormat{
	"media-type": {
		options:     []string{"min_length", "max_length", "allow_parameters", "types", "suffixes"},
		reasons:     mediaTypeReasons,
		constraints: []string{"min_length", "max_length", "allow_parameters", "types", "suffixes"},
		defaults:    []string{"max_length"},
		indexed:     false, // NO_SLASH names no position, which wantIndexed holds.
		writes:      true,
	},
	"restricted-name": {},
	"tchar":           {},
	"ows-char":        {},
	"token":           {},
	"field-name":      {},
	"token-end":       {},
	"token-start":     {},
	"ows-end":         {},
	"ows-start":       {},
	"quoted-string": {
		reasons: []string{"NO_OPENING_QUOTE", "UNCLOSED_QUOTE", "QUOTED_PAIR", "QUOTED_CHARACTER", "AFTER_CLOSING_QUOTE"},
		indexed: true,
	},
	"token-or-quoted-string": {reasons: []string{"QUOTED_CHARACTER"}, writes: true},
	"field-value": {
		reasons: []string{"LEADING_WHITESPACE", "CR_LF_OR_NUL", "CONTROL", "BEYOND_ASCII", "TRAILING_WHITESPACE"},
		indexed: true,
	},
	"list-elements": {},
	"media-range": {
		options: []string{"min_length", "max_length"}, reasons: acceptReasons,
		constraints: []string{"min_length", "max_length"}, defaults: []string{"max_length"}, indexed: true,
	},
	"accept": {
		options: []string{"min_length", "max_length"}, reasons: acceptReasons,
		constraints: []string{"min_length", "max_length"}, defaults: []string{"max_length"}, indexed: true,
	},
	"accept-text":   {},
	"accept-weight": {writes: true},
}

var acceptReasons = []string{"NO_SLASH", "TYPE_LENGTH", "TYPE_CHARACTER", "SUBTYPE_LENGTH", "SUBTYPE_CHARACTER",
	"TRAILING_WHITESPACE", "SEPARATOR", "PARAMETER_NAME", "UNCLOSED_QUOTE", "QUOTED_PAIR", "QUOTED_CHARACTER",
	"NO_VALUE", "DUPLICATE_PARAMETER", "WEIGHT"}

// The cases of the suite at the commit that scripts/fetch-references.sh pins, by family and by
// format, as the hub's README counts them. A moved pin changes them, and shows here what it brings.
var wantCases = map[string]int{
	"accept-first-fault": 279, "accept-lists": 1447, "accept-names": 1019, "accept-parameters": 1079,
	"accept-qvalues": 2266, "accept-sampled": 271, "accept-weights": 262, "beyond-ascii": 169,
	"choice-accept-length": 120, "choice-accept-text": 41, "choice-canonical-text": 32,
	"choice-field-obs-text": 239, "choice-length-limit": 97, "choice-obs-text": 64, "field-octets": 112,
	"field-sampled": 305, "field-values": 803, "first-fault": 39, "host-patterns": 75, "list-elements": 1231,
	"media-ranges": 24, "module-tables": 49, "names": 543, "no-utf8": 274, "options": 187, "ows-chars": 382,
	"ows-runs": 542, "parameters": 636, "quoted-strings": 1037, "quoted": 280, "ranges-alone": 793,
	"restricted-names": 326, "rfc-examples": 64, "sampled": 300, "tchars": 382,
	"token-or-quoted-strings": 340, "token-runs": 542, "tokens": 1272,
}

const (
	wantCasesTotal = 17923
	// wantLoneSurrogates is the cases of the capability this port declares that it lacks: a Go
	// string is bytes, and a lone surrogate has none.
	wantLoneSurrogates = 385
	// wantOctets is the cases of the capability this port has, which the one read of a string
	// serves, since a Go string holds any octets. They are run, and their number is asserted.
	wantOctets = 471
	// wantQuotedCharacter is the cases of the writer's reason that this port has, since a Go string
	// holds any control and any octet: the values that no quoted string can write, run.
	wantQuotedCharacter = 164
	// wantNegative is the cases that state an option below 0, which this port's int64 holds, and
	// refuses: two of a media type and four of Accept, run and not skipped.
	wantNegative = 6
	// wantUnholdable is the cases whose options an int of this platform cannot hold: none, since no
	// number of the suite is beyond 8,193 and an int of 32 bits holds it.
	wantUnholdable = 0
)

// The port's declarations of what it lacks, which docs/differences.md of the hub states.
var declared = []string{"lone_surrogates"}

type result struct {
	files, cases, run, passed, unholdable, negative, octets int
	skipped                                                 int
	marked                                                  map[string]int // Cases a capability marks.
	perFamily, perFormat                                    map[string]int
	failures                                                []string
	faults                                                  []string
}

// wantFormats is the cases by format. The hub's README does not count them, and a family may hold
// both, so this port counts them itself.
var wantFormats = map[string]int{
	"accept": 6423, "accept-text": 41, "accept-weight": 262, "field-name": 664, "field-value": 1086,
	"list-elements": 1231, "media-range": 851, "media-type": 2806, "ows-char": 382, "ows-end": 271,
	"ows-start": 271, "quoted-string": 1309, "restricted-name": 353, "tchar": 382, "token": 664,
	"token-end": 271, "token-or-quoted-string": 385, "token-start": 271,
}

// marks says which capabilities of the suite a case marks, by its content as the contract says.
func marks(c suiteCase) (names []string) {
	if c.ofOctets {
		names = append(names, "octets")
	}
	if c.loneSurrogate {
		names = append(names, "lone_surrogates")
	}
	if c.value != nil && c.reason == "QUOTED_CHARACTER" {
		names = append(names, "QUOTED_CHARACTER")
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
	hub := hubDirectory(t, hubName, hubVariable)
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
	t.Logf("%d files, %d cases: %d ran, %d passed, %d skipped for lone_surrogates (%d of octets and %d of "+
		"QUOTED_CHARACTER run)", res.files, res.cases, res.run, res.passed, res.skipped, res.octets,
		res.marked["QUOTED_CHARACTER"])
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
	if want := map[string]int{"octets": wantOctets, "lone_surrogates": wantLoneSurrogates,
		"QUOTED_CHARACTER": wantQuotedCharacter}; !maps.Equal(res.marked, want) {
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
		families[strings.Replace(m[1], "restricted-names", "restricted-names", 1)], _ = strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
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
	want := map[string]int{"octets": wantOctets, "lone_surrogates": wantLoneSurrogates,
		"QUOTED_CHARACTER": wantQuotedCharacter}
	if !maps.Equal(capabilities, want) {
		t.Errorf("the README's capabilities:\n got %v\nwant %v", capabilities, want)
	}
}

// The suite is the commit that the script pins, unless a directory is named to try a change to the
// suite before it is pinned.
func TestTheSuiteIsAtItsPin(t *testing.T) {
	if os.Getenv(hubVariable) != "" {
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
	dir := hubDirectory(t, hubName, hubVariable)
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
	t.Setenv(hubVariable, "")
	t.Chdir(t.TempDir())
	if dir, err := findHub(hubName, hubVariable); err == nil || dir != "" ||
		!strings.Contains(err.Error(), "fetch-references.sh fetches it") {
		t.Errorf("a suite that is not fetched is %q, %v", dir, err)
	}
	var seen recorder
	if got := hubDirectory(&seen, hubName, hubVariable); got != "" || seen.failed != 1 || seen.skipped != 0 {
		t.Errorf("hubDirectory gives %q, fails %d times and skips %d, want none, once and never",
			got, seen.failed, seen.skipped)
	}
	t.Setenv(hubVariable, empty)
	if dir, err := findHub(hubName, hubVariable); err != nil || dir != empty {
		t.Errorf("a named checkout is %q, %v", dir, err)
	}
}

// recorder is a failer that keeps what it is told, so that a test can see that hubDirectory fails
// and does not skip.
type recorder struct{ failed, skipped int }

func (*recorder) Helper()        {}
func (r *recorder) Fatal(...any) { r.failed++ }
func (r *recorder) Skip(...any)  { r.skipped++ }

// optionsOf reads a case's options. A number that an int64 cannot hold is not made, and the case is
// then one whose format cannot be asked for: the type refuses it. A list is the list of the case,
// of strings, which the case may state as code points.
func optionsOf(c suiteCase) (options httpfield.MediaTypeOptions, unholdable, negative bool, err error) {
	for name, field := range map[string]**int64{"min_length": &options.MinLength, "max_length": &options.MaxLength} {
		raw, ok := c.options[name]
		if !ok {
			continue
		}
		var n int64
		if err := json.Unmarshal(raw, &n); err != nil {
			unholdable = true
			continue
		}
		negative = negative || n < 0
		*field = new(n)
	}
	if raw, ok := c.options["allow_parameters"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return options, false, false, err
		}
		options.AllowParameters = &b
	}
	for name, field := range map[string]*[]string{"types": &options.Types, "suffixes": &options.Suffixes} {
		raw, ok := c.options[name]
		if !ok {
			continue
		}
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return options, false, false, err
		}
		list := []string{}
		for _, item := range items {
			points, err := readText(item)
			if err != nil {
				return options, false, false, err
			}
			list = append(list, string(points))
		}
		*field = list
	}
	return options, unholdable, negative, nil
}

// withoutValueOptions is the case's options but those that name a constraint on the value.
func withoutValueOptions(o httpfield.MediaTypeOptions) httpfield.MediaTypeOptions {
	o.AllowParameters, o.Types, o.Suffixes = nil, nil, nil
	return o
}

// The pads that a range is read between: a read that strays past either end of its range reads a
// character that changes its answer, and one before it beyond ASCII and beyond the Basic
// Multilingual Plane makes an index counted from the range, or in another unit, wrong.
const padBefore, padAfter = "\U0001f600x;", "a\u00e9"

// A read is one entry point of the library for a format that a case is asked of, answering the
// media type, or the text read, and the error; a read that answers no error answers whether it
// read, and its error is a placeholder.
type read struct {
	by   string
	from int // Where the case's text begins in what the read is given, which a refusal's index adds.
	call func() (httpfield.MediaType, string, error)
	// quiet is a read with no error: a TryParse, or a check.
	quiet bool
	// text is whether the read answers the text as given, and no media type.
	text bool
}

var errQuiet = errors.New("a quiet read refused")

// readsOf are every read of a format that a case is asked of.
func readsOf(f *httpfield.MediaTypeFormat, name, text string) []read {
	padded := padBefore + text + padAfter
	from, to := len(padBefore), len(padBefore)+len(text)
	octets := []byte(padded)
	quiet := func(m httpfield.MediaType, ok bool) (httpfield.MediaType, string, error) {
		if !ok {
			return m, "", errQuiet
		}
		return m, "", nil
	}
	quietText := func(s string, ok bool) (httpfield.MediaType, string, error) {
		if !ok {
			return httpfield.MediaType{}, s, errQuiet
		}
		return httpfield.MediaType{}, s, nil
	}
	check := func(ok bool) (httpfield.MediaType, string, error) { return quietText("", ok) }
	media := func(m httpfield.MediaType, err error) (httpfield.MediaType, string, error) { return m, "", err }
	str := func(s string, err error) (httpfield.MediaType, string, error) { return httpfield.MediaType{}, s, err }
	// The value function makes the media type of the parts it is handed, by a read of them alone,
	// so that a value read so is the one Parse answers where the parts are where they stand.
	value := func(s string, a, b, slash, subtypeEnd int) httpfield.MediaType {
		big, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
		m, err := big.ParseRange(s, a, b)
		if err != nil || !big.WritableParts(s, a, b, slash, subtypeEnd) {
			panic(fmt.Sprintf("the value function is handed %q [%d, %d) %d %d", s, a, b, slash, subtypeEnd))
		}
		return m
	}
	return []read{
		{by: name + ".Parse", call: func() (httpfield.MediaType, string, error) { return media(f.Parse(text)) }},
		{by: name + ".ParseRange", from: from, call: func() (httpfield.MediaType, string, error) {
			return media(f.ParseRange(padded, from, to))
		}},
		{by: name + ".ParseBytes", from: from, call: func() (httpfield.MediaType, string, error) {
			return media(f.ParseBytes(octets, from, to))
		}},
		{by: name + ".TryParse", quiet: true, call: func() (httpfield.MediaType, string, error) { return quiet(f.TryParse(text)) }},
		{by: name + ".TryParseRange", quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quiet(f.TryParseRange(padded, from, to))
		}},
		{by: name + ".TryParseBytes", quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quiet(f.TryParseBytes(octets, from, to))
		}},
		{by: "ParseMediaTypeValue of " + name, call: func() (httpfield.MediaType, string, error) {
			return media(httpfield.ParseMediaTypeValue(f, text, value))
		}},
		{by: "ParseMediaTypeValueRange of " + name, from: from, call: func() (httpfield.MediaType, string, error) {
			return media(httpfield.ParseMediaTypeValueRange(f, padded, from, to, value))
		}},
		{by: "ParseMediaTypeValueBytes of " + name, from: from, call: func() (httpfield.MediaType, string, error) {
			return media(httpfield.ParseMediaTypeValueBytes(f, octets, from, to, value))
		}},
		{by: "TryParseMediaTypeValue of " + name, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quiet(httpfield.TryParseMediaTypeValue(f, text, value))
		}},
		{by: "TryParseMediaTypeValueRange of " + name, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quiet(httpfield.TryParseMediaTypeValueRange(f, padded, from, to, value))
		}},
		{by: "TryParseMediaTypeValueBytes of " + name, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quiet(httpfield.TryParseMediaTypeValueBytes(f, octets, from, to, value))
		}},
		{by: name + ".ParseString", text: true, call: func() (httpfield.MediaType, string, error) { return str(f.ParseString(text)) }},
		{by: name + ".ParseStringRange", text: true, from: from, call: func() (httpfield.MediaType, string, error) {
			return str(f.ParseStringRange(padded, from, to))
		}},
		{by: name + ".ParseStringBytes", text: true, from: from, call: func() (httpfield.MediaType, string, error) {
			return str(f.ParseStringBytes(octets, from, to))
		}},
		{by: name + ".TryParseString", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quietText(f.TryParseString(text))
		}},
		{by: name + ".TryParseStringRange", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quietText(f.TryParseStringRange(padded, from, to))
		}},
		{by: name + ".TryParseStringBytes", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return quietText(f.TryParseStringBytes(octets, from, to))
		}},
		{by: name + ".AppendString", text: true, call: func() (httpfield.MediaType, string, error) {
			out, err := f.AppendString([]byte(padBefore), text)
			if err != nil && string(out) != padBefore {
				return httpfield.MediaType{}, "", fmt.Errorf("a refused write wrote %q", out)
			}
			return httpfield.MediaType{}, strings.TrimPrefix(string(out), padBefore), err
		}},
		{by: name + ".Valid", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return check(f.Valid(text))
		}},
		{by: name + ".ValidRange", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return check(f.ValidRange(padded, from, to))
		}},
		{by: name + ".ValidBytes", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return check(f.ValidBytes(octets, from, to))
		}},
		{by: name + ".WritableString", text: true, quiet: true, call: func() (httpfield.MediaType, string, error) {
			return check(f.WritableString(text))
		}},
	}
}

// ask asks the library one case through every read it has: of StandardMediaType where the case
// has no option, and of a format made of the case's options. It says whether the case states an
// option that an int64 cannot hold, which the type refuses, and whether it states one below 0.
func ask(c suiteCase) (unholdable, negative bool, err error) {
	switch c.format {
	case "tchar", "ows-char", "token", "field-name", "token-end", "token-start", "ows-end", "ows-start",
		"quoted-string", "token-or-quoted-string", "field-value", "list-elements":
		return false, false, askField(c)
	case "media-range", "accept", "accept-text", "accept-weight":
		return askAccept(c)
	}
	options, unholdable, negative, err := optionsOf(c)
	if err != nil {
		return false, false, err
	}
	switch {
	case c.refusesOption:
		if unholdable {
			return true, negative, nil
		}
		format, err := httpfield.NewMediaTypeFormat(options)
		if err == nil {
			return false, negative, errors.New("the options make a format, and the case refuses them")
		}
		if _, ok := err.(*httpfield.MediaTypeSyntaxError); ok {
			return false, negative, fmt.Errorf("the refusal of options is a MediaTypeSyntaxError: %w", err)
		}
		if _, ok := err.(*httpfield.MediaTypeConstraintError); ok {
			return false, negative, fmt.Errorf("the refusal of options is a MediaTypeConstraintError: %w", err)
		}
		if format != nil {
			return false, negative, errors.New("a format beside the refusal of options")
		}
		return false, negative, nil
	case unholdable:
		return true, negative, errors.New("a case of an option no int64 holds does not refuse the options")
	case c.format == "restricted-name":
		var want bool
		if err := json.Unmarshal(c.accepted, &want); err != nil {
			return false, negative, err
		}
		if got := httpfield.ValidMediaTypeName(c.text); got != want {
			return false, negative, fmt.Errorf("ValidMediaTypeName answers %v", got)
		}
		return false, negative, nil
	case c.value != nil:
		return false, negative, errors.New("a case of a value, which the contract says no media type case holds")
	}
	format, err := httpfield.NewMediaTypeFormat(options)
	if err != nil {
		return false, negative, fmt.Errorf("the options are refused: %w", err)
	}
	var reads []read
	if len(c.options) == 0 {
		reads = append(reads, readsOf(httpfield.StandardMediaType, "StandardMediaType", c.text)...)
	}
	reads = append(reads, readsOf(format, "the format", c.text)...)
	var first httpfield.MediaType
	for i, r := range reads {
		got, text, err := r.call()
		if err := judge(c, r, options, got, text, err); err != nil {
			return false, negative, fmt.Errorf("%s: %w", r.by, err)
		}
		if i == 0 {
			first = got
		}
		if !r.quiet && !r.text && c.accepted != nil && (!got.Equal(first) || got.String() != first.String()) {
			return false, negative, fmt.Errorf("%s: reads %q, and Parse %q", r.by, got, first)
		}
	}
	if c.accepted != nil {
		if err := judgeAccepted(c, first, format); err != nil {
			return false, negative, err
		}
	}
	return false, negative, nil
}

// judge holds one read of a text to the case. A quiet read is held to the verdict, and a read of
// the text as given to the text itself.
func judge(c suiteCase, r read, options httpfield.MediaTypeOptions, got httpfield.MediaType, text string, err error) error {
	if r.quiet {
		if (err == nil) != (c.accepted != nil) {
			return fmt.Errorf("answers %v", err == nil)
		}
		if err == nil && r.text && text != "" && text != c.text {
			return fmt.Errorf("answers the text %q", text)
		}
		if err != nil && (got.String() != "" || text != "") {
			return errors.New("a value beside a refusal")
		}
		return nil
	}
	switch {
	case c.reason != "":
		refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
		if !ok {
			return fmt.Errorf("got %T %v, want a *MediaTypeSyntaxError for %s", err, err, c.reason)
		}
		want := c.index
		if want >= 0 {
			want += r.from
		}
		if string(refusal.Reason) != c.reason || refusal.Index != want {
			return fmt.Errorf("refused for %s at %d, want %s at %d", refusal.Reason, refusal.Index, c.reason, want)
		}
		if (c.reason == "NO_SLASH") != (refusal.Index == -1) {
			return fmt.Errorf("the index of %s is %d", refusal.Reason, refusal.Index)
		}
	case c.constraint != "":
		refusal, ok := err.(*httpfield.MediaTypeConstraintError)
		if !ok {
			return fmt.Errorf("got %T %v, want a *MediaTypeConstraintError for %s", err, err, c.constraint)
		}
		if string(refusal.Constraint) != camel(c.constraint) {
			return fmt.Errorf("refused by %s, want %s", refusal.Constraint, camel(c.constraint))
		}
		if err := judgeViolation(c, options); err != nil {
			return err
		}
	default:
		if err != nil {
			return fmt.Errorf("refused: %w", err)
		}
		if r.text && text != c.text {
			return fmt.Errorf("answers the text %q", text)
		}
		return nil
	}
	if got.String() != "" || text != "" {
		return errors.New("a value beside a refusal")
	}
	return nil
}

// judgeViolation asks the judgement of a value by the options, as the contract says: where the
// constraint is on the value, the text is read again without the options that judge the value, and
// the value is judged by all of them. A constraint on the text asks none.
func judgeViolation(c suiteCase, options httpfield.MediaTypeOptions) error {
	if c.constraint == "min_length" || c.constraint == "max_length" {
		return nil
	}
	reading, err := httpfield.NewMediaTypeFormat(withoutValueOptions(options))
	if err != nil {
		return fmt.Errorf("the options without those of the value are refused: %w", err)
	}
	value, err := reading.Parse(c.text)
	if err != nil {
		return fmt.Errorf("the text read with no option on the value is refused: %w", err)
	}
	whole, err := httpfield.NewMediaTypeFormat(options)
	if err != nil {
		return err
	}
	if got, ok := constraintOf(panicking{}, whole, value); !ok || string(got) != camel(c.constraint) {
		return fmt.Errorf("the write of the value read answers %q, %v, want %s", got, ok, camel(c.constraint))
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

func judgeAccepted(c suiteCase, got httpfield.MediaType, format *httpfield.MediaTypeFormat) error {
	var want struct {
		Type       string            `json:"type"`
		Subtype    string            `json:"subtype"`
		Parameters map[string]string `json:"parameters"`
		Suffix     *string           `json:"suffix"`
	}
	members, err := object(c.accepted, []string{"type", "subtype", "parameters"}, []string{"suffix"})
	if err != nil {
		return fmt.Errorf("accepted: %w", err)
	}
	if err := errors.Join(json.Unmarshal(members["type"], &want.Type), json.Unmarshal(members["subtype"], &want.Subtype)); err != nil {
		return err
	}
	// The parameters' values are text values, which may be code points; this port asks no such
	// case. A value of a lone surrogate is skipped before it is read.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(members["parameters"], &raw); err != nil {
		return err
	}
	want.Parameters = map[string]string{}
	for name, value := range raw {
		points, err := readText(value)
		if err != nil {
			return err
		}
		want.Parameters[name] = string(points)
	}
	if suffix, ok := members["suffix"]; ok {
		var s string
		if err := json.Unmarshal(suffix, &s); err != nil {
			return err
		}
		want.Suffix = &s
	}
	if c.written == nil {
		return errors.New("an accepted case that holds no written")
	}

	if got.Type() != want.Type || got.Subtype() != want.Subtype {
		return fmt.Errorf("type/subtype %q/%q, want %q/%q", got.Type(), got.Subtype(), want.Type, want.Subtype)
	}
	var names, values []string
	for name, value := range got.Parameters() {
		names, values = append(names, name), append(values, value)
	}
	if !slices.IsSorted(names) {
		return fmt.Errorf("the names are not in ascending order: %q", names)
	}
	have := map[string]string{}
	for i := range names {
		have[names[i]] = values[i]
	}
	if len(have) != len(names) || !maps.Equal(have, want.Parameters) {
		return fmt.Errorf("parameters %q, want %q", have, want.Parameters)
	}
	for name, value := range want.Parameters {
		for _, ask := range []string{name, strings.ToUpper(name)} {
			if v, ok := got.Parameter(ask); !ok || v != value {
				return fmt.Errorf("Parameter(%q) is %q, %v, want %q", ask, v, ok, value)
			}
		}
	}
	if v, ok := got.Parameter("no-such-name"); ok {
		return fmt.Errorf("Parameter of a name that is none answers %q", v)
	}
	suffix, ok := got.Suffix()
	if ok != (want.Suffix != nil) || want.Suffix != nil && suffix != *want.Suffix {
		return fmt.Errorf("Suffix answers %q, %v, want %v", suffix, ok, want.Suffix)
	}
	// The value is written by a format of the greatest bounds, by the format of the case, and by
	// its own writers, String and MarshalText, which are StandardMediaType's.
	greatest, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		return err
	}
	if out, err := greatest.Append([]byte(padBefore), got); err != nil || string(out) != padBefore+*c.written {
		return fmt.Errorf("Append writes %q, %v, want %q", out, err, *c.written)
	}
	if got.String() != *c.written {
		return fmt.Errorf("String writes %q, want %q", got.String(), *c.written)
	}
	if out, err := got.MarshalText(); (err == nil) != (len(*c.written) <= 1024) || err == nil && string(out) != *c.written {
		return fmt.Errorf("MarshalText writes %q, %v", out, err)
	}
	// The format of the case writes what it read, but where the canonical text is shorter than its
	// MinLength: the write rule's one exception.
	out, err := format.Append(nil, got)
	switch short := int64(len(*c.written)) < format.MinLength(); {
	case short && !isConstraint(err, httpfield.MediaTypeConstraintMinLength):
		return fmt.Errorf("the format of the case writes %q, %v, of a canonical text below its MinLength", out, err)
	case !short && (err != nil || string(out) != *c.written || !format.Writable(got)):
		return fmt.Errorf("the format of the case writes %q, %v", out, err)
	}
	// What is written is read again, under the case's maximum and no other option, as an equal
	// media type of one text.
	again, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: parserMax(c)})
	if err != nil {
		return err
	}
	back, err := again.Parse(*c.written)
	if err != nil || !back.Equal(got) || back.String() != got.String() {
		return fmt.Errorf("the text written reads again as %q, %v", back, err)
	}
	if v, bad := constraintOf(panicking{}, format, got); bad {
		return fmt.Errorf("the write of the value read is refused by %s", v)
	}
	return nil
}

// parserMax is the case's maximum length, so that a text written reads again.
func parserMax(c suiteCase) *int64 {
	raw, ok := c.options["max_length"]
	if !ok {
		return nil
	}
	var n int64
	if json.Unmarshal(raw, &n) != nil {
		return nil
	}
	return &n
}

// panicking is a testing.TB for a helper outside a test, which panics where a test would fail.
type panicking struct{ testing.TB }

func (panicking) Helper()                   {}
func (panicking) Fatalf(f string, a ...any) { panic(fmt.Sprintf(f, a...)) }
func (panicking) Fatal(a ...any)            { panic(fmt.Sprint(a...)) }

// The cases of a lone surrogate are not asked of this port, whose text is bytes, and which has
// none: the skips are the cases of the one capability, which its count holds.
func TestWhatIsSkippedIsWhatIsDeclared(t *testing.T) {
	hub := hubDirectory(t, hubName, hubVariable)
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
