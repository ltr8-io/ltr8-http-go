package httpfield_test

import (
	"encoding"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// The surface is what the hub's docs/surface.md lists for the Go and nothing more: what is public
// after 1.0.0 cannot be taken away. A name added here is added to the hub's docs/surface.md too.
var wantSurface = []string{
	"MediaType", "MediaType.Equal", "MediaType.MarshalText", "MediaType.Parameter", "MediaType.Parameters", "MediaType.String",
	"MediaType.Subtype", "MediaType.Suffix", "MediaType.Type", "MediaType.UnmarshalText", "MediaTypeConstraint",
	"MediaTypeConstraintAllowParameters", "MediaTypeConstraintError", "MediaTypeConstraintError.Constraint",
	"MediaTypeConstraintError.Error", "MediaTypeConstraintMaxLength", "MediaTypeConstraintMinLength",
	"MediaTypeConstraintSuffixes", "MediaTypeConstraintTypes", "MediaTypeParser", "MediaTypeParser.Parse",
	"MediaTypeParser.Valid", "MediaTypeParser.Violation", "MediaTypeParserOptions",
	"MediaTypeParserOptions.AllowParameters", "MediaTypeParserOptions.MaxLength", "MediaTypeParserOptions.MinLength",
	"MediaTypeParserOptions.Suffixes", "MediaTypeParserOptions.Types", "MediaTypeReason",
	"MediaTypeReasonDuplicateParameter", "MediaTypeReasonMediaRange", "MediaTypeReasonNoSlash",
	"MediaTypeReasonNoValue", "MediaTypeReasonParameterName", "MediaTypeReasonQuotedCharacter",
	"MediaTypeReasonQuotedPair", "MediaTypeReasonSeparator", "MediaTypeReasonSubtypeCharacter",
	"MediaTypeReasonSubtypeLength", "MediaTypeReasonTrailingWhitespace", "MediaTypeReasonTypeCharacter",
	"MediaTypeReasonTypeLength", "MediaTypeReasonUnclosedQuote", "MediaTypeSyntaxError",
	"MediaTypeSyntaxError.Error", "MediaTypeSyntaxError.Index", "MediaTypeSyntaxError.Reason", "NewMediaTypeParser",
	"ParseMediaType", "ValidMediaType", "ValidMediaTypeName",
}

// What the signatures are, which compile or do not.
var (
	_ func(string) (httpfield.MediaType, error)                                                  = httpfield.ParseMediaType
	_ func(string) bool                                                                          = httpfield.ValidMediaType
	_ func(string) bool                                                                          = httpfield.ValidMediaTypeName
	_ func(httpfield.MediaTypeParserOptions) (httpfield.MediaTypeParser, error)                  = httpfield.NewMediaTypeParser
	_ func(httpfield.MediaTypeParser, string) (httpfield.MediaType, error)                       = httpfield.MediaTypeParser.Parse
	_ func(httpfield.MediaTypeParser, string) bool                                               = httpfield.MediaTypeParser.Valid
	_ func(httpfield.MediaTypeParser, httpfield.MediaType) (httpfield.MediaTypeConstraint, bool) = httpfield.MediaTypeParser.Violation
	_ func(httpfield.MediaType) string                                                           = httpfield.MediaType.Type
	_ func(httpfield.MediaType) string                                                           = httpfield.MediaType.Subtype
	_ func(httpfield.MediaType) (string, bool)                                                   = httpfield.MediaType.Suffix
	_ func(httpfield.MediaType, string) (string, bool)                                           = httpfield.MediaType.Parameter
	_ func(httpfield.MediaType, httpfield.MediaType) bool                                        = httpfield.MediaType.Equal
	_ func(httpfield.MediaType) string                                                           = httpfield.MediaType.String
	_ func(httpfield.MediaType) ([]byte, error)                                                  = httpfield.MediaType.MarshalText
	_ func(*httpfield.MediaType, []byte) error                                                   = (*httpfield.MediaType).UnmarshalText
	_ encoding.TextMarshaler                                                                     = httpfield.MediaType{}
	_ encoding.TextUnmarshaler                                                                   = (*httpfield.MediaType)(nil)
)

func sources(t *testing.T) (*token.FileSet, []*ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range matches {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return fset, files
}

// exported lists the exported names of the package, with the exported methods and fields of its
// types, and says which of them lack a doc comment.
func exported(t *testing.T) (names, undocumented []string) {
	t.Helper()
	_, files := sources(t)
	add := func(name string, documented bool) {
		names = append(names, name)
		if !documented {
			undocumented = append(undocumented, name)
		}
	}
	for _, file := range files {
		if file.Name.Name != "httpfield" {
			t.Errorf("the package is %s", file.Name.Name)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				name := d.Name.Name
				if d.Recv != nil {
					typ := d.Recv.List[0].Type
					if star, ok := typ.(*ast.StarExpr); ok {
						typ = star.X
					}
					recv := typ.(*ast.Ident).Name
					if !ast.IsExported(recv) {
						continue
					}
					name = recv + "." + name
				}
				add(name, d.Doc != nil)
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if !s.Name.IsExported() {
							continue
						}
						add(s.Name.Name, d.Doc != nil || s.Doc != nil)
						if st, ok := s.Type.(*ast.StructType); ok {
							for _, field := range st.Fields.List {
								for _, fn := range field.Names {
									if fn.IsExported() {
										add(s.Name.Name+"."+fn.Name, field.Doc != nil || field.Comment != nil)
									}
								}
							}
						}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.IsExported() {
								add(n.Name, d.Doc != nil && !d.Lparen.IsValid() || s.Doc != nil)
							}
						}
					}
				}
			}
		}
	}
	slices.Sort(names)
	return names, undocumented
}

