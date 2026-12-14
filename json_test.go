package httpfield_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	httpfield "github.com/ltr8-io/ltr8-http-go"
)

type document struct {
	Type  httpfield.MediaType `json:"type"`
	Maybe httpfield.MediaType `json:"maybe,omitzero"`
	Named map[string]httpfield.MediaType
}

func TestJSONOfAField(t *testing.T) {
	a, _ := httpfield.ParseMediaType("Text/HTML; Charset=UTF-8; Q=\"a b\"")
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
	a, _ := httpfield.ParseMediaType("a/b")
	b, _ := httpfield.ParseMediaType("c/d;e=f")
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
	if out, err := json.Marshal(document{}); err == nil {
		t.Errorf("%s", out)
	}
	if _, err := (httpfield.MediaType{}).MarshalText(); err == nil {
		t.Error("the zero MediaType is written")
	}
	// With omitzero the zero field is left out, and a pointer that is nil is null.
	a, _ := httpfield.ParseMediaType("a/b")
	out, err := json.Marshal(struct {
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
	a, _ := httpfield.ParseMediaType("a/b")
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
	a, _ := httpfield.ParseMediaType("a/b;c=d")
	for _, tc := range []struct {
		text   string
		syntax bool
		reason httpfield.MediaTypeReason
		index  int
	}{
		{"", true, httpfield.MediaTypeReasonNoSlash, -1},
		{"a/b;c", true, httpfield.MediaTypeReasonParameterName, 5},
		{"*/*", true, httpfield.MediaTypeReasonMediaRange, 0},
		{"a/b" + strings.Repeat(";c=d", 1500), true, httpfield.MediaTypeReasonDuplicateParameter, 3 + 5},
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

// The greatest text that a parser reads is written and read again by JSON, and so is the text
// that is one octet more refused with the constraint.
func TestUnmarshalTextTakesTheGreatestLength(t *testing.T) {
	parser, _ := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(8192)})
	text := "a/b"
	for i := 0; len(text)+8 <= 8192; i++ {
		text += ";" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676)) + "=v"
	}
	for len(text) < 8192 {
		text += "v"
	}
	mt, err := parser.Parse(text)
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
	var m httpfield.MediaType
	err = m.UnmarshalText([]byte(text + "v"))
	if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength {
		t.Errorf("%v", err)
	}
	if m.String() != "" {
		t.Error("a refusal set the receiver")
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
	parser, _ := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(3)})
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
