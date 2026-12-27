package httpfield_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// A value is written as a token where it is one, and otherwise quoted with a "\" before each quote
// and "\" alone; what is written reads back as the value; and a value no quoted string holds is
// refused at its first such byte, with dst as it was.
func TestATokenOrQuotedStringReadsBack(t *testing.T) {
	for value, want := range map[string]string{"abc": "abc", "": `""`, "a b": `"a b"`, `a"b`: `"a\"b"`,
		`a\b`: `"a\\b"`, "a\tb": "\"a\tb\"", "a/b": `"a/b"`, "!#$%&'*+-.^_`|~09AZaz": "!#$%&'*+-.^_`|~09AZaz"} {
		out, err := httpfield.AppendTokenOrQuotedString([]byte("x"), value)
		if err != nil || string(out) != "x"+want {
			t.Errorf("%q is written %q, %v, want %q", value, out, err, want)
		}
	}
	for value, index := range map[string]int{"\x00": 0, "ab\x7f": 2, "a\u00e9": 1, "a\nb": 1, "\x1f": 0} {
		out, err := httpfield.AppendTokenOrQuotedString([]byte("keep"), value)
		refusal, ok := err.(*httpfield.FieldSyntaxError)
		if !ok || refusal.Reason != httpfield.FieldReasonQuotedCharacter || refusal.Index != index || string(out) != "keep" {
			t.Errorf("%q: %q, %v, want QUOTED_CHARACTER at %d", value, out, err, index)
		}
	}
	rng := rand.New(rand.NewPCG(5, 6))
	for range 50000 {
		b := make([]byte, rng.IntN(12))
		for i := range b {
			b[i] = byte(0x20 + rng.IntN(0x5f))
			if rng.IntN(20) == 0 {
				b[i] = '\t'
			}
		}
		value := string(b)
		out, err := httpfield.AppendTokenOrQuotedString(nil, value)
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		switch {
		case httpfield.ValidToken(value):
			if string(out) != value {
				t.Fatalf("the token %q is written %q", value, out)
			}
		default:
			back, err := httpfield.ParseQuotedString(string(out))
			if err != nil || back != value {
				t.Fatalf("%q is written %q, which reads %q, %v", value, out, back, err)
			}
		}
	}
}

// A quoted string's reads answer the value with each "\" taken away, and an index into the text
// given, from the range's start.
func TestAQuotedStringsIndex(t *testing.T) {
	for text, want := range map[string]string{`"a\"b"`: `a"b`, `""`: "", `"\\"`: `\`, `"\a"`: "a", "\"\t \"": "\t "} {
		if got, err := httpfield.ParseQuotedString(text); err != nil || got != want {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	for text, want := range map[string]struct {
		reason httpfield.FieldReason
		index  int
	}{
		``: {"NO_OPENING_QUOTE", 0}, `a"`: {"NO_OPENING_QUOTE", 0}, `"a`: {"UNCLOSED_QUOTE", 0},
		`"a\`: {"QUOTED_PAIR", 2}, "\"a\x00\"": {"QUOTED_CHARACTER", 2}, `"a"b`: {"AFTER_CLOSING_QUOTE", 3},
		"\"a\\\x7f\"": {"QUOTED_PAIR", 2},
	} {
		_, err := httpfield.ParseQuotedString(text)
		refusal, ok := err.(*httpfield.FieldSyntaxError)
		if !ok || refusal.Reason != want.reason || refusal.Index != want.index {
			t.Errorf("%q: %v, want %v", text, err, want)
		}
		padded := "\U0001f600\"" + text + "\""
		_, err = httpfield.ParseQuotedStringRange(padded, 5, 5+len(text))
		refusal, ok = err.(*httpfield.FieldSyntaxError)
		if !ok || refusal.Reason != want.reason || refusal.Index != want.index+5 {
			t.Errorf("%q of a range: %v, want %v at %d", text, err, want.reason, want.index+5)
		}
		if httpfield.ValidQuotedStringBytes([]byte(padded), 5, 5+len(text)) {
			t.Errorf("%q of octets is valid", text)
		}
	}
}

