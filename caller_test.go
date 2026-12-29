package httpfield_test

import (
	"bytes"
	"errors"
	"testing"

	httpfield "ltr8.io/http"
)

// typedNilRefusal is a refusal whose methods read nothing of their receiver, so that a nil pointer
// of it is a refusal: a typed nil in the options' interface is the caller's value, and is called.
type typedNilRefusal struct{}

func (*typedNilRefusal) Syntax(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeReason, int) error {
	return errOwn
}

func (*typedNilRefusal) Length(*httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int64, int64) error {
	return errOwn
}

func (*typedNilRefusal) Constraint(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int, int) error {
	return errOwn
}

// typedNilAccept is typedNilRefusal's kind of refusal, of Accept.
type typedNilAccept struct{}

func (*typedNilAccept) Syntax(string, *httpfield.AcceptFormat, httpfield.AcceptReason, int) error {
	return errOwn
}

func (*typedNilAccept) Length(*httpfield.AcceptFormat, httpfield.AcceptConstraint, int64, int64) error {
	return errOwn
}

// What a caller hands a read or a write is not trusted: the zero MediaType, which no read gives,
// a text that is no UTF-8, the empty text, and a typed nil as a refusal. Each is refused as a text
// of the same octets would be, or written as the README says, and none panics.
func TestWhatACallerHandsIsNotTrusted(t *testing.T) {
	zero := httpfield.MediaType{}
	if zero.Type() != "" || zero.Subtype() != "" || zero.String() != "" || !zero.Equal(zero) {
		t.Errorf("the zero MediaType answers %q %q %q", zero.Type(), zero.Subtype(), zero.String())
	}
	if _, ok := zero.Suffix(); ok {
		t.Error("the zero MediaType has a suffix")
	}
	if _, ok := zero.Parameter("a"); ok {
		t.Error("the zero MediaType has a parameter")
	}
	for range zero.Parameters() {
		t.Error("the zero MediaType has parameters")
	}
	if httpfield.StandardMediaType.Writable(zero) {
		t.Error("the zero MediaType is writable")
	}
	if out, err := httpfield.StandardMediaType.Append([]byte("x"), zero); !isSyntax(err, httpfield.MediaTypeReasonNoSlash, -1) ||
		string(out) != "x" {
		t.Errorf("the zero MediaType is written %q, %v", out, err)
	}
	for text, want := range map[string]struct {
		reason httpfield.MediaTypeReason
		index  int
	}{
		"":                  {httpfield.MediaTypeReasonNoSlash, -1},
		"text/\xff":         {httpfield.MediaTypeReasonSubtypeCharacter, 5},
		"\xed\xa0\x80/a":    {httpfield.MediaTypeReasonTypeCharacter, 0},
		"text/a;b=\"\xc0\"": {httpfield.MediaTypeReasonQuotedCharacter, 10},
		"text/a;\x80=b":     {httpfield.MediaTypeReasonParameterName, 7},
		"\xf4\x90\x80\x80":  {httpfield.MediaTypeReasonNoSlash, -1},
	} {
		if _, err := httpfield.StandardMediaType.Parse(text); !isSyntax(err, want.reason, want.index) {
			t.Errorf("Parse(%q): %v", text, err)
		}
		if out, err := httpfield.StandardMediaType.AppendString([]byte("x"), text); !isSyntax(err, want.reason, want.index) ||
			string(out) != "x" {
			t.Errorf("AppendString(%q): %q, %v", text, out, err)
		}
		if httpfield.StandardMediaType.WritableString(text) || httpfield.StandardMediaType.Valid(text) {
			t.Errorf("%q is judged writable", text)
		}
	}
	var typed *typedNilRefusal
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"text"}, WriteRefusal: typed})
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"Append of the zero value": errOf(f.Append(nil, zero)),
		"Append of a type":         errOf(f.Append(nil, mustParse(t, "image/png"))),
		"AppendString":             errOf(f.AppendString(nil, "text/\xff")),
	} {
		if err != errOwn {
			t.Errorf("%s: the typed nil refusal is not called: %v", name, err)
		}
	}
	// Of Accept: the zero MediaRange is no range, the zero Accept is the field of none, and a text
	// that is no UTF-8 is refused where its first octet beyond ASCII stands.
	if out, err := httpfield.StandardAccept.AppendMediaRange([]byte("x"), httpfield.MediaRange{}); string(out) != "x" ||
		!isAccept(err, httpfield.AcceptReasonNoSlash, 0) || httpfield.StandardAccept.WritableMediaRange(httpfield.MediaRange{}) {
		t.Errorf("the zero MediaRange is written %q, %v", out, err)
	}
	if out, err := httpfield.StandardAccept.Append([]byte("x"), httpfield.Accept{}); err != nil || string(out) != "x" {
		t.Errorf("the zero Accept is written %q, %v", out, err)
	}
	least, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MinLength: new(int64(1)), WriteRefusal: (*typedNilAccept)(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := least.Append(nil, httpfield.Accept{}); err != errOwn {
		t.Errorf("the typed nil refusal of Accept is not called: %v", err)
	}
	for text, index := range map[string]int{"a/b, \xff/b": 5, "a/b;c=\"\xc0\"": 7, "\xed\xa0\x80": 0, "a/b,c/\x80": 6} {
		if out, err := httpfield.StandardAccept.AppendString([]byte("x"), text); string(out) != "x" || err == nil {
			t.Errorf("AppendString(%q): %q, %v", text, out, err)
		} else if e, ok := errors.AsType[*httpfield.AcceptSyntaxError](err); !ok || e.Index != index {
			t.Errorf("AppendString(%q): %v, want an index of %d", text, err, index)
		}
	}
	for value, index := range map[string]int{"\xff": 0, "a\xc0\x80": 1, "a b\x7f": 3, "\U0001F600": 0} {
		if out, err := httpfield.AppendTokenOrQuotedString([]byte("x"), value); string(out) != "x" ||
			!isField(err, httpfield.FieldReasonQuotedCharacter, index) {
			t.Errorf("AppendTokenOrQuotedString(%q): %q, %v", value, out, err)
		}
	}
}

