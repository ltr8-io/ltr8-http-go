//go:build darwin || linux

package httpfield_test

import (
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	httpfield "ltr8.io/http"
)

// sink keeps a read that the compiler would otherwise take out.
var (
	sink     byte
	sinkBool bool
)

// guardedText answers a text of n bytes, none of which can be read: they are in memory that a read
// faults on. A string's length is in its header, so a judgement by the length alone reads nothing.
func guardedText(t *testing.T, n int) string {
	t.Helper()
	page := syscall.Getpagesize()
	mem, err := syscall.Mmap(-1, 0, (n+page-1)/page*page, syscall.PROT_NONE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		// A skip is not seen in the log, and nothing else holds the rule.
		t.Fatalf("no memory to map: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(mem) })
	return unsafe.String(&mem[0], n)
}

// The length is judged before any byte of the text is read, where its octets settle it. A text
// holds at least a quarter as many code points as octets, and at most as many, so one of more than
// four times the maximum is longer than it and one of fewer octets than the least is shorter,
// each with no byte read. Every text here is of memory that faults, so a scan before the judgement,
// or a count that reads the text, is a failed test and no crash. Each is judged false as the length
// says, by each quiet read and each check, past four times the default, below a least, past four
// times a maximum that a caller sets and past four times the upper bound, and past a maximum when
// options that judge the media type are set too. A read or a write that answers an error counts
// the text whole once it is refused, so it reads the text: see
// TestALengthRefusalCountsTheWholeText, which holds these texts to their refusals. A text between
// is counted, and so read: see TestATextBetweenIsCountedByCodePoints.
func TestNoQuietJudgementReadsATextThatTheOptionsRefuse(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	type entry struct {
		name  string
		valid func(string) bool
	}
	for _, tc := range []struct {
		name    string
		n       int
		options httpfield.MediaTypeOptions
		plain   bool // The functions and the zero parser answer alike.
	}{
		{"past four times the default", 4097, httpfield.MediaTypeOptions{}, true},
		{"far past the default", 1 << 20, httpfield.MediaTypeOptions{}, true},
		{"past four times a maximum", 257, httpfield.MediaTypeOptions{MaxLength: new(int64(64))}, false},
		{"past four times the upper bound", 4*8192 + 1, httpfield.MediaTypeOptions{MaxLength: new(int64(8192))}, false},
		{"past four times the default, a least set", 4097, httpfield.MediaTypeOptions{MinLength: new(int64(8))}, false},
		{"below a least", 7, httpfield.MediaTypeOptions{MinLength: new(int64(8)), MaxLength: new(int64(64))}, false},
		{"past four times a maximum, with every other option", 257, httpfield.MediaTypeOptions{MaxLength: new(int64(64)), AllowParameters: new(false),
			Types: []string{"text"}, Suffixes: []string{"json"}}, false},
		{"below a least, with every other option", 7, httpfield.MediaTypeOptions{MinLength: new(int64(8)), AllowParameters: new(false),
			Types: []string{"text"}, Suffixes: []string{"json"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A fault is a panic of the goroutine that sets it so, and a subtest has a goroutine of
			// its own.
			debug.SetPanicOnFault(true)
			t.Cleanup(func() { debug.SetPanicOnFault(false) })
			text := guardedText(t, tc.n)
			parser, err := httpfield.NewMediaTypeFormat(tc.options)
			if err != nil {
				t.Fatal(err)
			}
			formats := []*httpfield.MediaTypeFormat{parser}
			if tc.plain {
				formats = append(formats, httpfield.StandardMediaType)
			}
			var entries []entry
			for _, f := range formats {
				octets := func(s string) []byte { return unsafe.Slice(unsafe.StringData(s), len(s)) }
				entries = append(entries,
					entry{"Valid", f.Valid},
					entry{"ValidRange", func(s string) bool { return f.ValidRange(s, 0, len(s)) }},
					entry{"ValidBytes", func(s string) bool { return f.ValidBytes(octets(s), 0, len(s)) }},
					entry{"TryParse", func(s string) bool { _, ok := f.TryParse(s); return ok }},
					entry{"TryParseRange", func(s string) bool { _, ok := f.TryParseRange(s, 0, len(s)); return ok }},
					entry{"TryParseBytes", func(s string) bool { _, ok := f.TryParseBytes(octets(s), 0, len(s)); return ok }},
					entry{"TryParseString", func(s string) bool { _, ok := f.TryParseString(s); return ok }},
					entry{"WritableString", f.WritableString},
					entry{"WritableParts", func(s string) bool { return f.WritableParts(s, 0, len(s), 1, 2) }})
			}
			for _, e := range entries {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Errorf("%s: the text was read: %v", e.name, r)
						}
					}()
					if e.valid(text) {
						t.Errorf("%s: true", e.name)
					}
				}()
			}
		})
	}
}

