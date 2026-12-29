package httpfield_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	httpfield "ltr8.io/http"
)

func mustAccept(t *testing.T, text string) httpfield.Accept {
	t.Helper()
	a, err := httpfield.StandardAccept.Parse(text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return a
}

func acceptFormat(t *testing.T, o httpfield.AcceptOptions) *httpfield.AcceptFormat {
	t.Helper()
	f, err := httpfield.NewAcceptFormat(o)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// The weight of a media type is the most specific range's that matches it, the first of two alike,
// and 0 where none does: RFC 9110 section 12.5.1's example, and the order of a field not deciding.
func TestTheWeightOfAMediaType(t *testing.T) {
	const field = "text/*;q=0.3, text/plain;q=0.7, text/plain;format=flowed, text/plain;format=fixed;q=0.4, " +
		"*/*;q=0.5"
	for _, tc := range []struct {
		media string
		want  int
	}{
		{"text/plain;format=flowed", 1000},
		{"text/plain", 700},
		{"text/html", 300},
		{"image/jpeg", 500},
		{"text/plain;format=fixed", 400},
		{"text/plain;level=3", 700},
		{"Text/Plain;Format=FLOWED", 700},
	} {
		m := mustParse(t, tc.media)
		if got := mustAccept(t, field).Weight(m); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.media, got, tc.want)
		}
		// The order of the ranges decides nothing but between two alike.
		ranges := strings.Split(field, ", ")
		slices.Reverse(ranges)
		if got := mustAccept(t, strings.Join(ranges, ", ")).Weight(m); got != tc.want {
			t.Errorf("%s, the field reversed: %d, want %d", tc.media, got, tc.want)
		}
	}
	m := mustParse(t, "a/b")
	for field, want := range map[string]int{"a/b;q=0.2, a/b;q=0.9": 200, "a/b;q=0.9, a/b;q=0.2": 900,
		"a/*;q=0.2, a/*;q=0.9": 200, "": 0, "c/d": 0, "a/b;x=1": 0, "*/*;q=0": 0, "*/*;x=1, a/*": 1000,
		"a/b;x=1;q=0.1, a/b;q=0.2": 200} {
		if got := mustAccept(t, field).Weight(m); got != want {
			t.Errorf("%q of a/b: %d, want %d", field, got, want)
		}
	}
	if got := mustAccept(t, "*/*").Weight(httpfield.MediaType{}); got != 0 {
		t.Errorf("the zero MediaType has the weight %d", got)
	}
}

// A weight is read from "q" in either case, is none of the parameters, and is written in the fewest
// digits that spell it, and not at all where it is 1.
func TestTheWeightOfARange(t *testing.T) {
	for text, want := range map[string]struct {
		canonical string
		weight    int
	}{
		"a/b": {"a/b", 1000}, "a/b;q=1": {"a/b", 1000}, "a/b;q=1.000": {"a/b", 1000}, "a/b;Q=0": {"a/b;q=0", 0},
		"a/b;q=0.": {"a/b;q=0", 0}, "a/b;q=0.500": {"a/b;q=0.5", 500}, "a/b;q=0.05": {"a/b;q=0.05", 50},
		"a/b;q=0.001": {"a/b;q=0.001", 1}, "a/b;q=0.12": {"a/b;q=0.12", 120}, "a/b;q=0.999": {"a/b;q=0.999", 999},
		"A/B;Z=1;Q=0.1;Y=2": {"a/b;y=2;z=1;q=0.1", 100}, "*/*;q=0.3": {"*/*;q=0.3", 300},
		"a/*;charset=UTF-8": {"a/*;charset=utf-8", 1000},
	} {
		r, err := httpfield.StandardAccept.ParseMediaRange(text)
		if err != nil || r.String() != want.canonical || r.Weight() != want.weight {
			t.Errorf("%q: %q of %d, %v, want %q of %d", text, r, r.Weight(), err, want.canonical, want.weight)
			continue
		}
		if _, ok := r.Parameter("q"); ok {
			t.Errorf("%q: the weight is a parameter", text)
		}
	}
	// The weight's value is judged after every parameter, and its index is the first character a
	// qvalue does not admit where it stands.
	for text, want := range map[string]struct {
		reason httpfield.AcceptReason
		index  int
	}{
		"a/b;q=2": {"WEIGHT", 6}, "a/b;q=1.5": {"WEIGHT", 8}, "a/b;q=0.1234": {"WEIGHT", 11},
		"a/b;q=\"1\"": {"WEIGHT", 6}, "a/b;q=1e0": {"WEIGHT", 7}, "a/b;q=.5": {"WEIGHT", 6},
		"a/b;q=0,5": {"SEPARATOR", 7}, "a/b;q=0.5;c=\"": {"UNCLOSED_QUOTE", 12}, "a/b;q=2;c": {"PARAMETER_NAME", 9},
	} {
		_, err := httpfield.StandardAccept.ParseMediaRange(text)
		var syntax *httpfield.AcceptSyntaxError
		if !errors.As(err, &syntax) || syntax.Reason != want.reason || syntax.Index != want.index {
			t.Errorf("%q: %v, want %s at %d", text, err, want.reason, want.index)
		}
	}
	// A second "q", in any case, is a duplicate, judged as the parameters are.
	if _, err := httpfield.StandardAccept.ParseMediaRange("a/b;q=1;Q=0"); err == nil ||
		err.(*httpfield.AcceptSyntaxError).Reason != httpfield.AcceptReasonDuplicateParameter {
		t.Errorf("a second q: %v", err)
	}
}

