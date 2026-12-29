package httpfield_test

import (
	"fmt"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

func mustParse(t testing.TB, text string) httpfield.MediaType {
	t.Helper()
	m, err := httpfield.StandardMediaType.Parse(text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return m
}

// constraintOf is the option on the value that a media type breaks, by the write of a format of
// f's options on the value alone, built again from its accessors with the greatest length: the
// judgement of a value by the options, which the contract asks of a reader.
func constraintOf(t testing.TB, f *httpfield.MediaTypeFormat, m httpfield.MediaType) (httpfield.MediaTypeConstraint, bool) {
	t.Helper()
	types, _ := f.Types()
	suffixes, _ := f.Suffixes()
	judge, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192)),
		AllowParameters: new(f.AllowParameters()), Types: types, Suffixes: suffixes})
	if err != nil {
		t.Fatal(err)
	}
	_, err = judge.Append(nil, m)
	if err == nil {
		if !judge.Writable(m) {
			t.Fatalf("%q: written, and Writable answers false", m)
		}
		return "", false
	}
	refusal, ok := err.(*httpfield.MediaTypeConstraintError)
	if !ok || refusal.Bound != -1 || judge.Writable(m) {
		t.Fatalf("%q: the write is refused with %v", m, err)
	}
	return refusal.Constraint, true
}

func collect(seq iter.Seq2[string, string]) (names, values []string) {
	for name, value := range seq {
		names, values = append(names, name), append(values, value)
	}
	return names, values
}

// Two media types that are equal have one text, which is the key of a map; == does not compile, and
// the type is none that a caller can make but by a read.
func TestEqualityAndTheKeyOfAMap(t *testing.T) {
	spellings := []string{"text/html;charset=utf-8;a=b", "TEXT/HTML ; A=b ; CHARSET=UTF-8", "Text/Html;a=\"b\";charset=\"UTF-8\"",
		"text/html;;a=b;charset=utf-8;", "text/html; charset=\"u\\tf-8\"; a=b"}
	first := mustParse(t, spellings[0])
	set := map[string]int{}
	for _, s := range spellings[:4] {
		m := mustParse(t, s)
		if !m.Equal(first) || !first.Equal(m) || m.String() != first.String() {
			t.Errorf("%q is not equal to %q: %q", s, spellings[0], m)
		}
		set[m.String()]++
	}
	if len(set) != 1 {
		t.Errorf("one media type, %d keys: %v", len(set), set)
	}
	// "u\tf-8" is the value utf-8 read from a quoted pair: it is the same media type, whose text is
	// a token.
	if m := mustParse(t, spellings[4]); !m.Equal(first) {
		t.Errorf("%q is not equal", m)
	}
	for _, other := range []string{"text/html;charset=utf-8", "text/html;a=B;charset=utf-8", "text/html;a=b;charset=utf-16",
		"text/htm;a=b;charset=utf-8", "text/html;a=b;charset=utf-8;c=d", "texts/html;a=b;charset=utf-8", "text/html;a=\"b \";charset=utf-8"} {
		if first.Equal(mustParse(t, other)) {
			t.Errorf("%q is equal to %q", other, first)
		}
	}
	if httpfield.MediaType.Equal(mustParse(t, "a/b"), httpfield.MediaType{}) {
		t.Error("a media type is equal to the zero one")
	}
	if reflect.TypeFor[httpfield.MediaType]().Comparable() {
		t.Error("a MediaType is comparable by ==, which compares what it holds by address")
	}
}

// A media type never changes: what a caller gets from it, and what it gave to a read, is a string,
// and a list that a caller changed after is not the media type's.
func TestAMediaTypeNeverChanges(t *testing.T) {
	text := []byte("text/html;b=\"x y\";a=\"q\\\"r\";c=d")
	m := mustParse(t, string(text))
	want := m.String()
	for i := range text {
		text[i] = 'Z' // The bytes the string was made of, which a string copy does not share.
	}
	names, values := collect(m.Parameters())
	if m.String() != want || !slices.Equal(names, []string{"a", "b", "c"}) || !slices.Equal(values, []string{"q\"r", "x y", "d"}) {
		t.Errorf("%q: %q %q", m, names, values)
	}
	// Each call gives the same, and what a caller changes of its copy changes nothing.
	names[0], values[0] = "changed", "changed"
	again, againValues := collect(m.Parameters())
	if !slices.Equal(again, []string{"a", "b", "c"}) || againValues[0] != "q\"r" || m.String() != want {
		t.Errorf("the parameters changed: %q %q", again, againValues)
	}
	// A stop of the iteration at the first yields no more.
	n := 0
	for range m.Parameters() {
		n++
		break
	}
	if n != 1 {
		t.Error("the iteration did not stop")
	}
}

