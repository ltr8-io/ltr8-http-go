package httpfield_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// handed records what a caller's refusal is handed, and answers an error of its own.
type handed struct {
	calls []string
}

var errOwn = errors.New("the caller's own")

func (h *handed) Syntax(text string, from, to int, f *httpfield.MediaTypeFormat, r httpfield.MediaTypeReason, i int) error {
	h.calls = append(h.calls, fmt.Sprintf("read Syntax %q %d %d %d %s %d", text, from, to, f.MaxLength(), r, i))
	return errOwn
}

func (h *handed) Length(text string, from, to int, f *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint,
	count, bound int64) error {
	h.calls = append(h.calls, fmt.Sprintf("read Length %q %d %d %d %s %d %d", text, from, to, f.MaxLength(), c, count, bound))
	return errOwn
}

func (h *handed) Constraint(text string, from, to int, f *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint,
	slash, subtypeEnd int) error {
	h.calls = append(h.calls, fmt.Sprintf("read Constraint %q %d %d %d %s %d %d", text, from, to, f.MaxLength(), c, slash, subtypeEnd))
	return errOwn
}

// writes records what a caller's write refusal is handed.
type writes struct{ h *handed }

func (w writes) Syntax(text string, f *httpfield.MediaTypeFormat, r httpfield.MediaTypeReason, i int) error {
	w.h.calls = append(w.h.calls, fmt.Sprintf("write Syntax %q %d %s %d", text, f.MaxLength(), r, i))
	return errOwn
}

func (w writes) Length(f *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint, count, bound int64) error {
	w.h.calls = append(w.h.calls, fmt.Sprintf("write Length %d %s %d %d", f.MaxLength(), c, count, bound))
	return errOwn
}

func (w writes) Constraint(text string, f *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint, slash, subtypeEnd int) error {
	w.h.calls = append(w.h.calls, fmt.Sprintf("write Constraint %q %d %s %d %d", text, f.MaxLength(), c, slash, subtypeEnd))
	return errOwn
}

func recording(t *testing.T, o httpfield.MediaTypeOptions) (*httpfield.MediaTypeFormat, *handed) {
	t.Helper()
	h := &handed{}
	o.ReadRefusal, o.WriteRefusal = h, writes{h}
	f, err := httpfield.NewMediaTypeFormat(o)
	if err != nil {
		t.Fatal(err)
	}
	return f, h
}

func one(string, int, int, int, int) int { return 1 }