// Every weight that a qvalue spells is written in the fewest digits, and reads back the same.
func TestEveryWeightIsWrittenAndReadBack(t *testing.T) {
	for w := 0; w <= 1000; w++ {
		var spelled string
		switch {
		case w == 1000:
			spelled = "1"
		default:
			spelled = strings.TrimRight(strings.TrimRight("0."+string(rune('0'+w/100))+string(rune('0'+w/10%10))+
				string(rune('0'+w%10)), "0"), ".")
		}
		r, err := httpfield.StandardAccept.ParseMediaRange("a/b;q=" + spelled)
		if err != nil || r.Weight() != w {
			t.Fatalf("%s: %d, %v", spelled, r.Weight(), err)
		}
		want := "a/b;q=" + spelled
		if w == 1000 {
			want = "a/b"
		}
		if r.String() != want {
			t.Fatalf("%d is written %q, want %q", w, r, want)
		}
		back, err := httpfield.StandardAccept.ParseMediaRange(r.String())
		if err != nil || !back.Equal(r) {
			t.Fatalf("%q reads back as %q, %v", r, back, err)
		}
	}
}

// A star stands only as the whole type of "*/*" or the whole subtype: anywhere else it is a
// character of the name, refused, and a star type before another subtype is refused at the type.
func TestWhereAStarStands(t *testing.T) {
	for text, want := range map[string]string{"*/*": "", "a/*": "", "*/a": "TYPE_CHARACTER", "**/*": "TYPE_CHARACTER",
		"a/**": "SUBTYPE_CHARACTER", "a/*b": "SUBTYPE_CHARACTER", "*a/*": "TYPE_CHARACTER", "*/*+json": "TYPE_CHARACTER"} {
		_, err := httpfield.StandardAccept.ParseMediaRange(text)
		var got string
		if err != nil {
			got = string(err.(*httpfield.AcceptSyntaxError).Reason)
		}
		if got != want {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	r, _ := httpfield.StandardAccept.ParseMediaRange("TEXT/*")
	if r.Type() != "text" || r.Subtype() != "*" || !r.Matches(mustParse(t, "text/x+json")) || r.Matches(mustParse(t, "image/png")) {
		t.Errorf("text/* is %q/%q", r.Type(), r.Subtype())
	}
}

// An index into a field counts from its start, through every element before the one refused, and
// the first element refused decides.
func TestAFieldsIndexCountsFromItsStart(t *testing.T) {
	for text, want := range map[string][2]any{
		"a/b, c":            {httpfield.AcceptReasonNoSlash, 5},
		"a/b,,  ,c/d;q=2":   {httpfield.AcceptReasonWeight, 14},
		"a/b, c/d ":         {httpfield.AcceptReasonTrailingWhitespace, 8},
		"a/b ;x=\"a,b\", c": {httpfield.AcceptReasonNoSlash, 14},
		"x, a/b;q=2":        {httpfield.AcceptReasonNoSlash, 0},
		"a/b;x=\"a":         {httpfield.AcceptReasonUnclosedQuote, 6},
	} {
		_, err := httpfield.StandardAccept.Parse(text)
		var syntax *httpfield.AcceptSyntaxError
		if !errors.As(err, &syntax) || syntax.Reason != want[0] || syntax.Index != want[1] {
			t.Errorf("%q: %v, want %v", text, err, want)
		}
		_, err = httpfield.StandardAccept.ParseRange("\U0001f600"+text+"z", 4, 4+len(text))
		if !errors.As(err, &syntax) || syntax.Reason != want[0] || syntax.Index != want[1].(int)+4 {
			t.Errorf("%q of a range: %v, want %v", text, err, want)
		}
	}
	for _, text := range []string{"", ",", " , ,\t", "a/b,", ", a/b"} {
		a, err := httpfield.StandardAccept.Parse(text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
		}
		if n := len(slices.Collect(a.Ranges())); n != strings.Count(text, "/") {
			t.Errorf("%q: %d ranges", text, n)
		}
	}
}

// The length of a field is judged before anything of it, in code points, and a write is judged by
// the length of its canonical text, which may be longer than the text it was read from.
func TestTheLengthOfAField(t *testing.T) {
	f := acceptFormat(t, httpfield.AcceptOptions{MinLength: new(int64(4)), MaxLength: new(int64(7))})
	if f.MinLength() != 4 || f.MaxLength() != 7 || httpfield.StandardAccept.MaxLength() != 1024 ||
		httpfield.StandardAccept.MinLength() != 0 {
		t.Errorf("the accessors answer %d, %d", f.MinLength(), f.MaxLength())
	}
	for text, want := range map[string]httpfield.AcceptConstraint{"a/b": "MinLength", "a/b,c/d,": "MaxLength",
		"\u00e9\u00e9\u00e9\u00e9": "", "a/b,c/d": "", "x\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9": "MaxLength"} {
		_, err := f.Parse(text)
		var constraint *httpfield.AcceptConstraintError
		switch {
		case want == "" && errors.As(err, &constraint):
			t.Errorf("%q: %v", text, err)
		case want != "" && (!errors.As(err, &constraint) || constraint.Constraint != want ||
			constraint.Bound != map[httpfield.AcceptConstraint]int64{"MinLength": 4, "MaxLength": 7}[want]):
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}
	a, err := f.Parse("a/b,c/d")
	if err != nil || a.String() != "a/b, c/d" {
		t.Fatalf("%q, %v", a, err)
	}
	dst := []byte("keep")
	out, err := f.Append(dst, a)
	if c, ok := err.(*httpfield.AcceptConstraintError); !ok || c.Constraint != "MaxLength" || string(out) != "keep" {
		t.Errorf("a write longer than the text read: %q, %v", out, err)
	}
	if f.Writable(a) || !httpfield.StandardAccept.Writable(a) {
		t.Error("Writable answers otherwise than Append")
	}
	if out, err := f.Append(nil, httpfield.Accept{}); err == nil || out != nil {
		t.Errorf("the zero Accept under a MinLength: %q, %v", out, err)
	}
	if out, err := httpfield.StandardAccept.Append([]byte("x"), httpfield.Accept{}); err != nil || string(out) != "x" {
		t.Errorf("the zero Accept: %q, %v", out, err)
	}
	for _, o := range []httpfield.AcceptOptions{{MinLength: new(int64(-1))}, {MaxLength: new(int64(0))},
		{MaxLength: new(int64(8193))}, {MinLength: new(int64(1025))}, {MinLength: new(int64(9)), MaxLength: new(int64(8))}} {
		if f, err := httpfield.NewAcceptFormat(o); err == nil || f != nil {
			t.Errorf("%+v makes a format", o)
		} else if _, ok := err.(httpfield.AcceptParserError); ok {
			t.Errorf("%+v is refused as a text is: %v", o, err)
		}
	}
	if f, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(8192)), MinLength: new(int64(8192))}); err != nil ||
		f.MaxLength() != 8192 {
		t.Errorf("the greatest bound: %v", err)
	}
}