// The parameters in ascending order of the lower case of their names, by bytes, so that "_" comes
// before "a" and "^" before "_".
func TestTheOrderOfTheParameters(t *testing.T) {
	m := mustParse(t, "a/b;Z=1;_=2;a=3;B=4;^=5;~=6;`=7;|=8;9=9;A0=0")
	names, _ := collect(m.Parameters())
	if want := []string{"9", "^", "_", "`", "a", "a0", "b", "z", "|", "~"}; !slices.Equal(names, want) {
		t.Errorf("%q, want %q", names, want)
	}
	if got, want := m.String(), "a/b;9=9;^=5;_=2;`=7;a=3;a0=0;b=4;z=1;|=8;~=6"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// Parameter finds a name in any ASCII case, and a name beyond ASCII that folds to one in Unicode
// finds none.
func TestParameterByName(t *testing.T) {
	m := mustParse(t, "a/b;charset=UTF-8;Boundary=\"x y\";k=v")
	for name, want := range map[string]string{"charset": "utf-8", "CHARSET": "utf-8", "CharSet": "utf-8", "boundary": "x y",
		"BOUNDARY": "x y", "k": "v", "K": "v"} {
		if got, ok := m.Parameter(name); !ok || got != want {
			t.Errorf("Parameter(%q) is %q, %v, want %q", name, got, ok, want)
		}
	}
	// "\u212a" is the Kelvin sign, which folds to k in Unicode.
	for _, name := range []string{"", "charse", "charsett", "charset ", " charset", "\u212a", "charset\x00", "ch\u00e1rset", "x"} {
		if got, ok := m.Parameter(name); ok {
			t.Errorf("Parameter(%q) is %q", name, got)
		}
	}
	// A media range finds a parameter alike, and its weight is none of them in either case.
	r, err := httpfield.StandardAccept.ParseMediaRange("a/*;charset=UTF-8;Boundary=\"x y\";Q=0.5;k=v")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"charset": "utf-8", "CHARSET": "utf-8", "CharSet": "utf-8", "boundary": "x y",
		"BOUNDARY": "x y", "k": "v", "K": "v"} {
		if got, ok := r.Parameter(name); !ok || got != want {
			t.Errorf("the range's Parameter(%q) is %q, %v, want %q", name, got, ok, want)
		}
	}
	for _, name := range []string{"q", "Q", "\u212a", "charse", ""} {
		if got, ok := r.Parameter(name); ok {
			t.Errorf("the range's Parameter(%q) is %q", name, got)
		}
	}
}