// Nothing of the caller's is kept or changed. A read of octets keeps no reference into them: the
// media type, the text as given and what a value function is handed stand as they were read after
// the caller writes over the array. A write changes nothing of dst below its length, and a refused
// one answers dst as it was given.
func TestNothingOfTheCallersIsKeptOrChanged(t *testing.T) {
	octets := []byte(`Text/HTML; Charset=UTF-8; a="b\"c"`)
	f := httpfield.StandardMediaType
	m, err := f.ParseBytes(octets, 0, len(octets))
	if err != nil {
		t.Fatal(err)
	}
	given, err := f.ParseStringBytes(octets, 0, len(octets))
	if err != nil {
		t.Fatal(err)
	}
	handed, err := httpfield.ParseMediaTypeValueBytes(f, octets, 0, len(octets),
		func(s string, _, _, _, _ int) string { return s })
	if err != nil {
		t.Fatal(err)
	}
	quiet, _ := f.TryParseBytes(octets, 0, len(octets))
	copy(octets, bytes.Repeat([]byte("x"), len(octets)))
	if m.String() != `text/html;a="b\"c";charset=utf-8` || !m.Equal(quiet) {
		t.Errorf("the media type read is %q after its octets changed", m.String())
	}
	if value, _ := m.Parameter("a"); value != `b"c` {
		t.Errorf("a parameter read is %q after its octets changed", value)
	}
	for _, s := range []string{given, handed} {
		if s != `Text/HTML; Charset=UTF-8; a="b\"c"` {
			t.Errorf("the text handed back is %q after its octets changed", s)
		}
	}
	// A write appends after dst's length and changes nothing before it.
	buf := []byte("head:")
	out, err := f.Append(buf[:5:5], m)
	if err != nil || string(out) != `head:text/html;a="b\"c";charset=utf-8` || string(buf) != "head:" {
		t.Errorf("%q, %v, and dst is %q", out, err, buf)
	}
	spare := []byte("head:XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX")
	out, err = f.Append(spare[:5], m)
	if err != nil || &out[0] != &spare[0] || string(spare[:5]) != "head:" {
		t.Errorf("%q, %v", out, err)
	}
	// A refused write answers dst itself: its array, its length and its capacity.
	for name, write := range map[string]func([]byte) ([]byte, error){
		"Append":       func(d []byte) ([]byte, error) { return f.Append(d, httpfield.MediaType{}) },
		"AppendString": func(d []byte) ([]byte, error) { return f.AppendString(d, "text/html ") },
		"AppendParts":  func(d []byte) ([]byte, error) { return f.AppendParts(d, "a/b;c", 0, 5, 1, 3) },
	} {
		fresh := []byte("head:XXXXXXXXXXXXXXX")
		dst := fresh[:5:20]
		out, err := write(dst)
		if err == nil || &out[0] != &dst[0] || len(out) != 5 || cap(out) != 20 ||
			string(fresh) != "head:XXXXXXXXXXXXXXX" {
			t.Errorf("%s: %q, %v", name, out, err)
		}
	}
	// Of Accept and the field grammar, alike.
	field := []byte(`A/B;c="d\"e";Q=0.5, */*`)
	accept, err := httpfield.StandardAccept.ParseBytes(field, 0, len(field))
	if err != nil {
		t.Fatal(err)
	}
	quotedOctets := []byte(`"a\"b"`)
	unquoted, err := httpfield.ParseQuotedStringBytes(quotedOctets, 0, len(quotedOctets))
	if err != nil {
		t.Fatal(err)
	}
	valueOctets := []byte("a, b")
	value, err := httpfield.ParseFieldValueBytes(valueOctets, 0, len(valueOctets))
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{field, quotedOctets, valueOctets} {
		copy(b, bytes.Repeat([]byte("x"), len(b)))
	}
	if accept.String() != `a/b;c="d\"e";q=0.5, */*` || unquoted != `a"b` || value != "a, b" {
		t.Errorf("the values changed with the octets: %q %q %q", accept, unquoted, value)
	}
	for name, write := range map[string]func([]byte) ([]byte, error){
		"Accept Append": func(d []byte) ([]byte, error) {
			return httpfield.StandardAccept.AppendMediaRange(d, httpfield.MediaRange{})
		},
		"Accept AppendString":       func(d []byte) ([]byte, error) { return httpfield.StandardAccept.AppendString(d, "a/b ") },
		"AppendTokenOrQuotedString": func(d []byte) ([]byte, error) { return httpfield.AppendTokenOrQuotedString(d, "a\x00") },
	} {
		fresh := []byte("head:XXXXXXXXXXXXXXX")
		dst := fresh[:5:20]
		out, err := write(dst)
		if err == nil || &out[0] != &dst[0] || len(out) != 5 || cap(out) != 20 ||
			string(fresh) != "head:XXXXXXXXXXXXXXX" {
			t.Errorf("%s: %q, %v", name, out, err)
		}
	}
}