// The zero MediaRange is written as no range: refused for NO_SLASH at 0, after its length.
func TestTheZeroMediaRangeIsNotWritten(t *testing.T) {
	var zero httpfield.MediaRange
	out, err := httpfield.StandardAccept.AppendMediaRange([]byte("x"), zero)
	if s, ok := err.(*httpfield.AcceptSyntaxError); !ok || s.Reason != httpfield.AcceptReasonNoSlash || s.Index != 0 ||
		string(out) != "x" {
		t.Errorf("%q, %v", out, err)
	}
	if httpfield.StandardAccept.WritableMediaRange(zero) {
		t.Error("the zero MediaRange is writable")
	}
	f := acceptFormat(t, httpfield.AcceptOptions{MinLength: new(int64(1))})
	if _, err := f.AppendMediaRange(nil, zero); err == nil || err.(*httpfield.AcceptConstraintError).Constraint != "MinLength" {
		t.Errorf("the zero MediaRange under a MinLength: %v", err)
	}
	if zero.Type() != "" || zero.Subtype() != "" || zero.Weight() != 0 || zero.String() != "" ||
		zero.Matches(mustParse(t, "a/b")) || !zero.Equal(httpfield.MediaRange{}) {
		t.Error("the zero MediaRange answers something")
	}
	for range zero.Parameters() {
		t.Error("the zero MediaRange has a parameter")
	}
}

