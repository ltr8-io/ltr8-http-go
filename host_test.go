package httpfield_test

import (
	"mime"
	"slices"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// What the README says of the standard library's mime.ParseMediaType is run here, each claim by a
// test: this library refuses what it takes, takes what it refuses, or answers another value.
func TestWhatMimeTakesThatWeRefuse(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		reason     httpfield.MediaTypeReason
	}{
		{"no slash", "texthtml", httpfield.MediaTypeReasonNoSlash},
		{"a media range", "*/*", httpfield.MediaTypeReasonMediaRange},
		{"a type of 128 characters", strings.Repeat("a", 128) + "/b", httpfield.MediaTypeReasonTypeLength},
		{"a subtype that is no restricted-name", "a/{b}", httpfield.MediaTypeReasonSubtypeCharacter},
		{"a line feed before a semicolon", "text/plain\n;a=b", httpfield.MediaTypeReasonSubtypeCharacter},
		{"a line feed after a semicolon", "text/plain;\na=b", httpfield.MediaTypeReasonParameterName},
		{"a space before the equals sign", "text/plain;a =b", httpfield.MediaTypeReasonParameterName},
		{"a space after the equals sign", "text/plain;a= b", httpfield.MediaTypeReasonNoValue},
		{"spaces at the end after a parameter", "text/plain;a=b ", httpfield.MediaTypeReasonTrailingWhitespace},
		{"a control character in a quoted value", "text/plain;a=\"\x01\"", httpfield.MediaTypeReasonQuotedCharacter},
		{"a parameter that repeats with the same value", "text/plain;a=1;a=1", httpfield.MediaTypeReasonDuplicateParameter},
	} {
		if _, _, err := mime.ParseMediaType(tc.text); err != nil {
			t.Errorf("%s: mime refuses %q: %v", tc.name, tc.text, err)
		}
		if _, err := httpfield.StandardMediaType.Parse(tc.text); !isReason(err, tc.reason) {
			t.Errorf("%s: %v, want %s", tc.name, err, tc.reason)
		}
	}
}

func isReason(err error, reason httpfield.MediaTypeReason) bool {
	refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
	return ok && refusal.Reason == reason
}

func TestWhatMimeRefusesThatWeTake(t *testing.T) {
	for _, text := range []string{"text/html;;a=b", "text/html;a=b;;c=d", "text/html;;"} {
		if _, _, err := mime.ParseMediaType(text); err == nil && text != "text/html;;" {
			t.Errorf("mime takes %q", text)
		}
		m, err := httpfield.StandardMediaType.Parse(text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
		}
		if strings.Contains(text, "a=b") && !slices.Contains(keys(m), "a") {
			t.Errorf("%q: the parameters are %q", text, keys(m))
		}
	}
}

func keys(m httpfield.MediaType) (names []string) {
	names, _ = collect(m.Parameters())
	return names
}

