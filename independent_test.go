package httpfield_test

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	httpfield "ltr8.io/http"
)

// This file is a second reading of a media type, written from the hub's contract and the RFCs'
// grammars and from nothing of the library: regular expressions of the ABNF for the verdict, and a
// reader of its own, which finds the first fault by the contract's order with the same expressions,
// for the reason and the index. The two readings and the library are compared over every short
// text of an alphabet that makes each fault, and over random texts.

const (
	reTchar   = "[!#$%&'*+\\-.^_`|~0-9A-Za-z]"
	reQdtext  = `[\t \x21\x23-\x5B\x5D-\x7E]`
	rePair    = `\\[\t \x21-\x7E]`
	reQuoted  = `"(?:` + reQdtext + `|` + rePair + `)*"`
	reParam   = reTchar + `+=(?:` + reTchar + `+|` + reQuoted + `)`
	reRName   = `[A-Za-z0-9][A-Za-z0-9!#$&\-^_.+]{0,126}`
	reWhole   = `^` + reRName + `/` + reRName + `(?:[ \t]*;[ \t]*(?:` + reParam + `)?)*\z`
	reNameRun = `^[A-Za-z0-9!#$&\-^_.+]*`
)

var (
	grammar    = regexp.MustCompile(reWhole)
	tcharRun   = regexp.MustCompile(`^` + reTchar + `*`)
	owsRun     = regexp.MustCompile(`^[ \t]*`)
	qdItem     = regexp.MustCompile(`^(?:` + reQdtext + `|` + rePair + `)`)
	pairOf     = regexp.MustCompile(`\\(.)`)
	notName    = regexp.MustCompile(`[^A-Za-z0-9!#$&\-^_.+]`)
	notFirst   = regexp.MustCompile(`^[^A-Za-z0-9]`)
	subtypeRun = regexp.MustCompile(`^[^; \t]*`)
	tokenOnly  = regexp.MustCompile(`^` + reTchar + `+$`)
)

// A reading is what the second reading answers of a text.
type reading struct {
	reason     string
	index      int
	typ, sub   string
	parameters [][2]string // In ascending order of the names.
	canonical  string
}

// secondName judges the type or the subtype that stands in name, whose first byte is at from.
func secondName(name string, from int, length, character string) (string, int) {
	if name == "" || points(name) > 127 {
		return length, from
	}
	if notFirst.MatchString(name) {
		return character, from
	}
	if loc := notName.FindStringIndex(name); loc != nil {
		return character, from + loc[0]
	}
	return "", 0
}

// second reads text by the contract's order.
func second(text string) reading { return secondUnder(text, false) }

// secondUnder reads text by the contract's order, and under refuse, the option RefuseParameters,
// refuses a parameter at its first character: whatever stands after a ";" and its spaces and tabs
// that is no ";".
func secondUnder(text string, refuse bool) reading {
	fail := func(reason string, index int) reading { return reading{reason: reason, index: index} }
	slash := strings.Index(text, "/")
	if slash < 0 {
		return fail("NO_SLASH", -1)
	}
	typ := text[:slash]
	rest := text[slash+1:]
	sub := subtypeRun.FindString(rest)
	switch {
	case typ == "*":
		return fail("MEDIA_RANGE", 0)
	case sub == "*":
		return fail("MEDIA_RANGE", slash+1)
	}
	if r, i := secondName(typ, 0, "TYPE_LENGTH", "TYPE_CHARACTER"); r != "" {
		return fail(r, i)
	}
	if r, i := secondName(sub, slash+1, "SUBTYPE_LENGTH", "SUBTYPE_CHARACTER"); r != "" {
		return fail(r, i)
	}
	pos := slash + 1 + len(sub)
	seen := map[string]bool{}
	var parameters [][2]string
	for {
		white := owsRun.FindString(text[pos:])
		after := pos + len(white)
		switch {
		case after == len(text) && white != "":
			return fail("TRAILING_WHITESPACE", pos)
		case after == len(text):
			return reading{typ: strings.ToLower(typ), sub: strings.ToLower(sub), parameters: sortedParameters(parameters)}
		case text[after] != ';':
			return fail("SEPARATOR", after)
		}
		pos = after + 1
		pos += len(owsRun.FindString(text[pos:]))
		if pos == len(text) {
			return reading{typ: strings.ToLower(typ), sub: strings.ToLower(sub), parameters: sortedParameters(parameters)}
		}
		if text[pos] == ';' {
			continue
		}
		if refuse {
			return fail("PARAMETER", pos)
		}
		name := tcharRun.FindString(text[pos:])
		at := pos
		pos += len(name)
		if name == "" || pos == len(text) || text[pos] != '=' {
			return fail("PARAMETER_NAME", pos)
		}
		pos++
		var value string
		switch {
		case pos < len(text) && text[pos] == '"':
			open := pos
			pos++
			var inner strings.Builder
			for {
				if item := qdItem.FindString(text[pos:]); item != "" {
					inner.WriteString(item)
					pos += len(item)
					continue
				}
				switch {
				case pos == len(text):
					return fail("UNCLOSED_QUOTE", open)
				case text[pos] == '"':
					pos++
				case text[pos] == '\\':
					return fail("QUOTED_PAIR", pos)
				default:
					return fail("QUOTED_CHARACTER", pos)
				}
				break
			}
			value = pairOf.ReplaceAllString(inner.String(), "$1")
		default:
			token := tcharRun.FindString(text[pos:])
			if token == "" {
				return fail("NO_VALUE", pos)
			}
			pos += len(token)
			value = token
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			return fail("DUPLICATE_PARAMETER", at)
		}
		seen[lower] = true
		if lower == "charset" {
			value = strings.ToLower(value)
		}
		parameters = append(parameters, [2]string{lower, value})
	}
}