type acceptRefusals struct {
	text     string
	from, to int
	reason   httpfield.AcceptReason
	index    int
	count    int64
	calls    int
	answer   error
}

func (r *acceptRefusals) Syntax(text string, from, to int, _ *httpfield.AcceptFormat, reason httpfield.AcceptReason, index int) error {
	r.text, r.from, r.to, r.reason, r.index = text, from, to, reason, index
	r.calls++
	return r.answer
}

func (r *acceptRefusals) Length(text string, from, to int, _ *httpfield.AcceptFormat, _ httpfield.AcceptConstraint, count, _ int64) error {
	r.text, r.from, r.to, r.count = text, from, to, count
	r.calls++
	return r.answer
}

type acceptWrites struct {
	text  string
	count int64
	calls int
}

func (w *acceptWrites) Syntax(text string, _ *httpfield.AcceptFormat, _ httpfield.AcceptReason, _ int) error {
	w.text = text
	w.calls++
	return errOwn
}

func (w *acceptWrites) Length(_ *httpfield.AcceptFormat, _ httpfield.AcceptConstraint, count, _ int64) error {
	w.count = count
	w.calls++
	return errOwn
}

// A caller's refusal is handed the very text, the range, and an index into the text; a quiet read
// calls none; a nil answer panics.
func TestACallersAcceptRefusal(t *testing.T) {
	read := &acceptRefusals{answer: errOwn}
	write := &acceptWrites{}
	f := acceptFormat(t, httpfield.AcceptOptions{MaxLength: new(int64(10)), ReadRefusal: read, WriteRefusal: write})
	const text = "\U0001f600a/b, c;d"
	if _, err := f.ParseRange(text, 4, len(text)); err != errOwn || read.text != text || read.from != 4 ||
		read.to != len(text) || read.reason != httpfield.AcceptReasonNoSlash || read.index != 9 {
		t.Errorf("%v, %+v", err, read)
	}
	octets := []byte("zz\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9/\u00e9\u00e9\u00e9\u00e9")
	if _, err := f.ParseMediaRangeBytes(octets, 2, len(octets)); err != errOwn || read.text != string(octets) ||
		read.from != 2 || read.count != 11 {
		t.Errorf("%v, %+v", err, read)
	}
	// A range of octets that ends before the slice does is handed the octets to its end, and no
	// further, so that every index is one into the caller's array.
	field := []byte("xa/b;c, d/e")
	for name, err := range map[string]error{
		"ParseBytes":           errOf(f.ParseBytes(field, 1, 6)),
		"ParseMediaRangeBytes": errOf(f.ParseMediaRangeBytes(field, 1, 6)),
		"ParseStringBytes":     errOf(f.ParseStringBytes(field, 1, 6)),
	} {
		if err != errOwn || read.text != "xa/b;c" || read.from != 1 || read.to != 6 ||
			read.reason != httpfield.AcceptReasonParameterName || read.index != 6 {
			t.Errorf("%s: %v, %+v", name, err, read)
		}
	}
	calls := read.calls
	if _, ok := f.TryParse(text); ok || f.Valid(text) || f.ValidMediaRange("a") || read.calls != calls {
		t.Error("a quiet read called the refusal")
	}
	if _, ok := f.TryParseMediaRangeRange("a/b", 0, 3); !ok {
		t.Error("a quiet read refused a range")
	}
	if _, err := f.AppendString(nil, "a/b;c"); err != errOwn || write.text != "a/b;c" {
		t.Errorf("%v, %+v", err, write)
	}
	if _, err := f.AppendString(nil, "a/b;c=\u00e9\u00e9\u00e9\u00e9\u00e9"); err != errOwn || write.count != 11 {
		t.Errorf("%v, %+v", err, write)
	}
	long := mustAccept(t, "a/b, c/d, e/f")
	if _, err := f.Append(nil, long); err != errOwn || write.count != 13 {
		t.Errorf("%v, %+v", err, write)
	}
	read.answer = nil
	func() {
		defer func() {
			if r := recover(); r == nil || !strings.Contains(r.(string), "AcceptReadRefusal's Syntax") {
				t.Errorf("a nil answer: %v", r)
			}
		}()
		_, _ = f.Parse("x")
	}()
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("the zero AcceptFormat read")
			}
		}()
		var zero httpfield.AcceptFormat
		zero.Valid("a/b")
	}()
}

