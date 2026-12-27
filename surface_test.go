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

// The surface is what the hub's docs/surface.md lists for the Go and nothing more: a name that is
// public is taken away only by a break that the changelog records. A name added here is added to
// the hub's docs/surface.md too.
var wantSurface = []string{
	"MediaType", "MediaType.Equal", "MediaType.MarshalText", "MediaType.Parameter", "MediaType.Parameters", "MediaType.String",
	"MediaType.Subtype", "MediaType.Suffix", "MediaType.Type", "MediaType.UnmarshalText", "MediaTypeConstraint",
	"MediaTypeConstraintAllowParameters", "MediaTypeConstraintError", "MediaTypeConstraintError.Constraint",
	"MediaTypeConstraintError.Bound", "MediaTypeConstraintError.Error", "MediaTypeParserError", "MediaTypeConstraintMaxLength", "MediaTypeConstraintMinLength",
	"MediaTypeConstraintSuffixes", "MediaTypeConstraintTypes",
	"MediaTypeFormat", "MediaTypeFormat.AllowParameters", "MediaTypeFormat.Append", "MediaTypeFormat.AppendParts",
	"MediaTypeFormat.AppendString", "MediaTypeFormat.MaxLength", "MediaTypeFormat.MinLength", "MediaTypeFormat.Parse",
	"MediaTypeFormat.ParseBytes", "MediaTypeFormat.ParseRange", "MediaTypeFormat.ParseString",
	"MediaTypeFormat.ParseStringBytes", "MediaTypeFormat.ParseStringRange", "MediaTypeFormat.Suffixes",
	"MediaTypeFormat.TryParse", "MediaTypeFormat.TryParseBytes", "MediaTypeFormat.TryParseRange",
	"MediaTypeFormat.TryParseString", "MediaTypeFormat.TryParseStringBytes", "MediaTypeFormat.TryParseStringRange",
	"MediaTypeFormat.Types", "MediaTypeFormat.Valid", "MediaTypeFormat.ValidBytes", "MediaTypeFormat.ValidRange",
	"MediaTypeFormat.Writable", "MediaTypeFormat.WritableParts", "MediaTypeFormat.WritableString",
	"MediaTypeOptions", "MediaTypeOptions.AllowParameters", "MediaTypeOptions.MaxLength", "MediaTypeOptions.MinLength",
	"MediaTypeOptions.ReadRefusal", "MediaTypeOptions.Suffixes", "MediaTypeOptions.Types", "MediaTypeOptions.WriteRefusal",
	"MediaTypeReadRefusal", "MediaTypeValue", "MediaTypeWriteRefusal",
	"MediaTypeReason",
	"MediaTypeReasonDuplicateParameter", "MediaTypeReasonMediaRange", "MediaTypeReasonNoSlash",
	"MediaTypeReasonNoValue", "MediaTypeReasonParameterName", "MediaTypeReasonQuotedCharacter",
	"MediaTypeReasonQuotedPair", "MediaTypeReasonSeparator", "MediaTypeReasonSubtypeCharacter",
	"MediaTypeReasonSubtypeLength", "MediaTypeReasonTrailingWhitespace", "MediaTypeReasonTypeCharacter",
	"MediaTypeReasonTypeLength", "MediaTypeReasonUnclosedQuote", "MediaTypeSyntaxError",
	"MediaTypeSyntaxError.Error", "MediaTypeSyntaxError.Index", "MediaTypeSyntaxError.Reason", "NewMediaTypeFormat",
	"ParseMediaTypeValue", "ParseMediaTypeValueBytes", "ParseMediaTypeValueRange", "StandardMediaType",
	"TryParseMediaTypeValue", "TryParseMediaTypeValueBytes", "TryParseMediaTypeValueRange", "ValidMediaTypeName",
}

type (
	mt  = httpfield.MediaType
	mtf = httpfield.MediaTypeFormat
)

