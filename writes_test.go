package httpfield_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// constraintOf is the constraint, the count and the bound of a length or a value's refusal, of a
// media type or of Accept, and "" where err is neither.
func lengthOf(err error) (string, int64, int64) {
	if e, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); ok {
		return string(e.Constraint), e.Count, e.Bound
	}
	if e, ok := errors.AsType[*httpfield.AcceptConstraintError](err); ok {
		return string(e.Constraint), e.Count, e.Bound
	}
	return "", 0, 0
}

// A write is judged under the format's options, as the hub's suite states a write of version 3 of
// its case format. A text the format reads may be written in a spelling that breaks a length of
// its own, and its write is refused for that length with the code points written as its count:
// these are the suite's thirteen spellings out of bounds, which the runner of version 2 does not
// read. Writable agrees, and the refused write appends nothing.
func TestASpellingOutOfBoundsIsRefusedByTheWrite(t *testing.T) {
	media := func(min, max int64) *httpfield.MediaTypeFormat {
		o := httpfield.MediaTypeOptions{}
		if min > 0 {
			o.MinLength = new(min)
		}
		if max > 0 {
			o.MaxLength = new(max)
		}
		f, err := httpfield.NewMediaTypeFormat(o)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	accept := func(min, max int64) *httpfield.AcceptFormat {
		o := httpfield.AcceptOptions{}
		if min > 0 {
			o.MinLength = new(min)
		}
		if max > 0 {
			o.MaxLength = new(max)
		}
		f, err := httpfield.NewAcceptFormat(o)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, tc := range []struct {
		id         string
		read       func() (caseWrite, error)
		constraint string
		count      int64
		bound      int64
	}{
		{"choice-length-limit.spelling.2", mediaWrite(media(8, 0), "a/b ; c=d"), "MinLength", 7, 8},
		{"choice-length-limit.spelling.3", mediaWrite(media(9, 0), "a/b ; c=d"), "MinLength", 7, 9},
		{"choice-length-limit.spelling.5", mediaWrite(media(8, 0), `A/B;C="d"`), "MinLength", 7, 8},
		{"choice-length-limit.spelling.6", mediaWrite(media(9, 0), `A/B;C="d"`), "MinLength", 7, 9},
		{"choice-accept-length.default.9", acceptWrite(accept(0, 0), strings.Repeat("a/b,", 255)+"c/de"), "MaxLength", 1279, 1024},
		{"choice-accept-length.spelling.2", acceptWrite(accept(10, 0), "a/b;q=0.500"), "MinLength", 9, 10},
		{"choice-accept-length.spelling.3", acceptWrite(accept(11, 0), "a/b;q=0.500"), "MinLength", 9, 11},
		{"choice-accept-length.spelling.5", acceptWrite(accept(4, 0), "a/b ; q=1"), "MinLength", 3, 4},
		{"choice-accept-length.spelling.6", acceptWrite(accept(0, 7), "a/b,c/d"), "MaxLength", 8, 7},
		{"choice-accept-length.spelling.9", acceptWrite(accept(15, 0), "a/b;q=0.500,c/d"), "MinLength", 14, 15},
		{"choice-accept-length.spelling.11", rangeWrite(accept(10, 0), "a/b;q=0.500"), "MinLength", 9, 10},
		{"choice-accept-length.spelling.12", rangeWrite(accept(11, 0), "a/b;q=0.500"), "MinLength", 9, 11},
		{"choice-accept-length.spelling.14", rangeWrite(accept(4, 0), "a/b ; q=1"), "MinLength", 3, 4},
	} {
		w, err := tc.read()
		if err != nil {
			t.Errorf("%s: the read is refused: %v", tc.id, err)
			continue
		}
		out, err := w.append([]byte("x"))
		if c, count, bound := lengthOf(err); c != tc.constraint || count != tc.count || bound != tc.bound ||
			string(out) != "x" || w.writable {
			t.Errorf("%s: %q, %v, writable %v, want %s of %d against %d", tc.id, out, err, w.writable,
				tc.constraint, tc.count, tc.bound)
		}
	}
}

// caseWrite is a write of a value read, and whether the format judges it writable.
type caseWrite struct {
	append   func([]byte) ([]byte, error)
	writable bool
}

func mediaWrite(f *httpfield.MediaTypeFormat, text string) func() (caseWrite, error) {
	return func() (w caseWrite, err error) {
		m, err := f.Parse(text)
		w.append = func(d []byte) ([]byte, error) { return f.Append(d, m) }
		w.writable = f.Writable(m)
		return w, err
	}
}

func acceptWrite(f *httpfield.AcceptFormat, text string) func() (caseWrite, error) {
	return func() (w caseWrite, err error) {
		a, err := f.Parse(text)
		w.append = func(d []byte) ([]byte, error) { return f.Append(d, a) }
		w.writable = f.Writable(a)
		return w, err
	}
}

func rangeWrite(f *httpfield.AcceptFormat, text string) func() (caseWrite, error) {
	return func() (w caseWrite, err error) {
		r, err := f.ParseMediaRange(text)
		w.append = func(d []byte) ([]byte, error) { return f.AppendMediaRange(d, r) }
		w.writable = f.WritableMediaRange(r)
		return w, err
	}
}

// A media type refused for a constraint on its value is read again without it and written again
// under every option, and the write is refused for the same constraint, with no count; a refusal
// of a length on a read and on the write of the same text holds the text's code points; and a
// write under options that admit it is the canonical text. These are version 3's writes under
// options, of the media type, of a media range and of Accept.
func TestAWriteUnderOptions(t *testing.T) {
	text := new([]string{"text"})
	json := new([]string{"json"})
	for _, tc := range []struct {
		options    httpfield.MediaTypeOptions
		text       string
		constraint httpfield.MediaTypeConstraint
	}{
		{httpfield.MediaTypeOptions{Types: *text}, "Image/PNG", httpfield.MediaTypeConstraintTypes},
		{httpfield.MediaTypeOptions{Suffixes: *json}, "application/ld+xml", httpfield.MediaTypeConstraintSuffixes},
		{httpfield.MediaTypeOptions{Suffixes: *json}, "application/jsonx", httpfield.MediaTypeConstraintSuffixes},
		{httpfield.MediaTypeOptions{Types: *text, MaxLength: new(int64(9))}, "image/png", httpfield.MediaTypeConstraintTypes},
	} {
		f, err := httpfield.NewMediaTypeFormat(tc.options)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Parse(tc.text); !isConstraint(err, tc.constraint) {
			t.Errorf("%q: the read answers %v, want %s", tc.text, err, tc.constraint)
		}
		v := mustParse(t, tc.text)
		out, err := f.Append([]byte("x"), v)
		if c, count, bound := lengthOf(err); c != string(tc.constraint) || count != -1 || bound != -1 ||
			string(out) != "x" || f.Writable(v) {
			t.Errorf("%q: the write again answers %q, %#v", tc.text, out, err)
		}
	}
	for _, tc := range []struct {
		options httpfield.MediaTypeOptions
		text    string
		written string
	}{
		{httpfield.MediaTypeOptions{Types: *text, RefuseParameters: true}, "TEXT/Plain", "text/plain"},
		{httpfield.MediaTypeOptions{Types: *text, RefuseParameters: true}, "TEXT/Plain ; ;", "text/plain"},
		{httpfield.MediaTypeOptions{Suffixes: *json, MaxLength: new(int64(27))}, "application/LD+JSON ; a=\"b\"", "application/ld+json;a=b"},
	} {
		f, err := httpfield.NewMediaTypeFormat(tc.options)
		if err != nil {
			t.Fatal(err)
		}
		m, err := f.Parse(tc.text)
		if err != nil {
			t.Errorf("%q: %v", tc.text, err)
			continue
		}
		if out, err := f.Append(nil, m); err != nil || string(out) != tc.written || !f.Writable(m) {
			t.Errorf("%q is written %q, %v, want %q", tc.text, out, err, tc.written)
		}
	}
	// choice-accept-length.write-upper-bound.6: a value of 1,637 ranges, which a format of the
	// upper bound reads from its text with bare commas, 6,557 code points, and whose canonical
	// text, a comma and a space between each two, is one past the bound.
	upper, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	field := strings.Repeat("a/b,", 1636) + "c/ddddd;q=0.5"
	value, err := upper.Parse(field)
	if err != nil || len(field) != 6557 || len(slices.Collect(value.Ranges())) != 1637 {
		t.Fatalf("write-upper-bound.6 is not read: %v", err)
	}
	if out, err := upper.Append([]byte("x"), value); string(out) != "x" || upper.Writable(value) {
		t.Errorf("write-upper-bound.6 is written: %v", err)
	} else if c, count, bound := lengthOf(err); c != "MaxLength" || count != 8193 || bound != 8192 {
		t.Errorf("write-upper-bound.6: %v, want MaxLength of 8193", err)
	}
	three, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(3)), MinLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		err   error
		con   string
		count int64
	}{
		{"Accept of a/b,c/d", errOf(three.Parse("a/b,c/d")), "MaxLength", 7},
		{"Accept of a\u00e9", errOf(three.Parse("a\u00e9")), "MinLength", 2},
		{"a media range of a/bc", errOf(three.ParseMediaRange("a/bc")), "MaxLength", 4},
		{"AppendString of Accept", errOf(three.AppendString(nil, "a/b, c/d")), "MaxLength", 8},
		{"AppendString of a character beyond U+FFFF", errOf(three.AppendString(nil, "\U0001F600")), "MinLength", 1},
	} {
		if c, count, bound := lengthOf(tc.err); c != tc.con || count != tc.count || bound != 3 {
			t.Errorf("%s: %v, want %s of %d", tc.name, tc.err, tc.con, tc.count)
		}
	}
}

