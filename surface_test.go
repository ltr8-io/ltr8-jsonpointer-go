package jsonpointer_test

import (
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

	"encoding/json/jsontext"

	jsonpointer "ltr8.io/jsonpointer"
)

// The surface is what the hub's docs/surface.md lists for the Go and nothing more: what is public
// after 1.0.0 cannot be taken away. A name added here is added to the hub's docs/surface.md too.
var wantSurface = []string{
	"ArrayIndex", "Child", "Constraint", "ConstraintError", "ConstraintError.Bound",
	"ConstraintError.Constraint", "ConstraintError.Count", "ConstraintError.Error", "ConstraintMaxLength", "ConstraintMinLength",
	"Form", "FormFragment", "FormText", "Format", "Format.Append", "Format.AppendString",
	"Format.AppendTokens", "Format.Form", "Format.MaxLength", "Format.MinLength", "Format.Parse",
	"Format.ParseBytes", "Format.ParseRange", "Format.ParseString", "Format.ParseStringBytes",
	"Format.ParseStringRange", "Format.TryParse", "Format.TryParseBytes", "Format.TryParseRange",
	"Format.TryParseString", "Format.TryParseStringBytes", "Format.TryParseStringRange",
	"Format.Valid", "Format.ValidBytes", "Format.ValidRange", "Format.Writable",
	"Format.WritableString", "Format.WritableTokens", "Fragment", "FromTokens", "IsAfterLast",
	"IsArrayIndex", "NewFormat", "Options", "Options.Form", "Options.MaxLength", "Options.MinLength",
	"Options.ReadRefusal", "Options.WriteRefusal", "ParseValue", "ParseValueBytes", "ParseValueRange",
	"ParserError", "ReadRefusal", "Reason", "ReasonCharacter", "ReasonEncoding", "ReasonEscape",
	"ReasonPercent", "ReasonStart", "Standard", "StandardFragment", "SyntaxError", "SyntaxError.Error", "SyntaxError.Index",
	"SyntaxError.Reason", "TokenError", "TokenError.Error", "TokenError.Reason", "TokenError.Token",
	"TokenReason", "TokenReasonEncoding", "TryParseValue", "TryParseValueBytes", "TryParseValueRange",
	"WriteRefusal",
}

