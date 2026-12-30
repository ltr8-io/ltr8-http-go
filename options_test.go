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
		{"StandardMediaType", httpfield.StandardMediaType.Parse, httpfield.StandardMediaType.Valid},
		{"a format of no option", noOption.Parse, noOption.Valid},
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
		max       *int64
		ok        bool
		accepted  int
		parseable bool
	}{
		{"8,192", new(int64(8192)), true, 8192, true},
		{"8,193", new(int64(8193)), false, 0, false},
		{"1", new(int64(1)), true, 1, false},
		{"0", new(int64(0)), false, 0, false},
		{"-1", new(int64(-1)), false, 0, false},
		{"1,024 set", new(int64(1024)), true, 1024, true},
		{"1,025", new(int64(1025)), true, 1025, true},
	} {
		parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: tc.max})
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
	if _, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(1025))}); err == nil {
		t.Error("a MinLength above the default maximum, with no MaxLength, made a parser")
	}
	if _, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(1024))}); err != nil {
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
	if _, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(0))}); err == nil {
		t.Error("MaxLength 0 made a parser")
	}
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(0))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse("a/b"); err != nil {
		t.Error(err)
	}
	parser, err = httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(3)), MaxLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]httpfield.MediaTypeConstraint{"a/": httpfield.MediaTypeConstraintMinLength, "a/bc": httpfield.MediaTypeConstraintMaxLength} {
		if _, err := parser.Parse(text); !isConstraint(err, want) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// Options that admit nothing make no format, each message compared whole and each rule broken
// alone. The format beside the error is nil.
func TestOptions(t *testing.T) {
	long := strings.Repeat("a", 128)
	for _, tc := range []struct {
		name    string
		options httpfield.MediaTypeOptions
		message string
	}{
		{"MinLength below 0", httpfield.MediaTypeOptions{MinLength: new(int64(-1))}, "httpfield: MinLength is -1, below 0"},
		{"MaxLength 0", httpfield.MediaTypeOptions{MaxLength: new(int64(0))}, "httpfield: MaxLength is 0, outside 1 to 8192"},
		{"MaxLength below 0", httpfield.MediaTypeOptions{MaxLength: new(int64(-5))}, "httpfield: MaxLength is -5, outside 1 to 8192"},
		{"MaxLength above the bound", httpfield.MediaTypeOptions{MaxLength: new(int64(8193))}, "httpfield: MaxLength is 8193, outside 1 to 8192"},
		{"MinLength above MaxLength", httpfield.MediaTypeOptions{MinLength: new(int64(11)), MaxLength: new(int64(10))},
			"httpfield: MinLength is 11, above the MaxLength, 10"},
		{"MinLength above the default", httpfield.MediaTypeOptions{MinLength: new(int64(1025))},
			"httpfield: MinLength is 1025, above the MaxLength, 1024"},
		{"Types empty", httpfield.MediaTypeOptions{Types: []string{}}, "httpfield: Types is empty, and admits nothing"},
		{"Suffixes empty", httpfield.MediaTypeOptions{Suffixes: []string{}}, "httpfield: Suffixes is empty, and admits nothing"},
		{"Types a name that is none", httpfield.MediaTypeOptions{Types: []string{"text", "a b"}},
			"httpfield: Types[1] is not a restricted-name"},
		{"Types the first of two that are none", httpfield.MediaTypeOptions{Types: []string{"*", "a b"}},
			"httpfield: Types[0] is not a restricted-name"},
		{"Types a name of 128", httpfield.MediaTypeOptions{Types: []string{long}}, "httpfield: Types[0] is not a restricted-name"},
		{"Types an empty name", httpfield.MediaTypeOptions{Types: []string{"a", ""}}, "httpfield: Types[1] is not a restricted-name"},
		{"Types a name beyond ASCII", httpfield.MediaTypeOptions{Types: []string{"téxt"}},
			"httpfield: Types[0] is not a restricted-name"},
		{"Suffixes a name that is none", httpfield.MediaTypeOptions{Suffixes: []string{"json", "-x"}},
			"httpfield: Suffixes[1] is not a restricted-name"},
		{"Suffixes a name with a +", httpfield.MediaTypeOptions{Suffixes: []string{"json", "a+b"}},
			"httpfield: Suffixes[1] holds a +"},
		{"Suffixes a +", httpfield.MediaTypeOptions{Suffixes: []string{"+"}}, "httpfield: Suffixes[0] is not a restricted-name"},
	} {
		parser, err := httpfield.NewMediaTypeFormat(tc.options)
		if err == nil || err.Error() != tc.message {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.message)
		}
		if parser != nil {
			t.Errorf("%s: a format beside the error", tc.name)
		}
	}
	// Types may hold a "+": a type is a restricted-name, and the name of a suffix alone may not.
	if _, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"a+b"}}); err != nil {
		t.Error(err)
	}
}

