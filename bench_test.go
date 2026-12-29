package httpfield_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// The time of a read is measured and never asserted: no test reads a clock. "go test -bench ."
// runs these. A row of refusals checks the reason and the index of what it times before its clock
// starts, so that no row times another refusal, and the call alone is in the clock.

func benchParser(b *testing.B, max int) *httpfield.MediaTypeFormat {
	b.Helper()
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(max))})
	if err != nil {
		b.Fatal(err)
	}
	return parser
}

// names are n distinct parameter names of the length that n needs, from the 26 letters.
func names(n int, order string) []string {
	width := 1
	for p := 26; p < n; p *= 26 {
		width++
	}
	list := make([]string, n)
	for i := range list {
		name := make([]byte, width)
		for j, v := width-1, i; j >= 0; j, v = j-1, v/26 {
			name[j] = byte('a' + v%26)
		}
		list[i] = string(name)
	}
	switch order {
	case "descending":
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			list[i], list[j] = list[j], list[i]
		}
	case "random":
		rand.New(rand.NewPCG(7, 8)).Shuffle(n, func(i, j int) { list[i], list[j] = list[j], list[i] })
	case "upper":
		for i := range list {
			list[i] = strings.ToUpper(list[i])
		}
	}
	return list
}

// parameters is a text of "a/b" and as many parameters, each ";name=value", as fill the greatest
// number of octets, with the names in the order given.
func parameters(max int, order, value string) string {
	var b strings.Builder
	b.WriteString("a/b")
	list := names(max/(len(value)+4), order)
	for _, name := range list {
		if b.Len()+2+len(name)+len(value) > max {
			break
		}
		b.WriteString(";" + name + "=" + value)
	}
	return b.String()
}

// shortNames is a text of names of one and then two characters, each of a value of one octet, that
// fills max octets: the most parameters that a text can hold, and so the dearest to read. The
// names are in the order of distinctNames, or in a random one.
func shortNames(max int, random bool) (string, int) {
	var list []string
	size := 3
	for _, name := range distinctNames() {
		if size+len(name)+3 > max {
			break
		}
		list = append(list, name)
		size += len(name) + 3
	}
	if random {
		rand.New(rand.NewPCG(3, 4)).Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	}
	var b strings.Builder
	b.WriteString("a/b")
	for _, name := range list {
		b.WriteString(";" + name + "=v")
	}
	return b.String(), len(list)
}

func mustShort(max int, random bool) string {
	text, _ := shortNames(max, random)
	return text
}