// writeSyntax records what a write's Syntax is handed, and makes the library's own error of it.
type writeSyntax struct{ text *string }

func (w writeSyntax) Syntax(text string, _ *httpfield.MediaTypeFormat, reason httpfield.MediaTypeReason, index int) error {
	*w.text = fmt.Sprintf("%s %d", text, index)
	return &httpfield.MediaTypeSyntaxError{Reason: reason, Index: index}
}

func (writeSyntax) Length(_ *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint, count, bound int64) error {
	return &httpfield.MediaTypeConstraintError{Constraint: c, Count: count, Bound: bound}
}

func (writeSyntax) Constraint(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int, int) error {
	return &httpfield.MediaTypeConstraintError{Constraint: "Constraint", Count: -1, Bound: -1}
}

// Under RefuseParameters a parameter is refused as the text's syntax, at its first character:
// after a ";" and the spaces and tabs that follow it, before any fault of its own, and after a
// fault of the type or the subtype and the length. An empty parameter is none. False reads as a
// format of no option. A write of a media type with a parameter is refused as the read of its
// canonical text is, for the same reason at the same index, after the length and before Types
// and Suffixes, and a caller's refusal is handed that text and that index; a write of a text and
// of parts is refused as their read is, at the index.
func TestAParameterUnderRefuseParameters(t *testing.T) {
	refuse, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{RefuseParameters: true})
	if err != nil {
		t.Fatal(err)
	}
	unset, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{RefuseParameters: false})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text   string
		reason httpfield.MediaTypeReason
		index  int
	}{
		{"a/b;c=d", httpfield.MediaTypeReasonParameter, 4},
		{"a/b; c=d", httpfield.MediaTypeReasonParameter, 5},
		{"a/b;\tc=d", httpfield.MediaTypeReasonParameter, 5},
		{"a/b;;c=d", httpfield.MediaTypeReasonParameter, 5},
		{"a/b; ;c=d", httpfield.MediaTypeReasonParameter, 6},
		{"a/b ;c=d", httpfield.MediaTypeReasonParameter, 5},
		{"a/b;=", httpfield.MediaTypeReasonParameter, 4},
		{"a/b;\"x\"", httpfield.MediaTypeReasonParameter, 4},
		{"a/b;c=d ", httpfield.MediaTypeReasonParameter, 4},
		{"a/b; c", httpfield.MediaTypeReasonParameter, 5},
		{"a/b;\x01", httpfield.MediaTypeReasonParameter, 4},
		{"a/b;\u00e9=c", httpfield.MediaTypeReasonParameter, 4},
		{"a/b;c=d;c=e", httpfield.MediaTypeReasonParameter, 4},
		{"a/b c=d", httpfield.MediaTypeReasonSeparator, 4},
		{"a/b;c=d,", httpfield.MediaTypeReasonParameter, 4},
		{"a/b\u00e9;c=d", httpfield.MediaTypeReasonSubtypeCharacter, 3},
		{"a\u00e9/b;c=d", httpfield.MediaTypeReasonTypeCharacter, 1},
		{"*/b;c=d", httpfield.MediaTypeReasonMediaRange, 0},
		{"a/b;c=d ;", httpfield.MediaTypeReasonParameter, 4},
		{"a/b; ", "", 0},
		{"a/b;", "", 0},
		{"a/b; ;", "", 0},
		{"a/b ;\t; ", "", 0},
	} {
		_, err := refuse.Parse(tc.text)
		if tc.reason == "" {
			if err != nil || !refuse.Valid(tc.text) {
				t.Errorf("%q under RefuseParameters: %v", tc.text, err)
			}
		} else if !isSyntax(err, tc.reason, tc.index) || refuse.Valid(tc.text) {
			t.Errorf("%q under RefuseParameters: %v, want %s at %d", tc.text, err, tc.reason, tc.index)
		}
		_, plain := httpfield.StandardMediaType.Parse(tc.text)
		if _, got := unset.Parse(tc.text); fmt.Sprint(got) != fmt.Sprint(plain) {
			t.Errorf("%q under RefuseParameters false: %v, and of no option %v", tc.text, got, plain)
		}
		// A range of a larger text counts its index from the larger text's start.
		whole := "x\u00e9" + tc.text + "y"
		_, err = refuse.ParseRange(whole, 3, 3+len(tc.text))
		if tc.reason != "" && !isSyntax(err, tc.reason, 3+tc.index) {
			t.Errorf("%q in a range: %v", tc.text, err)
		}
	}
	// A length is judged first.
	short, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{RefuseParameters: true, MaxLength: new(int64(6))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := short.Parse("a/b;c=d"); !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) {
		t.Errorf("a length after a parameter: %v", err)
	}

	// The write's order: the length, then a parameter, then Types.
	ordered, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{RefuseParameters: true, MaxLength: new(int64(9)),
		Types: []string{"text"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text string
		want string
	}{
		{"a/b;c=dddd", "MaxLength"},
		{"a/b;c=d", "PARAMETER"},
		{"text/b;c=d", "MaxLength"},
		{"text/b;c", "PARAMETER"},
		{"a/b", "Types"},
		{"text/b", ""},
	} {
		m, err := httpfield.StandardMediaType.Parse(tc.text)
		if tc.want == "PARAMETER" && tc.text == "text/b;c" {
			// No value: the write of the text is refused as its read is.
			out, err := ordered.AppendString([]byte("x"), tc.text)
			if string(out) != "x" || !isSyntax(err, httpfield.MediaTypeReasonParameter, 7) || ordered.WritableString(tc.text) {
				t.Errorf("AppendString of %q: %q, %v", tc.text, out, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		out, err := ordered.Append([]byte("x"), m)
		var got string
		switch e := err.(type) {
		case nil:
			got = ""
		case *httpfield.MediaTypeSyntaxError:
			got = string(e.Reason)
			// The write is refused as the read of the text it would write.
			read := errOf(ordered.Parse(m.String()))
			if fmt.Sprintf("%#v", err) != fmt.Sprintf("%#v", read) || e.Index != strings.IndexByte(m.String(), ';')+1 {
				t.Errorf("the write of %q is refused with %#v, and the read of %q with %#v", tc.text, err, m, read)
			}
		case *httpfield.MediaTypeConstraintError:
			got = string(e.Constraint)
		}
		if got != tc.want || ordered.Writable(m) != (tc.want == "") || (tc.want != "") != (string(out) == "x") {
			t.Errorf("the write of %q: %q, %v, want %s", tc.text, out, err, tc.want)
		}
	}
	// A caller's write refusal is handed the canonical text, the reason and the index of the read
	// of that text, which is the library's own error's.
	var handed string
	called, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{RefuseParameters: true,
		WriteRefusal: writeSyntax{&handed}})
	if err != nil {
		t.Fatal(err)
	}
	for text, index := range map[string]int{"Text/HTML ; A=B": 10, "a/b;c=d;e=f": 4, "x-y/ld+json ;\tq=0;a=\"b c\"": 12} {
		m := mustParse(t, text)
		own := errOf(refuse.Append(nil, m))
		if _, err := called.Append(nil, m); !isSyntax(err, httpfield.MediaTypeReasonParameter, index) ||
			handed != fmt.Sprintf("%s %d", m, index) || fmt.Sprintf("%#v", own) != fmt.Sprintf("%#v", err) {
			t.Errorf("%q: a caller's write refusal: %v, handed %q, and the library's %v", text, err, handed, own)
		}
	}
	// AppendString and AppendParts are refused as their read is, at the parameter's first
	// character, and AppendParts counts the index of the library's own error from the text's start.
	const parts = "zz text/html ; a=b"
	if _, err := refuse.AppendParts(nil, parts, 3, len(parts), 7, 12); !isSyntax(err, httpfield.MediaTypeReasonParameter, 15) {
		t.Errorf("AppendParts: %v", err)
	}
	if _, err := called.AppendParts(nil, parts, 3, len(parts), 7, 12); !isSyntax(err, httpfield.MediaTypeReasonParameter, 12) ||
		handed != "text/html ; a=b 12" {
		t.Errorf("AppendParts through a caller's refusal: %v, handed %q", err, handed)
	}
	if _, err := refuse.AppendString(nil, "text/html ; a=b"); !isSyntax(err, httpfield.MediaTypeReasonParameter, 12) {
		t.Errorf("AppendString: %v", err)
	}
	if _, err := refuse.Append(nil, mustParse(t, "text/html;")); err != nil {
		t.Errorf("a media type of no parameter: %v", err)
	}
}