// The runs answer an index into the text, never past the range, and the range's own end where the
// run fills it.
func TestTheRunsStayInTheirRange(t *testing.T) {
	const text = "ab  cd  ef"
	for _, tc := range []struct {
		name     string
		run      func(string, int, int) int
		from, to int
		want     int
	}{
		{"TokenEnd", httpfield.TokenEnd, 0, 10, 2}, {"TokenEnd", httpfield.TokenEnd, 0, 1, 1},
		{"TokenEnd", httpfield.TokenEnd, 2, 10, 2}, {"TokenEnd", httpfield.TokenEnd, 4, 4, 4},
		{"TokenStart", httpfield.TokenStart, 0, 10, 8}, {"TokenStart", httpfield.TokenStart, 5, 6, 5},
		{"TokenStart", httpfield.TokenStart, 0, 4, 4}, {"OWSEnd", httpfield.OWSEnd, 2, 10, 4},
		{"OWSEnd", httpfield.OWSEnd, 2, 3, 3}, {"OWSStart", httpfield.OWSStart, 0, 4, 2},
		{"OWSStart", httpfield.OWSStart, 3, 4, 3}, {"OWSStart", httpfield.OWSStart, 0, 5, 5},
	} {
		if got := tc.run(text, tc.from, tc.to); got != tc.want {
			t.Errorf("%s(%q, %d, %d) is %d, want %d", tc.name, text, tc.from, tc.to, got, tc.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a range out of the text does not panic")
		}
	}()
	httpfield.TokenEnd(text, 3, 11)
}

// A list splits at the commas outside a quoted string, drops the empty elements and the whitespace
// beside the commas, and keeps whitespace at the list's own ends for the element's reader.
func TestAListSplits(t *testing.T) {
	split := func(text string, from, to int) (elements []string) {
		for start := httpfield.ListElementStart(text, from, to); start < to; {
			end := httpfield.ListElementEnd(text, start, to)
			elements = append(elements, text[start:end])
			start = httpfield.ListElementStart(text, end, to)
		}
		return elements
	}
	for text, want := range map[string][]string{
		"a, b": {"a", "b"}, " a": {" a"}, "a ": {"a "}, ",,a,,": {"a"}, `a="x,y", b`: {`a="x,y"`, "b"},
		`a="x\",y", b`: {`a="x\",y"`, "b"}, `a="x, b`: {`a="x, b`}, "": nil, " ": {" "}, " , ": nil,
		"a ,\tb": {"a", "b"}, "a b, c": {"a b", "c"},
	} {
		got := split(text, 0, len(text))
		if strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
			t.Errorf("%q splits %q, want %q", text, got, want)
		}
		if got := split("z,"+text+",z", 2, 2+len(text)); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%q of a range splits %q, want %q", text, got, want)
		}
	}
}

// A field value is answered as the text, and a refusal's index is into the text given.
func TestAFieldValueIsTheText(t *testing.T) {
	const text = "z a\tb z"
	got, err := httpfield.ParseFieldValueRange(text, 2, 5)
	if err != nil || got != "a\tb" {
		t.Fatalf("%q, %v", got, err)
	}
	for value, want := range map[string]struct {
		reason httpfield.FieldReason
		index  int
	}{
		" a": {"LEADING_WHITESPACE", 0}, "a ": {"TRAILING_WHITESPACE", 1}, "a\r\nb": {"CR_LF_OR_NUL", 1},
		"a\x01": {"CONTROL", 1}, "a \u00e9": {"BEYOND_ASCII", 2}, "a\x7f": {"CONTROL", 1}, "a  \t": {"TRAILING_WHITESPACE", 1},
	} {
		_, err := httpfield.ParseFieldValueBytes([]byte("x"+value), 1, 1+len(value))
		refusal, ok := err.(*httpfield.FieldSyntaxError)
		if !ok || refusal.Reason != want.reason || refusal.Index != want.index+1 {
			t.Errorf("%q: %v, want %v", value, err, want)
		}
		if httpfield.ValidFieldValue(value) {
			t.Errorf("%q is valid", value)
		}
	}
	if got := (&httpfield.FieldSyntaxError{Reason: "LATER", Index: 2}).Error(); got != "httpfield: LATER, at byte 2" {
		t.Error(got)
	}
	_, err = httpfield.ParseFieldValue("s3cr3t\x00")
	if err == nil || strings.Contains(err.Error(), "s3cr3t") {
		t.Error(err)
	}
}

// quotedReadsBack holds a quoted string read to the value its write reads back as, and a field
// value read to its check; FuzzRead asks it.
func quotedReadsBack(text string) error {
	value, err := httpfield.ParseQuotedString(text)
	if (err == nil) != httpfield.ValidQuotedString(text) {
		return fmt.Errorf("%q: the check answers otherwise than the read, %v", text, err)
	}
	if err == nil {
		out, err := httpfield.AppendTokenOrQuotedString(nil, value)
		if err != nil {
			return fmt.Errorf("%q reads %q, which is not written: %v", text, value, err)
		}
		back := string(out)
		if !httpfield.ValidToken(back) {
			if back, err = httpfield.ParseQuotedString(back); err != nil {
				return fmt.Errorf("%q reads %q, written %q, which is refused: %v", text, value, out, err)
			}
		}
		if back != value {
			return fmt.Errorf("%q reads %q, which reads back as %q", text, value, back)
		}
	}
	got, err := httpfield.ParseFieldValue(text)
	if (err == nil) != httpfield.ValidFieldValue(text) || err == nil && got != text {
		return fmt.Errorf("%q: the field value %q, %v", text, got, err)
	}
	return nil
}