// A caller's refusal is handed what the shape says, and its error is what the read or the write
// returns, unwrapped: a read's the text given and its range, of octets the array to the range's
// end, an index and the parts from the text's start, and the length's count and bound; a write's
// the text it would write, never the value, and no text for a length.
func TestACallersRefusalIsHandedWhatItSays(t *testing.T) {
	f, h := recording(t, httpfield.MediaTypeOptions{MinLength: new(int64(4)), MaxLength: new(int64(20)),
		Types: []string{"text"}})
	image := mustParse(t, "image/png;Q=1")
	long := mustParse(t, "text/html;a=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	for _, tc := range []struct {
		name string
		call func() error
		want string
	}{
		{"Parse", func() error { _, err := f.Parse("text/html;a"); return err },
			`read Syntax "text/html;a" 0 11 20 PARAMETER_NAME 11`},
		{"Parse, no slash", func() error { _, err := f.Parse("texthtml"); return err },
			`read Syntax "texthtml" 0 8 20 NO_SLASH -1`},
		{"ParseRange", func() error { _, err := f.ParseRange("\u00e9:text/html;a;", 3, 14); return err },
			"read Syntax \"\u00e9:text/html;a;\" 3 14 20 PARAMETER_NAME 14"},
		{"ParseRange, no slash", func() error { _, err := f.ParseRange("x:texthtml", 2, 10); return err },
			`read Syntax "x:texthtml" 2 10 20 NO_SLASH -1`},
		{"ParseBytes", func() error { _, err := f.ParseBytes([]byte("xx text/html;a yy"), 3, 14); return err },
			`read Syntax "xx text/html;a" 3 14 20 PARAMETER_NAME 14`},
		{"ParseString, a length", func() error { _, err := f.ParseString("a/\u00e9\u00e9" + strings.Repeat("b", 17)); return err },
			"read Length \"a/\u00e9\u00e9bbbbbbbbbbbbbbbbb\" 0 23 20 MaxLength 21 20"},
		{"ParseStringRange, a length", func() error { _, err := f.ParseStringRange("ab/cd", 1, 4); return err },
			`read Length "ab/cd" 1 4 20 MinLength 3 4`},
		{"ParseBytes, a constraint", func() error { _, err := f.ParseBytes([]byte("::image/png::"), 2, 11); return err },
			`read Constraint "::image/png" 2 11 20 Types 7 11`},
		{"ParseMediaTypeValueRange", func() error {
			_, err := httpfield.ParseMediaTypeValueRange(f, "-image/x;a=b-", 1, 12, one)
			return err
		}, `read Constraint "-image/x;a=b-" 1 12 20 Types 6 8`},
		{"Append, a constraint", func() error { _, err := f.Append(nil, image); return err },
			`write Constraint "image/png;q=1" 20 Types 5 9`},
		{"Append, a length", func() error { _, err := f.Append(nil, long); return err },
			`write Length 20 MaxLength 53 20`},
		{"Append, the zero MediaType", func() error { _, err := f.Append(nil, httpfield.MediaType{}); return err },
			`write Length 20 MinLength 0 4`},
		{"AppendString", func() error { _, err := f.AppendString(nil, "text/html;a"); return err },
			`write Syntax "text/html;a" 20 PARAMETER_NAME 11`},
		{"AppendString, a constraint", func() error { _, err := f.AppendString(nil, "Image/Png"); return err },
			`write Constraint "Image/Png" 20 Types 5 9`},
		{"AppendString, a length", func() error { _, err := f.AppendString(nil, "a/b"); return err },
			`write Length 20 MinLength 3 4`},
		{"AppendParts", func() error { _, err := f.AppendParts(nil, "::text/html;a::", 2, 13, 6, 11); return err },
			`write Syntax "text/html;a" 20 PARAMETER_NAME 11`},
		{"AppendParts, no slash", func() error { _, err := f.AppendParts(nil, "::texthtml::", 2, 10, 10, 10); return err },
			`write Syntax "texthtml" 20 NO_SLASH -1`},
		{"AppendParts, a constraint", func() error { _, err := f.AppendParts(nil, "::image/png;a=b::", 2, 15, 7, 11); return err },
			`write Constraint "image/png;a=b" 20 Types 5 9`},
		{"AppendParts, a length", func() error { _, err := f.AppendParts(nil, "x/y", 0, 3, 99, 99); return err },
			`write Length 20 MinLength 3 4`},
	} {
		h.calls = nil
		if err := tc.call(); err != errOwn || len(h.calls) != 1 || h.calls[0] != tc.want {
			t.Errorf("%s: %v, handed %q, want %q", tc.name, err, h.calls, tc.want)
		}
	}
	// A format of no MinLength refuses the zero MediaType for its text, the empty one.
	g, h := recording(t, httpfield.MediaTypeOptions{})
	if _, err := g.Append(nil, httpfield.MediaType{}); err != errOwn || len(h.calls) != 1 ||
		h.calls[0] != `write Syntax "" 1024 NO_SLASH -1` {
		t.Errorf("the zero MediaType: %v, %q", err, h.calls)
	}
}