// What mime reads otherwise: a backslash that escapes a character that needs none is kept; the
// value of charset is not folded; a name with a star is joined or decoded as RFC 2231 says, where
// this library reads it as the name it is; the parameters are a map, and the text written has a
// space after each semicolon.
func TestWhatMimeReadsOtherwise(t *testing.T) {
	_, params, err := mime.ParseMediaType(`text/plain;a="\b"`)
	if err != nil || params["a"] != `\b` {
		t.Errorf("mime reads a quoted \\b as %q, %v", params["a"], err)
	}
	if got, ok := mustParse(t, `text/plain;a="\b"`).Parameter("a"); !ok || got != "b" {
		t.Errorf("this library reads it as %q", got)
	}
	_, params, _ = mime.ParseMediaType("Text/Plain;Charset=UTF-8")
	if params["charset"] != "UTF-8" {
		t.Errorf("mime folds charset: %q", params["charset"])
	}
	if got, _ := mustParse(t, "Text/Plain;Charset=UTF-8").Parameter("charset"); got != "utf-8" {
		t.Errorf("this library gives %q", got)
	}
	// RFC 2231 and RFC 8187: title*=utf-8''%C3%A9 is the parameter title of the value é.
	_, params, err = mime.ParseMediaType("text/plain;title*=utf-8''%C3%A9")
	if err != nil || params["title"] != "é" || len(params) != 1 {
		t.Errorf("mime decodes a name with a star: %q, %v", params, err)
	}
	m := mustParse(t, "text/plain;title*=utf-8''%C3%A9")
	if v, ok := m.Parameter("title*"); !ok || v != "utf-8''%C3%A9" {
		t.Errorf("this library keeps the name and the value as written: %q, %v", v, ok)
	}
	if _, ok := m.Parameter("title"); ok {
		t.Error("this library joins a name with a star")
	}
	// Pieces are joined.
	_, params, _ = mime.ParseMediaType("text/plain;name*0=a;name*1=b")
	if params["name"] != "ab" {
		t.Errorf("mime joins the pieces: %q", params)
	}
	if names := keys(mustParse(t, "text/plain;name*0=a;name*1=b")); !slices.Equal(names, []string{"name*0", "name*1"}) {
		t.Errorf("this library keeps %q", names)
	}
	// The text that mime writes has a space after each semicolon, and a value beyond ASCII is
	// written as RFC 2231 says. This library writes neither.
	if got := mime.FormatMediaType("text/plain", map[string]string{"a": "b", "c": "d"}); got != "text/plain; a=b; c=d" {
		t.Errorf("FormatMediaType writes %q", got)
	}
	if got := mime.FormatMediaType("text/plain", map[string]string{"a": "é"}); got != "text/plain; a*=utf-8''%C3%A9" {
		t.Errorf("FormatMediaType writes %q", got)
	}
	if got := mustParse(t, "text/plain; c=d ;a=b").String(); got != "text/plain;a=b;c=d" {
		t.Errorf("this library writes %q", got)
	}
	// A parameter that repeats with a value that differs is refused by both, and with the same
	// value by this library alone (the first test).
	if _, _, err := mime.ParseMediaType("text/plain;a=1;A=2"); err == nil {
		t.Error("mime takes a repeated name")
	}
	// mime tells a refusal by text alone, and gives no reason or index.
	if _, _, err := mime.ParseMediaType("text/plain;a"); err == nil || strings.Contains(err.Error(), "index") {
		t.Errorf("mime says %v", err)
	}
}

// The suite's texts, each asked of mime and of this library, are tallied: what the README counts.
// A moved pin may change the numbers, and shows here what it brings.
func TestHowMimeAnswersTheSuite(t *testing.T) {
	hub := hubDirectory(t, hubName, hubVariable)
	cases, err := readSuite(hub, formats)
	if err != nil {
		t.Fatal(err)
	}
	var texts, takes, refuses, takenByMimeOnly, takenByUsOnly, otherValue int
	for _, c := range cases {
		if c.format != "media-type" || len(c.options) != 0 || !c.hasText || c.ofOctets || c.loneSurrogate {
			continue
		}
		texts++
		ours, ourErr := httpfield.StandardMediaType.Parse(c.text)
		_, params, err := mime.ParseMediaType(c.text)
		switch {
		case ourErr == nil:
			takes++
			if err != nil {
				takenByUsOnly++
				continue
			}
			have := map[string]string{}
			for name, value := range ours.Parameters() {
				have[name] = value
			}
			if len(have) != len(params) {
				otherValue++
				continue
			}
			for name, value := range have {
				if params[name] != value {
					otherValue++
					break
				}
			}
		default:
			refuses++
			if err == nil {
				takenByMimeOnly++
			}
		}
	}
	t.Logf("%d texts: this library takes %d and refuses %d; mime takes %d of the refused, refuses %d of the taken, and gives another value for %d of the rest",
		texts, takes, refuses, takenByMimeOnly, takenByUsOnly, otherValue)
	for name, got := range map[string]int{"texts": texts, "takes": takes, "refuses": refuses,
		"takenByMimeOnly": takenByMimeOnly, "takenByUsOnly": takenByUsOnly, "otherValue": otherValue} {
		if want := wantMime[name]; got != want {
			t.Errorf("%s: %d, want %d", name, got, want)
		}
	}
}

// wantMime is the tally above, which the README states.
var wantMime = map[string]int{"texts": 2254, "takes": 1039, "refuses": 1215, "takenByMimeOnly": 330,
	"takenByUsOnly": 10, "otherValue": 97}