func sortedParameters(p [][2]string) [][2]string {
	sort.Slice(p, func(i, j int) bool { return p[i][0] < p[j][0] })
	return p
}

// secondWritten writes a reading as the contract says.
func secondWritten(r reading) string {
	var b strings.Builder
	b.WriteString(r.typ + "/" + r.sub)
	for _, p := range r.parameters {
		b.WriteString(";" + p[0] + "=")
		if tokenOnly.MatchString(p[1]) {
			b.WriteString(p[1])
			continue
		}
		b.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p[1]) + `"`)
	}
	return b.String()
}

// secondSuffix is RFC 6839's suffix of a subtype.
func secondSuffix(sub string) (string, bool) {
	i := strings.LastIndex(sub, "+")
	if i < 0 {
		return "", false
	}
	return sub[i+1:], true
}

// refusing is the format of RefuseParameters alone.
var refusing = func() *httpfield.MediaTypeFormat {
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{RefuseParameters: true})
	if err != nil {
		panic(err)
	}
	return f
}()

// compareRefusing asks a format of RefuseParameters and the second reading under it the same text,
// and says where they part.
func compareRefusing(text string) error {
	if points(text) > 1024 {
		return nil
	}
	want := secondUnder(text, true)
	_, err := refusing.Parse(text)
	if refusing.Valid(text) != (err == nil) {
		return fmt.Errorf("under RefuseParameters Valid answers %v, and Parse %v", !(err == nil), err)
	}
	if want.reason == "" {
		if err != nil {
			return fmt.Errorf("under RefuseParameters refused: %w", err)
		}
		return nil
	}
	refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
	if !ok || string(refusal.Reason) != want.reason || refusal.Index != want.index {
		return fmt.Errorf("under RefuseParameters refused with %v, want %s at %d", err, want.reason, want.index)
	}
	return nil
}

