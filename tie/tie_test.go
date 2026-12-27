// Package tie_test is a caller that binds a field's type to one read and one write of a format by
// their signatures alone, as a schema-backed serializer does, with no table of names. It uses the
// public surface and nothing else.
package tie_test

import (
	"encoding/json/jsontext"
	"reflect"
	"slices"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

// facets are what a schema says of a field of a pointer, shaped as a serializer's are.
type facets struct {
	fragment  bool
	minLength *int64
	maxLength *int64
}

func formatOf(t *testing.T, f facets) *jsonpointer.Format {
	t.Helper()
	o := jsonpointer.Options{MinLength: f.minLength, MaxLength: f.maxLength}
	if f.fragment {
		o.Form = jsonpointer.FormFragment
	}
	format, err := jsonpointer.NewFormat(o)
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
func bind(t *testing.T, format *jsonpointer.Format, typ reflect.Type) binding {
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

// A field of a pointer and a field of its text bind by shape, read and write, under facets.
func TestAFieldBindsByShape(t *testing.T) {
	for _, f := range []facets{{}, {fragment: true}, {maxLength: new(int64(16))}} {
		format := formatOf(t, f)
		text := "/a~1b/%C3%A9"
		if !f.fragment {
			text = "/a~1b/\u00e9"
		}
		pointers := bind(t, format, reflect.TypeFor[jsontext.Pointer]())
		got, err := call(pointers.read, text)
		if err != nil || got != jsontext.Pointer("/a~1b/\u00e9") {
			t.Fatalf("%+v: read %q, %v", f, got, err)
		}
		ranged, err := call(pointers.readRange, "xx"+text, 2, 2+len(text))
		if err != nil || ranged != got {
			t.Fatalf("%+v: read of a range %q, %v", f, ranged, err)
		}
		written, err := call(pointers.write, []byte(nil), got)
		if err != nil || string(written.([]byte)) != text {
			t.Fatalf("%+v: written %q, %v", f, written, err)
		}
		texts := bind(t, format, reflect.TypeFor[string]())
		same, err := call(texts.read, text)
		if err != nil || same != text {
			t.Fatalf("%+v: the text read %q, %v", f, same, err)
		}
		if _, err := call(texts.read, "a"); err == nil {
			t.Fatalf("%+v: the text read takes what the format refuses", f)
		}
		if out, err := call(texts.write, []byte(nil), text); err != nil || string(out.([]byte)) != text {
			t.Fatalf("%+v: the text written %q, %v", f, out, err)
		}
	}
}

// path is a caller's own type, of the tokens decoded.
type path []string

// A caller's own type binds through the value function, closed over when the binding is made, and
// the write by parts.
func TestACallersTypeBindsThroughTheValueFunction(t *testing.T) {
	format := formatOf(t, facets{fragment: true})
	read := func(text string) (path, error) {
		return jsonpointer.ParseValue(format, text, path(nil),
			func(p path, token string) path { return append(p, token) })
	}
	write := func(dst []byte, p path) ([]byte, error) { return format.AppendTokens(dst, p) }
	got, err := read("/a~1b/%7E0")
	if err != nil || !slices.Equal(got, path{"a/b", "~"}) {
		t.Fatalf("%q, %v", got, err)
	}
	out, err := write(nil, got)
	if err != nil || string(out) != "/a~1b/~0" {
		t.Fatalf("%q, %v", out, err)
	}
}