// A read of octets holds nothing of them, and a read of a string holds no more than the canonical
// text needs.
func TestAReadOfOctetsHoldsNoneOfThem(t *testing.T) {
	octets := []byte("a/b;c=d, E/F")
	a, err := httpfield.StandardAccept.ParseBytes(octets, 0, len(octets))
	if err != nil {
		t.Fatal(err)
	}
	r, err := httpfield.StandardAccept.ParseMediaRangeBytes(octets, 0, 7)
	if err != nil {
		t.Fatal(err)
	}
	s, err := httpfield.StandardAccept.ParseStringBytes(octets, 0, len(octets))
	if err != nil {
		t.Fatal(err)
	}
	for i := range octets {
		octets[i] = 'x'
	}
	if a.String() != "a/b;c=d, e/f" || r.String() != "a/b;c=d" || s != "a/b;c=d, E/F" {
		t.Errorf("the values changed with the octets: %q %q %q", a, r, s)
	}
	text := "A/B"
	if s, err := httpfield.StandardAccept.ParseString(text); err != nil || s != text {
		t.Errorf("%q, %v", s, err)
	}
}

// Reading a field is reading each element alone where the list rule splits it, with each index
// moved by the element's start: for generated fields, the field's answer is its elements'.
func TestAFieldIsItsElements(t *testing.T) {
	rng := rand.New(rand.NewPCG(9110, 12))
	pieces := []string{"a", "b", "/", "*", ";", "=", "q", "Q", "0", "1", ".", "5", ",", " ", "\t", "\"", "\\", "x",
		"\u00e9", "\x00", "(", "+"}
	for range 50000 {
		var b strings.Builder
		for range rng.IntN(16) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		if err := fieldIsItsElements(b.String()); err != nil {
			t.Fatal(err)
		}
	}
}

// fieldIsItsElements holds the read of text as a field to the reads of its elements alone, the
// checks to the read, and the text written to the value read; FuzzRead asks it too.
func fieldIsItsElements(text string) error {
	got, gerr := httpfield.StandardAccept.Parse(text)
	var want []httpfield.MediaRange
	var werr error
	for start := httpfield.ListElementStart(text, 0, len(text)); start < len(text); {
		end := httpfield.ListElementEnd(text, start, len(text))
		r, err := httpfield.StandardAccept.ParseMediaRangeRange(text, start, end)
		if err != nil {
			werr = err
			break
		}
		want = append(want, r)
		start = httpfield.ListElementStart(text, end, len(text))
	}
	if points(text) > 1024 {
		if _, ok := gerr.(*httpfield.AcceptConstraintError); !ok {
			return fmt.Errorf("%q: %v, want a refusal of its length", text, gerr)
		}
		return nil
	}
	switch {
	case (gerr == nil) != (werr == nil):
		return fmt.Errorf("%q: %v, and its elements %v", text, gerr, werr)
	case gerr != nil:
		g, ok1 := gerr.(*httpfield.AcceptSyntaxError)
		w, ok2 := werr.(*httpfield.AcceptSyntaxError)
		if !ok1 || !ok2 || *g != *w {
			return fmt.Errorf("%q: %v, and its elements %v", text, gerr, werr)
		}
	case !slices.EqualFunc(slices.Collect(got.Ranges()), want, httpfield.MediaRange.Equal):
		return fmt.Errorf("%q: %q, and its elements %q", text, got, want)
	default:
		back, err := httpfield.StandardAccept.Parse(got.String())
		if err != nil || !back.Equal(got) {
			return fmt.Errorf("%q is written %q, which reads %q, %v", text, got, back, err)
		}
	}
	if httpfield.StandardAccept.Valid(text) != (gerr == nil) || httpfield.StandardAccept.WritableString(text) != (gerr == nil) {
		return fmt.Errorf("%q: the checks answer otherwise than the read", text)
	}
	return nil
}

