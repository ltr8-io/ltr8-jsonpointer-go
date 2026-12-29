package jsonpointer_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/url"
	"testing"

	jsonpointer "ltr8.io/jsonpointer"
)

// What the README says of the standard library's reads of a fragment is run here, each claim by a
// test: the library refuses what they take, or takes what they write differently.
func TestWhatNetURLDoesWithAFragment(t *testing.T) {
	fragment := func(t *testing.T, text string) *url.URL {
		t.Helper()
		u, err := url.Parse("https://example.com/p#" + text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		return u
	}
	// url.Parse takes a space, | and [ in a fragment, which a fragment does not admit.
	for _, text := range []string{"/a b", "/a|b", "/a[b", "/^"} {
		if u := fragment(t, text); u.Fragment != text || u.RawFragment != text {
			t.Errorf("url.Parse of %q: %q, %q", text, u.Fragment, u.RawFragment)
		}
		if _, err := jsonpointer.StandardFragment.Parse(text); err == nil {
			t.Errorf("StandardFragment.Parse took %q", text)
		}
	}
	// It decodes %80 to a byte that is no UTF-8: Fragment holds the byte, and RawFragment is empty,
	// since the default encoding of the byte is the text.
	if u := fragment(t, "/%80"); u.Fragment != "/\x80" || u.RawFragment != "" || u.EscapedFragment() != "/%80" {
		t.Errorf("url.Parse of /%%80: %q, %q, %q", u.Fragment, u.RawFragment, u.EscapedFragment())
	}
	if got, err := url.PathUnescape("/a b\x00%80"); err != nil || got != "/a b\x00\x80" {
		t.Errorf("url.PathUnescape: %q, %v", got, err)
	}
	// The text after the # of a URL that was parsed is RawFragment, or EscapedFragment() where
	// that is empty. EscapedFragment() of a parsed URL turns a fragment that is refused into one
	// that is read: /^ is /%5E.
	u := fragment(t, "/^")
	if got := u.EscapedFragment(); got != "/%5E" {
		t.Errorf("EscapedFragment of /^: %q", got)
	}
	if got, err := jsonpointer.StandardFragment.Parse(u.EscapedFragment()); err != nil || got != "/^" {
		t.Errorf("the fragment EscapedFragment makes: %q, %v", got, err)
	}
	if _, err := jsonpointer.StandardFragment.Parse(u.RawFragment); err == nil {
		t.Error("RawFragment of /^ is read")
	}
	for _, text := range []string{"/%5E", "/%80", "/%7E0", "/a%2Fb"} {
		u := fragment(t, text)
		got := u.RawFragment
		if got == "" {
			got = u.EscapedFragment()
		}
		if got != text {
			t.Errorf("the text after the # of %q is %q", text, got)
		}
	}
	// ' is %27 in EscapedFragment of a URL built from a Fragment, and itself in one that is parsed,
	// and in the fragment this library writes.
	built := &url.URL{Fragment: "/a'b"}
	if got := built.EscapedFragment(); got != "/a%27b" {
		t.Errorf("EscapedFragment of a built URL: %q", got)
	}
	if got := fragment(t, "/a'b").EscapedFragment(); got != "/a'b" {
		t.Errorf("EscapedFragment of a parsed URL: %q", got)
	}
	if got, err := jsonpointer.Fragment("/a'b"); err != nil || got != "/a'b" {
		t.Errorf("Fragment: %q, %v", got, err)
	}
}

// What the standard library reads into a jsontext.Pointer is not judged as a pointer is.
func TestWhatTheHostPutsIntoAPointer(t *testing.T) {
	// encoding/json writes U+FFFD where a lone surrogate or a byte that is no UTF-8 is, so the
	// pointer read is a valid one, of another member.
	for name, document := range map[string]string{"a lone surrogate": `"/a\ud800"`, "the byte FF": "\"/a\xff\""} {
		var pointer jsontext.Pointer
		if err := json.Unmarshal([]byte(document), &pointer); err != nil || pointer != "/a\ufffd" {
			t.Errorf("encoding/json, %s: %q, %v", name, pointer, err)
		}
		if !jsonpointer.Standard.Valid(string(pointer)) {
			t.Errorf("%s: Valid refuses what was read", name)
		}
	}
	// encoding/json/v2 refuses both, and reads "/a~2" and "abc" as they are: it judges UTF-8 and
	// not the pointer.
	for name, document := range map[string]string{"a lone surrogate": `"/a\ud800"`, "the byte FF": "\"/a\xff\""} {
		var pointer jsontext.Pointer
		if err := jsonv2.Unmarshal([]byte(document), &pointer); err == nil {
			t.Errorf("encoding/json/v2, %s: %q", name, pointer)
		}
	}
	for _, text := range []string{"/a~2", "abc"} {
		var pointer jsontext.Pointer
		if err := jsonv2.Unmarshal([]byte(`"`+text+`"`), &pointer); err != nil || pointer != jsontext.Pointer(text) {
			t.Errorf("encoding/json/v2 of %q: %q, %v", text, pointer, err)
		}
		if jsonpointer.Standard.Valid(string(pointer)) {
			t.Errorf("%q is valid", text)
		}
	}
	// Rows.Scan of database/sql puts any string, and any bytes, into a *jsontext.Pointer.
	for _, value := range []any{"abc", "/a~2", []byte("/a\xff")} {
		var pointer jsontext.Pointer
		if err := scanOne(t, value, &pointer); err != nil || string(pointer) != string(asBytes(value)) {
			t.Errorf("Rows.Scan of %q: %q, %v", value, pointer, err)
		}
		if jsonpointer.Standard.Valid(string(pointer)) {
			t.Errorf("%q is valid", pointer)
		}
	}
}

func asBytes(value any) []byte {
	if s, ok := value.(string); ok {
		return []byte(s)
	}
	return value.([]byte)
}

// scanOne scans one value of a driver of one row into dest.
func scanOne(t *testing.T, value any, dest any) error {
	t.Helper()
	db := sql.OpenDB(oneRow{value})
	defer db.Close()
	rows, err := db.Query("select")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("no row")
	}
	return rows.Scan(dest)
}

// oneRow is a database/sql driver whose every query answers one row of one value.
type oneRow struct{ value driver.Value }

func (o oneRow) Connect(context.Context) (driver.Conn, error) { return conn(o), nil }
func (o oneRow) Driver() driver.Driver                        { return nil }

type conn oneRow

func (conn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not used") }
func (conn) Close() error                        { return nil }
func (conn) Begin() (driver.Tx, error)           { return nil, errors.New("not used") }
func (c conn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &rows{value: c.value}, nil
}

type rows struct {
	value driver.Value
	done  bool
}

func (*rows) Columns() []string { return []string{"pointer"} }
func (*rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.value
	return nil
}