// The library's own refusals hold what the caller's are handed, the index from the start of the
// text given: of a range and of octets as of a whole text, and of a write from the text it writes.
func TestTheLibrarysRefusals(t *testing.T) {
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(4)), Types: []string{"text"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"ParseRange", errOf(f.ParseRange("\u00e9:text/html;a;", 3, 14)),
			&httpfield.MediaTypeSyntaxError{Reason: httpfield.MediaTypeReasonParameterName, Index: 14}},
		{"ParseBytes, no slash", errOf(f.ParseBytes([]byte("x:texthtml"), 2, 10)),
			&httpfield.MediaTypeSyntaxError{Reason: httpfield.MediaTypeReasonNoSlash, Index: -1}},
		{"ParseStringRange, a length", errOf(f.ParseStringRange("ab/cd", 1, 4)),
			&httpfield.MediaTypeConstraintError{Constraint: httpfield.MediaTypeConstraintMinLength, Count: 3, Bound: 4}},
		{"ParseRange, a constraint", errOf(f.ParseRange("::image/png::", 2, 11)),
			&httpfield.MediaTypeConstraintError{Constraint: httpfield.MediaTypeConstraintTypes, Count: -1, Bound: -1}},
		{"Append", errOf(f.Append(nil, mustParse(t, "image/png"))),
			&httpfield.MediaTypeConstraintError{Constraint: httpfield.MediaTypeConstraintTypes, Count: -1, Bound: -1}},
		{"Append, the zero MediaType", errOf(httpfield.StandardMediaType.Append(nil, httpfield.MediaType{})),
			&httpfield.MediaTypeSyntaxError{Reason: httpfield.MediaTypeReasonNoSlash, Index: -1}},
		{"AppendParts", errOf(f.AppendParts(nil, "\u00e9:text/html;a;", 3, 14, 7, 12)),
			&httpfield.MediaTypeSyntaxError{Reason: httpfield.MediaTypeReasonParameterName, Index: 14}},
		{"AppendParts, no slash", errOf(f.AppendParts(nil, "x:texthtml", 2, 10, 10, 10)),
			&httpfield.MediaTypeSyntaxError{Reason: httpfield.MediaTypeReasonNoSlash, Index: -1}},
		{"AppendString, a length", errOf(f.AppendString(nil, "a/b")),
			&httpfield.MediaTypeConstraintError{Constraint: httpfield.MediaTypeConstraintMinLength, Count: 3, Bound: 4}},
	} {
		if fmt.Sprintf("%#v", tc.err) != fmt.Sprintf("%#v", tc.want) {
			t.Errorf("%s: %#v, want %#v", tc.name, tc.err, tc.want)
		}
	}
}

func errOf[V any](_ V, err error) error { return err }

// The quiet reads and the checks call no refusal, and neither does a read or a write that
// succeeds.
func TestTheQuietReadsCallNoRefusal(t *testing.T) {
	f, h := recording(t, httpfield.MediaTypeOptions{MinLength: new(int64(4)), MaxLength: new(int64(12)), Types: []string{"text"}})
	for _, text := range []string{"a", "a/b", "text/html;", "image/png", "text/html;charset=utf-8", "text/\xff", "*/*"} {
		b := []byte(text)
		f.TryParse(text)
		f.TryParseRange(text, 0, len(text))
		f.TryParseBytes(b, 0, len(b))
		f.TryParseString(text)
		f.TryParseStringRange(text, 0, len(text))
		f.TryParseStringBytes(b, 0, len(b))
		httpfield.TryParseMediaTypeValue(f, text, one)
		httpfield.TryParseMediaTypeValueRange(f, text, 0, len(text), one)
		httpfield.TryParseMediaTypeValueBytes(f, b, 0, len(b), one)
		f.Valid(text)
		f.ValidRange(text, 0, len(text))
		f.ValidBytes(b, 0, len(b))
		f.WritableString(text)
		f.WritableParts(text, 0, len(text), strings.IndexByte(text+"/", '/'), len(text))
		if m, err := httpfield.StandardMediaType.Parse(text); err == nil {
			f.Writable(m)
		}
	}
	f.Writable(httpfield.MediaType{})
	if _, err := f.Parse("text/html"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Append(nil, mustParse(t, "text/html")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.AppendParts(nil, "text/html", 0, 9, 4, 9); err != nil {
		t.Fatal(err)
	}
	if len(h.calls) != 0 {
		t.Errorf("a refusal was called: %q", h.calls)
	}
}

// nilRefusal answers nil, which is the caller's fault.
type nilRefusal struct{}

func (nilRefusal) Syntax(string, int, int, *httpfield.MediaTypeFormat, httpfield.MediaTypeReason, int) error {
	return nil
}

func (nilRefusal) Length(string, int, int, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int64, int64) error {
	return nil
}

func (nilRefusal) Constraint(string, int, int, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int, int) error {
	return nil
}

type nilWrite struct{}

func (nilWrite) Syntax(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeReason, int) error {
	return nil
}

func (nilWrite) Length(*httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int64, int64) error {
	return nil
}

func (nilWrite) Constraint(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int, int) error {
	return nil
}

// A refusal that answers a nil error panics, naming the method: a nil error would be a read that
// answered the zero value as a success.
func TestARefusalThatAnswersNilPanics(t *testing.T) {
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8)), Types: []string{"a"},
		ReadRefusal: nilRefusal{}, WriteRefusal: nilWrite{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, want string
		call       func()
	}{
		{"Syntax", "httpfield: the MediaTypeReadRefusal's Syntax answered a nil error", func() { _, _ = f.Parse("a") }},
		{"Length", "httpfield: the MediaTypeReadRefusal's Length answered a nil error", func() { _, _ = f.Parse("a/bcdefghi") }},
		{"Constraint", "httpfield: the MediaTypeReadRefusal's Constraint answered a nil error", func() { _, _ = f.Parse("b/c") }},
		{"write Syntax", "httpfield: the MediaTypeWriteRefusal's Syntax answered a nil error", func() { _, _ = f.AppendString(nil, "a") }},
		{"write Length", "httpfield: the MediaTypeWriteRefusal's Length answered a nil error",
			func() { _, _ = f.AppendString(nil, "a/bcdefghi") }},
		{"write Constraint", "httpfield: the MediaTypeWriteRefusal's Constraint answered a nil error",
			func() { _, _ = f.Append(nil, mustParse(t, "b/c")) }},
	} {
		func() {
			defer func() {
				if r := recover(); r != tc.want {
					t.Errorf("%s: %v", tc.name, r)
				}
			}()
			tc.call()
		}()
	}
}