func TestSuffix(t *testing.T) {
	for text, want := range map[string]struct {
		suffix string
		ok     bool
	}{
		"a/b": {"", false}, "a/ld+json": {"json", true}, "a/a+b+c": {"c", true}, "a/b+": {"", true}, "a/+b": {"", false},
		"a/b+C": {"c", true}, "a/b++": {"", true}, "a/b+c;d=e+f": {"c", true},
	} {
		m, err := httpfield.StandardMediaType.Parse(text)
		if text == "a/+b" {
			if err == nil {
				t.Errorf("%q is read", text)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		if got, ok := m.Suffix(); got != want.suffix || ok != want.ok {
			t.Errorf("%q: Suffix is %q, %v, want %q, %v", text, got, ok, want.suffix, want.ok)
		}
	}
}

// A name of 126 letters and a character beyond ASCII is refused for the character and not for its
// length, as text and as octets, in a type, a subtype and a name of Types: a name of 127 letters is
// one, and of 128 is not. The same read serves a text and its octets.
func TestANameOf126LettersAndACharacterBeyondASCII(t *testing.T) {
	letters := strings.Repeat("a", 126)
	for _, tc := range []struct {
		name, text string
		reason     httpfield.MediaTypeReason
		index      int
	}{
		{"a type of 126 letters and an e acute", letters + "\u00e9/b", httpfield.MediaTypeReasonTypeCharacter, 126},
		{"a subtype of the same", "a/" + letters + "\u00e9", httpfield.MediaTypeReasonSubtypeCharacter, 128},
		{"a type of 127 letters and an e acute", letters + "a\u00e9/b", httpfield.MediaTypeReasonTypeLength, 0},
		{"a subtype of 127 letters and an e acute", "a/" + letters + "a\u00e9", httpfield.MediaTypeReasonSubtypeLength, 2},
		{"a type of 128 letters", letters + "aa/b", httpfield.MediaTypeReasonTypeLength, 0},
		{"a type of 127 letters and the octet BF, a 128th code point", letters + "a\xbf/b", httpfield.MediaTypeReasonTypeLength, 0},
		{"a type of 126 letters and the octet BF", letters + "\xbf/b", httpfield.MediaTypeReasonTypeCharacter, 126},
		{"a type of 126 letters and a truncated E2 82, one subpart", letters + "\xe2\x82/b", httpfield.MediaTypeReasonTypeCharacter, 126},
		{"a type of 126 letters and E2 82 41, one subpart and a letter", letters + "\xe2\x82A/b", httpfield.MediaTypeReasonTypeLength, 0},
		{"a type of 127 letters and the octet FF", letters + "a\xff/b", httpfield.MediaTypeReasonTypeLength, 0},
		{"a type of 126 letters and the octet FF", letters + "\xff/b", httpfield.MediaTypeReasonTypeCharacter, 126},
		{"a type of the octet BF alone", "\xbf/b", httpfield.MediaTypeReasonTypeCharacter, 0},
		{"a type of three octets that are no character", "\x80\x80\x80/b", httpfield.MediaTypeReasonTypeCharacter, 0},
		{"a type that is a star and then the octet BF", "*\xbf/b", httpfield.MediaTypeReasonTypeCharacter, 0},
	} {
		_, err := httpfield.StandardMediaType.Parse(tc.text)
		refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
		if !ok || refusal.Reason != tc.reason || refusal.Index != tc.index {
			t.Errorf("%s: %v, want %s at %d", tc.name, err, tc.reason, tc.index)
		}
	}
	if _, err := httpfield.StandardMediaType.Parse(letters + "a/" + letters + "a"); err != nil {
		t.Errorf("names of 127 letters: %v", err)
	}
	if !httpfield.ValidMediaTypeName(letters+"a") || httpfield.ValidMediaTypeName(letters+"aa") ||
		httpfield.ValidMediaTypeName(letters+"\u00e9") || httpfield.ValidMediaTypeName("\xbf") || httpfield.ValidMediaTypeName("") {
		t.Error("ValidMediaTypeName")
	}
	// Each option's list takes a name by the same rule.
	for _, list := range [][]string{{letters + "\u00e9"}, {letters + "aa"}, {"\xbf"}} {
		if _, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: list}); err == nil {
			t.Errorf("Types %q", list)
		}
	}
}

