package httpfield_test

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

func Example() {
	mediaType, err := httpfield.StandardMediaType.Parse(`Application/LD+JSON; Profile="https://example.com/p"; Charset=UTF-8`)
	if err != nil {
		panic(err)
	}
	fmt.Println(mediaType)
	fmt.Println(mediaType.Type(), mediaType.Subtype())
	suffix, ok := mediaType.Suffix()
	fmt.Println(suffix, ok)
	charset, ok := mediaType.Parameter("CHARSET")
	fmt.Println(charset, ok)
	for name, value := range mediaType.Parameters() {
		fmt.Printf("%s=%s\n", name, value)
	}
	// Output:
	// application/ld+json;charset=utf-8;profile="https://example.com/p"
	// application ld+json
	// json true
	// utf-8 true
	// charset=utf-8
	// profile=https://example.com/p
}

func ExampleMediaTypeFormat_Parse() {
	_, err := httpfield.StandardMediaType.Parse("text/html;charset")
	if refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
		fmt.Println(refusal.Reason, refusal.Index)
	}
	_, err = httpfield.StandardMediaType.Parse("text/" + strings.Repeat("a", 1024))
	fmt.Println(err)
	// Output:
	// PARAMETER_NAME 17
	// httpfield: the text is longer than MaxLength, which is 1024 code points
}

func ExampleMediaType_Equal() {
	a, _ := httpfield.StandardMediaType.Parse("Text/HTML; Charset=UTF-8")
	b, _ := httpfield.StandardMediaType.Parse(`text/html;charset="utf-8";`)
	fmt.Println(a.Equal(b), a.String() == b.String())
	// Output:
	// true true
}

func ExampleNewMediaTypeFormat() {
	format, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		MaxLength:        new(int64(256)),
		RefuseParameters: true,
		Types:            []string{"application"},
		Suffixes:         []string{"json"},
	})
	if err != nil {
		panic(err)
	}
	texts := []string{"application/ld+json", "application/json;a=b", "text/json", "application/xml"}
	for _, text := range texts {
		_, err := format.Parse(text)
		if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); ok {
			fmt.Println(text, refusal.Constraint)
			continue
		}
		if refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
			fmt.Println(text, refusal.Reason, refusal.Index)
			continue
		}
		fmt.Println(text, err)
	}
	// Output:
	// application/ld+json <nil>
	// application/json;a=b PARAMETER 17
	// text/json Types
	// application/xml Suffixes
}

func ExampleMediaTypeFormat_ParseRange() {
	field := "Content-Type: text/html;charset"
	_, err := httpfield.StandardMediaType.ParseRange(field, 14, len(field))
	fmt.Println(err)
	mediaType, ok := httpfield.StandardMediaType.TryParseBytes([]byte(field), 14, 23)
	fmt.Println(mediaType, ok)
	// Output:
	// httpfield: not a media type: a parameter that is not a name followed by "=", at byte 31
	// text/html true
}

func ExampleMediaTypeFormat_Append() {
	mediaType, _ := httpfield.StandardMediaType.Parse("Text/HTML; Charset=UTF-8; A=\"b c\"")
	dst, err := httpfield.StandardMediaType.Append([]byte("Content-Type: "), mediaType)
	fmt.Println(string(dst), err)
	images, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"image"}})
	dst, err = images.Append(nil, mediaType)
	fmt.Println(len(dst), err)
	// Output:
	// Content-Type: text/html;a="b c";charset=utf-8 <nil>
	// 0 httpfield: the type of the media type is none of Types
}

// A caller's own value of a media type, made of where its parts stand, with no MediaType made.
func ExampleParseMediaTypeValue() {
	isJSON := func(text string, from, to, slash, subtypeEnd int) bool {
		return strings.HasSuffix(strings.ToLower(text[slash+1:subtypeEnd]), "json")
	}
	json, err := httpfield.ParseMediaTypeValue(httpfield.StandardMediaType, "application/LD+JSON; a=b", isJSON)
	fmt.Println(json, err)
	// Output:
	// true <nil>
}

// quoting is a caller's own refusal of a read, which quotes the caller's own text, as no error of
// the library does.
type quoting struct{}

func (quoting) Syntax(text string, from, to int, f *httpfield.MediaTypeFormat, r httpfield.MediaTypeReason,
	i int) error {
	return fmt.Errorf("field %q: %s at %d", text[from:to], r, i)
}

func (quoting) Length(text string, from, to int, f *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint,
	count, bound int64) error {
	return fmt.Errorf("field: %d code points, and %s is %d", count, c, bound)
}

func (quoting) Constraint(text string, from, to int, f *httpfield.MediaTypeFormat, c httpfield.MediaTypeConstraint,
	slash, subtypeEnd int) error {
	return fmt.Errorf("field %q: the type %q breaks %s", text[from:to], text[from:slash], c)
}

func ExampleMediaTypeReadRefusal() {
	format, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		MaxLength: new(int64(16)), Types: []string{"text"}, ReadRefusal: quoting{}})
	for _, text := range []string{"text/html;a", "image/png", "text/html;charset=utf-8"} {
		_, err := format.Parse(text)
		fmt.Println(err)
	}
	// Output:
	// field "text/html;a": PARAMETER_NAME at 11
	// field "image/png": the type "image" breaks Types
	// field: 23 code points, and MaxLength is 16
}

func ExampleValidMediaTypeName() {
	fmt.Println(httpfield.ValidMediaTypeName("vnd.api+json"), httpfield.ValidMediaTypeName("*"), httpfield.ValidMediaTypeName("+json"))
	// Output:
	// true false false
}

// The README's examples are these, which run: a block of the README that no example holds fails.
func TestReadmeExamplesAreRun(t *testing.T) {
	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(string(readme), -1)
	if len(blocks) < 4 {
		t.Errorf("the README has %d examples", len(blocks))
	}
	unindented := regexp.MustCompile(`(?m)^[\t ]+`)
	run := unindented.ReplaceAllString(string(source), "")
	for _, block := range blocks {
		if !strings.Contains(run, unindented.ReplaceAllString(block[1], "")) {
			t.Errorf("no example test has this of the README:\n%s", block[1])
		}
	}
}

func ExampleListElementStart() {
	text := `a=1, b="x,y" ,, c`
	for start := httpfield.ListElementStart(text, 0, len(text)); start < len(text); {
		end := httpfield.ListElementEnd(text, start, len(text))
		fmt.Println(text[start:end])
		start = httpfield.ListElementStart(text, end, len(text))
	}
	// Output:
	// a=1
	// b="x,y"
	// c
}

func ExampleAcceptFormat_Parse() {
	accept, err := httpfield.StandardAccept.Parse("Text/HTML, text/*;q=0.50, */*;q=0.1")
	if err != nil {
		panic(err)
	}
	fmt.Println(accept)
	for _, text := range []string{"text/html", "text/plain", "image/png"} {
		mediaType, _ := httpfield.StandardMediaType.Parse(text)
		fmt.Println(text, accept.Weight(mediaType))
	}
	// Output:
	// text/html, text/*;q=0.5, */*;q=0.1
	// text/html 1000
	// text/plain 500
	// image/png 100
}