// A refused write answers the destination as it was: its length and its contents, and nothing
// written past its length either.
func TestARefusedWriteWritesNothing(t *testing.T) {
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(5)), Types: []string{"text"}})
	if err != nil {
		t.Fatal(err)
	}
	for name, write := range map[string]func([]byte) ([]byte, error){
		"Append of a type":         func(d []byte) ([]byte, error) { return f.Append(d, mustParse(t, "image/png")) },
		"Append of a length":       func(d []byte) ([]byte, error) { return f.Append(d, mustParse(t, "a/b")) },
		"Append of the zero value": func(d []byte) ([]byte, error) { return f.Append(d, httpfield.MediaType{}) },
		"AppendString":             func(d []byte) ([]byte, error) { return f.AppendString(d, "text/html;a") },
		"AppendParts":              func(d []byte) ([]byte, error) { return f.AppendParts(d, "image/png", 0, 9, 5, 9) },
	} {
		buf := []byte("head:XXXXXXXXXXXXXXXXXXXX")
		dst := buf[:5]
		out, err := write(dst)
		if err == nil || len(out) != 5 || &out[0] != &dst[0] || string(buf) != "head:XXXXXXXXXXXXXXXXXXXX" {
			t.Errorf("%s: %q, %v, and the buffer is %q", name, out, err, buf)
		}
	}
}

// A write by parts of a range of a larger text refuses as the read of that range does: the
// library's own error counts its index from the start of the larger text, and a caller's refusal is
// handed the range's text, with its index from that text's start. A character beyond U+FFFF and an
// octet that is no UTF-8 stand before the range, so an index from the range's start, or one in
// another unit, parts from the read's.
func TestAWriteByPartsRefusesAsTheReadOfItsRange(t *testing.T) {
	f, h := recording(t, httpfield.MediaTypeOptions{})
	for _, inner := range []string{"text/html;a", "text/html;a=\"b", "text/html ", "text/h\u00e9", "texthtml",
		"text/html;a=1;A=2", "*/html", "text/html;a=\"\x01\""} {
		text := "\U0001F600\xff;" + inner + ";\U0001F600"
		from, to := 6, 6+len(inner)
		slash, subtypeEnd := to, to
		if at := strings.IndexByte(inner, '/'); at >= 0 {
			slash, subtypeEnd = from+at, from+at+1
			for subtypeEnd < to && !strings.ContainsRune("; \t", rune(text[subtypeEnd])) {
				subtypeEnd++
			}
		}
		read := errOf(httpfield.StandardMediaType.ParseRange(text, from, to))
		written := errOf(httpfield.StandardMediaType.AppendParts(nil, text, from, to, slash, subtypeEnd))
		if read == nil || fmt.Sprintf("%#v", written) != fmt.Sprintf("%#v", read) {
			t.Errorf("%q: the write by parts gives %#v, and the read of the range %#v", inner, written, read)
		}
		alone := errOf(httpfield.StandardMediaType.Parse(inner))
		syntax, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](alone)
		if !ok {
			t.Fatalf("%q: %v", inner, alone)
		}
		h.calls = nil
		_ = errOf(f.AppendParts(nil, text, from, to, slash, subtypeEnd))
		if want := fmt.Sprintf("write Syntax %q 1024 %s %d", inner, syntax.Reason, syntax.Index); len(h.calls) != 1 ||
			h.calls[0] != want {
			t.Errorf("%q: the caller's refusal is handed %q, want %q", inner, h.calls, want)
		}
		// The text and the index a caller's refusal is handed are a pair, as the library's own
		// error and the caller's whole text are: each names the same byte, or the end of the range.
		if lib, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](written); ok && syntax.Index >= 0 &&
			(lib.Index != from+syntax.Index || syntax.Index < len(inner) && text[lib.Index] != inner[syntax.Index]) {
			t.Errorf("%q: the caller's index %d into the range and the library's %d into the text part", inner,
				syntax.Index, lib.Index)
		}
	}
}

