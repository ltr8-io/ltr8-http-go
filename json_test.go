package httpfield_test

import (
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

type document struct {
	Type  httpfield.MediaType `json:"type"`
	Maybe httpfield.MediaType `json:"maybe,omitzero"`
	Named map[string]httpfield.MediaType
}

func TestJSONOfAField(t *testing.T) {
	a, _ := httpfield.StandardMediaType.Parse("Text/HTML; Charset=UTF-8; Q=\"a b\"")
	in := document{Type: a}
	out, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"type":"text/html;charset=utf-8;q=\"a b\"","Named":null}`; string(out) != want {
		t.Errorf("%s, want %s", out, want)
	}
	var back document
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if !back.Type.Equal(a) || back.Maybe.String() != "" {
		t.Errorf("%+v", back)
	}
	// The JSON may spell the text with escapes, which the decoder resolves before the read.
	if err := json.Unmarshal([]byte(`{"type":"Text\/html;a=\"\\\"\""}`), &back); err != nil {
		t.Fatal(err)
	}
	if back.Type.String() != `text/html;a="\""` {
		t.Errorf("%q", back.Type.String())
	}
}

// A MediaType holds a slice, so it is no key of a map: only its values are held, and a program
// that makes it a key does not compile, which TestEqualsDoesNotCompile shows of ==.
func TestJSONOfAMapValue(t *testing.T) {
	a, _ := httpfield.StandardMediaType.Parse("a/b")
	b, _ := httpfield.StandardMediaType.Parse("c/d;e=f")
	out, err := json.Marshal(map[string]httpfield.MediaType{"x": a, "y": b})
	if err != nil || string(out) != `{"x":"a/b","y":"c/d;e=f"}` {
		t.Fatalf("%s, %v", out, err)
	}
	var back map[string]httpfield.MediaType
	if err := json.Unmarshal(out, &back); err != nil || !back["x"].Equal(a) || !back["y"].Equal(b) {
		t.Errorf("%v, %v", back, err)
	}
}

func TestJSONOfTheZeroValue(t *testing.T) {
	// A zero field with no omitzero is an error, and not a text that no read accepts.
	// encoding/json words its own part of the message by its version: Go 1.26 names the type, and
	// Go 1.27 the pointer to it. The rest is compared whole.
	out, err := json.Marshal(document{})
	const rest = ": httpfield: the zero MediaType is no media type"
	if err == nil || (err.Error() != "json: error calling MarshalText for type httpfield.MediaType"+rest &&
		err.Error() != "json: error calling MarshalText for type *httpfield.MediaType"+rest) {
		t.Errorf("%s, %v", out, err)
	}
	if _, err := (httpfield.MediaType{}).MarshalText(); err == nil || err.Error() != "httpfield: the zero MediaType is no media type" {
		t.Errorf("the zero MediaType is written: %v", err)
	}
	// With omitzero the zero field is left out, and a pointer that is nil is null.
	a, _ := httpfield.StandardMediaType.Parse("a/b")
	out, err = json.Marshal(struct {
		Z httpfield.MediaType  `json:"z,omitzero"`
		P *httpfield.MediaType `json:"p"`
		Q *httpfield.MediaType `json:"q"`
	}{P: nil, Q: &a})
	if err != nil || string(out) != `{"p":null,"q":"a/b"}` {
		t.Errorf("%s, %v", out, err)
	}
	// An element of a slice is always written.
	if _, err := json.Marshal([]httpfield.MediaType{{}}); err == nil {
		t.Error("a slice of the zero value is written")
	}
}

// null is no text, so encoding/json does not call UnmarshalText and leaves the field as it was.
func TestJSONNull(t *testing.T) {
	a, _ := httpfield.StandardMediaType.Parse("a/b")
	v := document{Type: a}
	if err := json.Unmarshal([]byte(`{"type":null}`), &v); err != nil || !v.Type.Equal(a) {
		t.Errorf("%v, %v", v.Type, err)
	}
	var p *httpfield.MediaType
	if err := json.Unmarshal([]byte(`null`), &p); err != nil || p != nil {
		t.Errorf("%v, %v", p, err)
	}
}

func TestUnmarshalTextRefusalsLeaveTheReceiver(t *testing.T) {
	a, _ := httpfield.StandardMediaType.Parse("a/b;c=d")
	for _, tc := range []struct {
		text   string
		syntax bool
		reason httpfield.MediaTypeReason
		index  int
	}{
		{"", true, httpfield.MediaTypeReasonNoSlash, -1},
		{"a/b;c", true, httpfield.MediaTypeReasonParameterName, 5},
		{"*/*", true, httpfield.MediaTypeReasonMediaRange, 0},
		{"a/b" + strings.Repeat(";c=d", 100), true, httpfield.MediaTypeReasonDuplicateParameter, 3 + 5},
	} {
		m := a
		err := m.UnmarshalText([]byte(tc.text))
		refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err)
		if !ok || refusal.Reason != tc.reason || refusal.Index != tc.index {
			t.Errorf("%.20q: %v", tc.text, err)
		}
		if !m.Equal(a) {
			t.Errorf("%.20q: the receiver became %q", tc.text, m)
		}
	}
}

// UnmarshalText reads to the default length, 1,024 octets, as ParseMediaType does. A media type
// that a parser with a raised MaxLength reads is written, and refused when it is read as text: a
// field that may hold one is a string, which that parser reads.
func TestUnmarshalTextReadsToTheDefault(t *testing.T) {
	text := "a/b"
	for len(text)+8 <= 1024 {
		text += ";" + string(rune('a'+len(text)/26%26)) + string(rune('a'+len(text)%26)) + string(rune('a'+len(text)/676)) + "=v"
	}
	for len(text) < 1024 {
		text += "v"
	}
	mt, err := httpfield.StandardMediaType.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(mt)
	if err != nil {
		t.Fatal(err)
	}
	var back httpfield.MediaType
	if err := json.Unmarshal(out, &back); err != nil || !back.Equal(mt) {
		t.Errorf("%v", err)
	}
	for _, long := range []string{text + "v", text + ";x=y"} {
		var m httpfield.MediaType
		err = m.UnmarshalText([]byte(long))
		if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength {
			t.Errorf("%v", err)
		}
		if m.String() != "" {
			t.Error("a refusal set the receiver")
		}
	}

	// A media type of 2,000 octets is read by a format that raises the limit and written by
	// json.Marshal, as at 1.0.0: MarshalText is the value's own text, held to no length. It is
	// refused by UnmarshalText, StandardMediaType's read, and read again from a string field by the
	// same format.
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	wide := "a/b;" + strings.Repeat("c", 1996)[:1994] + "=d"
	if len(wide) != 2000 {
		t.Fatal(len(wide))
	}
	big, err := parser.Parse(wide)
	if err != nil {
		t.Fatal(err)
	}
	out, err = json.Marshal(big)
	if err != nil || string(out) != `"`+wide+`"` {
		t.Fatalf("the long media type is not written: %s, %v", out, err)
	}
	if text, err := big.MarshalText(); err != nil || string(text) != wide {
		t.Errorf("MarshalText: %q, %v", text, err)
	}
	if written, err := parser.Append(nil, big); err != nil || string(written) != wide {
		t.Errorf("the format's Append: %q, %v", written, err)
	}
	if _, err := httpfield.StandardMediaType.Append(nil, big); !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) {
		t.Errorf("StandardMediaType's Append: %v", err)
	}
	var field httpfield.MediaType
	err = json.Unmarshal(out, &field)
	if _, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); !ok {
		t.Errorf("%v", err)
	}
	var asString struct{ T string }
	if err := json.Unmarshal([]byte(`{"T":`+string(out)+`}`), &asString); err != nil {
		t.Fatal(err)
	}
	if again, err := parser.Parse(asString.T); err != nil || !again.Equal(big) {
		t.Errorf("%v", err)
	}
}

// The length is judged before the octets are copied or read: a text of 64 MiB is refused with the
// bytes of an error, and never the bytes of a copy.
func TestUnmarshalTextJudgesTheLengthBeforeItCopies(t *testing.T) {
	text := make([]byte, 64<<20)
	copy(text, "a/b")
	var m httpfield.MediaType
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	const calls = 20
	for range calls {
		err := m.UnmarshalText(text)
		if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength {
			t.Fatalf("%v", err)
		}
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > calls*1024 {
		t.Errorf("%d bytes were allocated for %d refusals of a text of %d", got, calls, len(text))
	}
}

// UnmarshalText keeps nothing of the octets it is given: the value is made again.
func TestUnmarshalTextKeepsNothing(t *testing.T) {
	buf := []byte(`text/html;charset=utf-8;a="b\"c"`)
	var m httpfield.MediaType
	if err := m.UnmarshalText(buf); err != nil {
		t.Fatal(err)
	}
	want := m.String()
	for i := range buf {
		buf[i] = 'Z'
	}
	if m.String() != want || m.Type() != "text" {
		t.Errorf("%q", m)
	}
	if v, _ := m.Parameter("a"); v != `b"c` {
		t.Errorf("%q", v)
	}
}

