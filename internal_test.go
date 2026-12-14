package httpfield

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// The scan says how long the canonical text will be, so that build allocates it once. The length
// that it says is the length that build writes, for every text that is read: a text that built
// longer would grow its buffer, and the views of the value that point into it would point into the
// old one.
func TestTheScanFindsTheLengthOfTheCanonicalText(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	pieces := []string{"a", "B", ";", " ", "=", "\"", "\\", "/", "x-y", "charset", "CHARSET", "UTF-8", "\t", "{", "+", "\"\\\"\"", "\"a b\"", "q"}
	checked := 0
	for range 300000 {
		var b strings.Builder
		b.WriteString([]string{"a/b", "Text/Html", "a/b+c"}[r.IntN(3)])
		for range r.IntN(12) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		text := b.String()
		sh, reason, _ := judge(text)
		if reason != "" {
			continue
		}
		checked++
		m := build(text, sh)
		if len(m.text) != sh.canonical || len(m.params) != sh.parameters {
			t.Fatalf("%q: the scan says %d octets and %d parameters, build makes %d and %d", text, sh.canonical,
				sh.parameters, len(m.text), len(m.params))
		}
		if len(m.text) > len(text) {
			t.Fatalf("%q: the canonical text %q is longer", text, m.text)
		}
	}
	if checked < 10000 {
		t.Errorf("only %d texts were read", checked)
	}
}