// BenchmarkParse reads a media type, the usual ones and the dearest found.
func BenchmarkParse(b *testing.B) {
	for _, tc := range []struct {
		name string
		max  int
		text string
	}{
		{"usual, text/html", 1024, "text/html"},
		{"usual, application/json", 1024, "application/json"},
		{"usual, with a charset", 1024, "text/html; charset=UTF-8"},
		{"usual, a multipart boundary", 1024, `multipart/form-data; boundary="----WebKitFormBoundary7MA4YWxkTrZu0gW"`},
		{"1,024 octets, parameters ascending", 1024, parameters(1024, "ascending", "v")},
		{"1,024 octets, parameters descending", 1024, parameters(1024, "descending", "v")},
		{"1,024 octets, parameters in random order", 1024, parameters(1024, "random", "v")},
		{"1,024 octets, names of one and two characters, ascending", 1024, mustShort(1024, false)},
		{"1,024 octets, names of one and two characters, random order", 1024, mustShort(1024, true)},
		{"8,192 octets, names of one and two characters, ascending", 8192, mustShort(8192, false)},
		{"8,192 octets, names of one and two characters, random order", 8192, mustShort(8192, true)},
		{"1,024 octets, names in capitals", 1024, parameters(1024, "upper", "v")},
		{"1,024 octets, values with a quote", 1024, parameters(1024, "descending", `"\""`)},
		{"1,024 octets, values to quote", 1024, parameters(1024, "descending", `"a b"`)},
		{"8,192 octets, parameters ascending", 8192, parameters(8192, "ascending", "v")},
		{"8,192 octets, parameters descending", 8192, parameters(8192, "descending", "v")},
		{"8,192 octets, parameters in random order", 8192, parameters(8192, "random", "v")},
		{"8,192 octets, values with a quote", 8192, parameters(8192, "random", `"\""`)},
		{"8,192 octets, one name of 8,000 letters", 8192, "a/b;" + strings.Repeat("n", 8000) + "=v"},
		{"8,192 octets, one quoted value of 8,000 letters", 8192, "a/b;n=\"" + strings.Repeat("v", 8000) + "\""},
		{"8,192 octets, one quoted value of 4,000 pairs", 8192, "a/b;n=\"" + strings.Repeat(`\"`, 4000) + "\""},
		{"8,192 octets, empty parameters", 8192, "a/b" + strings.Repeat(";", 8000)},
		{"8,192 octets, white space about semicolons", 8192, "a/b" + strings.Repeat(" ; \t", 2000) + ";a=b"},
	} {
		parser := benchParser(b, tc.max)
		if _, err := parser.Parse(tc.text); err != nil || len(tc.text) > tc.max {
			b.Fatalf("%s: %v", tc.name, err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(tc.text)))
			b.ReportAllocs()
			for b.Loop() {
				sinkMediaType, sinkError = parser.Parse(tc.text)
			}
		})
		b.Run(tc.name+" (Valid)", func(b *testing.B) {
			b.SetBytes(int64(len(tc.text)))
			b.ReportAllocs()
			for b.Loop() {
				sinkValid = parser.Valid(tc.text)
			}
		})
	}
}