// What encoding/json hands to UnmarshalText of a lone surrogate and of an octet that is no UTF-8
// is U+FFFD, which no media type holds, so the read refuses it.
func TestJSONOfWhatIsNoUnicode(t *testing.T) {
	for _, tc := range []struct {
		json  string
		index int
		why   httpfield.MediaTypeReason
	}{
		{`"text/\ud800"`, 5, httpfield.MediaTypeReasonSubtypeCharacter},
		{`"text/html;a=\"\udc00\""`, 13, httpfield.MediaTypeReasonQuotedCharacter},
		{"\"text/\xff\"", 5, httpfield.MediaTypeReasonSubtypeCharacter},
		{"\"te\xc3xt/html\"", 2, httpfield.MediaTypeReasonTypeCharacter},
		{"\"text/html;a=\\\"\xe2\x82\\\"\"", 13, httpfield.MediaTypeReasonQuotedCharacter},
	} {
		var m httpfield.MediaType
		err := json.Unmarshal([]byte(tc.json), &m)
		refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err)
		if !ok || refusal.Reason != tc.why || refusal.Index != tc.index {
			t.Errorf("%q: %v", tc.json, err)
		}
		if m.String() != "" {
			t.Errorf("%q: read as %q", tc.json, m)
		}
	}
	// A field that takes a stranger's text under a lower limit is a string, which a parser reads.
	var field struct{ T string }
	if err := json.Unmarshal([]byte(`{"T":"a/b"}`), &field); err != nil {
		t.Fatal(err)
	}
	parser, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(3))})
	if _, err := parser.Parse(field.T); err != nil {
		t.Error(err)
	}
	if _, err := parser.Parse(field.T + "x"); err == nil {
		t.Error("the lower limit holds nothing")
	}
}

func TestUnmarshalTextOfANonString(t *testing.T) {
	var m httpfield.MediaType
	for _, in := range []string{`1`, `true`, `{}`, `[]`} {
		if err := json.Unmarshal([]byte(in), &m); err == nil {
			t.Errorf("%s was read", in)
		}
	}
}