// What the signatures are, which compile or do not.
var (
	_ *mtf                                                                     = httpfield.StandardMediaType
	_ func(string) bool                                                        = httpfield.ValidMediaTypeName
	_ func(httpfield.MediaTypeOptions) (*mtf, error)                           = httpfield.NewMediaTypeFormat
	_ func(*mtf, string) (mt, error)                                           = (*mtf).Parse
	_ func(*mtf, string, int, int) (mt, error)                                 = (*mtf).ParseRange
	_ func(*mtf, []byte, int, int) (mt, error)                                 = (*mtf).ParseBytes
	_ func(*mtf, string) (mt, bool)                                            = (*mtf).TryParse
	_ func(*mtf, string, int, int) (mt, bool)                                  = (*mtf).TryParseRange
	_ func(*mtf, []byte, int, int) (mt, bool)                                  = (*mtf).TryParseBytes
	_ func(*mtf, string) (string, error)                                       = (*mtf).ParseString
	_ func(*mtf, string, int, int) (string, error)                             = (*mtf).ParseStringRange
	_ func(*mtf, []byte, int, int) (string, error)                             = (*mtf).ParseStringBytes
	_ func(*mtf, string) (string, bool)                                        = (*mtf).TryParseString
	_ func(*mtf, string, int, int) (string, bool)                              = (*mtf).TryParseStringRange
	_ func(*mtf, []byte, int, int) (string, bool)                              = (*mtf).TryParseStringBytes
	_ func(*mtf, string) bool                                                  = (*mtf).Valid
	_ func(*mtf, string, int, int) bool                                        = (*mtf).ValidRange
	_ func(*mtf, []byte, int, int) bool                                        = (*mtf).ValidBytes
	_ func(*mtf, []byte, mt) ([]byte, error)                                   = (*mtf).Append
	_ func(*mtf, []byte, string) ([]byte, error)                               = (*mtf).AppendString
	_ func(*mtf, []byte, string, int, int, int, int) ([]byte, error)           = (*mtf).AppendParts
	_ func(*mtf, mt) bool                                                      = (*mtf).Writable
	_ func(*mtf, string) bool                                                  = (*mtf).WritableString
	_ func(*mtf, string, int, int, int, int) bool                              = (*mtf).WritableParts
	_ func(*mtf) int64                                                         = (*mtf).MinLength
	_ func(*mtf) int64                                                         = (*mtf).MaxLength
	_ func(*mtf) bool                                                          = (*mtf).AllowParameters
	_ func(*mtf) ([]string, bool)                                              = (*mtf).Types
	_ func(*mtf) ([]string, bool)                                              = (*mtf).Suffixes
	_ func(*mtf, string, httpfield.MediaTypeValue[int]) (int, error)           = httpfield.ParseMediaTypeValue[int]
	_ func(*mtf, string, int, int, httpfield.MediaTypeValue[int]) (int, error) = httpfield.ParseMediaTypeValueRange[int]
	_ func(*mtf, []byte, int, int, httpfield.MediaTypeValue[int]) (int, error) = httpfield.ParseMediaTypeValueBytes[int]
	_ func(*mtf, string, httpfield.MediaTypeValue[int]) (int, bool)            = httpfield.TryParseMediaTypeValue[int]
	_ func(*mtf, string, int, int, httpfield.MediaTypeValue[int]) (int, bool)  = httpfield.TryParseMediaTypeValueRange[int]
	_ func(*mtf, []byte, int, int, httpfield.MediaTypeValue[int]) (int, bool)  = httpfield.TryParseMediaTypeValueBytes[int]
	_ httpfield.MediaTypeValue[int]                                            = func(string, int, int, int, int) int { return 0 }
	_ func(mt) string                                                          = mt.Type
	_ func(mt) string                                                          = mt.Subtype
	_ func(mt) (string, bool)                                                  = mt.Suffix
	_ func(mt, string) (string, bool)                                          = mt.Parameter
	_ func(mt, mt) bool                                                        = mt.Equal
	_ func(mt) string                                                          = mt.String
	_ func(mt) ([]byte, error)                                                 = mt.MarshalText
	_ func(*mt, []byte) error                                                  = (*mt).UnmarshalText
	_ encoding.TextMarshaler                                                   = mt{}
	_ encoding.TextUnmarshaler                                                 = (*mt)(nil)
)

// The refusals' methods are these, by name and signature, and a type of a caller's that holds
// them is a refusal.
type (
	readRefusal  struct{}
	writeRefusal struct{}
)