// BenchmarkRefusal refuses a text at its last octet, by each reason that can stand there, and for
// its length. The reason and the index are checked before the clock starts.
func BenchmarkRefusal(b *testing.B) {
	for _, max := range []int{1024, 8192} {
		parser := benchParser(b, max)
		many := parameters(max-10, "random", "v")
		for _, tc := range []struct {
			name   string
			text   string
			reason httpfield.MediaTypeReason
		}{
			{"a name that repeats the first", many + ";" + strings.SplitN(many, ";", 3)[1][:strings.Index(strings.SplitN(many, ";", 3)[1], "=")] + "=v", httpfield.MediaTypeReasonDuplicateParameter},
			{"a name that repeats the last", many + ";" + many[strings.LastIndex(many, ";")+1:strings.LastIndex(many, "=")] + "=v", httpfield.MediaTypeReasonDuplicateParameter},
			{"a parameter with no value", many + ";x=", httpfield.MediaTypeReasonNoValue},
			{"a parameter with no equals sign", many + ";x", httpfield.MediaTypeReasonParameterName},
			{"a separator", many + " x", httpfield.MediaTypeReasonSeparator},
			{"white space at the end", many + " ", httpfield.MediaTypeReasonTrailingWhitespace},
			{"an unclosed quote", many + `;x="`, httpfield.MediaTypeReasonUnclosedQuote},
			{"a character beyond ASCII in a quote", many + ";x=\"é", httpfield.MediaTypeReasonQuotedCharacter},
			{"no slash", strings.Repeat("a", max), httpfield.MediaTypeReasonNoSlash},
		} {
			if len(tc.text) > max {
				b.Fatalf("%s: %d octets", tc.name, len(tc.text))
			}
			_, err := parser.Parse(tc.text)
			refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
			if !ok || refusal.Reason != tc.reason {
				b.Fatalf("%s: %v, want %s", tc.name, err, tc.reason)
			}
			b.Run(fmt.Sprintf("%d/%s", max, tc.name), func(b *testing.B) {
				b.SetBytes(int64(len(tc.text)))
				b.ReportAllocs()
				for b.Loop() {
					sinkMediaType, sinkError = parser.Parse(tc.text)
				}
			})
		}
		// A text past the maximum is refused for its length. Its octets settle that where they are
		// more than four times the maximum, and else the text is counted, to the maximum and one
		// more; the library's error then counts it whole, so a text of characters of more octets
		// costs more than one of ASCII, and one its octets settle costs its count.
		for _, tc := range []struct {
			name string
			text string
		}{
			{"a text of ASCII past the maximum", strings.Repeat("a", max+1)},
			{"a text of 2-octet characters past the maximum", strings.Repeat("\u00e9", max+1)},
			{"a text of 3-octet characters past the maximum", strings.Repeat("\u20ac", max+1)},
			{"a text of 4-octet characters past the maximum, settled by its octets", strings.Repeat("\U0001f600", max+1)},
		} {
			_, err := parser.Parse(tc.text)
			if refusal, ok := err.(*httpfield.MediaTypeConstraintError); !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength {
				b.Fatalf("%s: %v", tc.name, err)
			}
			b.Run(fmt.Sprintf("%d/%s", max, tc.name), func(b *testing.B) {
				b.SetBytes(int64(len(tc.text)))
				b.ReportAllocs()
				for b.Loop() {
					sinkMediaType, sinkError = parser.Parse(tc.text)
				}
			})
		}
		// A text of the most code points the maximum admits, and the most octets: refused after the
		// count for its form, since it has no "/" or holds a character beyond ASCII.
		for _, tc := range []struct {
			name   string
			text   string
			reason httpfield.MediaTypeReason
		}{
			{"a text of 4-octet characters at the maximum, with no slash", strings.Repeat("\U0001f600", max), httpfield.MediaTypeReasonNoSlash},
			{"a text of 3-octet characters at the maximum, with no slash", strings.Repeat("\u20ac", max), httpfield.MediaTypeReasonNoSlash},
			{"a text of 4-octet characters at the maximum, in a quote", "a/b;x=\"" + strings.Repeat("\U0001f600", max-7), httpfield.MediaTypeReasonQuotedCharacter},
		} {
			_, err := parser.Parse(tc.text)
			refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
			if !ok || refusal.Reason != tc.reason {
				b.Fatalf("%s: %v, want %s", tc.name, err, tc.reason)
			}
			b.Run(fmt.Sprintf("%d/%s", max, tc.name), func(b *testing.B) {
				b.SetBytes(int64(len(tc.text)))
				b.ReportAllocs()
				for b.Loop() {
					sinkMediaType, sinkError = parser.Parse(tc.text)
				}
			})
		}
	}
}

// BenchmarkTheCountOfARefusedText times the library's error of a text that its octets alone refuse,
// a MiB of them, which the error then counts whole: of ASCII, of characters of two, three and four
// octets, and of octets that are no UTF-8, each one code point. Valid of the same reads none of it.
func BenchmarkTheCountOfARefusedText(b *testing.B) {
	const size = 1 << 20
	for _, tc := range []struct {
		name  string
		text  string
		count int64
	}{
		{"ASCII", strings.Repeat("a", size), size},
		{"2-octet characters", strings.Repeat("\u00e9", size/2), size / 2},
		{"3-octet characters", strings.Repeat("\u20ac", size/4) + strings.Repeat("a", size/4), size / 2},
		{"4-octet characters", strings.Repeat("\U0001f600", size/4), size / 4},
		{"ill-formed octets", strings.Repeat("\xff", size), size},
	} {
		if len(tc.text) != size {
			b.Fatalf("%s: %d octets", tc.name, len(tc.text))
		}
		_, err := httpfield.StandardMediaType.Parse(tc.text)
		refusal, ok := err.(*httpfield.MediaTypeConstraintError)
		if !ok || refusal.Constraint != httpfield.MediaTypeConstraintMaxLength || refusal.Count != tc.count {
			b.Fatalf("%s: %#v, want a count of %d", tc.name, err, tc.count)
		}
		b.Run("Parse/"+tc.name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(tc.text)
			}
		})
		b.Run("Valid/"+tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				sinkValid = httpfield.StandardMediaType.Valid(tc.text)
			}
		})
	}
}