func TestThePublicSurface(t *testing.T) {
	names, undocumented := exported(t)
	want := slices.Sorted(slices.Values(wantSurface))
	if !slices.Equal(names, want) {
		t.Errorf("the exported names:\n got %v\nwant %v", names, want)
	}
	if len(undocumented) != 0 {
		t.Errorf("no doc comment: %v", undocumented)
	}
}

// A library's runtime dependencies are of the ltr8 family alone, and this one has one: no source
// imports anything but the standard library and ltr8.io/unicode-units, and go.mod requires that
// module alone, at its release, with no replace.
func TestNoDependency(t *testing.T) {
	fset := token.NewFileSet()
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range matches {
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") && path != "ltr8.io/http" && path != "ltr8.io/unicode-units" {
				t.Errorf("%s imports %s", name, path)
			}
			if path == "unsafe" && name != "guard_test.go" || path == "reflect" && !strings.HasSuffix(name, "_test.go") {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mod), "replace") || strings.Count(string(mod), "require") != 1 ||
		!strings.Contains(string(mod), "\nrequire ltr8.io/unicode-units v1.0.0\n") {
		t.Errorf("go.mod holds more or less than the one dependency, ltr8.io/unicode-units v1.0.0:\n%s", mod)
	}
	if !strings.Contains(string(mod), "\ngo 1.26.0\n") {
		t.Errorf("go.mod does not name the oldest Go that the library needs, 1.26.0:\n%s", mod)
	}
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(strings.TrimSpace(string(sum))) {
		if !strings.HasPrefix(line, "ltr8.io/unicode-units v1.0.0") {
			t.Errorf("go.sum holds %q, which is no part of the one dependency", line)
		}
	}
}