func (readRefusal) Syntax(string, int, int, *mtf, httpfield.MediaTypeReason, int) error { return nil }
func (readRefusal) Length(string, int, int, *mtf, httpfield.MediaTypeConstraint, int64, int64) error {
	return nil
}
func (readRefusal) Constraint(string, int, int, *mtf, httpfield.MediaTypeConstraint, int, int) error {
	return nil
}
func (writeRefusal) Syntax(string, *mtf, httpfield.MediaTypeReason, int) error { return nil }
func (writeRefusal) Length(*mtf, httpfield.MediaTypeConstraint, int64, int64) error {
	return nil
}
func (writeRefusal) Constraint(string, *mtf, httpfield.MediaTypeConstraint, int, int) error {
	return nil
}

var (
	_ httpfield.MediaTypeReadRefusal  = readRefusal{}
	_ httpfield.MediaTypeWriteRefusal = writeRefusal{}
)

// Each refusal has exactly these methods, so that a caller's own type of them is one.
func TestTheRefusalsMethods(t *testing.T) {
	for _, tc := range []struct {
		typ     reflect.Type
		methods []string
	}{
		{reflect.TypeFor[httpfield.MediaTypeReadRefusal](), []string{"Constraint", "Length", "Syntax"}},
		{reflect.TypeFor[httpfield.MediaTypeWriteRefusal](), []string{"Constraint", "Length", "Syntax"}},
	} {
		var got []string
		for i := range tc.typ.NumMethod() {
			got = append(got, tc.typ.Method(i).Name)
		}
		if !slices.Equal(got, tc.methods) {
			t.Errorf("%v has the methods %v, want %v", tc.typ, got, tc.methods)
		}
	}
}

