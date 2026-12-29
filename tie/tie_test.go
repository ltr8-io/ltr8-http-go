// Package tie_test is a caller that binds a field's type to one read and one write of a format by
// their signatures alone, as a schema-backed serializer does, with no table of names. It uses the
// public surface and nothing else.
package tie_test

import (
	"reflect"
	"testing"

	httpfield "ltr8.io/http"
)

// facets are what a schema says of a field of a media type, shaped as a serializer's are.
type facets struct {
	maxLength       *int64
	allowParameters *bool
	types           []string
}

func formatOf(t *testing.T, f facets) *httpfield.MediaTypeFormat {
	t.Helper()
	format, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: f.maxLength,
		AllowParameters: f.allowParameters, Types: f.types})
	if err != nil {
		t.Fatal(err)
	}
	return format
}

var (
	errorType = reflect.TypeFor[error]()
	bytesType = reflect.TypeFor[[]byte]()
)

// binding is the read of a whole text, the read of a range and the write of one type.
type binding struct {
	read, readRange, write reflect.Value
}

// bind finds, among the format's methods, the one of each shape for the type: (string) (T, error),
// (string, int, int) (T, error) and ([]byte, T) ([]byte, error). Two of one shape are a fault.
func bind(t *testing.T, format any, typ reflect.Type) binding {
	t.Helper()
	value := reflect.ValueOf(format)
	shapes := map[string]reflect.Type{
		"read": reflect.FuncOf([]reflect.Type{reflect.TypeFor[string]()},
			[]reflect.Type{typ, errorType}, false),
		"range": reflect.FuncOf([]reflect.Type{reflect.TypeFor[string](), reflect.TypeFor[int](),
			reflect.TypeFor[int]()}, []reflect.Type{typ, errorType}, false),
		"write": reflect.FuncOf([]reflect.Type{bytesType, typ}, []reflect.Type{bytesType, errorType}, false),
	}
	found := map[string][]reflect.Value{}
	for i := range value.NumMethod() {
		method := value.Method(i)
		for shape, want := range shapes {
			if method.Type() == want {
				found[shape] = append(found[shape], method)
			}
		}
	}
	for shape := range shapes {
		if len(found[shape]) != 1 {
			t.Fatalf("%v has %d methods of the shape %s", typ, len(found[shape]), shape)
		}
	}
	return binding{found["read"][0], found["range"][0], found["write"][0]}
}

func call(f reflect.Value, args ...any) (any, error) {
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.ValueOf(a)
	}
	out := f.Call(in)
	err, _ := out[1].Interface().(error)
	return out[0].Interface(), err
}

// A field of a media type and a field of its text bind by shape, read and write, under facets.
func TestAFieldBindsByShape(t *testing.T) {
	for _, f := range []facets{{}, {allowParameters: new(false)}, {maxLength: new(int64(16)), types: []string{"text"}}} {
		format := formatOf(t, f)
		text, canonical := "Text/HTML", "text/html"
		if f.allowParameters == nil && f.maxLength == nil {
			text, canonical = "Text/HTML ; Charset=UTF-8", "text/html;charset=utf-8"
		}
		mediaTypes := bind(t, format, reflect.TypeFor[httpfield.MediaType]())
		got, err := call(mediaTypes.read, text)
		if err != nil || got.(httpfield.MediaType).String() != canonical {
			t.Fatalf("%+v: read %q, %v", f, got, err)
		}
		ranged, err := call(mediaTypes.readRange, "xx"+text+"yy", 2, 2+len(text))
		if err != nil || !ranged.(httpfield.MediaType).Equal(got.(httpfield.MediaType)) {
			t.Fatalf("%+v: read of a range %q, %v", f, ranged, err)
		}
		written, err := call(mediaTypes.write, []byte(nil), got)
		if err != nil || string(written.([]byte)) != canonical {
			t.Fatalf("%+v: written %q, %v", f, written, err)
		}
		texts := bind(t, format, reflect.TypeFor[string]())
		same, err := call(texts.read, text)
		if err != nil || same != text {
			t.Fatalf("%+v: the text read %q, %v", f, same, err)
		}
		if _, err := call(texts.read, "text"); err == nil {
			t.Fatalf("%+v: the text read takes what the format refuses", f)
		}
		if out, err := call(texts.write, []byte(nil), text); err != nil || string(out.([]byte)) != text {
			t.Fatalf("%+v: the text written %q, %v", f, out, err)
		}
		if _, err := call(texts.write, []byte(nil), "image/png;a"); err == nil {
			t.Fatalf("%+v: the text written takes what the format refuses", f)
		}
	}
}