// The surface is held by kind as well as by name: types that are their own and no alias, errors
// that are a pointer's, the fields of each struct exactly, none embedded, and a read that answers
// its own error unwrapped.
func TestTheKindOfEachName(t *testing.T) {
	const path = "ltr8.io/http"
	for _, tc := range []struct {
		typ  reflect.Type
		kind reflect.Kind
		name string
	}{
		{reflect.TypeFor[httpfield.MediaTypeReason](), reflect.String, "MediaTypeReason"},
		{reflect.TypeFor[httpfield.MediaTypeConstraint](), reflect.String, "MediaTypeConstraint"},
		{reflect.TypeFor[httpfield.MediaType](), reflect.Struct, "MediaType"},
		{reflect.TypeFor[httpfield.MediaTypeParser](), reflect.Struct, "MediaTypeParser"},
	} {
		if tc.typ.Kind() != tc.kind || tc.typ.PkgPath() != path || tc.typ.Name() != tc.name {
			t.Errorf("%v is %v, named %q of %q", tc.typ, tc.typ.Kind(), tc.typ.Name(), tc.typ.PkgPath())
		}
	}
	// Each constant is of its type, and not of the untyped string.
	for _, c := range []any{httpfield.MediaTypeReasonNoSlash, httpfield.MediaTypeReasonMediaRange, httpfield.MediaTypeReasonTypeLength,
		httpfield.MediaTypeReasonTypeCharacter, httpfield.MediaTypeReasonSubtypeLength, httpfield.MediaTypeReasonSubtypeCharacter,
		httpfield.MediaTypeReasonTrailingWhitespace, httpfield.MediaTypeReasonSeparator, httpfield.MediaTypeReasonParameterName,
		httpfield.MediaTypeReasonUnclosedQuote, httpfield.MediaTypeReasonQuotedPair, httpfield.MediaTypeReasonQuotedCharacter,
		httpfield.MediaTypeReasonNoValue, httpfield.MediaTypeReasonDuplicateParameter} {
		if reflect.TypeOf(c) != reflect.TypeFor[httpfield.MediaTypeReason]() {
			t.Errorf("%v is a %T", c, c)
		}
	}
	for _, c := range []any{httpfield.MediaTypeConstraintMinLength, httpfield.MediaTypeConstraintMaxLength,
		httpfield.MediaTypeConstraintAllowParameters, httpfield.MediaTypeConstraintTypes, httpfield.MediaTypeConstraintSuffixes} {
		if reflect.TypeOf(c) != reflect.TypeFor[httpfield.MediaTypeConstraint]() {
			t.Errorf("%v is a %T", c, c)
		}
	}
	errorType := reflect.TypeFor[error]()
	for _, value := range []any{httpfield.MediaTypeSyntaxError{}, httpfield.MediaTypeConstraintError{}, httpfield.MediaType{},
		httpfield.MediaTypeParser{}, httpfield.MediaTypeParserOptions{}} {
		if reflect.TypeOf(value).Implements(errorType) {
			t.Errorf("a %T as a value is an error: only its pointer is", value)
		}
	}
	for _, value := range []any{&httpfield.MediaTypeSyntaxError{}, &httpfield.MediaTypeConstraintError{}} {
		if !reflect.TypeOf(value).Implements(errorType) {
			t.Errorf("a %T is no error", value)
		}
		if reflect.TypeOf(value).Elem().NumMethod() != 0 {
			t.Errorf("a %T as a value has methods", value)
		}
	}
	type field struct {
		name string
		typ  reflect.Type
	}
	for _, tc := range []struct {
		typ    reflect.Type
		fields []field
	}{
		{reflect.TypeFor[httpfield.MediaTypeSyntaxError](), []field{
			{"Reason", reflect.TypeFor[httpfield.MediaTypeReason]()}, {"Index", reflect.TypeFor[int]()}}},
		{reflect.TypeFor[httpfield.MediaTypeConstraintError](), []field{
			{"Constraint", reflect.TypeFor[httpfield.MediaTypeConstraint]()}}},
		{reflect.TypeFor[httpfield.MediaTypeParserOptions](), []field{
			{"MinLength", reflect.TypeFor[*int]()}, {"MaxLength", reflect.TypeFor[*int]()},
			{"AllowParameters", reflect.TypeFor[*bool]()}, {"Types", reflect.TypeFor[[]string]()},
			{"Suffixes", reflect.TypeFor[[]string]()}}},
	} {
		// A field that is not exported is no part of the surface. The only one is the limit that
		// a length refusal states in its message.
		exported := 0
		for field := range tc.typ.Fields() {
			switch {
			case field.IsExported():
				exported++
			case tc.typ == reflect.TypeFor[httpfield.MediaTypeConstraintError]() &&
				field.Name == "limit" && field.Type == reflect.TypeFor[int]():
			default:
				t.Errorf("%v has the field %s, which is not exported", tc.typ, field.Name)
			}
		}
		if exported != len(tc.fields) {
			t.Errorf("%v has %d exported fields, want %d", tc.typ, exported, len(tc.fields))
			continue
		}
		for i, want := range tc.fields {
			got := tc.typ.Field(i)
			if got.Name != want.name || got.Type != want.typ || got.Anonymous || !got.IsExported() {
				t.Errorf("%v field %d is %s %v, embedded %v", tc.typ, i, got.Name, got.Type, got.Anonymous)
			}
		}
	}
	// A MediaType and a MediaTypeParser show no field: each is made by a read or by a function, and
	// a field that a caller could set would let it make a value that no read gives.
	for _, typ := range []reflect.Type{reflect.TypeFor[httpfield.MediaType](), reflect.TypeFor[httpfield.MediaTypeParser]()} {
		for field := range typ.Fields() {
			if field.IsExported() || field.Anonymous {
				t.Errorf("%v field %s is exported or embedded", typ, field.Name)
			}
		}
	}
	// A MediaType holds a slice, which is why == does not compile: a guard of [0]func() does not
	// stand in its place, and a field of a type that == takes would make it compile.
	if reflect.TypeFor[httpfield.MediaType]().Comparable() {
		t.Error("a MediaType is comparable")
	}
	// Each method is on the receiver that the surface says: the value for a MediaType and a
	// MediaTypeParser, and the pointer for an error.
	for _, tc := range []struct {
		typ     reflect.Type
		methods []string
	}{
		{reflect.TypeFor[httpfield.MediaType](), []string{"Equal", "MarshalText", "Parameter", "Parameters", "String", "Subtype", "Suffix", "Type"}},
		{reflect.TypeFor[*httpfield.MediaType](), []string{"Equal", "MarshalText", "Parameter", "Parameters", "String", "Subtype", "Suffix", "Type", "UnmarshalText"}},
		{reflect.TypeFor[httpfield.MediaTypeParser](), []string{"Parse", "Valid", "Violation"}},
		{reflect.TypeFor[*httpfield.MediaTypeSyntaxError](), []string{"Error"}},
		{reflect.TypeFor[*httpfield.MediaTypeConstraintError](), []string{"Error"}},
	} {
		var got []string
		for i := range tc.typ.NumMethod() {
			got = append(got, tc.typ.Method(i).Name)
		}
		if !slices.Equal(got, tc.methods) {
			t.Errorf("%v has the methods %v, want %v", tc.typ, got, tc.methods)
		}
	}
	// A MediaType is a Stringer, so that a caller prints it as its text.
	if _, ok := any(httpfield.MediaType{}).(interface{ String() string }); !ok {
		t.Error("a MediaType is no Stringer")
	}
	// A read answers its own error and not one that wraps it, as the type of the value itself.
	parser, _ := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MaxLength: new(3), Types: []string{"x"}})
	for name, tc := range map[string]struct {
		err  func() error
		want reflect.Type
	}{
		"ParseMediaType, a fault":  {func() error { _, err := httpfield.ParseMediaType("a"); return err }, reflect.TypeFor[*httpfield.MediaTypeSyntaxError]()},
		"ParseMediaType, a length": {func() error { _, err := httpfield.ParseMediaType(strings.Repeat("a", 1025)); return err }, reflect.TypeFor[*httpfield.MediaTypeConstraintError]()},
		"Parser.Parse, a length":   {func() error { _, err := parser.Parse("a/bc"); return err }, reflect.TypeFor[*httpfield.MediaTypeConstraintError]()},
		"Parser.Parse, a type":     {func() error { _, err := parser.Parse("a/b"); return err }, reflect.TypeFor[*httpfield.MediaTypeConstraintError]()},
		"Parser.Parse, a fault":    {func() error { _, err := parser.Parse("ab"); return err }, reflect.TypeFor[*httpfield.MediaTypeSyntaxError]()},
		"a media type that reads":  {func() error { _, err := parser.Parse("x/b"); return err }, nil},
	} {
		if err := tc.err(); reflect.TypeOf(err) != tc.want {
			t.Errorf("%s answers a %T, want %v", name, err, tc.want)
		}
	}
	// A parser is made by a function, and its error is no error of a text.
	if _, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{MinLength: new(-1)}); err == nil ||
		reflect.TypeOf(err) == reflect.TypeFor[*httpfield.MediaTypeSyntaxError]() ||
		reflect.TypeOf(err) == reflect.TypeFor[*httpfield.MediaTypeConstraintError]() {
		t.Errorf("NewMediaTypeParser answers a %T for options of no parser", err)
	}
}