// An index is compared exactly, in bytes from the start of the text given, where a character
// beyond U+FFFF or a part that is no UTF-8 stands before the fault: a media range's star is looked
// for before the type's characters are judged, so the type may hold either, and a range read may
// follow either.
func TestAnIndexIsExactAfterACharacterBeyondTheBMP(t *testing.T) {
	for text, index := range map[string]int{
		"\U0001F600/*":       5,
		"\xff/*":             2,
		"\xf0\x9f\x98/*":     4,
		"\xed\xa0\x80\xff/*": 5,
	} {
		if _, err := httpfield.StandardMediaType.Parse(text); !isSyntax(err, httpfield.MediaTypeReasonMediaRange, index) {
			t.Errorf("Parse(%q): %v, want MEDIA_RANGE at %d", text, err, index)
		}
	}
	text := "\U0001F600\xff\xc0" + "text/h\u00e9;a=b"
	for name, err := range map[string]error{
		"ParseRange":       errOf(httpfield.StandardMediaType.ParseRange(text, 6, len(text))),
		"ParseBytes":       errOf(httpfield.StandardMediaType.ParseBytes([]byte(text), 6, len(text))),
		"ParseStringRange": errOf(httpfield.StandardMediaType.ParseStringRange(text, 6, len(text))),
		"AppendParts":      errOf(httpfield.StandardMediaType.AppendParts(nil, text, 6, len(text), 10, 14)),
	} {
		if !isSyntax(err, httpfield.MediaTypeReasonSubtypeCharacter, 12) {
			t.Errorf("%s: %v, want SUBTYPE_CHARACTER at 12", name, err)
		}
	}
	// Of the field grammar a run's index and a list's bounds may follow a character beyond U+FFFF,
	// and of Accept a range read may: each counts bytes from the text's start.
	for name, got := range map[string][2]int{
		"TokenStart":       {httpfield.TokenStart("\U0001D400ab", 0, 6), 4},
		"OWSStart":         {httpfield.OWSStart("\U0001F600\xff \t", 0, 7), 5},
		"TokenEnd":         {httpfield.TokenEnd("\U0001F600ab\xff", 4, 7), 6},
		"ListElementStart": {httpfield.ListElementStart("\U0001F600,\xff, a", 6, 9), 8},
		"ListElementEnd":   {httpfield.ListElementEnd("\U0001F600,\xff, a", 0, 9), 4},
	} {
		if got[0] != got[1] {
			t.Errorf("%s answers %d, want %d", name, got[0], got[1])
		}
	}
	field := "\U0001F600\xff,a/b;q=2"
	for name, err := range map[string]error{
		"ParseRange":           errOf(httpfield.StandardAccept.ParseRange(field, 6, len(field))),
		"ParseBytes":           errOf(httpfield.StandardAccept.ParseBytes([]byte(field), 6, len(field))),
		"ParseMediaRangeRange": errOf(httpfield.StandardAccept.ParseMediaRangeRange(field, 6, len(field))),
	} {
		if e, ok := errors.AsType[*httpfield.AcceptSyntaxError](err); !ok || e.Reason != httpfield.AcceptReasonWeight || e.Index != 12 {
			t.Errorf("%s: %v, want WEIGHT at 12", name, err)
		}
	}
	quoted := "\U0001F600\xff\"a\x01\""
	if _, err := httpfield.ParseQuotedStringRange(quoted, 5, len(quoted)); !isField(err, httpfield.FieldReasonQuotedCharacter, 7) {
		t.Errorf("ParseQuotedStringRange: %v", err)
	}
	// A count is of code points, a character beyond U+FFFF one and each ill-formed subpart one.
	three, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	for text, count := range map[string]int64{"a/\U0001F600\xff": 4, "a/\xc0\x80": 4, "a/\xed\xa0\x80": 5, "a/\xf0\x9f\x98b": 4} {
		_, err := three.Parse(text)
		if e, ok := errors.AsType[*httpfield.AcceptConstraintError](err); !ok || e.Count != count || e.Bound != 3 {
			t.Errorf("Accept of %q: %#v, want a count of %d", text, err, count)
		}
		f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(3))})
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Parse(text)
		if e, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); !ok || e.Count != count || e.Bound != 3 {
			t.Errorf("a media type of %q: %#v, want a count of %d", text, err, count)
		}
	}
}

func isField(err error, reason httpfield.FieldReason, index int) bool {
	e, ok := errors.AsType[*httpfield.FieldSyntaxError](err)
	return ok && e.Reason == reason && e.Index == index
}

func isAccept(err error, reason httpfield.AcceptReason, index int) bool {
	e, ok := errors.AsType[*httpfield.AcceptSyntaxError](err)
	return ok && e.Reason == reason && e.Index == index
}
