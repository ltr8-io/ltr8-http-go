package httpfield_test

import (
	"testing"

	httpfield "github.com/ltr8-io/ltr8-http-go"
)

// FuzzRead asks every read of any bytes, under options made of the bytes of the fuzzer too, and
// holds the answers to the second reading and to each other.
func FuzzRead(f *testing.F) {
	for _, text := range []string{
		"", "a/b", "text/html;charset=utf-8", "Text/HTML; Charset=\"UTF-8\"", "*/*", "a/*", "a/b;", "a/b;;a=b", "a/b ", "a/b;a",
		"a/b;a=", "a/b;a=\"", "a/b;a=\"\\", "a/b;a=\"\\\x01\"", "a/b;a=1;A=2", "a/b;a=\"x\\\"y\"", "a/b+json", "a/b+",
		"é/b", "a/é", "a/b;é=c", "a/b;c=é", "a/b;c=\"é\"", "a\xbf/b", "a/b\xff", "a/b;c=\"\xff\"",
		"a/b;c=d;e=f;g=h", "a/b ; c=d ; ; e=f", "a/b;c =d", "a/b;c= d", "a/b\n", "/", "a/", "/b",
	} {
		f.Add(text, uint16(0), uint16(0), byte(0))
		f.Add(text, uint16(1), uint16(8), byte(3))
	}
	f.Fuzz(func(t *testing.T, text string, min, max uint16, set byte) {
		if len(text) <= 1024 {
			if err := compare(text); err != nil {
				t.Fatalf("%q: %v", text, err)
			}
		}
		var options httpfield.MediaTypeParserOptions
		if set&1 != 0 {
			options.MinLength = new(int(min))
		}
		if set&2 != 0 {
			options.MaxLength = new(int(max))
		}
		if set&4 != 0 {
			options.AllowParameters = new(false)
		}
		if set&8 != 0 {
			options.Types = []string{"text", "A"}
		}
		if set&16 != 0 {
			options.Suffixes = []string{"json"}
		}
		lo, hi := 0, 1024
		if set&1 != 0 {
			lo = int(min)
		}
		if set&2 != 0 {
			hi = int(max)
		}
		parser, err := httpfield.NewMediaTypeParser(options)
		if makes := hi >= 1 && hi <= 8192 && lo <= hi; (err == nil) != makes {
			t.Fatalf("min %d, max %d: %v", lo, hi, err)
		}
		if err != nil {
			return
		}
		got, err := parser.Parse(text)
		want := second(text)
		switch {
		case len(text) < lo:
			if !isConstraint(err, httpfield.MediaTypeConstraintMinLength) {
				t.Fatalf("%q: %v", text, err)
			}
		case len(text) > hi:
			if !isConstraint(err, httpfield.MediaTypeConstraintMaxLength) {
				t.Fatalf("%q: %v", text, err)
			}
		case want.reason != "":
			if refusal, ok := err.(*httpfield.MediaTypeSyntaxError); !ok || string(refusal.Reason) != want.reason || refusal.Index != want.index {
				t.Fatalf("%q: %v, want %s at %d", text, err, want.reason, want.index)
			}
		case err != nil:
			if _, ok := err.(*httpfield.MediaTypeConstraintError); !ok {
				t.Fatalf("%q: %v", text, err)
			}
			if v, bad := parser.Violation(mustParse(t, text)); !bad || err.Error() != (&httpfield.MediaTypeConstraintError{Constraint: v}).Error() {
				t.Fatalf("%q: %v, and Violation says %q", text, err, v)
			}
		default:
			if v, bad := parser.Violation(got); bad {
				t.Fatalf("%q: read, and Violation says %q", text, v)
			}
		}
		if err != nil && got.String() != "" || parser.Valid(text) != (err == nil) {
			t.Fatalf("%q: %q, %v", text, got, err)
		}
	})
}
