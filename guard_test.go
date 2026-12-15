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
// or a count that reads the text, is a failed test and no crash. Each is refused as the length
// says, by each entry point, past four times the default, below a least, past four times a maximum
// that a caller sets and past four times the upper bound, and past a maximum when options that
// judge the media type are set too. A text between is counted, and so read: see
// TestATextBetweenIsCountedAndNoFurther.
func TestNoTextThatTheOptionsRefuseIsRead(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	type entry struct {
		name  string
		parse func(string) (httpfield.MediaType, error)
		valid func(string) bool
	}
	for _, tc := range []struct {
		name       string
		n          int
		options    httpfield.MediaTypeParserOptions
		plain      bool // The functions and the zero parser answer alike.
		constraint httpfield.MediaTypeConstraint
	}{
		{"past four times the default", 4097, httpfield.MediaTypeParserOptions{}, true, httpfield.MediaTypeConstraintMaxLength},
		{"far past the default", 1 << 20, httpfield.MediaTypeParserOptions{}, true, httpfield.MediaTypeConstraintMaxLength},
		{"past four times a maximum", 257, httpfield.MediaTypeParserOptions{MaxLength: new(64)}, false, httpfield.MediaTypeConstraintMaxLength},
		{"past four times the upper bound", 4*8192 + 1, httpfield.MediaTypeParserOptions{MaxLength: new(8192)}, false, httpfield.MediaTypeConstraintMaxLength},
		{"past four times the default, a least set", 4097, httpfield.MediaTypeParserOptions{MinLength: new(8)}, false, httpfield.MediaTypeConstraintMaxLength},
		{"below a least", 7, httpfield.MediaTypeParserOptions{MinLength: new(8), MaxLength: new(64)}, false, httpfield.MediaTypeConstraintMinLength},
		{"past four times a maximum, with every other option", 257, httpfield.MediaTypeParserOptions{MaxLength: new(64), AllowParameters: new(false),
			Types: []string{"text"}, Suffixes: []string{"json"}}, false, httpfield.MediaTypeConstraintMaxLength},
		{"below a least, with every other option", 7, httpfield.MediaTypeParserOptions{MinLength: new(8), AllowParameters: new(false),
			Types: []string{"text"}, Suffixes: []string{"json"}}, false, httpfield.MediaTypeConstraintMinLength},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A fault is a panic of the goroutine that sets it so, and a subtest has a goroutine of
			// its own.
			debug.SetPanicOnFault(true)
			t.Cleanup(func() { debug.SetPanicOnFault(false) })
			text := guardedText(t, tc.n)
			parser, err := httpfield.NewMediaTypeParser(tc.options)
			if err != nil {
				t.Fatal(err)
			}
			entries := []entry{{"Parser.Parse", parser.Parse, parser.Valid}}
			if tc.plain {
				entries = append(entries, entry{"the function", httpfield.ParseMediaType, httpfield.ValidMediaType},
					entry{"the zero parser", httpfield.MediaTypeParser{}.Parse, httpfield.MediaTypeParser{}.Valid})
			}
			for _, e := range entries {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Errorf("%s: the text was read: %v", e.name, r)
						}
					}()
					got, err := e.parse(text)
					if refusal, ok := err.(*httpfield.MediaTypeConstraintError); !ok || refusal.Constraint != tc.constraint ||
						got.String() != "" {
						t.Errorf("%s: %q, %v, want a refusal by %s", e.name, got, err, tc.constraint)
					}
					if e.valid(text) {
						t.Errorf("%s: Valid", e.name)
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
		"ParseMediaType": func(s string) { _, _ = httpfield.ParseMediaType(s) },
		"ValidMediaType": func(s string) { sinkBool = httpfield.ValidMediaType(s) },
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
	big, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(8192)})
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
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{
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

// UnmarshalText judges the length first too: a text of more than four times the default in octets
// and one of 1 MiB, both on memory that faults where it is read or copied, are refused as the
// length says.
func TestUnmarshalTextOfALongTextReadsNoneOfIt(t *testing.T) {
	debug.SetPanicOnFault(true)
	t.Cleanup(func() { debug.SetPanicOnFault(false) })
	for _, n := range []int{4097, 1 << 20} {
		text := guardedText(t, n)
		octets := unsafe.Slice(unsafe.StringData(text), len(text))
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%d octets: the text was read: %v", n, r)
				}
			}()
			var m httpfield.MediaType
			err := m.UnmarshalText(octets)
			if refusal, ok := err.(*httpfield.MediaTypeConstraintError); !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength {
				t.Errorf("%d octets: %v", n, err)
			}
		}()
	}
}

// A text of fewer octets than the maximum is not read by the length, since it cannot hold more code
// points than it has octets; one of more than four times the maximum is refused, as above. Between
// them the count reads the text and no more of it than the answer needs: of a maximum of 64, a
// text of 65 octets is read, and refused for its length only where its code points are more than
// 64.
func TestATextBetweenIsCountedAndNoFurther(t *testing.T) {
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(64)})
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
