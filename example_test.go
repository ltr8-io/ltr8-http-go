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
	mediaType, err := httpfield.ParseMediaType(`Application/LD+JSON; Profile="https://example.com/p"; Charset=UTF-8`)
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

func ExampleParseMediaType() {
	_, err := httpfield.ParseMediaType("text/html;charset")
	if refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
		fmt.Println(refusal.Reason, refusal.Index)
	}
	_, err = httpfield.ParseMediaType("text/" + strings.Repeat("a", 1024))
	fmt.Println(err)
	// Output:
	// PARAMETER_NAME 17
	// httpfield: the text is longer than MaxLength, which is 1024 code points
}

func ExampleMediaType_Equal() {
	a, _ := httpfield.ParseMediaType("Text/HTML; Charset=UTF-8")
	b, _ := httpfield.ParseMediaType(`text/html;charset="utf-8";`)
	fmt.Println(a.Equal(b), a.String() == b.String())
	// Output:
	// true true
}

func ExampleNewMediaTypeParser() {
	parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{
		MaxLength:       new(256),
		AllowParameters: new(false),
		Types:           []string{"application"},
		Suffixes:        []string{"json"},
	})
	if err != nil {
		panic(err)
	}
	texts := []string{"application/ld+json", "application/json;a=b", "text/json", "application/xml"}
	for _, text := range texts {
		_, err := parser.Parse(text)
		if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); ok {
			fmt.Println(text, refusal.Constraint)
			continue
		}
		fmt.Println(text, err)
	}
	// Output:
	// application/ld+json <nil>
	// application/json;a=b AllowParameters
	// text/json Types
	// application/xml Suffixes
}

func ExampleMediaTypeParser_Violation() {
	parser, _ := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{Types: []string{"image"}})
	_, err := parser.Parse("text/plain")
	fmt.Println(err)
	// A caller who wants the media type that an option refused reads it with no option on it.
	mediaType, _ := httpfield.ParseMediaType("text/plain")
	constraint, broken := parser.Violation(mediaType)
	fmt.Println(mediaType, constraint, broken)
	// Output:
	// httpfield: the type of the media type is none of Types
	// text/plain Types true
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