// essence is a caller's own type, of the type and the subtype as they were written.
type essence struct{ typ, subtype string }

// A caller's own type binds through the value function, closed over when the binding is made, and
// the write by parts.
func TestACallersTypeBindsThroughTheValueFunction(t *testing.T) {
	format := formatOf(t, facets{allowParameters: new(false)})
	read := func(text string) (essence, error) {
		return httpfield.ParseMediaTypeValue(format, text, func(s string, from, to, slash, end int) essence {
			return essence{s[from:slash], s[slash+1 : end]}
		})
	}
	write := func(dst []byte, e essence) ([]byte, error) {
		text := e.typ + "/" + e.subtype
		return format.AppendParts(dst, text, 0, len(text), len(e.typ), len(text))
	}
	got, err := read("Text/HTML")
	if err != nil || got != (essence{"Text", "HTML"}) {
		t.Fatalf("%q, %v", got, err)
	}
	out, err := write(nil, got)
	if err != nil || string(out) != "Text/HTML" {
		t.Fatalf("%q, %v", out, err)
	}
	if _, err := read("text/html;a=b"); err == nil {
		t.Fatal("a media type with a parameter is read, and the format allows none")
	}
}

// A field of an Accept binds as a field of a media type does: the Accept, each of its ranges, and
// its text, each to one read, one read of a range and one write.
func TestAnAcceptFieldBindsByShape(t *testing.T) {
	format, err := httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(64))})
	if err != nil {
		t.Fatal(err)
	}
	const text, canonical = "Text/HTML;Q=0.50 , */*", "text/html;q=0.5, */*"
	accepts := bind(t, format, reflect.TypeFor[httpfield.Accept]())
	got, err := call(accepts.read, text)
	if err != nil || got.(httpfield.Accept).String() != canonical {
		t.Fatalf("read %q, %v", got, err)
	}
	ranged, err := call(accepts.readRange, "z"+text+"z", 1, 1+len(text))
	if err != nil || !ranged.(httpfield.Accept).Equal(got.(httpfield.Accept)) {
		t.Fatalf("read of a range %q, %v", ranged, err)
	}
	if written, err := call(accepts.write, []byte(nil), got); err != nil || string(written.([]byte)) != canonical {
		t.Fatalf("written %q, %v", written, err)
	}
	ranges := bind(t, format, reflect.TypeFor[httpfield.MediaRange]())
	one, err := call(ranges.read, "Text/*;q=0")
	if err != nil || one.(httpfield.MediaRange).String() != "text/*;q=0" {
		t.Fatalf("a range read %q, %v", one, err)
	}
	if written, err := call(ranges.write, []byte("x"), one); err != nil || string(written.([]byte)) != "xtext/*;q=0" {
		t.Fatalf("a range written %q, %v", written, err)
	}
	texts := bind(t, format, reflect.TypeFor[string]())
	if same, err := call(texts.read, text); err != nil || same != text {
		t.Fatalf("the text read %q, %v", same, err)
	}
	if _, err := call(texts.write, []byte(nil), "text/html;q=2"); err == nil {
		t.Fatal("the text written takes what the format refuses")
	}
}
