package httpfield_test

import (
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// The library's own refusal of a length holds the text's length in code points as Count, beside the
// bound as Bound: of a read, the text or the range read; of a write, the text it would have
// written. Each text holds U+1F600, which is four octets, two UTF-16 units and one code point, so
// a count of anything but code points is seen. One text of each pair is of more than four times
// the maximum in octets, which the judgement refuses with no byte read, and the error counts it
// whole all the same; the other is between, and counted. A value's canonical text is ASCII, so a
// write of a value counts its octets. A constraint that is no length holds -1 for each.
func TestALengthRefusalCountsTheWholeText(t *testing.T) {
	const wide = "\U0001F600"
	type refused struct {
		constraint string
		count      int64
		bound      int64
	}
	mediaOf := func(err error) refused {
		e, ok := err.(*httpfield.MediaTypeConstraintError)
		if !ok {
			return refused{constraint: "not a MediaTypeConstraintError"}
		}
		return refused{string(e.Constraint), e.Count, e.Bound}
	}
	acceptOf := func(err error) refused {
		e, ok := err.(*httpfield.AcceptConstraintError)
		if !ok {
			return refused{constraint: "not an AcceptConstraintError"}
		}
		return refused{string(e.Constraint), e.Count, e.Bound}
	}
	media, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(8)), MaxLength: new(int64(64))})
	if err != nil {
		t.Fatal(err)
	}
	accept, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MinLength: new(int64(8)), MaxLength: new(int64(64))})
	if err != nil {
		t.Fatal(err)
	}
	between := "a/" + strings.Repeat(wide, 63) // 65 code points in 254 octets
	past := "a/" + strings.Repeat(wide, 70)    // 72 code points in 282 octets
	short := wide + "/" + wide                 // 3 code points in 9 octets
	shortest := "a/" + wide                    // 3 code points in 6 octets, fewer than the least
	wrap := func(s string) string { return "::" + s + "::" }
	for _, tc := range []struct {
		text string
		want refused
	}{
		{between, refused{"MaxLength", 65, 64}},
		{past, refused{"MaxLength", 72, 64}},
		{short, refused{"MinLength", 3, 8}},
		{shortest, refused{"MinLength", 3, 8}},
	} {
		w := wrap(tc.text)
		to := len(w) - 2
		for name, err := range map[string]error{
			"MediaType Parse":            errOf(media.Parse(tc.text)),
			"MediaType ParseRange":       errOf(media.ParseRange(w, 2, to)),
			"MediaType ParseBytes":       errOf(media.ParseBytes([]byte(w), 2, to)),
			"MediaType ParseString":      errOf(media.ParseString(tc.text)),
			"MediaType ParseStringRange": errOf(media.ParseStringRange(w, 2, to)),
			"MediaType AppendString":     errOf(media.AppendString(nil, tc.text)),
			"MediaType AppendParts":      errOf(media.AppendParts(nil, w, 2, to, 3, to)),
		} {
			if got := mediaOf(err); got != tc.want {
				t.Errorf("%s of %q: %+v, want %+v", name, tc.text, got, tc.want)
			}
		}
		for name, err := range map[string]error{
			"Accept Parse":                errOf(accept.Parse(tc.text)),
			"Accept ParseRange":           errOf(accept.ParseRange(w, 2, to)),
			"Accept ParseBytes":           errOf(accept.ParseBytes([]byte(w), 2, to)),
			"Accept ParseMediaRange":      errOf(accept.ParseMediaRange(tc.text)),
			"Accept ParseMediaRangeRange": errOf(accept.ParseMediaRangeRange(w, 2, to)),
			"Accept ParseMediaRangeBytes": errOf(accept.ParseMediaRangeBytes([]byte(w), 2, to)),
			"Accept ParseString":          errOf(accept.ParseString(tc.text)),
			"Accept AppendString":         errOf(accept.AppendString(nil, tc.text)),
		} {
			if got := acceptOf(err); got != tc.want {
				t.Errorf("%s of %q: %+v, want %+v", name, tc.text, got, tc.want)
			}
		}
	}

	// UnmarshalText is StandardMediaType's read, and counts as it does.
	for _, n := range []int{1025, 4097, 1 << 20} {
		var m httpfield.MediaType
		if got, want := mediaOf(m.UnmarshalText([]byte(strings.Repeat("a", n)))), (refused{"MaxLength", int64(n), 1024}); got != want {
			t.Errorf("UnmarshalText of %d octets: %+v, want %+v", n, got, want)
		}
	}

	// A write of a value counts its canonical text, which the format would have written.
	narrowMedia, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(16))})
	if err != nil {
		t.Fatal(err)
	}
	long := mustParse(t, "Text/HTML; Charset=UTF-8")
	if got, want := mediaOf(errOf(narrowMedia.Append(nil, long))), (refused{"MaxLength", 23, 16}); got != want {
		t.Errorf("Append of %q: %+v, want %+v", long, got, want)
	}
	tiny := mustParse(t, "a/b")
	if got, want := mediaOf(errOf(media.Append(nil, tiny))), (refused{"MinLength", 3, 8}); got != want {
		t.Errorf("Append of %q: %+v, want %+v", tiny, got, want)
	}
	field, err := httpfield.StandardAccept.Parse("text/html;q=0.5,  application/json")
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(8))})
	if err != nil {
		t.Fatal(err)
	}
	// The canonical text is "text/html;q=0.5, application/json", of 33 code points.
	if got, want := acceptOf(errOf(narrow.Append(nil, field))), (refused{"MaxLength", 33, 8}); got != want {
		t.Errorf("Append of %q: %+v, want %+v", field, got, want)
	}
	ranged, err := httpfield.StandardAccept.ParseMediaRange("application/json")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := acceptOf(errOf(narrow.AppendMediaRange(nil, ranged))), (refused{"MaxLength", 16, 8}); got != want {
		t.Errorf("AppendMediaRange of %q: %+v, want %+v", ranged, got, want)
	}

	// A constraint that is no length holds no count and no bound.
	typed, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"text"}, AllowParameters: new(false)})
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"Parse, Types":           errOf(typed.Parse("image/png")),
		"Parse, AllowParameters": errOf(typed.Parse("text/html;a=b")),
		"Append, Types":          errOf(typed.Append(nil, mustParse(t, "image/png"))),
		"AppendString, Types":    errOf(typed.AppendString(nil, "image/png")),
	} {
		if got := mediaOf(err); got.count != -1 || got.bound != -1 {
			t.Errorf("%s: %+v, want a Count and a Bound of -1", name, got)
		}
	}
}
