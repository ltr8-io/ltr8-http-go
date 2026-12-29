package httpfield_test

import (
	"errors"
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
		{httpfield.MediaTypeOptions{AllowParameters: new(false)}, "text/html;charset=utf-8", httpfield.MediaTypeConstraintAllowParameters},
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
		{httpfield.MediaTypeOptions{Types: *text, AllowParameters: new(false)}, "TEXT/Plain", "text/plain"},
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
