# ltr8-jsonpointer-go

`jsonpointer` is a Go package that reads and writes a JSON Pointer, as
[RFC 6901](https://www.rfc-editor.org/rfc/rfc6901) defines it: the text `/foo/0/a~1b`, and the
same pointer as a URI fragment identifier, `#/foo/0/a~1b`. It reads each text strictly, tells a
caller why and where a text is refused, makes a pointer from reference tokens, writes it as a
fragment, answers whether a token is an array index, and holds a read to a length. It evaluates a
pointer against no document: section 4 and section 7 of the RFC are an application's.

A pointer is the standard library's `jsontext.Pointer` of `encoding/json/jsontext`, which is a
`string`. The package defines no type for one, and adds as functions what that type lacks.

It is the Go port of the ltr8-jsonpointer project, one library in several languages, whose hub is
[ltr8-io/ltr8-jsonpointer](https://github.com/ltr8-io/ltr8-jsonpointer). The documentation of the
ltr8 libraries is published at https://ltr8.io, and this port's page is
https://ltr8.io/jsonpointer/go.

```
go get ltr8.io/jsonpointer@v1.0.0
```

## Use

The package's name is `jsonpointer`, the last element of its import path:

```
import jsonpointer "ltr8.io/jsonpointer"
```

A **format** reads a text to a pointer and writes a pointer as text, under the options it was made
of. It is immutable and safe for any number of goroutines. `jsonpointer.Standard` is the format of a
pointer's text, `/a~1b/0`, with no option, and `jsonpointer.StandardFragment` the format of the URI
fragment identifier, `/a~1b/0` as it is written after a `#`. `jsonpointer.NewFormat` makes one of
other options.

A read gives a `jsontext.Pointer` and an error. Beside an error the pointer is the empty one, which
is also the pointer of no token. What the standard library's type answers rightly is its own:
`Tokens`, `LastToken`, `Parent` and `Contains`, and `==` for equality.

```go
pointer, err := jsonpointer.Standard.Parse("/a~1b/0")
if err != nil {
	panic(err)
}
fmt.Printf("%q %q\n", slices.Collect(pointer.Tokens()), pointer.Parent())
fragment, err := jsonpointer.StandardFragment.Append(nil, pointer)
fmt.Println(string(fragment), err)
// Output:
// ["a/b" "0"] "/a~1b"
// /a~1b/0 <nil>
```

A pointer has exactly one text, so the type holds the text alone, and two pointers are equal where
their texts are, which makes one the key of a map. The pointer that `Parse` returns is the text
itself: one made from part of a larger text keeps the larger text in memory, and `strings.Clone`
of the text frees it.

### The reads

Each read takes a whole `string`, a range of one, or a range of a `[]byte`:

| Read | Of a text | Of a range of a text | Of a range of octets | Answers |
|---|---|---|---|---|
| The pointer | `Parse(text)` | `ParseRange(text, from, to)` | `ParseBytes(octets, from, to)` | a `jsontext.Pointer` and an `error` |
| Quiet | `TryParse` | `TryParseRange` | `TryParseBytes` | the pointer and `false` where `Parse` refuses |
| The text as given | `ParseString` | `ParseStringRange` | `ParseStringBytes` | the text itself, judged as `Parse` judges it, and an `error` |
| Quiet | `TryParseString` | `TryParseStringRange` | `TryParseStringBytes` | the text and `false` where it refuses |
| The check | `Valid` | `ValidRange` | `ValidBytes` | whether `Parse` reads it |
| A fold of the tokens | `ParseValue(f, text, start, token)` | `ParseValueRange` | `ParseValueBytes` | the caller's value and an `error` |
| Quiet | `TryParseValue` | `TryParseValueRange` | `TryParseValueBytes` | the value and `false` where it refuses |

Every read of one format reads a text exactly where `Parse` does, and refuses it for the same reason
at the same index. **An index counts bytes from the start of the text given**, and not from `from`:
a range is read where it lies, so that an index is one into the caller's whole text.

```go
document := `{"$ref": "/a~2"}`
_, err := jsonpointer.Standard.ParseRange(document, 10, 14)
fmt.Println(err)
_, ok := jsonpointer.Standard.TryParseRange(document, 10, 14)
fmt.Println(ok)
// Output:
// jsonpointer: a ~ that 0 or 1 does not follow, at byte 12
// false
```

A read of octets judges them where they are, and copies them once into the pointer it answers: a
`string` holds any octets, and the read of a pointer's octets is the read of its text. The quiet
reads and the checks make no error and call no refusal. A range out of the text panics, with the
library's message: `from` below 0, `to` below `from`, or `to` past `len(text)`. Of a `[]byte`, the
length is the text, whatever the slice's capacity: no read reaches an octet past it.

The reads by a value function are functions of the package, since a method of Go 1.26 cannot take a
type parameter. The function is handed each reference token in order, decoded, from the start value
given, and is called only once the whole text is judged, never for a text refused: a caller folds a
pointer into a path of its own, or walks a document, and makes no pointer.

```go
depth, err := jsonpointer.ParseValue(jsonpointer.StandardFragment, "/a/b%7E1c/0", 0,
	func(depth int, token string) int { return depth + 1 })
fmt.Println(depth, err)
names, err := jsonpointer.ParseValue(jsonpointer.Standard, "/a~1b/~0", []string(nil),
	func(names []string, token string) []string { return append(names, token) })
fmt.Printf("%q %v\n", names, err)
// Output:
// 3 <nil>
// ["a/b" "~"] <nil>
```

### What it refuses

A read of a text that is no pointer gives a `*SyntaxError`, which `errors.AsType` or `errors.As`
finds. Its `Reason` is one of five, the same in every port of the project, and its `Index` counts
bytes from the start of the text given:

| `Reason` | What is wrong | `Index` |
|---|---|---|
| `ReasonCharacter` | a fragment's character that the grammar of RFC 3986 does not admit: a space, `#`, `[`, `"` and any character beyond ASCII | the first byte of the character |
| `ReasonPercent` | a `%` of a fragment that two hexadecimal digits do not follow, the end of the text included | the `%` |
| `ReasonEncoding` | the text, or the octets that a fragment stands for, are not well-formed UTF-8 | the first octet of the sequence that is not, and in a fragment the `%` where it is encoded |
| `ReasonStart` | a pointer that is not empty and does not begin with `/` | 0 |
| `ReasonEscape` | a `~` that `0` or `1` does not follow, the end of the text included | the `~`, and in a fragment the `%` of a `%7E` |

A minor version may add a reason; a caller that matches every reason keeps a default arm.

A text with several faults is refused for the first of the lowest layer that has one: the
fragment's characters, then the encoding, then the pointer's `START` and then `ESCAPE`. So a text
that is no UTF-8 is refused for that whatever precedes it, a lone `~` before a byte of `0xFF`
included, and a fragment of a space and a bad `%` is refused at the first of them.

```go
_, err := jsonpointer.Standard.Parse("/a~2")
if refusal, ok := errors.AsType[*jsonpointer.SyntaxError](err); ok {
	fmt.Println(refusal.Reason, refusal.Index)
}
_, err = jsonpointer.Standard.Parse("/" + strings.Repeat("a", 1024))
fmt.Println(err)
// Output:
// ESCAPE 2
// jsonpointer: the text is longer than MaxLength, 1024 code points
```

A text that is no UTF-8 is refused, and no text is read as another character in place of a byte
that is none. A message is for reading and may change, and the reason and the index are the
contract. **Only the message of an error is safe to log.** The three errors of the package hold no
text, and their messages quote none of it.

### A fragment

`StandardFragment` reads the fragment of RFC 3986 section 3.5 as a URI parser hands it back,
**without the `#`**: a `#` is refused as any other character the grammar does not admit. Any octet
may be percent-encoded, so `%2F` is a `/` that separates tokens, and `%7E0`, `~%30` and `%7E%30`
are each the escape `~0`; `%7E30` decodes to `~30`, whose `~3` is no escape. The octets that the
text stands for are the pointer's text, which `Standard` reads.

```go
pointer, err := jsonpointer.StandardFragment.Parse("/c%25d/e%5Ef/%7E0")
fmt.Printf("%q %v\n", slices.Collect(pointer.Tokens()), err)
_, err = jsonpointer.StandardFragment.Parse("#/foo")
fmt.Println(err)
// Output:
// ["c%d" "e^f" "~"] <nil>
// jsonpointer: a character that a fragment does not admit, at byte 0
```

A fragment is written in the spelling of fewest encodings: each octet that the grammar admits as
itself, and every other as `%` and two upper-case digits. So `'` is written as it is, `%` as `%25`
and `e` with an acute accent as `%C3%A9`.

The standard library's reads of a fragment are lax, and none is this library's: `url.Parse` takes a
space, `|`, `[` and `^` in a fragment and decodes `%80` to a byte that is no UTF-8, and
`url.PathUnescape` takes any character. A caller who has the URI as a string hands
`StandardFragment.Parse` the text after its `#`. Of a `*url.URL` that `url.Parse` made, that is
`u.RawFragment`, or `u.EscapedFragment()` where `RawFragment` is empty. **`EscapedFragment()` turns
a fragment that is refused into one that is read**: it writes the `/^` that was parsed as `/%5E`,
which `StandardFragment` reads, so `RawFragment` is the text to judge. `EscapedFragment()` of a
`URL` built from a `Fragment` writes `'` as `%27`, where this library writes it as it is and a
parsed `URL` keeps it. A test runs each of these claims (`TestWhatNetURLDoesWithAFragment`).

### The writes

A format writes by appending to the caller's `[]byte`, as Go's own writers do, and answers the
longer slice:

| Write | Of | Its check |
|---|---|---|
| `Append(dst, pointer)` | a `jsontext.Pointer`, as its text or as its fragment | `Writable(pointer)` |
| `AppendTokens(dst, tokens)` | the reference tokens, decoded, of a caller's own value | `WritableTokens(tokens)` |
| `AppendString(dst, text)` | a text, as it is, where `ParseString` reads it | `WritableString(text)` |

```go
text, err := jsonpointer.Standard.AppendTokens(nil, []string{"m~n", "a/b"})
fmt.Println(string(text), err)
fragment, err := jsonpointer.StandardFragment.AppendTokens([]byte("#"), []string{"a b", "\u00e9"})
fmt.Println(string(fragment), err)
_, err = jsonpointer.Standard.AppendTokens(nil, []string{"a", "\xff"})
fmt.Println(err)
// Output:
// /m~0n/a~1b <nil>
// #/a%20b/%C3%A9 <nil>
// jsonpointer: token 1 is not well-formed UTF-8
```

**What a format writes, its read reads back as the same pointer, and what its read would refuse of
the text it would write, the write refuses**, with the same reason and index, or the same constraint
and bound. Nothing is rounded or changed. The same pointer is the same text, and so the same tokens.
A pointer's text is written as it is, the one spelling a pointer has; a fragment in the spelling of
fewest encodings. A refused write answers `dst` as it was, and writes nothing past its length
either. A write is held to the format's lengths, as a read is: `Standard` writes a pointer of at
most 1,024 code points. **The one exception to the rule is a length bound**: a fragment of many
encodings may be read within the bounds and written in fewer characters, as `/%41%41` under a
`MinLength` of 7 is read as `/AA` and the write of `/AA` is refused. `ParseString` and
`AppendString` go both ways under every option.

A `jsontext.Pointer` is a string that a conversion makes of any text, so `Append` judges the pointer
as the format's read would judge the text it writes, and refuses one that is no pointer for that, at
the index of the fault in the text it would write: of a fragment, the `%` where an octet is encoded.
A token that is no UTF-8 has no text in any form, and `AppendTokens` refuses it with a
`*TokenError`, of its own reason, `TokenReasonEncoding`, which names which token and no index,
before it judges the length.

```go
pointer, _ := jsonpointer.FromTokens("c%d", "e^f", "g|h", "\u00e9")
fragment, err := jsonpointer.StandardFragment.Append(nil, pointer)
fmt.Println(string(fragment), err)
_, err = jsonpointer.Standard.Append(nil, jsontext.Pointer("/a~2")) // A conversion judges nothing.
fmt.Println(err)
// Output:
// /c%25d/e%5Ef/g%7Ch/%C3%A9 <nil>
// jsonpointer: a ~ that 0 or 1 does not follow, at byte 2
```

To a `bytes.Buffer`, `buf.Write(f.Append(buf.AvailableBuffer(), pointer))` copies nothing. There is
no write to an `io.Writer`: a write to one may fail half done, and a refused write writes nothing.

### From tokens

`FromTokens` makes a pointer of reference tokens, decoded, so `~0` is the two characters `~` and
`0`. `Child` adds one. `Fragment` writes any pointer as its fragment. None of the three has a length
bound, as the value of any length is theirs to make: a format's write is held to its lengths.

```go
pointer, err := jsonpointer.FromTokens("m~n", "a/b", "")
fmt.Println(pointer, err)
_, err = jsonpointer.FromTokens("a", "\xff")
fmt.Println(err)
// Output:
// /m~0n/a~1b/ <nil>
// jsonpointer: token 1 is not well-formed UTF-8
```

A token is a `string` and may be no UTF-8. It is refused with a `*TokenError`, for
`TokenReasonEncoding` and with no index of a text: it says which token, or -1 where `Child` was
given the one token. The standard library's `AppendToken` writes U+FFFD in its place, which makes
another pointer in silence, so this library does not call it.

### A value that is no pointer

`jsontext.Pointer("abc")` is a value, since a conversion judges nothing, and so is what the
standard library reads into one. **The host's methods refuse nothing**: `Tokens` of `abc` is the one
token `abc`, of `/~2` the one token `~2`, and `AppendToken` of `abc` gives another value that is no
pointer. Judge a value that did not come from this library with `Standard.Valid(string(pointer))`,
or read it. The host's `IsValid` judges one longer than the default admits valid.

**`Valid` does not catch every lax read, since a read can change the text before `Valid` sees it.**
`json.Unmarshal` of `"/a\ud800"`, or of a string with a raw byte `0xFF`, gives `/a` and U+FFFD, a
valid pointer to another member. `Rows.Scan` of `database/sql` puts any string or bytes into a
`*jsontext.Pointer`, `abc` and `/a~2` included. `encoding/json/v2` refuses the lone surrogate and
the byte that is no UTF-8, but it reads `/a~2` and `abc` into a pointer as they are: it judges
UTF-8 and not the pointer. So hand `Parse` the text itself, as the document or the column holds it,
or judge the value that was read with `Valid`, which refuses `abc` and `/a~2`. A test runs each of
these (`TestWhatTheHostPutsIntoAPointer`).

`Child` and `Fragment` judge their pointer by its form first, and refuse one that is none with the
`*SyntaxError` that `Standard.Parse` gives its text, the same reason and index. The pointer is
judged before the token. `FromTokens` is given no pointer, and what it answers with no error is
always one.

### The length of a text

Every read holds the text to a maximum length in code points: 1,024 for a pointer and 8,192 for a
fragment, as the text is written, so `~0` counts two and `%C3%A9` six. A character counts one
whatever its octets, and so does each maximal subpart of ill-formed UTF-8 (section 3.9 of the
Unicode Standard): a text of 1,023 characters of four octets after a `/` is a pointer of 1,024 and
is read, and one of 1,024 is refused. A caller raises the maximum to at most 8 times it, 8,192 and
65,536, with a format made from options. The length is judged first, by ltr8-unicode-units, and
reads no more of the text than the answer needs: a text of more than four times the maximum in
bytes, or of fewer bytes than a minimum, is judged unread, and one of up to the maximum in bytes is
within it unread. `Valid`, the quiet reads and the checks of a write stop there. A read or a write
that makes an error counts the text whole, since the error holds the count. Whatever else is wrong
with a text, it is refused for its length first.

```go
format, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8192))})
if err != nil {
	panic(err)
}
long := "/" + strings.Repeat("a", 4000)
_, err = jsonpointer.Standard.Parse(long) // Past the default of 1,024.
fmt.Println(err)
_, err = format.Parse(long)
fmt.Println(err, format.MaxLength())
_, err = jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8193))})
fmt.Println(err)
// Output:
// jsonpointer: the text is longer than MaxLength, 1024 code points
// <nil> 8192
// jsonpointer: MaxLength is 8193, above 8192
```

A text past the maximum is refused with a `*ConstraintError`, which names the option, `MinLength` or
`MaxLength`, and holds the text's length as `Count` and the figure the text was held to as `Bound`,
each an `int64` in code points, and no index. A write's `Count` is of the text it would have
written: a fragment as it is spelt, so `/😀` written as a fragment counts 13. Either refusal is a
`ParserError`, an interface that `*SyntaxError` and `*ConstraintError` alone implement, so
`errors.As` finds either by it and a type switch over one has a `default`: a later version may add a
kind.

### Options

| Field of `Options` | Where it is not set | What it is |
|---|---|---|
| `Form` | `FormText` | the text read and written: `FormText`, a pointer's own, or `FormFragment` |
| `MinLength` | 0 | the least length of a text in code points, a `*int64` |
| `MaxLength` | 1,024, or 8,192 of a fragment | the greatest, 0 to 8,192, or to 65,536 of a fragment, a `*int64` |
| `ReadRefusal` | the library's errors | what makes the error of a refused read |
| `WriteRefusal` | the library's errors | what makes the error of a refused write |

A length is a pointer, `nil` where it is not set, since a `MaxLength` of 0 is a number that a caller
sets: it admits the empty text alone. `NewFormat` refuses options that admit nothing: a `Form` that
is no form, a length below 0, a `MaxLength` past its upper bound, and a `MinLength` past the
maximum, which is the default where `MaxLength` is not set. **The error is not to be ignored**: the
`*Format` beside it is nil. A format keeps none of the caller's pointers, and its accessors,
`Form()`, `MinLength()` and `MaxLength()`, answer what holds in it, the defaults among it, so a
format made again from them reads and writes as it does. The zero `Format` is none that a caller
made, and panics where it is used.

### A caller's own refusal

A format made with a `ReadRefusal` or a `WriteRefusal` returns the error that it answers, as it
is, where a read or a write refuses, and makes none of the library's. Each method is handed what
was read or written, then the format that refused, then why:

| Method | Reached by | Handed | A caller does with it |
|---|---|---|---|
| `ReadRefusal.Syntax(text, from, to, f, reason, index)` | every read of a text that is no pointer of the form | the very string the read was given, the same string, and the range; the index into it | says what was wrong and where, quoting the caller's own text |
| `ReadRefusal.Length(text, from, to, f, constraint, count, bound)` | every read of a text outside the lengths | the same, the code points of the range, counted for the call alone, and the bound in force | states the length found and the one allowed |
| `WriteRefusal.Syntax(text, f, reason, index)` | `AppendString` of a text the read refuses, and `Append` of a value that is no pointer | the caller's own string, or the text `Append` would have written, made for the call alone | as the read's |
| `WriteRefusal.Length(f, constraint, count, bound)` | every write whose text is outside the lengths | no text: the count of the text it would write, and the bound | states the length and the bound |
| `WriteRefusal.Unwritable(f, reason, token)` | `AppendTokens` of a token that is no UTF-8 | nothing of the value: the reason and the token's position | says which token has no text; the caller holds the value |

A read of octets hands its refusal the array up to the range's end as a new string, made for the
call alone, whose every byte is the array's, so that an index into it is one into the array. A
method is called only where a read or a write refuses: never by a `TryParse`, a check, or a read or
a write that succeeds. Each answers an error and never a value; a nil error panics. The library's
own errors are what a format of a nil refusal returns, and a caller that answers some kinds itself
makes the library's for the rest, `&jsonpointer.SyntaxError{Reason: reason, Index: index}`, since
their fields are exported. A typed nil, a nil pointer of the caller's type held in the interface,
is no nil interface: it is the caller's refusal, and its methods are called.

```go
format, err := jsonpointer.NewFormat(jsonpointer.Options{MaxLength: new(int64(8)),
	ReadRefusal: field("$ref")})
if err != nil {
	panic(err)
}
_, err = format.Parse("/a~2")
fmt.Println(err)
_, err = format.Parse("/abcdefghij")
fmt.Println(err)
// Output:
// $ref: "/a~2" is no pointer: ESCAPE at 2
// $ref: 11 code points, past MaxLength 8
```

### Binding one read and one write

A method value is a function: `f.Parse` is a `func(string) (jsontext.Pointer, error)`,
`f.ParseRange` a `func(string, int, int) (jsontext.Pointer, error)` and `f.Append` a `func([]byte,
jsontext.Pointer) ([]byte, error)`, and of a `string` there are `f.ParseString`,
`f.ParseStringRange` and `f.AppendString`. A format has one read of each of those shapes and one
write for each type, so a caller that binds a field's type finds them by signature. A caller's own
type binds through a value function closed over when the binding is made and `AppendTokens`. The
test `tie/tie_test.go` binds so.

### From 1.0.0

| 1.0.0 | Now |
|---|---|
| `Parse(text)` | `Standard.Parse(text)` |
| `Valid(text)` | `Standard.Valid(text)` |
| `ParseFragment(text)` | `StandardFragment.Parse(text)` |
| `ValidFragment(text)` | `StandardFragment.Valid(text)` |
| `NewParser(ParserOptions{MaxLength: new(n)})` | `NewFormat(Options{MaxLength: new(int64(n))})` |
| `NewFragmentParser(ParserOptions{...})` | `NewFormat(Options{Form: FormFragment, ...})` |
| `Parser`, `parser.Parse`, `parser.Valid` | `*Format`, `f.Parse`, `f.Valid` |
| `ParserOptions` | `Options` |
| `ConstraintError.Bound`, an `int` | an `int64` |
| `TokenError.Reason`, the `Reason` `ReasonEncoding` | the `TokenReason` `TokenReasonEncoding` |
| `Fragment(pointer)` | unchanged; `StandardFragment.Append(nil, pointer)` is the write held to a length |

## Cost

Measured on an Apple M3 Max with Go 1.27.5, by `go test -run '^$' -bench .`. A benchmark checks the
reason and the index of each refusal it times before its clock starts, and times the call alone.
The times are of 1.0.0's reads, whose scan the format's reads run; the allocations are the format's.
The largest texts that the options admit:

| Call | Text | Time | Allocations |
|---|---|---:|---|
| `Standard.Parse` of a pointer | 32 octets | 15 ns | none |
| `Standard.Parse` of a pointer | 8,192 octets, ASCII | 0.22 us | none |
| `Standard.Parse` of a pointer | 8,192 octets, characters of 2 to 4 octets | 4.7 us | none |
| `StandardFragment.Parse` | 65,536 octets, no `%` | 125 us | none |
| `StandardFragment.Parse` | 65,536 octets of `%C3%A9%E2%82%AC` | 165 us | 24,576 B, once |
| `StandardFragment.Parse` | 65,536 octets, every one of them encoded (`%41%42%43` and so on) | 108 us | 24,576 B, once |
| `StandardFragment.Parse` | 65,536 octets of `a%7E0b~1c` repeated, plain octets among the encoded and the escapes: the dearest read found | 232 us | 57,344 B, once |
| a pointer refused at its last character, `ESCAPE` | 8,192 octets | 0.22 us | the 24 B of the error |
| a pointer refused at its last character, `ENCODING` | 8,192 octets | 3.7 us | 48 B in two allocations: the error, and ltr8-unicode-units' refusal for the index |
| the same, of characters cut at the end | 8,192 octets | 22 us | 48 B in two allocations |
| a fragment refused at its last character, `ESCAPE` or `ENCODING` | 65,536 octets | 115 us | the 24 B of the error |
| a fragment refused at its last character, `CHARACTER` or `PERCENT` | 65,536 octets | 31 us | the 24 B of the error |
| a pointer of 8,193 octets refused for its length | 8,193 octets, ASCII | 4.6 us | the 32 B of the error |
| a fragment of 65,537 octets refused for its length | 65,537 octets | 36 us | the 32 B of the error |
| a text of more than four times the maximum in octets, refused for its length, ASCII | 1,000,000 octets | 235 us, 0.24 ns an octet, its count | the 32 B of the error |
| the same, of characters of 2 to 4 octets (`é`, `€`, `😀`) | 1,000,000 octets | 0.67 to 1.7 ms, 0.67 to 1.7 ns an octet | the 32 B of the error |
| the same, of ill-formed octets (`FF`, `E2 82`) | 1,000,000 octets | 1.6 to 3.3 ms, 1.6 to 3.3 ns an octet | the 32 B of the error |
| the same, by `Valid`, `TryParse` and the other quiet reads | any | 7 to 13 ns, unread | none |
| `ParseBytes` of a pointer | 8,192 octets | | the pointer's 8,192 B, once |
| `ParseValueBytes` | any | | one string of the range's octets, of which every token is a slice, and a string for each token that holds an escape |
| a refusal through a caller's refusal that answers a held error | any | | none, but the string of a read of octets, of the array to the range's end |
| `Append`, `AppendTokens` and `AppendString`, into a buffer that holds what they write | 8,192 octets, and its fragment | | none |
| a refused write | any | | the error alone, and for `ENCODING` ltr8-unicode-units' refusal for the index too, as a read's; no text is made but for a caller's refusal |

A read costs about 0.03 ns an octet for a pointer of ASCII and 1.9 ns for a fragment, whatever the
size, and the dearest read, of a fragment that mixes plain octets with encoded ones and escapes, 3.5
ns an octet. A text between the maximum and four times it in octets is counted to find its length
too: about 0.55 ns an octet of ASCII. The dearest refusal costs what a read of the text costs, since
the text is scanned to its end for a fault of the encoding before any other. `Valid`, the quiet
reads and the checks of a write make nothing. A parsed pointer keeps the bytes of its text and a
16-byte header, and Go rounds a block up to its size class, so what a fragment makes is a little
more than the octets that it stands for.

## Requirements

Go 1.27 or later, the first in which `encoding/json/jsontext` builds with no experiment set, and
one dependency, [ltr8-unicode-units](https://github.com/ltr8-io/ltr8-unicode-units) v1.0.1, which
counts the length in code points.

## Building

```sh
./scripts/fetch-references.sh    # the conformance suite and its tools, from the hub
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...                    # hubsuite/ asks the suite; its plants need Python 3.13 or later
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
go test -race -run 'TestOneFormatInManyGoroutines' .  # one format shared by goroutines
GOARCH=386 go test ./...         # where an int has 32 bits; it runs on x86 alone
```

## Issues and contributions

Every port of the project answers the same questions, and the ports agree on `MAJOR.MINOR`, and the
patch is each port's own: every port at one `MAJOR.MINOR` gives the same answers, but for the
[differences the hub
lists](https://github.com/ltr8-io/ltr8-jsonpointer/blob/main/docs/differences.md).

A problem with this library, or with the project, is reported at the hub's
[issues](https://github.com/ltr8-io/ltr8-jsonpointer/issues), whichever port it concerns. Pull
requests are not accepted here: the ports must answer alike, so a change is made by the project
across every port at once, from an issue at the hub, which a pull request to one port cannot do.
The hub's [CONTRIBUTING.md](https://github.com/ltr8-io/ltr8-jsonpointer/blob/main/CONTRIBUTING.md)
gives the policy in full.

## Origin

This port is written from the hub's documents, its
[`docs/surface.md`](https://github.com/ltr8-io/ltr8-jsonpointer/blob/main/docs/surface.md) and
[`docs/differences.md`](https://github.com/ltr8-io/ltr8-jsonpointer/blob/main/docs/differences.md),
from its [conformance suite](https://github.com/ltr8-io/ltr8-jsonpointer/tree/main/conformance/cases)
and the contract in that directory's README, and from
[RFC 6901](https://www.rfc-editor.org/rfc/rfc6901) and RFC 3986 section 3.5. No other port is its
reference.

ltr8-jsonpointer is written for [TSON](https://tson.io) (Typed Schema Object Notation), whose
implementations read the text of a pointer. It knows nothing of TSON and is useful without it.

## Licence

Copyright (c) 2026, [Litterat Pty Ltd](https://litterat.io).

Apache License 2.0; see [LICENSE](LICENSE).
