package httpfield

import (
	"math/rand/v2"
	"os"
	"os/exec"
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
		sh, reason, _ := judge(text, false)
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

// judge128, judge1024 and judge8192 are not inlined into judge, nor the three of a media range into
// judgeRange. The compiler is asked, since the
// size of a frame is no part of any answer that another test can read.
func TestTheTablesAreNotInlined(t *testing.T) {
	cmd := exec.Command("go", "build", "-gcflags=-m=2", "-o", os.DevNull, ".")
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	text := string(out)
	for _, name := range []string{"judge128", "judge1024", "judge8192", "judgeRange128", "judgeRange1024",
		"judgeRange8192"} {
		for _, bad := range []string{"can inline " + name, "inlining call to " + name} {
			if strings.Contains(text, bad) {
				t.Errorf("the compiler says %q", bad)
			}
		}
		// Each is generic, and each instance is marked: of a string and of the octets of a []byte.
		if !strings.Contains(text, "cannot inline "+name+"[go.shape.string]: marked go:noinline") ||
			!strings.Contains(text, "cannot inline "+name+"[go.shape.[]uint8]: marked go:noinline") {
			t.Errorf("the compiler does not say that %s is marked go:noinline", name)
		}
	}
}

// The canonical length of the value of a parameter is written out for the values that each add or
// leave out a quote or a backslash, which a random text meets rarely: an empty quoted value is
// written with its quotes, an escaped quote and an escaped backslash with their backslash, and an
// escaped letter is the letter.
func TestTheScanFindsTheLengthOfAQuotedValue(t *testing.T) {
	for _, tc := range []struct{ text, canonical string }{
		{`a/b;a=""`, `a/b;a=""`},
		{`a/b;a="";b=""`, `a/b;a="";b=""`},
		{`a/b;a="\\"`, `a/b;a="\\"`},
		{`a/b;a="\""`, `a/b;a="\""`},
		{`a/b;a="x\\y"`, `a/b;a="x\\y"`},
		{`a/b;a="\\\\"`, `a/b;a="\\\\"`},
		{`a/b;a="\a"`, `a/b;a=a`},
		{`a/b;a="a b"`, `a/b;a="a b"`},
		{`a/b;a="\ "`, `a/b;a=" "`},
		{`a/b;a="ab"`, `a/b;a=ab`},
		{`a/b;a="\"\""`, `a/b;a="\"\""`},
	} {
		sh, reason, _ := judge(tc.text, false)
		if reason != "" {
			t.Errorf("%s: %s", tc.text, reason)
			continue
		}
		m := build(tc.text, sh)
		if m.text != tc.canonical || sh.canonical != len(tc.canonical) {
			t.Errorf("%s: written %q, scan says %d octets, want %q", tc.text, m.text, sh.canonical, tc.canonical)
		}
	}
}