// The parts a value function is handed are those the write by parts writes back, and a write of
// parts that are not where a read finds them panics, as no read hands them; WritableParts answers
// false of them.
func TestTheWriteByParts(t *testing.T) {
	text := "-- Text/HTML ; charset=utf-8 --"
	type parts struct {
		text                 string
		from, to, slash, end int
	}
	got, err := httpfield.ParseMediaTypeValueRange(httpfield.StandardMediaType, text, 3, 28,
		func(s string, from, to, slash, end int) parts { return parts{s, from, to, slash, end} })
	if err != nil || got != (parts{text, 3, 28, 7, 12}) {
		t.Fatalf("%+v, %v", got, err)
	}
	out, err := httpfield.StandardMediaType.AppendParts(nil, got.text, got.from, got.to, got.slash, got.end)
	if err != nil || string(out) != "Text/HTML ; charset=utf-8" {
		t.Fatalf("%q, %v", out, err)
	}
	if !httpfield.StandardMediaType.WritableParts(got.text, got.from, got.to, got.slash, got.end) {
		t.Error("WritableParts of the parts read")
	}
	for _, bad := range [][2]int{{6, 12}, {7, 11}, {7, 13}, {28, 28}, {7, 28}} {
		if httpfield.StandardMediaType.WritableParts(text, 3, 28, bad[0], bad[1]) {
			t.Errorf("%v: WritableParts", bad)
		}
		func() {
			defer func() {
				want := fmt.Sprintf("httpfield: the text over [3, 28) has no type over [3, %d) and subtype over [%d, %d)",
					bad[0], bad[0]+1, bad[1])
				if r := recover(); r != want {
					t.Errorf("%v: %v", bad, r)
				}
			}()
			_, _ = httpfield.StandardMediaType.AppendParts(nil, text, 3, 28, bad[0], bad[1])
		}()
	}
	// A range with no "/" has its parts at its end, and is refused for that and not for its parts.
	if _, err := httpfield.StandardMediaType.AppendParts(nil, "abc", 0, 3, 3, 3); !isSyntax(err, httpfield.MediaTypeReasonNoSlash, -1) {
		t.Error(err)
	}
	// The value function of a read of octets is handed the range copied, from its start.
	b := []byte("xx" + text)
	gotBytes, err := httpfield.ParseMediaTypeValueBytes(httpfield.StandardMediaType, b, 5, 30,
		func(s string, from, to, slash, end int) parts { return parts{s, from, to, slash, end} })
	if err != nil || gotBytes != (parts{"Text/HTML ; charset=utf-8", 0, 25, 4, 9}) {
		t.Errorf("%+v, %v", gotBytes, err)
	}
}

// A value function is called once, after the whole text is judged, and never for a text refused;
// what it answers is the read's, and a nil one panics.
func TestTheValueFunction(t *testing.T) {
	calls := 0
	count := func(string, int, int, int, int) int { calls++; return 7 }
	if v, err := httpfield.ParseMediaTypeValue(httpfield.StandardMediaType, "a/b;c=d", count); v != 7 || err != nil || calls != 1 {
		t.Errorf("%d, %v, %d calls", v, err, calls)
	}
	for _, text := range []string{"a/b;c", "a/b;c=d;c=e", "*/*", strings.Repeat("a", 1025)} {
		calls = 0
		v, err := httpfield.ParseMediaTypeValue(httpfield.StandardMediaType, text, count)
		_, ok := httpfield.TryParseMediaTypeValue(httpfield.StandardMediaType, text, count)
		if v != 0 || err == nil || ok || calls != 0 {
			t.Errorf("%q: %d, %v, %v, %d calls", text, v, err, ok, calls)
		}
	}
	defer func() {
		if r := recover(); r != "httpfield: the value function is nil" {
			t.Errorf("%v", r)
		}
	}()
	httpfield.ParseMediaTypeValue[int](httpfield.StandardMediaType, "a/b", nil)
}

