package httpfield_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// textOf is a media type of n octets.
func textOf(n int) string { return "a/" + strings.Repeat("b", n-2) }

// The default maximum is 1,024 octets and the upper bound 8,192, and one octet more is refused. A
// MinLength alone raises no maximum, and a 0 is a number that a caller sets.
func TestTheDefaultAndTheUpperBound(t *testing.T) {
	for _, fn := range []struct {
		name  string
		parse func(string) (httpfield.MediaType, error)
		valid func(string) bool
	}{
		{"the function", httpfield.ParseMediaType, httpfield.ValidMediaType},
		{"the zero parser", httpfield.MediaTypeParser{}.Parse, httpfield.MediaTypeParser{}.Valid},
	} {
		// The subtype of 127 characters is the longest, so a text of 1,024 octets is made of
		// parameters.
		at := "a/b;" + strings.Repeat("c", 1024-6) + "="
		at += "d"
		if len(at) != 1024 {
			t.Fatal(len(at))
		}
		if _, err := fn.parse(at); err != nil || !fn.valid(at) {
			t.Errorf("%s: 1,024 octets: %v", fn.name, err)
		}
		over := at + "d"
		if _, err := fn.parse(over); !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) || fn.valid(over) {
			t.Errorf("%s: 1,025 octets: %v", fn.name, err)
		}
	}
	for _, tc := range []struct {
		name      string
		max       *int
		ok        bool
		accepted  int
		parseable bool
	}{
		{"8,192", new(8192), true, 8192, true},
		{"8,193", new(8193), false, 0, false},
		{"1", new(1), true, 1, false},
		{"0", new(0), false, 0, false},
		{"-1", new(-1), false, 0, false},
		{"1,024 set", new(1024), true, 1024, true},
		{"1,025", new(1025), true, 1025, true},
	} {
		parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: tc.max})
		if (err == nil) != tc.ok {
			t.Errorf("MaxLength %s: %v", tc.name, err)
			continue
		}
		if err != nil || !tc.parseable {
			continue
		}
		at := "a/b;" + strings.Repeat("c", tc.accepted-6) + "=d"
		if _, err := parser.Parse(at); err != nil || !parser.Valid(at) {
			t.Errorf("MaxLength %s: %d octets: %v", tc.name, len(at), err)
		}
		if _, err := parser.Parse(at + "d"); !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) || parser.Valid(at+"d") {
			t.Errorf("MaxLength %s: one octet more: %v", tc.name, err)
		}
	}
	// A MinLength alone raises no maximum: one above the default is refused, as it admits nothing.
	if _, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: new(1025)}); err == nil {
		t.Error("a MinLength above the default maximum, with no MaxLength, made a parser")
	}
	if _, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: new(1024)}); err != nil {
		t.Error(err)
	}
}

func isConstraint(err error, want httpfield.MediaTypeConstraint) bool {
	refusal, ok := err.(*httpfield.MediaTypeConstraintError)
	return ok && refusal.Constraint == want
}