// A read of part of a larger text: what stands before and after the part changes no answer, and
// the length is the part's. An index counts from the start of a slice, which is a text of its own,
// and from the start of the text given to a read of a range or of octets.
func TestARangeOfALargerText(t *testing.T) {
	const part = "text/html;a=\"b\";c"
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(20))})
	if err != nil {
		t.Fatal(err)
	}
	for _, around := range [][2]string{{"", ""}, {"x", ""}, {"", "yyyy"}, {"\u00e9\xff", "\xbf;"}, {strings.Repeat("z", 2000), strings.Repeat("z", 2000)}} {
		whole := around[0] + part + around[1]
		slice := whole[len(around[0]) : len(around[0])+len(part)]
		if _, err := httpfield.StandardMediaType.Parse(slice); !isSyntax(err, httpfield.MediaTypeReasonParameterName, len(part)) {
			t.Errorf("around %q: %v", around, err)
		}
		from, to := len(around[0]), len(around[0])+len(part)
		_, rangeErr := httpfield.StandardMediaType.ParseRange(whole, from, to)
		_, bytesErr := httpfield.StandardMediaType.ParseBytes([]byte(whole), from, to)
		if !isSyntax(rangeErr, httpfield.MediaTypeReasonParameterName, to) ||
			!isSyntax(bytesErr, httpfield.MediaTypeReasonParameterName, to) {
			t.Errorf("around %q: %v, %v", around, rangeErr, bytesErr)
		}
		if m, err := parser.ParseRange(whole, from, to-2); err != nil || m.String() != "text/html;a=b" {
			t.Errorf("around %q: %q, %v", around, m, err)
		}
		okPart := whole[len(around[0]) : len(around[0])+len(part)-2]
		m, err := parser.Parse(okPart)
		if err != nil || m.String() != "text/html;a=b" {
			t.Errorf("around %q: %q, %v", around, m, err)
		}
		// The length is the part's: 20 octets are admitted, and 21 are not, whatever surrounds
		// them.
		const twenty = "a/b;c=dddddddddddddd"
		for n, want := range map[int]bool{20: true, 21: false} {
			text := around[0] + twenty + "dddddd" + around[1]
			slice := text[len(around[0]) : len(around[0])+n]
			if got := parser.Valid(slice); got != want || parser.ValidRange(text, len(around[0]), len(around[0])+n) != want {
				t.Errorf("around %q: %d octets: %v", around, n, got)
			}
		}
	}
}

func isSyntax(err error, reason httpfield.MediaTypeReason, index int) bool {
	refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
	return ok && refusal.Reason == reason && refusal.Index == index
}

// A media type that is read from part of a larger text keeps none of it in memory: the value holds
// its own text. A text of 64 MiB is made, a prefix is read, and the text is let go and collected.
func TestAMediaTypeHoldsNoPartOfTheText(t *testing.T) {
	heap := func() uint64 {
		var s runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&s)
		return s.HeapAlloc
	}
	keep := func() (httpfield.MediaType, httpfield.MediaType) {
		big := strings.Repeat("x", 64<<20) + "text/plain;charset=utf-8;a=\"b\\\"c\""
		plain := big[64<<20:]
		return mustParse(t, plain), mustParse(t, "text/plain;charset=utf-8"+big[:0])
	}
	before := heap()
	a, b := keep()
	after := heap()
	if after > before+8<<20 {
		t.Errorf("a value read from the end of a text of 64 MiB holds %d bytes", after-before)
	}
	if a.String() != "text/plain;a=\"b\\\"c\";charset=utf-8" || b.String() != "text/plain;charset=utf-8" {
		t.Error(a, b)
	}
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
}

// What Parameters, Parameter and the type and subtype hand out are strings of the media type, and
// a value made of one is of one text: a String that is read again is equal.
func TestTheTextWrittenReadsAgain(t *testing.T) {
	for _, text := range []string{"a/b", "A/B;C=\"d e\"", "a/b;c=\"\"", "a/b;c=\"\\\"\\\\\"", "a/b;c=\"{}\";d=\"\\\t\"", "a/b+json;charset=\"UTF-8\"",
		"a/b;c=\"~!#$%&'*+-.^_`|\"", "a/b;c=\"(,/:;<=>?@[]\""} {
		m := mustParse(t, text)
		back := mustParse(t, m.String())
		if !back.Equal(m) || back.String() != m.String() {
			t.Errorf("%q: %q reads as %q", text, m, back)
		}
		a, av := collect(m.Parameters())
		b, bv := collect(back.Parameters())
		if !slices.Equal(a, b) || !slices.Equal(av, bv) {
			t.Errorf("%q: %q %q", text, a, b)
		}
	}
	// The values written as a token and as a quoted string.
	for text, want := range map[string]string{"a/b;c=\"d\"": "a/b;c=d", "a/b;c=\"\"": "a/b;c=\"\"", "a/b;c=\"d e\"": "a/b;c=\"d e\"",
		"a/b;c=\"{\"": "a/b;c=\"{\"", "a/b;c=\"\\d\"": "a/b;c=d", "a/b;c=\"\\\"\"": "a/b;c=\"\\\"\"", "a/b;c=\"\\\\\"": "a/b;c=\"\\\\\"",
		"a/b;CHARSET=\"UTF-8\"": "a/b;charset=utf-8", "a/b;charset=\"UTF 8\"": "a/b;charset=\"utf 8\"", "a/b;CharSet=\"U\\\"F\"": "a/b;charset=\"u\\\"f\"",
		"a/b;charsets=UTF": "a/b;charsets=UTF", "a/b;charse=UTF": "a/b;charse=UTF"} {
		if got := mustParse(t, text).String(); got != want {
			t.Errorf("%q is written %q, want %q", text, got, want)
		}
	}
}