// The write rule: what a format reads it writes, and the text written reads back to an equal media
// type; where the canonical text is shorter than MinLength the write is refused, the rule's one
// exception. What a format refuses to read, a write of the same text refuses alike, and a value
// read with no option is written by a format exactly where that format reads its canonical text,
// with the same refusal.
func TestTheWriteRule(t *testing.T) {
	r := rand.New(rand.NewPCG(21, 22))
	names := []string{"text", "TEXT", "image", "json", "xml"}
	exceptions := 0
	for i := range 60000 {
		var o httpfield.MediaTypeOptions
		if r.IntN(3) == 0 {
			o.MinLength = new(r.Int64N(30))
		}
		if r.IntN(3) == 0 {
			o.MaxLength = new(30 + r.Int64N(30))
		}
		if r.IntN(4) == 0 {
			o.RefuseParameters = true
		}
		if r.IntN(3) == 0 {
			o.Types = []string{names[r.IntN(3)]}
		}
		if r.IntN(3) == 0 {
			o.Suffixes = []string{names[3+r.IntN(2)]}
		}
		f, err := httpfield.NewMediaTypeFormat(o)
		if err != nil {
			continue
		}
		text := pickText(r, names)
		if r.IntN(2) == 0 {
			text = randomText(r)
		}
		m, readErr := f.Parse(text)
		_, stringErr := f.ParseString(text)
		out, writeErr := f.AppendString(nil, text)
		if fmt.Sprint(readErr) != fmt.Sprint(stringErr) || fmt.Sprint(readErr) != fmt.Sprint(writeErr) ||
			readErr == nil && string(out) != text {
			t.Fatalf("%d: %q under %+v: read %v, the text read %v, the text written %q, %v", i, text, o, readErr,
				stringErr, out, writeErr)
		}
		if readErr == nil {
			written, err := f.Append(nil, m)
			if int64(len(m.String())) < f.MinLength() {
				exceptions++
				if !isConstraint(err, httpfield.MediaTypeConstraintMinLength) || f.Writable(m) {
					t.Fatalf("%d: %q under %+v: the canonical text below MinLength is written: %v", i, text, o, err)
				}
				continue
			}
			back, backErr := f.Parse(string(written))
			if err != nil || !f.Writable(m) || backErr != nil || !back.Equal(m) {
				t.Fatalf("%d: %q under %+v: written %q, %v, read back %q, %v", i, text, o, written, err, back, backErr)
			}
		}
		if plain, err := httpfield.StandardMediaType.Parse(text); err == nil {
			_, wantErr := f.Parse(plain.String())
			_, gotErr := f.Append(nil, plain)
			if fmt.Sprint(wantErr) != fmt.Sprint(gotErr) || f.Writable(plain) != (gotErr == nil) {
				t.Fatalf("%d: %q under %+v: the write of %q is %v, and its read %v", i, text, o, plain, gotErr, wantErr)
			}
		}
	}
	if exceptions == 0 {
		t.Error("no text met the exception")
	}
	// The README's instance of the exception.
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(14))})
	if err != nil {
		t.Fatal(err)
	}
	m, err := f.Parse("Text/HTML ; a=b")
	if _, werr := f.Append(nil, m); err != nil || m.String() != "text/html;a=b" ||
		!isConstraint(werr, httpfield.MediaTypeConstraintMinLength) {
		t.Errorf("%q, %v, and its write %v", m, err, werr)
	}
}

// A format is immutable: its options are copied when it is made, and a caller's change to what it
// gave or to what an accessor answered changes nothing (TestNothingOfTheCallerIsKept,
// TestTheAccessorsAnswerWhatHolds). Any number of goroutines read and write through one.
func TestAFormatIsSharedByGoroutines(t *testing.T) {
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"text"}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	for g := range 8 {
		go func() {
			for i := range 2000 {
				text := fmt.Sprintf("text/a%d;b=%d", g, i)
				m, err := f.Parse(text)
				if err == nil {
					var out []byte
					out, err = f.Append(nil, m)
					if err == nil && string(out) != text {
						err = fmt.Errorf("%q written %q", text, out)
					}
				}
				if err != nil {
					done <- err
					return
				}
			}
			done <- nil
		}()
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