// The quiet reads and the checks of Accept judge the length as a media type's do, and read none of
// a text whose octets settle it: past four times the default, past four times a maximum that a
// caller sets, and below a least.
func TestNoQuietJudgementOfAcceptReadsATextThatTheOptionsRefuse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		n       int
		options httpfield.AcceptOptions
	}{
		{"past four times the default", 4097, httpfield.AcceptOptions{}},
		{"past four times a maximum", 257, httpfield.AcceptOptions{MaxLength: new(int64(64))}},
		{"below a least", 7, httpfield.AcceptOptions{MinLength: new(int64(8))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			debug.SetPanicOnFault(true)
			t.Cleanup(func() { debug.SetPanicOnFault(false) })
			text := guardedText(t, tc.n)
			octets := unsafe.Slice(unsafe.StringData(text), len(text))
			f, err := httpfield.NewAcceptFormat(tc.options)
			if err != nil {
				t.Fatal(err)
			}
			n := len(text)
			for name, valid := range map[string]func() bool{
				"Valid":                   func() bool { return f.Valid(text) },
				"ValidRange":              func() bool { return f.ValidRange(text, 0, n) },
				"ValidBytes":              func() bool { return f.ValidBytes(octets, 0, n) },
				"ValidMediaRange":         func() bool { return f.ValidMediaRange(text) },
				"ValidMediaRangeRange":    func() bool { return f.ValidMediaRangeRange(text, 0, n) },
				"ValidMediaRangeBytes":    func() bool { return f.ValidMediaRangeBytes(octets, 0, n) },
				"TryParse":                func() bool { _, ok := f.TryParse(text); return ok },
				"TryParseRange":           func() bool { _, ok := f.TryParseRange(text, 0, n); return ok },
				"TryParseBytes":           func() bool { _, ok := f.TryParseBytes(octets, 0, n); return ok },
				"TryParseMediaRange":      func() bool { _, ok := f.TryParseMediaRange(text); return ok },
				"TryParseMediaRangeRange": func() bool { _, ok := f.TryParseMediaRangeRange(text, 0, n); return ok },
				"TryParseMediaRangeBytes": func() bool { _, ok := f.TryParseMediaRangeBytes(octets, 0, n); return ok },
				"TryParseString":          func() bool { _, ok := f.TryParseString(text); return ok },
				"TryParseStringRange":     func() bool { _, ok := f.TryParseStringRange(text, 0, n); return ok },
				"TryParseStringBytes":     func() bool { _, ok := f.TryParseStringBytes(octets, 0, n); return ok },
				"WritableString":          func() bool { return f.WritableString(text) },
			} {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Errorf("%s: the text was read: %v", name, r)
						}
					}()
					if valid() {
						t.Errorf("%s: true", name)
					}
				}()
			}
		})
	}
}

// The guard holds: a read of any byte of the text faults, so that the test above can fail. A text
// of the greatest length that is admitted is read, and so it faults where it is read.
func TestTheGuardedTextFaultsWhereItIsRead(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	text := guardedText(t, 1<<20)
	for _, i := range []int{0, 1, len(text) / 2, len(text) - 1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("byte %d was readable", i)
				}
			}()
			sink = text[i]
		}()
	}
	for name, read := range map[string]func(string){
		"ParseMediaType": func(s string) { _, _ = httpfield.StandardMediaType.Parse(s) },
		"ValidMediaType": func(s string) { sinkBool = httpfield.StandardMediaType.Valid(s) },
	} {
		for _, n := range []int{1, 1024} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("%s of %d octets, which the default admits, read none of it", name, n)
					}
				}()
				read(text[:n])
			}()
		}
	}
	big, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("Valid of a text that the maximum admits read none of it")
			}
		}()
		sinkBool = big.Valid(text[:8192])
	}()
}