// What the signatures are, which compile or do not.
var (
	_ func(...string) (jsontext.Pointer, error)                                            = jsonpointer.FromTokens
	_ func(jsontext.Pointer, string) (jsontext.Pointer, error)                             = jsonpointer.Child
	_ func(string) bool                                                                    = jsonpointer.IsArrayIndex
	_ func(string) (int64, bool)                                                           = jsonpointer.ArrayIndex
	_ func(string) bool                                                                    = jsonpointer.IsAfterLast
	_ func(jsonpointer.Options) (*jsonpointer.Format, error)                               = jsonpointer.NewFormat
	_ *jsonpointer.Format                                                                  = jsonpointer.Standard
	_ *jsonpointer.Format                                                                  = jsonpointer.StandardFragment
	_ func(*jsonpointer.Format, string) (jsontext.Pointer, error)                          = (*jsonpointer.Format).Parse
	_ func(*jsonpointer.Format, string, int, int) (jsontext.Pointer, error)                = (*jsonpointer.Format).ParseRange
	_ func(*jsonpointer.Format, []byte, int, int) (jsontext.Pointer, error)                = (*jsonpointer.Format).ParseBytes
	_ func(*jsonpointer.Format, string) (jsontext.Pointer, bool)                           = (*jsonpointer.Format).TryParse
	_ func(*jsonpointer.Format, string, int, int) (jsontext.Pointer, bool)                 = (*jsonpointer.Format).TryParseRange
	_ func(*jsonpointer.Format, []byte, int, int) (jsontext.Pointer, bool)                 = (*jsonpointer.Format).TryParseBytes
	_ func(*jsonpointer.Format, string) (string, error)                                    = (*jsonpointer.Format).ParseString
	_ func(*jsonpointer.Format, string, int, int) (string, error)                          = (*jsonpointer.Format).ParseStringRange
	_ func(*jsonpointer.Format, []byte, int, int) (string, error)                          = (*jsonpointer.Format).ParseStringBytes
	_ func(*jsonpointer.Format, string) (string, bool)                                     = (*jsonpointer.Format).TryParseString
	_ func(*jsonpointer.Format, string, int, int) (string, bool)                           = (*jsonpointer.Format).TryParseStringRange
	_ func(*jsonpointer.Format, []byte, int, int) (string, bool)                           = (*jsonpointer.Format).TryParseStringBytes
	_ func(*jsonpointer.Format, string) bool                                               = (*jsonpointer.Format).Valid
	_ func(*jsonpointer.Format, string, int, int) bool                                     = (*jsonpointer.Format).ValidRange
	_ func(*jsonpointer.Format, []byte, int, int) bool                                     = (*jsonpointer.Format).ValidBytes
	_ func(*jsonpointer.Format, []byte, jsontext.Pointer) ([]byte, error)                  = (*jsonpointer.Format).Append
	_ func(*jsonpointer.Format, []byte, []string) ([]byte, error)                          = (*jsonpointer.Format).AppendTokens
	_ func(*jsonpointer.Format, []byte, string) ([]byte, error)                            = (*jsonpointer.Format).AppendString
	_ func(*jsonpointer.Format, jsontext.Pointer) bool                                     = (*jsonpointer.Format).Writable
	_ func(*jsonpointer.Format, []string) bool                                             = (*jsonpointer.Format).WritableTokens
	_ func(*jsonpointer.Format, string) bool                                               = (*jsonpointer.Format).WritableString
	_ func(*jsonpointer.Format) jsonpointer.Form                                           = (*jsonpointer.Format).Form
	_ func(*jsonpointer.Format) int64                                                      = (*jsonpointer.Format).MinLength
	_ func(*jsonpointer.Format) int64                                                      = (*jsonpointer.Format).MaxLength
	_ func(*jsonpointer.Format, string, int, func(int, string) int) (int, error)           = jsonpointer.ParseValue[int]
	_ func(*jsonpointer.Format, string, int, int, int, func(int, string) int) (int, error) = jsonpointer.ParseValueRange[int]
	_ func(*jsonpointer.Format, []byte, int, int, int, func(int, string) int) (int, error) = jsonpointer.ParseValueBytes[int]
	_ func(*jsonpointer.Format, string, int, func(int, string) int) (int, bool)            = jsonpointer.TryParseValue[int]
	_ func(*jsonpointer.Format, string, int, int, int, func(int, string) int) (int, bool)  = jsonpointer.TryParseValueRange[int]
	_ func(*jsonpointer.Format, []byte, int, int, int, func(int, string) int) (int, bool)  = jsonpointer.TryParseValueBytes[int]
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
		if file.Name.Name != "jsonpointer" {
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

// A library's runtime dependencies are of the ltr8 family alone, and this one has one,
// ltr8-unicode-units: no source imports a path with a dot but its own and that one, and go.mod
// requires it at its release and nothing else, with no replace.
func TestOneDependency(t *testing.T) {
	fset := token.NewFileSet()
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	imported := false
	for _, name := range matches {
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") && path != "ltr8.io/jsonpointer" && path != "ltr8.io/unicode-units" {
				t.Errorf("%s imports %s", name, path)
			}
			if path == "ltr8.io/unicode-units" && !strings.HasSuffix(name, "_test.go") {
				imported = true
			}
			if path == "unsafe" && name != "guard_test.go" || path == "reflect" && !strings.HasSuffix(name, "_test.go") {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
	if !imported {
		t.Error("no source of the library imports ltr8.io/unicode-units")
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mod), "replace") || strings.Count(string(mod), "require") != 1 ||
		!strings.Contains(string(mod), "\nrequire ltr8.io/unicode-units v1.0.1\n") {
		t.Errorf("go.mod holds more than ltr8.io/unicode-units v1.0.1, or a replace:\n%s", mod)
	}
	if !strings.Contains(string(mod), "\ngo 1.27.0\n") {
		t.Errorf("go.mod does not name the oldest Go that the library needs, 1.27.0:\n%s", mod)
	}
}

// The surface is held by kind as well as by name: types that are their own and no alias, errors
// that are a pointer's, the fields of each struct exactly, none embedded, and a read that answers
// its own error unwrapped.
func TestTheKindOfEachName(t *testing.T) {
	const path = "ltr8.io/jsonpointer"
	for _, tc := range []struct {
		typ  reflect.Type
		kind reflect.Kind
		name string
	}{
		{reflect.TypeFor[jsonpointer.Reason](), reflect.String, "Reason"},
		{reflect.TypeFor[jsonpointer.Constraint](), reflect.String, "Constraint"},
		{reflect.TypeFor[jsonpointer.TokenReason](), reflect.String, "TokenReason"},
		{reflect.TypeFor[jsonpointer.Form](), reflect.Uint8, "Form"},
		{reflect.TypeFor[jsonpointer.Format](), reflect.Struct, "Format"},
		{reflect.TypeFor[jsonpointer.ReadRefusal](), reflect.Interface, "ReadRefusal"},
		{reflect.TypeFor[jsonpointer.WriteRefusal](), reflect.Interface, "WriteRefusal"},
	} {
		if tc.typ.Kind() != tc.kind || tc.typ.PkgPath() != path || tc.typ.Name() != tc.name {
			t.Errorf("%v is %v, named %q of %q", tc.typ, tc.typ.Kind(), tc.typ.Name(), tc.typ.PkgPath())
		}
	}
	// The pointer is the standard library's, and no type of this package.
	if got := reflect.TypeFor[jsontext.Pointer](); got.PkgPath() != "encoding/json/jsontext" || got.Kind() != reflect.String {
		t.Errorf("jsontext.Pointer is %v of %q", got.Kind(), got.PkgPath())
	}
	// The constants are of their types, and not of the untyped string.
	for _, c := range []struct {
		value any
		typ   reflect.Type
	}{
		{jsonpointer.ReasonCharacter, reflect.TypeFor[jsonpointer.Reason]()},
		{jsonpointer.ReasonPercent, reflect.TypeFor[jsonpointer.Reason]()},
		{jsonpointer.ReasonEncoding, reflect.TypeFor[jsonpointer.Reason]()},
		{jsonpointer.ReasonStart, reflect.TypeFor[jsonpointer.Reason]()},
		{jsonpointer.ReasonEscape, reflect.TypeFor[jsonpointer.Reason]()},
		{jsonpointer.ConstraintMinLength, reflect.TypeFor[jsonpointer.Constraint]()},
		{jsonpointer.ConstraintMaxLength, reflect.TypeFor[jsonpointer.Constraint]()},
		{jsonpointer.TokenReasonEncoding, reflect.TypeFor[jsonpointer.TokenReason]()},
		{jsonpointer.FormText, reflect.TypeFor[jsonpointer.Form]()},
		{jsonpointer.FormFragment, reflect.TypeFor[jsonpointer.Form]()},
	} {
		if reflect.TypeOf(c.value) != c.typ {
			t.Errorf("%v is a %T, want %v", c.value, c.value, c.typ)
		}
	}
	errorType := reflect.TypeFor[error]()
	for _, value := range []any{jsonpointer.SyntaxError{}, jsonpointer.ConstraintError{}, jsonpointer.TokenError{},
		jsonpointer.Format{}, jsonpointer.Options{}, new(jsonpointer.Format)} {
		if reflect.TypeOf(value).Implements(errorType) {
			t.Errorf("a %T as a value is an error: only its pointer is", value)
		}
	}
	for _, value := range []any{&jsonpointer.SyntaxError{}, &jsonpointer.ConstraintError{}, &jsonpointer.TokenError{}} {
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
		{reflect.TypeFor[jsonpointer.SyntaxError](), []field{
			{"Reason", reflect.TypeFor[jsonpointer.Reason]()}, {"Index", reflect.TypeFor[int]()}}},
		{reflect.TypeFor[jsonpointer.ConstraintError](), []field{
			{"Constraint", reflect.TypeFor[jsonpointer.Constraint]()}, {"Count", reflect.TypeFor[int64]()},
			{"Bound", reflect.TypeFor[int64]()}}},
		{reflect.TypeFor[jsonpointer.TokenError](), []field{
			{"Reason", reflect.TypeFor[jsonpointer.TokenReason]()}, {"Token", reflect.TypeFor[int]()}}},
		{reflect.TypeFor[jsonpointer.Options](), []field{
			{"Form", reflect.TypeFor[jsonpointer.Form]()}, {"MinLength", reflect.TypeFor[*int64]()},
			{"MaxLength", reflect.TypeFor[*int64]()}, {"ReadRefusal", reflect.TypeFor[jsonpointer.ReadRefusal]()},
			{"WriteRefusal", reflect.TypeFor[jsonpointer.WriteRefusal]()}}},
	} {
		// The exported fields come first and are the public ones; any after them are private.
		public := 0
		for i := range tc.typ.NumField() {
			if tc.typ.Field(i).IsExported() {
				public++
			} else if i < len(tc.fields) {
				t.Errorf("%v field %d is private, before the public ones", tc.typ, i)
			}
		}
		if public != len(tc.fields) {
			t.Errorf("%v has %d exported fields, want %d", tc.typ, public, len(tc.fields))
			continue
		}
		for i, want := range tc.fields {
			got := tc.typ.Field(i)
			if got.Name != want.name || got.Type != want.typ || got.Anonymous || !got.IsExported() {
				t.Errorf("%v field %d is %s %v, embedded %v", tc.typ, i, got.Name, got.Type, got.Anonymous)
			}
		}
	}
	// A Format shows no field but the guard against ==, and its other fields are unexported.
	formatType := reflect.TypeFor[jsonpointer.Format]()
	if guard := formatType.Field(0); guard.Name != "_" || guard.Type != reflect.TypeFor[[0]func()]() {
		t.Errorf("the first field of a Format is %s %v", guard.Name, guard.Type)
	}
	for i := range formatType.NumField() {
		if formatType.Field(i).IsExported() || formatType.Field(i).Anonymous {
			t.Errorf("a Format's field %s is exported or embedded", formatType.Field(i).Name)
		}
	}
	if formatType.NumMethod() != 0 {
		t.Error("a Format as a value has methods: they are its pointer's")
	}
	// Each method is on the receiver that the surface says: the pointer of a Format, and the
	// pointer of an error. The refusals' methods are the rules' kinds that a read or a write of the
	// library reaches.
	for _, tc := range []struct {
		typ     reflect.Type
		methods []string
	}{
		{reflect.TypeFor[*jsonpointer.Format](), []string{"Append", "AppendString", "AppendTokens", "Form",
			"MaxLength", "MinLength", "Parse", "ParseBytes", "ParseRange", "ParseString", "ParseStringBytes",
			"ParseStringRange", "TryParse", "TryParseBytes", "TryParseRange", "TryParseString",
			"TryParseStringBytes", "TryParseStringRange", "Valid", "ValidBytes", "ValidRange", "Writable",
			"WritableString", "WritableTokens"}},
		{reflect.TypeFor[jsonpointer.ReadRefusal](), []string{"Length", "Syntax"}},
		{reflect.TypeFor[jsonpointer.WriteRefusal](), []string{"Length", "Syntax", "Unwritable"}},
		{reflect.TypeFor[*jsonpointer.SyntaxError](), []string{"Error"}},
		{reflect.TypeFor[*jsonpointer.ConstraintError](), []string{"Error"}},
		{reflect.TypeFor[*jsonpointer.TokenError](), []string{"Error"}},
	} {
		var got []string
		for i := range tc.typ.NumMethod() {
			got = append(got, tc.typ.Method(i).Name)
		}
		if !slices.Equal(got, tc.methods) {
			t.Errorf("%v has the methods %v, want %v", tc.typ, got, tc.methods)
		}
	}
	// A read answers its own error and not one that wraps it, as the type of the value itself.
	parser, _ := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(1))})
	for name, tc := range map[string]struct {
		err  func() error
		want reflect.Type
	}{
		"Parse of a fault":       {func() error { _, err := jsonpointer.Standard.Parse("a"); return err }, reflect.TypeFor[*jsonpointer.SyntaxError]()},
		"Parse of a length":      {func() error { _, err := jsonpointer.Standard.Parse(strings.Repeat("/", 1025)); return err }, reflect.TypeFor[*jsonpointer.ConstraintError]()},
		"StandardFragment.Parse": {func() error { _, err := jsonpointer.StandardFragment.Parse("#"); return err }, reflect.TypeFor[*jsonpointer.SyntaxError]()},
		"Format.Parse a length":  {func() error { _, err := parser.Parse("/ab"); return err }, reflect.TypeFor[*jsonpointer.ConstraintError]()},
		"Format.Parse a fault":   {func() error { _, err := parser.Parse("a"); return err }, reflect.TypeFor[*jsonpointer.SyntaxError]()},
		"FromTokens":             {func() error { _, err := jsonpointer.FromTokens("\xff"); return err }, reflect.TypeFor[*jsonpointer.TokenError]()},
		"Child, the token":       {func() error { _, err := jsonpointer.Child("", "\xff"); return err }, reflect.TypeFor[*jsonpointer.TokenError]()},
		"Child, the pointer":     {func() error { _, err := jsonpointer.Child("a", ""); return err }, reflect.TypeFor[*jsonpointer.SyntaxError]()},
		"Fragment":               {func() error { _, err := jsonpointer.Fragment("a"); return err }, reflect.TypeFor[*jsonpointer.SyntaxError]()},
		"AppendTokens":           {func() error { _, err := jsonpointer.Standard.AppendTokens(nil, []string{"\xff"}); return err }, reflect.TypeFor[*jsonpointer.TokenError]()},
		"AppendString":           {func() error { _, err := jsonpointer.Standard.AppendString(nil, "a"); return err }, reflect.TypeFor[*jsonpointer.SyntaxError]()},
		"Append, a length":       {func() error { _, err := parser.Append(nil, "/ab"); return err }, reflect.TypeFor[*jsonpointer.ConstraintError]()},
		"a pointer that reads":   {func() error { _, err := parser.Parse("/"); return err }, nil},
	} {
		if err := tc.err(); reflect.TypeOf(err) != tc.want {
			t.Errorf("%s answers a %T, want %v", name, err, tc.want)
		}
	}
	// A format is made by a function, and its error is no error of a text.
	if _, err := jsonpointer.NewFormat(jsonpointer.Options{MinLength: new(int64(-1))}); err == nil ||
		reflect.TypeOf(err) == reflect.TypeFor[*jsonpointer.SyntaxError]() ||
		reflect.TypeOf(err) == reflect.TypeFor[*jsonpointer.ConstraintError]() ||
		reflect.TypeOf(err) == reflect.TypeFor[*jsonpointer.TokenError]() {
		t.Errorf("NewFormat answers a %T for options of no format", err)
	}
}