// What an option admits: a type or a suffix compared without ASCII case, a list a set, and the
// zero parser the one of no option.
func TestWhatTheOptionsAdmit(t *testing.T) {
	read := func(o httpfield.MediaTypeOptions, text string) error {
		t.Helper()
		parser, err := httpfield.NewMediaTypeFormat(o)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parser.Parse(text)
		if parser.Valid(text) != (err == nil) {
			t.Errorf("%q: Valid disagrees with Parse", text)
		}
		return err
	}
	types := httpfield.MediaTypeOptions{Types: []string{"Text", "image", "TEXT"}}
	for text, want := range map[string]bool{"text/x": true, "TEXT/x": true, "image/png": true, "audio/x": false,
		"textual/x": false, "tex/x": false, "texts/x": false} {
		if got := read(types, text) == nil; got != want {
			t.Errorf("Types %q: %v", text, got)
		}
	}
	suffixes := httpfield.MediaTypeOptions{Suffixes: []string{"JSON", "xml"}}
	for text, want := range map[string]bool{"a/json": true, "a/JSON": true, "a/ld+json": true, "a/x+Json": true, "a/a+b+xml": true,
		"a/jsonx": false, "a/xjson": false, "a/ld+jsonx": false, "a/json+": false, "a/+": false, "a/a+": false, "a/b": false,
		"a/xml+json": true, "a/xml+other": false, "a/json+other": false} {
		if got := read(suffixes, text) == nil; got != want {
			t.Errorf("Suffixes %q: %v", text, got)
		}
	}
	// A text is judged first by its syntax, a parameter under RefuseParameters among it, and then
	// by Types and Suffixes in that order.
	all := httpfield.MediaTypeOptions{RefuseParameters: true, Types: []string{"image"}, Suffixes: []string{"json"}}
	if err := read(all, "text/x;a=b"); !isSyntax(err, httpfield.MediaTypeReasonParameter, 7) {
		t.Errorf("a parameter under RefuseParameters: %v", err)
	}
	for text, want := range map[string]httpfield.MediaTypeConstraint{
		"text/x": httpfield.MediaTypeConstraintTypes, "image/x": httpfield.MediaTypeConstraintSuffixes} {
		if err := read(all, text); !isConstraint(err, want) {
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}
	if err := read(all, "image/x+json"); err != nil {
		t.Error(err)
	}
	for _, text := range []string{"image/x;", "image/x; ;", "image/x ;\t; "} {
		if err := read(all, text); !isConstraint(err, httpfield.MediaTypeConstraintSuffixes) {
			t.Errorf("%q: a media type of empty parameters holds none: %v", text, err)
		}
	}
	if err := read(all, "*/x;a"); !isSyntax(err, httpfield.MediaTypeReasonMediaRange, 0) {
		t.Errorf("a text that is no media type is refused for that first: %v", err)
	}
	// RefuseParameters false is the default, and reads as a format of no option.
	if err := read(httpfield.MediaTypeOptions{RefuseParameters: false}, "a/b;c=d"); err != nil {
		t.Error(err)
	}
}

// A parser keeps its own copy of the lists, and none of the caller's pointers.
func TestNothingOfTheCallerIsKept(t *testing.T) {
	types, suffixes := []string{"text", "image"}, []string{"json", "xml"}
	minLength, maxLength := int64(3), int64(20)
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		MinLength: &minLength, MaxLength: &maxLength, RefuseParameters: true, Types: types, Suffixes: suffixes})
	if err != nil {
		t.Fatal(err)
	}
	// The caller changes each thing it gave, the first and the last of a list among them.
	types[0], types[1] = "audio", "video"
	suffixes[0], suffixes[1] = "yaml", "zip"
	minLength, maxLength = 100, 100
	for text, want := range map[string]bool{"text/a+json": true, "image/a+xml": true, "audio/a+yaml": false, "video/a+zip": false,
		"text/a+json;a=b": false, "text/a+jsonxxxxxxxxxxxxxxxxxxxxx": false} {
		if got := parser.Valid(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	// Two lists that are valid and differ make two parsers, each its own.
	a, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"text"}, Suffixes: []string{"json"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"image"}, Suffixes: []string{"xml"}})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Valid("text/a+json") || a.Valid("image/a+xml") || !b.Valid("image/a+xml") || b.Valid("text/a+json") {
		t.Error("two parsers share their lists")
	}
}