// == on a MediaType does not compile: a program that writes it is refused by the compiler. The
// program is built in a module of its own that uses this directory, and Go asks nobody for it.
func TestEqualsDoesNotCompile(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module probe\n\ngo 1.26.0\n\nrequire ltr8.io/http v0.0.0\n\nreplace ltr8.io/http => " + root + "\n",
		"main.go": `package main

import httpfield "ltr8.io/http"

func main() {
	a, _ := httpfield.StandardMediaType.Parse("a/b")
	b, _ := httpfield.StandardMediaType.Parse("a/b")
	println(a == b)
}
`,
		"fine/main.go": `package main

import httpfield "ltr8.io/http"

func main() {
	a, _ := httpfield.StandardMediaType.Parse("a/b")
	b, _ := httpfield.StandardMediaType.Parse("a/b")
	println(a.Equal(b), map[string]int{a.String(): 1}[b.String()])
}
`,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	build := func(pkg string) (string, error) {
		cmd := exec.Command("go", "build", "-o", os.DevNull, pkg)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := build("./fine"); err != nil {
		t.Fatalf("Equal and a map keyed by String do not compile: %v\n%s", err, out)
	}
	if out, err := build("."); err == nil || !strings.Contains(out, "cannot be compared") {
		t.Errorf("== on a MediaType compiles: %v\n%s", err, out)
	}
}

// distinctNames are the shortest names that no two of which are the same in any case, 77 of one
// character and then of two: the densest parameters that a text of a length can hold.
func distinctNames() []string {
	const chars = "!#$%&'*+-.^_`|~0123456789abcdefghijklmnopqrstuvwxyz"
	var out []string
	for i := range len(chars) {
		out = append(out, chars[i:i+1])
	}
	for i := range len(chars) {
		for j := range len(chars) {
			out = append(out, chars[i:i+1]+chars[j:j+1])
		}
	}
	for i := range len(chars) {
		for j := range len(chars) {
			for k := range len(chars) {
				out = append(out, chars[i:i+1]+chars[j:j+1]+chars[k:k+1])
			}
		}
	}
	return out
}

// The table that finds a name that repeats is of a size for the text, and a text that fills it as
// far as a text can is read, and refused for the repeat of its last name and of its first. The
// texts are those of each size of table and one octet more or less, as long as the options admit.
func TestEveryTierOfTheTable(t *testing.T) {
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	all := distinctNames()
	checked, most := 0, 0
	for _, n := range []int{3, 4, 5, 6, 7, 8, 40, 41, 42, 43, 44, 45, 46, 127, 128, 129, 130, 131, 132, 133, 340, 341, 342, 343,
		1023, 1024, 1025, 1026, 1027, 1028, 2000, 4096, 8190, 8191, 8192} {
		// The densest text of at most n octets that has no empty parameter.
		var b strings.Builder
		b.WriteString("a/b")
		var used []string
		for _, name := range all {
			// The value of each earlier parameter is an octet that b does not hold yet.
			if b.Len()+len(used)+len(name)+3 > n {
				break
			}
			b.WriteString(";" + name + "=")
			used = append(used, name)
		}
		// Each parameter takes a value of one octet where the length is left, which a name alone
		// leaves out.
		text := strings.ReplaceAll(b.String(), "=;", "=v;")
		if strings.HasSuffix(text, "=") {
			text += "v"
		}
		if len(text) > n || len(used) == 0 {
			continue
		}
		checked++
		most = max(most, len(used))
		m, err := parser.Parse(text)
		if err != nil || !parser.Valid(text) {
			t.Errorf("%d octets, %d parameters: %v", len(text), len(used), err)
			continue
		}
		if got, _ := collect(m.Parameters()); len(got) != len(used) {
			t.Errorf("%d octets: %d parameters read of %d", len(text), len(got), len(used))
		}
		for _, repeat := range []string{used[0], used[len(used)-1], strings.ToUpper(used[len(used)/2])} {
			if len(text)+len(repeat)+3 > 8192 {
				continue
			}
			again := text + ";" + repeat + "=v"
			_, err := parser.Parse(again)
			refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
			if !ok || refusal.Reason != httpfield.MediaTypeReasonDuplicateParameter || refusal.Index != len(text)+1 || parser.Valid(again) {
				t.Errorf("%d octets, a repeat of %q: %v", len(again), repeat, err)
			}
		}
	}
	if checked < 30 || most < 1300 {
		t.Errorf("%d texts were read, the most of %d parameters", checked, most)
	}
}

// A name past 64 octets is hashed in pieces, and every piece is folded to lower case. A name that
// is repeated in capitals, in whole or in its last octet or in the octet that begins the second
// piece, is found for the repeat, at each length around the pieces, and a name that differs by a
// letter is not.
func TestALongNameThatRepeatsInCapitals(t *testing.T) {
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{63, 64, 65, 127, 128, 129, 130, 200, 1000} {
		name := strings.Repeat("ab", n)[:n]
		upper := strings.ToUpper(name)
		mixed := name[:n-1] + strings.ToUpper(name[n-1:])
		mixedAtPiece := name
		if n > 64 {
			mixedAtPiece = name[:64] + strings.ToUpper(name[64:65]) + name[65:]
		}
		for _, again := range []string{upper, mixed, mixedAtPiece} {
			text := "a/b;" + name + "=1;" + again + "=2"
			_, err := parser.Parse(text)
			refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
			if !ok || refusal.Reason != httpfield.MediaTypeReasonDuplicateParameter || refusal.Index != 4+n+3 || parser.Valid(text) {
				t.Errorf("%d octets, %.10q: %v", n, again, err)
			}
			// Another name of the same length is no repeat.
			other := "a/b;" + name + "=1;" + name[:n-1] + "c=2"
			if _, err := parser.Parse(other); err != nil {
				t.Errorf("%d octets: %v", n, err)
			}
		}
	}
}

// A text of at most 8,192 code points may be of 32,768 octets. Each holds a character beyond ASCII,
// which no part of a media type admits and which the scan refuses. A name starts only after octets
// that the scan has accepted, and those are ASCII, one code point each, so no name starts past
// 8,192 and the table's 16-bit places hold.
func TestATextOfManyOctetsIsRefusedAtItsFirstCharacterBeyondASCII(t *testing.T) {
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	var head strings.Builder
	head.WriteString("a/b")
	for i := 0; head.Len() < 8000; i++ {
		fmt.Fprintf(&head, ";n%d=v", i)
	}
	for _, tc := range []struct {
		name, tail string
		reason     httpfield.MediaTypeReason
		at         int
	}{
		{"a value of emoji", ";x=" + strings.Repeat("\U0001f600", 100), httpfield.MediaTypeReasonNoValue, 3},
		{"a name of emoji", ";" + strings.Repeat("\U0001f600", 100) + "=v", httpfield.MediaTypeReasonParameterName, 1},
		{"a quoted value of emoji", ";x=\"" + strings.Repeat("\U0001f600", 100) + "\"", httpfield.MediaTypeReasonQuotedCharacter, 4},
		{"ill-formed octets", ";x=" + strings.Repeat("\xf0\x9f\x98", 100), httpfield.MediaTypeReasonNoValue, 3},
	} {
		text := head.String() + tc.tail
		if len(text) <= 8192 {
			t.Fatalf("%s: %d octets", tc.name, len(text))
		}
		_, err := parser.Parse(text)
		refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
		if !ok || refusal.Reason != tc.reason || refusal.Index != head.Len()+tc.at {
			t.Errorf("%s: %v, want %s at %d", tc.name, err, tc.reason, head.Len()+tc.at)
		}
		if parser.Valid(text) {
			t.Errorf("%s: Valid", tc.name)
		}
	}
}
