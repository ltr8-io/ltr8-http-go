//go:build go1.27

package httpfield_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	httpfield "github.com/ltr8-io/ltr8-http-go"
)

// encoding/json/v2 answers otherwise than encoding/json, in three places that the README names.
// It builds from Go 1.27.
func TestJSONV2(t *testing.T) {
	a, _ := httpfield.ParseMediaType("a/b;c=d")

	// null sets the field to the zero MediaType, which v1 leaves as it was.
	v := struct{ M httpfield.MediaType }{a}
	if err := json.Unmarshal([]byte(`{"M":null}`), &v); err != nil || v.M.String() != "" {
		t.Errorf("null: %q, %v", v.M, err)
	}

	// A lone surrogate and an octet that is no UTF-8 are refused by the package itself, and never
	// reach UnmarshalText.
	for _, in := range []string{`{"M":"text/\ud800"}`, "{\"M\":\"text/\xff\"}"} {
		w := struct{ M httpfield.MediaType }{a}
		err := json.Unmarshal([]byte(in), &w)
		if _, ok := errors.AsType[*jsontext.SyntacticError](err); !ok {
			t.Errorf("%q: %T %v", in, err, err)
		}
		if _, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
			t.Errorf("%q: the text reached the read", in)
		}
		if !w.M.Equal(a) {
			t.Errorf("%q: the field became %q", in, w.M)
		}
	}

	// A refusal is inside a *json.SemanticError, so it is found with errors.AsType and is not the
	// error itself.
	w := struct{ M httpfield.MediaType }{a}
	err := json.Unmarshal([]byte(`{"M":"a/b;c"}`), &w)
	if _, ok := err.(*httpfield.MediaTypeSyntaxError); ok {
		t.Error("the refusal is the error itself")
	}
	if _, ok := errors.AsType[*json.SemanticError](err); !ok {
		t.Errorf("%T %v", err, err)
	}
	refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err)
	if !ok || refusal.Reason != httpfield.MediaTypeReasonParameterName || refusal.Index != 5 {
		t.Errorf("%v", err)
	}
	long := `{"M":"a/b` + `;` + strings.Repeat("c", 1100) + `=d"}`
	err = json.Unmarshal([]byte(long), &w)
	if c, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); !ok || c.Constraint != httpfield.MediaTypeConstraintMaxLength {
		t.Errorf("%v", err)
	}

	// What is written is the canonical text, and the zero value is an error.
	out, err := json.Marshal(struct{ M httpfield.MediaType }{a})
	if err != nil || string(out) != `{"M":"a/b;c=d"}` {
		t.Errorf("%s, %v", out, err)
	}
	if _, err := json.Marshal(struct{ M httpfield.MediaType }{}); err == nil {
		t.Error("the zero value is written")
	}
}
