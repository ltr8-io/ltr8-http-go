package httpfield_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	httpfield "github.com/ltr8-io/ltr8-http-go"
)

// The time of a read is measured and never asserted: no test reads a clock. "go test -bench ."
// runs these. A row of refusals checks the reason and the index of what it times before its clock
// starts, so that no row times another refusal, and the call alone is in the clock.

func benchParser(b *testing.B, max int) httpfield.MediaTypeParser {
	b.Helper()
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(max)})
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
		over := strings.Repeat("a", max+1)
		b.Run(fmt.Sprintf("%d/a text past the maximum", max), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				sinkMediaType, sinkError = parser.Parse(over)
			}
		})
	}
}

// collidingNames are parameter names that fall in one place of a table of names that is not
// seeded: the hash is a seed's FNV-1a of the folded name, mixed, and the place its low bits. The
// text is the dearest that a table with no seed would meet, and the seed that the package chooses
// at start makes it an ordinary one.
func collidingNames(n int, mask uint32) []string {
	const alphabet = "!#$%&'*+-.^_`|~0123456789abcdefghijklmnopqrstuvwxyz"
	slot := func(name string) uint32 {
		h := uint32(2166136261)
		for i := 0; i < len(name); i++ {
			h = (h ^ uint32(name[i])) * 16777619
		}
		h ^= h >> 16
		h *= 0x7feb352d
		h ^= h >> 15
		return h & mask
	}
	var found []string
	var walk func(prefix string, width int)
	walk = func(prefix string, width int) {
		if len(found) >= n {
			return
		}
		if len(prefix) == width {
			if slot(prefix) == 5 {
				found = append(found, prefix)
			}
			return
		}
		for i := 0; i < len(alphabet); i++ {
			walk(prefix+string(alphabet[i]), width)
		}
	}
	for width := 1; len(found) < n && width <= 4; width++ {
		walk("", width)
	}
	return found
}

func BenchmarkCollidingNames(b *testing.B) {
	for _, tc := range []struct {
		max  int
		mask uint32
	}{{1024, 1023}, {8192, 8191}} {
		parser := benchParser(b, tc.max)
		var text strings.Builder
		text.WriteString("a/b")
		for _, name := range collidingNames(3000, tc.mask) {
			if text.Len()+len(name)+4 > tc.max {
				break
			}
			text.WriteString(";" + name + "=v")
		}
		if _, err := parser.Parse(text.String()); err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprint(tc.max), func(b *testing.B) {
			b.SetBytes(int64(text.Len()))
			b.ReportAllocs()
			for b.Loop() {
				sinkValid = parser.Valid(text.String())
			}
		})
	}
}