// A name that a caller gives holds its own octets, which the caller can change under a string with
// unsafe. The parser copies each name, so that what it admits does not change with them. The
// names are in lower case already, where strings.ToLower makes no copy of its own.
func TestAChangeUnderANameOfTheCallerChangesNothing(t *testing.T) {
	buf := []byte("textimage+jsonxml")
	name := func(from, to int) string { return unsafe.String(&buf[from], to-from) }
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		Types:    []string{name(0, 4), name(4, 9)},
		Suffixes: []string{name(10, 14), name(14, 17)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range buf {
		buf[i] = 'z'
	}
	for text, want := range map[string]bool{"text/a+json": true, "image/a+xml": true, "zzzz/a+zzzz": false,
		"zzzzz/a+zzz": false, "text/a+xml": true, "image/a+json": true} {
		if got := parser.Valid(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

// A text of fewer octets than the maximum is not read by the length, since it cannot hold more code
// points than it has octets; one of more than four times the maximum is refused, as above. Between
// them the count reads the text: of a maximum of 64, a text of 65 octets is read, and refused for
// its length only where its code points are more than 64.
func TestATextBetweenIsCountedByCodePoints(t *testing.T) {
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(64))})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		text   string
		reason string
	}{
		{"65 octets of 65 code points", "a/b;c=" + strings.Repeat("d", 59), "MaxLength"},
		{"65 octets of 33 code points", "a/b;c=\"" + strings.Repeat("\u00e9", 29), "QUOTED_CHARACTER"},
		{"235 octets of 64 code points", "a/b;c=\"" + strings.Repeat("\U0001f600", 57), "QUOTED_CHARACTER"},
		{"240 octets of 69 code points", "a/b;c=\"" + strings.Repeat("\U0001f600", 57) + "aaaaa", "MaxLength"},
	} {
		_, err := parser.Parse(tc.text)
		switch refusal := err.(type) {
		case *httpfield.MediaTypeConstraintError:
			if string(refusal.Constraint) != tc.reason {
				t.Errorf("%s: %v", tc.name, err)
			}
		case *httpfield.MediaTypeSyntaxError:
			if string(refusal.Reason) != tc.reason {
				t.Errorf("%s: %v", tc.name, err)
			}
		default:
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// veryText records the memory of the text that a read refusal is handed.
type veryText struct{ data *byte }

func (v *veryText) Syntax(text string, _, _ int, _ *httpfield.MediaTypeFormat, _ httpfield.MediaTypeReason, _ int) error {
	v.data = unsafe.StringData(text)
	return errOwn
}

func (v *veryText) Length(text string, _, _ int, _ *httpfield.MediaTypeFormat, _ httpfield.MediaTypeConstraint, _, _ int64) error {
	v.data = unsafe.StringData(text)
	return errOwn
}

func (v *veryText) Constraint(text string, _, _ int, _ *httpfield.MediaTypeFormat, _ httpfield.MediaTypeConstraint, _, _ int) error {
	v.data = unsafe.StringData(text)
	return errOwn
}

// A read of a string hands its refusal the very string it was given, the same memory and not a
// copy, whole and not the range alone, for each kind of refusal; a value function is handed it so
// too. A write's refusal is handed the caller's own string by AppendString.
func TestARefusalIsHandedTheVeryText(t *testing.T) {
	v := &veryText{}
	f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(12)), Types: []string{"text"},
		ReadRefusal: v})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		text string
		read func(string) error
	}{
		{"Parse, a syntax", "text/html;a", func(s string) error { _, err := f.Parse(s); return err }},
		{"ParseRange, a length", "::text/html;a=b::", func(s string) error { _, err := f.ParseRange(s, 2, 15); return err }},
		{"ParseStringRange, a constraint", "::image/png::", func(s string) error { _, err := f.ParseStringRange(s, 2, 11); return err }},
		{"ParseMediaTypeValueRange", "::image/png::", func(s string) error {
			_, err := httpfield.ParseMediaTypeValueRange(f, s, 2, 11, func(string, int, int, int, int) int { return 0 })
			return err
		}},
	} {
		text := strings.Clone(tc.text)
		v.data = nil
		if err := tc.read(text); err != errOwn || v.data != unsafe.StringData(text) {
			t.Errorf("%s: %v, handed another text", tc.name, err)
		}
	}
	var handed *byte
	text := strings.Clone("::Text/HTML::")
	_, err = httpfield.ParseMediaTypeValueRange(httpfield.StandardMediaType, text, 2, 11,
		func(s string, _, _, _, _ int) int { handed = unsafe.StringData(s); return 0 })
	if err != nil || handed != unsafe.StringData(text) {
		t.Errorf("the value function is handed another text: %v", err)
	}
	w := &writtenText{}
	g, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"text"}, WriteRefusal: w})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{strings.Clone("text/html;a"), strings.Clone("image/png")} {
		w.data = nil
		if _, err := g.AppendString(nil, s); err != errOwn || w.data != unsafe.StringData(s) {
			t.Errorf("%q: AppendString's refusal is handed another text: %v", s, err)
		}
	}
}

type writtenText struct{ data *byte }

func (w *writtenText) Syntax(text string, _ *httpfield.MediaTypeFormat, _ httpfield.MediaTypeReason, _ int) error {
	w.data = unsafe.StringData(text)
	return errOwn
}

func (w *writtenText) Length(*httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int64, int64) error {
	return errOwn
}

func (w *writtenText) Constraint(text string, _ *httpfield.MediaTypeFormat, _ httpfield.MediaTypeConstraint, _, _ int) error {
	w.data = unsafe.StringData(text)
	return errOwn
}