// compare asks the library and the second reading the same text, with no option and under
// RefuseParameters, and says where they part.
func compare(text string) error {
	if err := compareRefusing(text); err != nil {
		return err
	}
	want := second(text)
	// The grammar does not know a name that repeats, which the contract adds and judges before what
	// follows it, so the grammar of a text refused for it says nothing.
	if g := grammar.MatchString(text); want.reason != "DUPLICATE_PARAMETER" && g != (want.reason == "") {
		return fmt.Errorf("the second reading answers %q, and the grammar says %v", want.reason, g)
	}
	if points(text) > 1024 {
		_, err := httpfield.StandardMediaType.Parse(text)
		if refusal, ok := err.(*httpfield.MediaTypeConstraintError); !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength {
			return fmt.Errorf("a text over the default is refused with %v", err)
		}
		return nil
	}
	got, err := httpfield.StandardMediaType.Parse(text)
	valid := httpfield.StandardMediaType.Valid(text)
	if valid != (want.reason == "") {
		return fmt.Errorf("Valid answers %v, want %q", valid, want.reason)
	}
	if want.reason != "" {
		refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
		if !ok || string(refusal.Reason) != want.reason || refusal.Index != want.index {
			return fmt.Errorf("refused with %v, want %s at %d", err, want.reason, want.index)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("refused: %w", err)
	}
	if got.Type() != want.typ || got.Subtype() != want.sub {
		return fmt.Errorf("type/subtype %q/%q, want %q/%q", got.Type(), got.Subtype(), want.typ, want.sub)
	}
	var have [][2]string
	for name, value := range got.Parameters() {
		have = append(have, [2]string{name, value})
	}
	if !slices.Equal(have, want.parameters) && (len(have) != 0 || len(want.parameters) != 0) {
		return fmt.Errorf("parameters %q, want %q", have, want.parameters)
	}
	for _, p := range want.parameters {
		if v, ok := got.Parameter(strings.ToUpper(p[0])); !ok || v != p[1] {
			return fmt.Errorf("Parameter(%q) is %q, %v, want %q", strings.ToUpper(p[0]), v, ok, p[1])
		}
	}
	suffix, ok := got.Suffix()
	if wantSuffix, wantOK := secondSuffix(want.sub); suffix != wantSuffix || ok != wantOK {
		return fmt.Errorf("Suffix answers %q, %v, want %q, %v", suffix, ok, wantSuffix, wantOK)
	}
	if written := secondWritten(want); got.String() != written {
		return fmt.Errorf("written %q, want %q", got.String(), written)
	}
	// What is written is read again, as an equal media type that writes the same text.
	back, err := httpfield.StandardMediaType.Parse(got.String())
	if err != nil || !back.Equal(got) || back.String() != got.String() {
		return fmt.Errorf("the text written reads again as %q, %v", back, err)
	}
	return nil
}

// symbols make each fault: every class of a character, a byte that is no UTF-8, and one beyond
// ASCII that is two bytes.
var symbols = []string{"a", "B", "/", "*", ";", " ", "\t", "=", "\"", "\\", "é", "\xbf", "\xff", "\x01", "+", "-", "\n", "{", "\x7f", "A=b"}

func TestEveryShortTextAgainstASecondReading(t *testing.T) {
	prefixes := []string{"", "a/b", "a/b;", "a/b;a=", "a/b;a=\"", "a/b;A=1;", "a/b;a=1;a", "*/", "a/*", "a/b ", "a/b;c=\"d\\"}
	n, reasons := 0, map[string]int{}
	for _, prefix := range prefixes {
		var texts func(string, int)
		texts = func(text string, left int) {
			n++
			reasons[second(text).reason]++
			if r := secondUnder(text, true).reason; r == "PARAMETER" {
				reasons[r]++
			}
			if err := compare(text); err != nil {
				t.Fatalf("%q: %v", text, err)
			}
			if left == 0 {
				return
			}
			for _, s := range symbols {
				texts(text+s, left-1)
			}
		}
		depth := 3
		if len(prefix) > 0 {
			depth = 4
		}
		texts(prefix, depth)
	}
	// The texts reach every reason and are read as well, so that the comparison is no empty one.
	for _, reason := range append([]string{""}, mediaTypeReasons...) {
		if reasons[reason] < 10 {
			t.Errorf("%d texts of the reason %q", reasons[reason], reason)
		}
	}
	t.Logf("%d texts", n)
}

// pieces draws a text from the parts of a media type, some of them at fault.
func randomText(r *rand.Rand) string {
	pick := func(parts ...string) string { return parts[r.IntN(len(parts))] }
	name := func() string {
		return pick("text", "Text", "a", "application", "x-y", "a.b", "A+B", "1", "", "*", "te st", "té", "\xbf", "$",
			strings.Repeat("a", 126), strings.Repeat("a", 127), strings.Repeat("a", 128), strings.Repeat("a", 126)+"é")
	}
	param := func() string {
		n := pick("a", "A", "b", "charset", "Charset", "x*", "name", "a b", "", "-", "~", "é")
		v := pick("", "1", "x", "\"\"", "\"a b\"", "\"a\\\"b\"", "\"a\\\\b\"", "\"\\", "\"a", "\"é\"", "\"\x01\"",
			"UTF-8", "\"UTF-8\"", "\"a\\\x01\"", "b;", "b c", "\"x\"y", "{", "\"\\a\\b\"", "\"\t\"")
		return n + "=" + v
	}
	var b strings.Builder
	b.WriteString(name() + pick("/", "/", "/", "", "//") + name())
	for range r.IntN(5) {
		b.WriteString(pick("", " ", "\t", "  ") + pick(";", ";", ";", "") + pick("", " ", "\t"))
		if r.IntN(5) != 0 {
			b.WriteString(param())
		}
	}
	b.WriteString(pick("", "", "", " ", ";", "\t"))
	return b.String()
}

func TestRandomTextsAgainstASecondReading(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 200000 {
		text := randomText(r)
		if err := compare(text); err != nil {
			t.Fatalf("text %d, %q: %v", i, text, err)
		}
	}
}

// Texts of many parameters: names that repeat, in each case, among many, and quoted values.
func TestManyParametersAgainstASecondReading(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 3000 {
		var b strings.Builder
		b.WriteString("a/b")
		for range r.IntN(300) {
			b.WriteString(";")
			name := fmt.Sprintf("%c%c", 'a'+r.IntN(26), 'A'+r.IntN(26))
			if r.IntN(2) == 0 {
				name = strings.ToLower(name)
			}
			b.WriteString(name + "=" + []string{"v", "\"w x\"", "\"\\\"\"", "\"\"", "Q"}[r.IntN(5)])
		}
		if text := b.String(); points(text) <= 1024 {
			if err := compare(text); err != nil {
				t.Fatalf("text %d, %q: %v", i, text, err)
			}
		}
	}
}

// A text of every length around the limit, and one of octets that begin each kind of character.
func TestEveryByteAgainstASecondReading(t *testing.T) {
	for b := range 256 {
		for _, text := range []string{
			string([]byte{byte(b)}) + "/a", "a/" + string([]byte{byte(b)}), "a" + string([]byte{byte(b)}) + "/a",
			"a/b;" + string([]byte{byte(b)}) + "=c", "a/b;c" + string([]byte{byte(b)}) + "=c", "a/b;c=" + string([]byte{byte(b)}),
			"a/b;c=\"" + string([]byte{byte(b)}) + "\"", "a/b;c=\"\\" + string([]byte{byte(b)}) + "\"", "a/b;c=d" + string([]byte{byte(b)}),
			"a/b" + string([]byte{byte(b)}), "a/b;c=\"d" + string([]byte{byte(b)}),
		} {
			if err := compare(text); err != nil {
				t.Fatalf("%q: %v", text, err)
			}
		}
	}
}

// A second reading of the options: the length, then the syntax, a parameter under RefuseParameters
// among it, then the media type's type and suffix.
func TestRandomOptionsAgainstASecondReading(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	names := []string{"text", "Text", "application", "json", "JSON", "xml", "a", "x-y"}
	for i := range 50000 {
		var o httpfield.MediaTypeOptions
		minLength, maxLength, noParams := int64(0), int64(1024), false
		if r.IntN(3) == 0 {
			minLength = r.Int64N(40)
			o.MinLength = &minLength
		}
		if r.IntN(3) == 0 {
			maxLength = 1 + r.Int64N(60)
			o.MaxLength = &maxLength
		}
		if r.IntN(3) == 0 {
			noParams = r.IntN(2) == 0
			o.RefuseParameters = noParams
		}
		var types, suffixes []string
		if r.IntN(3) == 0 {
			for range 1 + r.IntN(3) {
				types = append(types, names[r.IntN(len(names))])
			}
			o.Types = slices.Clone(types)
		}
		if r.IntN(3) == 0 {
			for range 1 + r.IntN(3) {
				suffixes = append(suffixes, names[r.IntN(len(names))])
			}
			o.Suffixes = slices.Clone(suffixes)
		}
		parser, err := httpfield.NewMediaTypeFormat(o)
		if (minLength > maxLength) != (err != nil) {
			t.Fatalf("%d: min %d, max %d: %v", i, minLength, maxLength, err)
		}
		if err != nil {
			continue
		}
		text := randomText(r)
		if r.IntN(2) == 0 {
			text = pickText(r, names)
		}
		want := secondUnder(text, noParams)
		var wantConstraint string
		switch {
		case int64(points(text)) < minLength:
			wantConstraint = "MinLength"
		case int64(points(text)) > maxLength:
			wantConstraint = "MaxLength"
		case want.reason == "":
			wantConstraint = secondConstraint(want, types, suffixes)
		}
		got, err := parser.Parse(text)
		switch {
		case wantConstraint != "":
			if refusal, ok := err.(*httpfield.MediaTypeConstraintError); !ok || string(refusal.Constraint) != wantConstraint {
				t.Fatalf("%d: %q under %+v: %v, want %s", i, text, o, err, wantConstraint)
			}
		case want.reason != "":
			if refusal, ok := err.(*httpfield.MediaTypeSyntaxError); !ok || string(refusal.Reason) != want.reason || refusal.Index != want.index {
				t.Fatalf("%d: %q under %+v: %v, want %s at %d", i, text, o, err, want.reason, want.index)
			}
		case err != nil:
			t.Fatalf("%d: %q under %+v: %v", i, text, o, err)
		}
		if parser.Valid(text) != (err == nil) {
			t.Fatalf("%d: %q under %+v: Valid", i, text, o)
		}
		if err == nil {
			if v, bad := constraintOf(t, parser, got); bad {
				t.Fatalf("%d: %q: Violation of what was read answers %s", i, text, v)
			}
		}
		if want.reason == "" && wantConstraint != "MinLength" && wantConstraint != "MaxLength" {
			whole, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if value, err := whole.Parse(text); err == nil {
				v, bad := constraintOf(t, parser, value)
				if bad != (wantConstraint != "") || string(v) != wantConstraint {
					t.Fatalf("%d: %q under %+v: Violation answers %q, %v, want %q", i, text, o, v, bad, wantConstraint)
				}
			}
		}
	}
}

func pickText(r *rand.Rand, names []string) string {
	typ, sub := names[r.IntN(len(names))], names[r.IntN(len(names))]
	switch r.IntN(3) {
	case 0:
		sub = names[r.IntN(len(names))] + "+" + sub
	case 1:
		sub += "+"
	}
	text := typ + "/" + sub
	if r.IntN(2) == 0 {
		text += ";q=1"
	}
	if r.IntN(4) == 0 {
		text += ";"
	}
	return text
}

// secondConstraint is the first option that a media type breaks, in the contract's order.
func secondConstraint(m reading, types, suffixes []string) string {
	has := func(list []string, name string) bool {
		return slices.ContainsFunc(list, func(s string) bool { return strings.ToLower(s) == strings.ToLower(name) })
	}
	switch {
	case types != nil && !has(types, m.typ):
		return "Types"
	case suffixes != nil:
		ok := has(suffixes, m.sub)
		if suffix, found := secondSuffix(m.sub); found {
			ok = has(suffixes, suffix) && !strings.Contains(suffix, "+")
		}
		if !ok {
			return "Suffixes"
		}
	}
	return ""
}

// points counts the code points of a text, each maximal subpart of an ill-formed sequence one, by
// the Unicode Standard's Table 3-7 and written here from it, as the second reading is, with no help
// from the library or from the host's decoder beyond its answer for a well-formed character.
func points(text string) int {
	n := 0
	for i := 0; i < len(text); n++ {
		if r, size := utf8.DecodeRuneInString(text[i:]); r != utf8.RuneError || size > 1 {
			i += size
			continue
		}
		i += subpart(text[i:])
	}
	return n
}

// subpart is the length of the maximal subpart of an ill-formed sequence that begins text.
func subpart(text string) int {
	ranges := [][2]byte{}
	cont := [2]byte{0x80, 0xbf}
	switch b := text[0]; {
	case 0xc2 <= b && b <= 0xdf:
		ranges = [][2]byte{cont}
	case b == 0xe0:
		ranges = [][2]byte{{0xa0, 0xbf}, cont}
	case 0xe1 <= b && b <= 0xec, b == 0xee, b == 0xef:
		ranges = [][2]byte{cont, cont}
	case b == 0xed:
		ranges = [][2]byte{{0x80, 0x9f}, cont}
	case b == 0xf0:
		ranges = [][2]byte{{0x90, 0xbf}, cont, cont}
	case 0xf1 <= b && b <= 0xf3:
		ranges = [][2]byte{cont, cont, cont}
	case b == 0xf4:
		ranges = [][2]byte{{0x80, 0x8f}, cont, cont}
	}
	size := 1
	for _, r := range ranges {
		if size >= len(text) || text[size] < r[0] || text[size] > r[1] {
			break
		}
		size++
	}
	return size
}