// A media type that a range names matches the range, and a media range is no media type.
func TestARangeMatches(t *testing.T) {
	for _, tc := range []struct {
		rng, media string
		want       bool
	}{
		{"text/html", "TEXT/HTML", true}, {"text/html", "text/html;level=1", true},
		{"text/html;level=1", "text/html", false}, {"text/html;level=1", "text/html;Level=\"1\"", true},
		{"text/html;level=1", "text/html;level=2", false}, {"text/*;charset=utf-8", "text/x;charset=UTF-8", true},
		{"text/*;a=B", "text/x;a=b", false}, {"*/*", "a/b+json", true}, {"a/b", "a/b+json", false},
		{"a/b+json", "a/b+json", true}, {"*/*;q=0", "a/b", true},
	} {
		r, err := httpfield.StandardAccept.ParseMediaRange(tc.rng)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Matches(mustParse(t, tc.media)); got != tc.want {
			t.Errorf("%s of %s: %v", tc.rng, tc.media, got)
		}
	}
	if _, err := httpfield.StandardMediaType.Parse("text/*"); err == nil {
		t.Error("a media range is read as a media type")
	}
}

// Two ranges are equal where their canonical texts are, and two fields where their ranges are, in
// order: a spelling apart is equal, and a weight, a parameter or an order apart is not.
func TestEqualityOfRangesAndFields(t *testing.T) {
	rng := func(text string) httpfield.MediaRange {
		t.Helper()
		r, err := httpfield.StandardAccept.ParseMediaRange(text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		return r
	}
	first := rng("text/html;level=1;q=0.5")
	for _, same := range []string{"TEXT/HTML ; Level=\"1\" ; q=0.50", "text/html;level=1;Q=0.500"} {
		if r := rng(same); !r.Equal(first) || !first.Equal(r) {
			t.Errorf("%q is not equal to %q", same, first)
		}
	}
	for _, other := range []string{"text/html;level=1", "text/html;level=2;q=0.5", "text/*;level=1;q=0.5",
		"text/html;q=0.5"} {
		if r := rng(other); r.Equal(first) || first.Equal(r) {
			t.Errorf("%q is equal to %q", other, first)
		}
	}
	if first.Equal(httpfield.MediaRange{}) {
		t.Error("a range is equal to the zero one")
	}
	field := mustAccept(t, "text/html;q=0.5, */*")
	if same := mustAccept(t, "TEXT/HTML;Q=0.50 ,*/*"); !same.Equal(field) || !field.Equal(same) {
		t.Errorf("%q is not equal to %q", same, field)
	}
	for _, other := range []string{"*/*, text/html;q=0.5", "text/html;q=0.5", "text/html;q=0.5, */*, */*",
		"text/html;q=0.4, */*"} {
		if a := mustAccept(t, other); a.Equal(field) || field.Equal(a) {
			t.Errorf("%q is equal to %q", other, field)
		}
	}
}

// An AcceptFormat is shared by goroutines, and each answers alike.
func TestAnAcceptFormatIsSharedByGoroutines(t *testing.T) {
	f := acceptFormat(t, httpfield.AcceptOptions{MaxLength: new(int64(200))})
	want := mustAccept(t, "text/html;q=0.9, */*;q=0.1")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				a, err := f.Parse("Text/HTML;Q=0.90 , */*;q=0.1")
				if err != nil || !a.Equal(want) || a.Weight(mustParseQuiet("text/html")) != 900 {
					t.Error(a, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func mustParseQuiet(text string) httpfield.MediaType {
	m, _ := httpfield.StandardMediaType.Parse(text)
	return m
}

// The library's errors quote nothing of the text, and an unknown reason is named as it is.
func TestTheAcceptErrorsQuoteNothing(t *testing.T) {
	const secret = "s3cr3t"
	for _, text := range []string{secret + "/" + secret + ";q=2", secret, secret + "/x;" + secret + "=\"" + secret} {
		_, err := httpfield.StandardAccept.Parse(text)
		if err == nil || strings.Contains(err.Error(), secret) || !strings.HasPrefix(err.Error(), "httpfield: ") {
			t.Errorf("%q: %v", text, err)
		}
	}
	if got := (&httpfield.AcceptSyntaxError{Reason: "LATER", Index: 3}).Error(); got != "httpfield: not an Accept: LATER, at byte 3" {
		t.Error(got)
	}
	if got := (&httpfield.AcceptConstraintError{Constraint: "MaxLength", Bound: 9}).Error(); !strings.Contains(got, "9") {
		t.Error(got)
	}
	if got := (&httpfield.AcceptConstraintError{Constraint: "Later"}).Error(); got != "httpfield: the text breaks Later" {
		t.Error(got)
	}
}