// A 0 that a caller sets is a number and no option left out: MinLength 0 admits any length, and
// MaxLength 0 admits nothing and is refused.
func TestAZeroIsSet(t *testing.T) {
	if _, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(0)}); err == nil {
		t.Error("MaxLength 0 made a parser")
	}
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: new(0)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse("a/b"); err != nil {
		t.Error(err)
	}
	parser, err = httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: new(3), MaxLength: new(3)})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]httpfield.MediaTypeConstraint{"a/": httpfield.MediaTypeConstraintMinLength, "a/bc": httpfield.MediaTypeConstraintMaxLength} {
		if _, err := parser.Parse(text); !isConstraint(err, want) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// Options that admit nothing make no parser, each message compared whole and each rule broken
// alone. The parser beside the error is the zero one.
func TestOptions(t *testing.T) {
	long := strings.Repeat("a", 128)
	for _, tc := range []struct {
		name    string
		options httpfield.MediaTypeParserOptions
		message string
	}{
		{"MinLength below 0", httpfield.MediaTypeParserOptions{MinLength: new(-1)}, "httpfield: MinLength is -1, below 0"},
		{"MaxLength 0", httpfield.MediaTypeParserOptions{MaxLength: new(0)}, "httpfield: MaxLength is 0, outside 1 to 8192"},
		{"MaxLength below 0", httpfield.MediaTypeParserOptions{MaxLength: new(-5)}, "httpfield: MaxLength is -5, outside 1 to 8192"},
		{"MaxLength above the bound", httpfield.MediaTypeParserOptions{MaxLength: new(8193)}, "httpfield: MaxLength is 8193, outside 1 to 8192"},
		{"MinLength above MaxLength", httpfield.MediaTypeParserOptions{MinLength: new(11), MaxLength: new(10)},
			"httpfield: MinLength is 11, above the MaxLength, 10"},
		{"MinLength above the default", httpfield.MediaTypeParserOptions{MinLength: new(1025)},
			"httpfield: MinLength is 1025, above the MaxLength, 1024"},
		{"Types empty", httpfield.MediaTypeParserOptions{Types: []string{}}, "httpfield: Types is empty, and admits nothing"},
		{"Suffixes empty", httpfield.MediaTypeParserOptions{Suffixes: []string{}}, "httpfield: Suffixes is empty, and admits nothing"},
		{"Types a name that is none", httpfield.MediaTypeParserOptions{Types: []string{"text", "a b"}},
			"httpfield: Types[1] is not a restricted-name"},
		{"Types the first of two that are none", httpfield.MediaTypeParserOptions{Types: []string{"*", "a b"}},
			"httpfield: Types[0] is not a restricted-name"},
		{"Types a name of 128", httpfield.MediaTypeParserOptions{Types: []string{long}}, "httpfield: Types[0] is not a restricted-name"},
		{"Types an empty name", httpfield.MediaTypeParserOptions{Types: []string{"a", ""}}, "httpfield: Types[1] is not a restricted-name"},
		{"Types a name beyond ASCII", httpfield.MediaTypeParserOptions{Types: []string{"téxt"}},
			"httpfield: Types[0] is not a restricted-name"},
		{"Suffixes a name that is none", httpfield.MediaTypeParserOptions{Suffixes: []string{"json", "-x"}},
			"httpfield: Suffixes[1] is not a restricted-name"},
		{"Suffixes a name with a +", httpfield.MediaTypeParserOptions{Suffixes: []string{"json", "a+b"}},
			"httpfield: Suffixes[1] holds a +"},
		{"Suffixes a +", httpfield.MediaTypeParserOptions{Suffixes: []string{"+"}}, "httpfield: Suffixes[0] is not a restricted-name"},
	} {
		parser, err := httpfield.NewMediaTypeParser(tc.options)
		if err == nil || err.Error() != tc.message {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.message)
		}
		if !reflect.DeepEqual(parser, httpfield.MediaTypeParser{}) {
			t.Errorf("%s: the parser beside the error is not the zero one", tc.name)
		}
	}
	// Types may hold a "+": a type is a restricted-name, and the name of a suffix alone may not.
	if _, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{Types: []string{"a+b"}}); err != nil {
		t.Error(err)
	}
}