// The format of no option reads as StandardMediaType does, and its accessors answer what holds in
// it, the defaults among it. The zero MediaTypeFormat is none that a caller made, and panics where
// it is used, naming the constructor; a nil one panics as Go does.
func TestZeroValues(t *testing.T) {
	made, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []*httpfield.MediaTypeFormat{made, httpfield.StandardMediaType} {
		if got, err := f.Parse("text/html;a=b"); err != nil || got.String() != "text/html;a=b" {
			t.Errorf("the format of no option reads %q, %v", got, err)
		}
		if _, err := f.Parse(strings.Repeat("a", 1025)); !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) {
			t.Error(err)
		}
		types, hasTypes := f.Types()
		suffixes, hasSuffixes := f.Suffixes()
		if f.MinLength() != 0 || f.MaxLength() != 1024 || f.RefuseParameters() || hasTypes || types != nil ||
			hasSuffixes || suffixes != nil {
			t.Errorf("the format of no option holds %d, %d, %v, %q, %q", f.MinLength(), f.MaxLength(),
				f.RefuseParameters(), types, suffixes)
		}
	}
	var zero httpfield.MediaTypeFormat
	for name, use := range map[string]func(){
		"Parse":         func() { _, _ = zero.Parse("a/b") },
		"Valid":         func() { zero.Valid("a/b") },
		"TryParseBytes": func() { zero.TryParseBytes([]byte("a/b"), 0, 3) },
		"Append":        func() { _, _ = zero.Append(nil, mustParse(t, "a/b")) },
		"AppendString":  func() { _, _ = zero.AppendString(nil, "a/b") },
		"AppendParts":   func() { _, _ = zero.AppendParts(nil, "a/b", 0, 3, 1, 3) },
		"WritableParts": func() { zero.WritableParts("a/b", 0, 3, 1, 3) },
		"MaxLength":     func() { zero.MaxLength() },
		"Types":         func() { zero.Types() },
		"ParseMediaTypeValue": func() {
			_, _ = httpfield.ParseMediaTypeValue(&zero, "a/b", func(string, int, int, int, int) int { return 0 })
		},
	} {
		func() {
			defer func() {
				if r := recover(); r != "httpfield: the zero MediaTypeFormat reads and writes nothing; NewMediaTypeFormat makes one" {
					t.Errorf("%s of the zero format: %v", name, r)
				}
			}()
			use()
		}()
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

// An option that is refused makes no format, whatever the options before it set: the value beside
// the error is nil, which reads nothing, and never a format of the options that came before.
func TestTheFormatBesideARefusalIsNil(t *testing.T) {
	sets := map[string]httpfield.MediaTypeOptions{
		"MaxLength":        {MaxLength: new(int64(8192))},
		"MinLength":        {MinLength: new(int64(1))},
		"RefuseParameters": {RefuseParameters: true},
		"all of them":      {MinLength: new(int64(2)), MaxLength: new(int64(8192)), RefuseParameters: true, Types: []string{"text"}},
	}
	refusals := map[string]func(o *httpfield.MediaTypeOptions){
		"empty Types":       func(o *httpfield.MediaTypeOptions) { o.Types = []string{} },
		"empty Suffixes":    func(o *httpfield.MediaTypeOptions) { o.Suffixes = []string{} },
		"bad Types":         func(o *httpfield.MediaTypeOptions) { o.Types = []string{"a", "*"} },
		"bad Suffixes":      func(o *httpfield.MediaTypeOptions) { o.Suffixes = []string{"json", "x+y"} },
		"a Suffixes with +": func(o *httpfield.MediaTypeOptions) { o.Suffixes = []string{"+"} },
	}
	for setName, set := range sets {
		for refusalName, refuse := range refusals {
			options := set
			refuse(&options)
			format, err := httpfield.NewMediaTypeFormat(options)
			if err == nil || format != nil {
				t.Errorf("%s, %s: %v, %v", setName, refusalName, format, err)
			}
		}
	}
}

// A format's accessors answer its options as they hold in it, and a format made again of them
// reads and writes as the first does.
func TestTheAccessorsAnswerWhatHolds(t *testing.T) {
	types, suffixes := []string{"Text", "image"}, []string{"JSON"}
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(3)), MaxLength: new(int64(40)),
		RefuseParameters: true, Types: types, Suffixes: suffixes})
	if err != nil {
		t.Fatal(err)
	}
	gotTypes, hasTypes := f.Types()
	gotSuffixes, hasSuffixes := f.Suffixes()
	if f.MinLength() != 3 || f.MaxLength() != 40 || !f.RefuseParameters() || !hasTypes || !hasSuffixes ||
		!reflect.DeepEqual(gotTypes, types) || !reflect.DeepEqual(gotSuffixes, suffixes) {
		t.Fatalf("%d %d %v %q %q", f.MinLength(), f.MaxLength(), f.RefuseParameters(), gotTypes, gotSuffixes)
	}
	// What an accessor answers is the caller's own: a change to it changes nothing of the format.
	gotTypes[0], gotSuffixes[0] = "audio", "xml"
	if again, _ := f.Types(); again[0] != "Text" {
		t.Errorf("a change to what Types answered changed the format: %q", again)
	}
	again, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(f.MinLength()),
		MaxLength: new(f.MaxLength()), RefuseParameters: f.RefuseParameters(), Types: types, Suffixes: suffixes})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"text/a+json", "TEXT/b+JSON", "image/json", "a/", "text/a+json;a=b", "audio/json",
		"text/xml", "text/" + strings.Repeat("a", 40)} {
		if f.Valid(text) != again.Valid(text) || f.WritableString(text) != again.WritableString(text) {
			t.Errorf("%q: the format made again answers otherwise", text)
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
		largest, smallest, upper := int64(limit), int64(limit), int64(8192)
		maxParser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: &largest})
		if err != nil {
			t.Fatal(err)
		}
		minParser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: &smallest, MaxLength: &upper})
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
	five, nine := int64(5), int64(9)
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: &five, MaxLength: &nine})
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
		{"the default", refusalOf(httpfield.StandardMediaType.Parse("a/" + strings.Repeat("\U0001f600", 1023))),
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

// The format of no option reads as StandardMediaType does: the suite asks every case of both.
var noOption = func() *httpfield.MediaTypeFormat {
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{})
	if err != nil {
		panic(err)
	}
	return f
}()