// No two reads of one shape answer one type, and no two writes, so that a caller who binds by the
// signature finds one: the checks and the quiet reads, which answer a bool, apart.
func TestNoTwoReadsShareAShape(t *testing.T) {
	typ := reflect.TypeFor[*httpfield.MediaTypeFormat]()
	seen := map[reflect.Type]string{}
	for i := range typ.NumMethod() {
		m := typ.Method(i)
		shape := m.Type
		if shape.NumOut() == 1 || shape.NumOut() == 2 && shape.Out(1) == reflect.TypeFor[bool]() {
			continue
		}
		if other, ok := seen[shape]; ok {
			t.Errorf("%s and %s share the shape %v", other, m.Name, shape)
		}
		seen[shape] = m.Name
	}
}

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
		!strings.Contains(string(mod), "\nrequire ltr8.io/unicode-units v1.0.1\n") {
		t.Errorf("go.mod holds more or less than the one dependency, ltr8.io/unicode-units v1.0.1:\n%s", mod)
	}
	if !strings.Contains(string(mod), "\ngo 1.26.0\n") {
		t.Errorf("go.mod does not name the oldest Go that the library needs, 1.26.0:\n%s", mod)
	}
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(strings.TrimSpace(string(sum))) {
		if !strings.HasPrefix(line, "ltr8.io/unicode-units v1.0.1") {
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
		{reflect.TypeFor[httpfield.MediaTypeFormat](), reflect.Struct, "MediaTypeFormat"},
		{reflect.TypeFor[httpfield.MediaTypeReadRefusal](), reflect.Interface, "MediaTypeReadRefusal"},
		{reflect.TypeFor[httpfield.MediaTypeWriteRefusal](), reflect.Interface, "MediaTypeWriteRefusal"},
		{reflect.TypeFor[httpfield.MediaTypeValue[int]](), reflect.Func, "MediaTypeValue[int]"},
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
		httpfield.MediaTypeFormat{}, httpfield.MediaTypeOptions{}} {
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
			{"Constraint", reflect.TypeFor[httpfield.MediaTypeConstraint]()}, {"Bound", reflect.TypeFor[int64]()}}},
		{reflect.TypeFor[httpfield.MediaTypeOptions](), []field{
			{"MinLength", reflect.TypeFor[*int64]()}, {"MaxLength", reflect.TypeFor[*int64]()},
			{"AllowParameters", reflect.TypeFor[*bool]()}, {"Types", reflect.TypeFor[[]string]()},
			{"Suffixes", reflect.TypeFor[[]string]()},
			{"ReadRefusal", reflect.TypeFor[httpfield.MediaTypeReadRefusal]()},
			{"WriteRefusal", reflect.TypeFor[httpfield.MediaTypeWriteRefusal]()}}},
	} {
		// A field that is not exported is no part of the surface, and there is none.
		exported := 0
		for field := range tc.typ.Fields() {
			switch {
			case field.IsExported():
				exported++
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
	// A MediaType and a MediaTypeFormat show no field: each is made by a read or by a function, and
	// a field that a caller could set would let it make a value that no read gives.
	for _, typ := range []reflect.Type{reflect.TypeFor[httpfield.MediaType](), reflect.TypeFor[httpfield.MediaTypeFormat]()} {
		for field := range typ.Fields() {
			if field.IsExported() || field.Anonymous {
				t.Errorf("%v field %s is exported or embedded", typ, field.Name)
			}
		}
	}
	// A MediaTypeFormat is not comparable either: two formats of different options may admit the
	// same texts, and == would tell them apart.
	if reflect.TypeFor[httpfield.MediaTypeFormat]().Comparable() {
		t.Error("a MediaTypeFormat is comparable")
	}
	// A MediaType holds a slice, which is why == does not compile: a guard of [0]func() does not
	// stand in its place, and a field of a type that == takes would make it compile.
	if reflect.TypeFor[httpfield.MediaType]().Comparable() {
		t.Error("a MediaType is comparable")
	}
	// Each method is on the receiver that the surface says: the value for a MediaType, and the
	// pointer for a MediaTypeFormat and an error.
	for _, tc := range []struct {
		typ     reflect.Type
		methods []string
	}{
		{reflect.TypeFor[httpfield.MediaType](), []string{"Equal", "MarshalText", "Parameter", "Parameters", "String", "Subtype", "Suffix", "Type"}},
		{reflect.TypeFor[*httpfield.MediaType](), []string{"Equal", "MarshalText", "Parameter", "Parameters", "String", "Subtype", "Suffix", "Type", "UnmarshalText"}},
		{reflect.TypeFor[httpfield.MediaTypeFormat](), nil},
		{reflect.TypeFor[*httpfield.MediaTypeFormat](), []string{"AllowParameters", "Append", "AppendParts", "AppendString",
			"MaxLength", "MinLength", "Parse", "ParseBytes", "ParseRange", "ParseString", "ParseStringBytes",
			"ParseStringRange", "Suffixes", "TryParse", "TryParseBytes", "TryParseRange", "TryParseString",
			"TryParseStringBytes", "TryParseStringRange", "Types", "Valid", "ValidBytes", "ValidRange", "Writable",
			"WritableParts", "WritableString"}},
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
	parser, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(3)), Types: []string{"x"}})
	for name, tc := range map[string]struct {
		err  func() error
		want reflect.Type
	}{
		"StandardMediaType, a fault":  {func() error { _, err := httpfield.StandardMediaType.Parse("a"); return err }, reflect.TypeFor[*httpfield.MediaTypeSyntaxError]()},
		"StandardMediaType, a length": {func() error { _, err := httpfield.StandardMediaType.Parse(strings.Repeat("a", 1025)); return err }, reflect.TypeFor[*httpfield.MediaTypeConstraintError]()},
		"Format.Parse, a length":      {func() error { _, err := parser.Parse("a/bc"); return err }, reflect.TypeFor[*httpfield.MediaTypeConstraintError]()},
		"Format.Parse, a type":        {func() error { _, err := parser.Parse("a/b"); return err }, reflect.TypeFor[*httpfield.MediaTypeConstraintError]()},
		"Format.Parse, a fault":       {func() error { _, err := parser.Parse("ab"); return err }, reflect.TypeFor[*httpfield.MediaTypeSyntaxError]()},
		"a media type that reads":     {func() error { _, err := parser.Parse("x/b"); return err }, nil},
	} {
		if err := tc.err(); reflect.TypeOf(err) != tc.want {
			t.Errorf("%s answers a %T, want %v", name, err, tc.want)
		}
	}
	// A format is made by a function, and its error is no error of a text.
	if _, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(-1))}); err == nil ||
		reflect.TypeOf(err) == reflect.TypeFor[*httpfield.MediaTypeSyntaxError]() ||
		reflect.TypeOf(err) == reflect.TypeFor[*httpfield.MediaTypeConstraintError]() {
		t.Errorf("NewMediaTypeFormat answers a %T for options of no format", err)
	}
}