// What an option admits: a type or a suffix compared without ASCII case, a list a set, and the
// zero parser the one of no option.
func TestWhatTheOptionsAdmit(t *testing.T) {
	read := func(o httpfield.MediaTypeParserOptions, text string) error {
		t.Helper()
		parser, err := httpfield.NewMediaTypeParser(o)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parser.Parse(text)
		if parser.Valid(text) != (err == nil) {
			t.Errorf("%q: Valid disagrees with Parse", text)
		}
		return err
	}
	types := httpfield.MediaTypeParserOptions{Types: []string{"Text", "image", "TEXT"}}
	for text, want := range map[string]bool{"text/x": true, "TEXT/x": true, "image/png": true, "audio/x": false,
		"textual/x": false, "tex/x": false, "texts/x": false} {
		if got := read(types, text) == nil; got != want {
			t.Errorf("Types %q: %v", text, got)
		}
	}
	suffixes := httpfield.MediaTypeParserOptions{Suffixes: []string{"JSON", "xml"}}
	for text, want := range map[string]bool{"a/json": true, "a/JSON": true, "a/ld+json": true, "a/x+Json": true, "a/a+b+xml": true,
		"a/jsonx": false, "a/xjson": false, "a/ld+jsonx": false, "a/json+": false, "a/+": false, "a/a+": false, "a/b": false,
		"a/xml+json": true, "a/xml+other": false, "a/json+other": false} {
		if got := read(suffixes, text) == nil; got != want {
			t.Errorf("Suffixes %q: %v", text, got)
		}
	}
	// A text is judged first by its syntax, and then by AllowParameters, Types and Suffixes in
	// that order.
	all := httpfield.MediaTypeParserOptions{AllowParameters: new(false), Types: []string{"image"}, Suffixes: []string{"json"}}
	for text, want := range map[string]httpfield.MediaTypeConstraint{"text/x;a=b": httpfield.MediaTypeConstraintAllowParameters,
		"text/x": httpfield.MediaTypeConstraintTypes, "image/x": httpfield.MediaTypeConstraintSuffixes} {
		if err := read(all, text); !isConstraint(err, want) {
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}
	if err := read(all, "image/x+json"); err != nil {
		t.Error(err)
	}
	if err := read(all, "image/x;"); err == nil || !isConstraint(err, httpfield.MediaTypeConstraintSuffixes) {
		t.Errorf("a media type with an empty parameter holds none: %v", err)
	}
	if err := read(all, "*/x;a"); err == nil || isConstraint(err, httpfield.MediaTypeConstraintAllowParameters) {
		t.Errorf("a text that is no media type is refused for that first: %v", err)
	}
	// AllowParameters true is the default.
	if err := read(httpfield.MediaTypeParserOptions{AllowParameters: new(true)}, "a/b;c=d"); err != nil {
		t.Error(err)
	}
}

// A parser keeps its own copy of the lists, and none of the caller's pointers.
func TestNothingOfTheCallerIsKept(t *testing.T) {
	types, suffixes := []string{"text", "image"}, []string{"json", "xml"}
	minLength, maxLength, allow := 3, 20, false
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{
		MinLength: &minLength, MaxLength: &maxLength, AllowParameters: &allow, Types: types, Suffixes: suffixes})
	if err != nil {
		t.Fatal(err)
	}
	// The caller changes each thing it gave, the first and the last of a list among them.
	types[0], types[1] = "audio", "video"
	suffixes[0], suffixes[1] = "yaml", "zip"
	minLength, maxLength, allow = 100, 100, true
	for text, want := range map[string]bool{"text/a+json": true, "image/a+xml": true, "audio/a+yaml": false, "video/a+zip": false,
		"text/a+json;a=b": false, "text/a+jsonxxxxxxxxxxxxxxxxxxxxx": false} {
		if got := parser.Valid(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	// Two lists that are valid and differ make two parsers, each its own.
	a, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{Types: []string{"text"}, Suffixes: []string{"json"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{Types: []string{"image"}, Suffixes: []string{"xml"}})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Valid("text/a+json") || a.Valid("image/a+xml") || !b.Valid("image/a+xml") || b.Valid("text/a+json") {
		t.Error("two parsers share their lists")
	}
}

// The zero parser is the one that no option makes, and the value beside the error of options is it.
func TestZeroValues(t *testing.T) {
	made, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{})
	if err != nil || !reflect.DeepEqual(made, httpfield.MediaTypeParser{}) {
		t.Errorf("the parser of no option is %+v, %v", made, err)
	}
	zero := httpfield.MediaTypeParser{}
	if got, err := zero.Parse("text/html;a=b"); err != nil || got.String() != "text/html;a=b" {
		t.Errorf("the zero parser reads %q, %v", got, err)
	}
	if _, err := zero.Parse(strings.Repeat("a", 1025)); !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) {
		t.Error(err)
	}
	if v, bad := zero.Violation(httpfield.MediaType{}); bad {
		t.Errorf("the zero parser judges against %s", v)
	}
	// The zero MediaType is no media type, and answers each question with nothing.
	var m httpfield.MediaType
	if m.Type() != "" || m.Subtype() != "" || m.String() != "" || !m.Equal(httpfield.MediaType{}) {
		t.Error("the zero media type holds something")
	}
	if _, ok := m.Suffix(); ok {
		t.Error("the zero media type has a suffix")
	}
	if _, ok := m.Parameter("a"); ok {
		t.Error("the zero media type has a parameter")
	}
	for range m.Parameters() {
		t.Error("the zero media type has a parameter")
	}
}

// An option that is refused makes no parser, and the value beside the error is the zero parser
// whatever the options before it set: a parser that kept the lengths and the switch would read what
// the zero one does not, to a length of 8,192 or with no parameter.
func TestTheParserBesideARefusalIsTheZeroOne(t *testing.T) {
	sets := map[string]httpfield.MediaTypeParserOptions{
		"MaxLength":       {MaxLength: new(8192)},
		"MinLength":       {MinLength: new(1)},
		"AllowParameters": {AllowParameters: new(false)},
		"all of them":     {MinLength: new(2), MaxLength: new(8192), AllowParameters: new(false), Types: []string{"text"}},
	}
	refusals := map[string]func(o *httpfield.MediaTypeParserOptions){
		"empty Types":       func(o *httpfield.MediaTypeParserOptions) { o.Types = []string{} },
		"empty Suffixes":    func(o *httpfield.MediaTypeParserOptions) { o.Suffixes = []string{} },
		"bad Types":         func(o *httpfield.MediaTypeParserOptions) { o.Types = []string{"a", "*"} },
		"bad Suffixes":      func(o *httpfield.MediaTypeParserOptions) { o.Suffixes = []string{"json", "x+y"} },
		"a Suffixes with +": func(o *httpfield.MediaTypeParserOptions) { o.Suffixes = []string{"+"} },
	}
	long := "a/b;" + strings.Repeat("c", 2000) + "=d"
	for setName, set := range sets {
		for refusalName, refuse := range refusals {
			options := set
			refuse(&options)
			parser, err := httpfield.NewMediaTypeParser(options)
			if err == nil {
				t.Errorf("%s, %s: made a parser", setName, refusalName)
				continue
			}
			if !reflect.DeepEqual(parser, httpfield.MediaTypeParser{}) {
				t.Errorf("%s, %s: the parser beside the error is %+v", setName, refusalName, parser)
			}
			if _, err := parser.Parse(long); err == nil {
				t.Errorf("%s, %s: the parser reads a text of %d octets", setName, refusalName, len(long))
			}
			if _, err := parser.Parse("a/b;c=d"); err != nil {
				t.Errorf("%s, %s: %v", setName, refusalName, err)
			}
		}
	}
}

// A length is of code points, at the limit, one under and one over, whatever the width of a
// character: two, three and four octets, and each maximal subpart of ill-formed UTF-8, which is one
// code point though it is of one to three octets. A count of octets, or of each bad octet as one,
// is out by the end of the first few characters. The text is counted by points, written from
// Table 3-7 of the Unicode Standard, and so no figure here is the library's own. A MaxLength
// refuses a text above it and a MinLength one below, and a text at the limit is refused for no
// length.
func TestALengthIsOfCodePointsAtTheLimitAndOneEitherSide(t *testing.T) {
	units := []struct{ name, text string }{
		{"a letter, 1 octet", "x"},
		{"e acute, 2 octets", "\u00e9"},
		{"euro sign, 3 octets", "\u20ac"},
		{"an emoji, 4 octets", "\U0001f600"},
		{"E2 82, a truncated 3-octet character", "\xe2\x82"},
		{"F0 9F 98, a truncated 4-octet character", "\xf0\x9f\x98"},
		{"F0 9F, a truncated 4-octet character", "\xf0\x9f"},
		{"C3, a truncated 2-octet character", "\xc3"},
		{"80, a lone continuation octet", "\x80"},
		{"FF, an octet that no character holds", "\xff"},
	}
	for _, limit := range []int{16, 64, 1024} {
		largest, smallest, upper := limit, limit, 8192
		maxParser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: &largest})
		if err != nil {
			t.Fatal(err)
		}
		minParser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: &smallest, MaxLength: &upper})
		if err != nil {
			t.Fatal(err)
		}
		for _, unit := range units {
			if points(unit.text) != 1 {
				t.Fatalf("%s: the second reading counts %d", unit.name, points(unit.text))
			}
			for _, count := range []int{limit - 1, limit, limit + 1} {
				// The head is of 7 code points and the tail of 3, so the units fill the rest.
				text := "a/b;c=\"" + strings.Repeat(unit.text, count-10) + "xxx"
				if points(text) != count {
					t.Fatalf("%s: %d code points, want %d", unit.name, points(text), count)
				}
				name := fmt.Sprintf("%s, %d of %d", unit.name, count, limit)

				_, err := maxParser.Parse(text)
				constraint, over := err.(*httpfield.MediaTypeConstraintError)
				if over != (count > limit) || over && constraint.Constraint != httpfield.MediaTypeConstraintMaxLength {
					t.Errorf("MaxLength, %s: %v", name, err)
				}
				if maxParser.Valid(text) {
					t.Errorf("MaxLength, %s: Valid answers true of a text that is no media type", name)
				}
				if _, short := minParser.Parse(text); short != nil {
					constraint, isConstraint := short.(*httpfield.MediaTypeConstraintError)
					if isConstraint != (count < limit) || isConstraint && constraint.Constraint != httpfield.MediaTypeConstraintMinLength {
						t.Errorf("MinLength, %s: %v", name, short)
					}
				} else {
					t.Errorf("MinLength, %s: read", name)
				}
			}
		}
	}
}

// A length refusal's message states the limit, in code points, and no more than that: the limit is
// of the option, or the default, and the count of the text is not stated.
func TestALengthRefusalStatesTheLimit(t *testing.T) {
	five, nine := 5, 9
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: &five, MaxLength: &nine})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"MaxLength", refusalOf(parser.Parse("a/bcdefghi")), "httpfield: the text is longer than MaxLength, which is 9 code points"},
		{"MinLength", refusalOf(parser.Parse("a/bc")), "httpfield: the text is shorter than MinLength, which is 5 code points"},
		{"the default", refusalOf(httpfield.ParseMediaType("a/" + strings.Repeat("\U0001f600", 1023))),
			"httpfield: the text is longer than MaxLength, which is 1024 code points"},
		{"UnmarshalText", new(httpfield.MediaType).UnmarshalText([]byte("a/" + strings.Repeat("b", 1023))),
			"httpfield: the text is longer than MaxLength, which is 1024 code points"},
	} {
		if tc.err == nil || tc.err.Error() != tc.want {
			t.Errorf("%s: %v, want %q", tc.name, tc.err, tc.want)
		}
	}
}

func refusalOf(_ httpfield.MediaType, err error) error { return err }
