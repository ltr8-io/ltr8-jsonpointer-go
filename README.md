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
https://ltr8.io/jsonpointer/go/.

```
go get ltr8.io/jsonpointer@v1.0.0
```

## Use

The package's name is `jsonpointer`, the last element of its import path:

```
import jsonpointer "ltr8.io/jsonpointer"
```

A read gives a `jsontext.Pointer` and an error. Beside an error the pointer is the empty one, which
is also the pointer of no token. What the standard library's type answers rightly is its own:
`Tokens`, `LastToken`, `Parent` and `Contains`, and `==` for equality.

```go
pointer, err := jsonpointer.Parse("/a~1b/0")
if err != nil {
	panic(err)
}
fmt.Printf("%q %q\n", slices.Collect(pointer.Tokens()), pointer.Parent())
fragment, err := jsonpointer.Fragment(pointer)
fmt.Println(fragment, err)
// Output:
// ["a/b" "0"] "/a~1b"
// /a~1b/0 <nil>
```

A pointer has exactly one text, so the type holds the text alone, and two pointers are equal where
their texts are, which makes one the key of a map. The pointer that `Parse` returns is the text
itself: one made from part of a larger text keeps the larger text in memory, and `strings.Clone`
of the text frees it.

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
_, err := jsonpointer.Parse("/a~2")
if refusal, ok := errors.AsType[*jsonpointer.SyntaxError](err); ok {
	fmt.Println(refusal.Reason, refusal.Index)
}
_, err = jsonpointer.Parse("/" + strings.Repeat("a", 1024))
fmt.Println(err)
// Output:
// ESCAPE 2
// jsonpointer: the text is longer than MaxLength, 1024 code points
```

A text is a `string`, which holds any bytes, so the one read serves a text and its octets. A text
that is no UTF-8 is refused, and no text is read as another character in place of a byte that is
none. A message is for reading and
may change, and the reason and the index are the contract. **Only the message of an error is safe to
log.** The three errors of the package hold no text, and their messages quote none of it.

### A fragment

`ParseFragment` reads the fragment of RFC 3986 section 3.5 as a URI parser hands it back, **without
the `#`**: a `#` is refused as any other character the grammar does not admit. Any octet may be
percent-encoded, so `%2F` is a `/` that separates tokens, and `%7E0` and `~%30` are the escape
`~0`. The octets that the text stands for are the pointer's text, which `Parse` reads.

```go
pointer, err := jsonpointer.ParseFragment("/c%25d/e%5Ef/%7E0")
fmt.Printf("%q %v\n", slices.Collect(pointer.Tokens()), err)
_, err = jsonpointer.ParseFragment("#/foo")
fmt.Println(err)
// Output:
// ["c%d" "e^f" "~"] <nil>
// jsonpointer: a character that a fragment does not admit, at byte 0
```

`Fragment` writes the spelling of fewest encodings: each octet that the grammar admits as itself,
and every other as `%` and two upper-case digits. So `'` is written as it is, `%` as `%25` and
`e` with an acute accent as `%C3%A9`.

The standard library's reads of a fragment are lax, and none is this library's: `url.Parse` takes a
space, `|`, `[` and `^` in a fragment and decodes `%80` to a byte that is no UTF-8, and
`url.PathUnescape` takes any character. A caller who has the URI as a string hands `ParseFragment`
the text after its `#`. Of a `*url.URL` that `url.Parse` made, that is `u.RawFragment`, or
`u.EscapedFragment()` where `RawFragment` is empty. **`EscapedFragment()` turns a fragment that is
refused into one that is read**: it writes the `/^` that was parsed as `/%5E`, which `ParseFragment`
reads, so `RawFragment` is the text to judge. `EscapedFragment()` of a `URL` built from a `Fragment`
writes `'` as `%27`, where `Fragment` here writes it as it is and a parsed `URL` keeps it. A test
runs each of these claims (`TestWhatNetURLDoesWithAFragment`).

### From tokens

`FromTokens` makes a pointer of reference tokens, decoded, so `~0` is the two characters `~` and
`0`. `Child` adds one.

```go
pointer, err := jsonpointer.FromTokens("m~n", "a/b", "")
fmt.Println(pointer, err)
_, err = jsonpointer.FromTokens("a", "\xff")
fmt.Println(err)
// Output:
// /m~0n/a~1b/ <nil>
// jsonpointer: token 1 is not well-formed UTF-8
```

A token is a `string` and may be no UTF-8. It is refused with a `*TokenError`, for `ReasonEncoding`
and with no index of a text: it says which token, or -1 where `Child` was given the one token. The
standard library's `AppendToken` writes U+FFFD in its place, which makes another pointer in
silence, so this library does not call it.

### A value that is no pointer

`jsontext.Pointer("abc")` is a value, since a conversion judges nothing, and so is what the
standard library reads into one. **The host's methods refuse nothing**: `Tokens` of `abc` is the one
token `abc`, of `/~2` the one token `~2`, and `AppendToken` of `abc` gives another value that is no
pointer. Judge a value that did not come from this library with `Valid(string(pointer))`, or
`Parse`. The host's `IsValid` judges one longer than the default admits valid.

**`Valid` does not catch every lax read, since a read can change the text before `Valid` sees it.**
`json.Unmarshal` of `"/a\ud800"`, or of a string with a raw byte `0xFF`, gives `/a` and U+FFFD, a
valid pointer to another member. `Rows.Scan` of `database/sql` puts any string or bytes into a
`*jsontext.Pointer`, `abc` and `/a~2` included. `encoding/json/v2` refuses the lone surrogate and
the byte that is no UTF-8, but it reads `/a~2` and `abc` into a pointer as they are: it judges
UTF-8 and not the pointer. So hand `Parse` the text itself, as the document or the column holds it,
or judge the value that was read with `Valid`, which refuses `abc` and `/a~2`. A test runs each of
these (`TestWhatTheHostPutsIntoAPointer`).

`Child` and `Fragment` judge their pointer by its form first, and refuse one that is none with the
`*SyntaxError` that `Parse` gives its text, the same reason and index. The pointer is judged before
the token. They bound no length: a pointer longer than a read admits is extended and written in
full. `FromTokens` and `Parse` are given no pointer, and what each answers with no error is always
one.

### The length of a text

Every read holds the text to a maximum length in code points: 1,024 for a pointer and 8,192 for a
fragment, as the text is written, so `~0` counts two and `%C3%A9` six. A character counts one
whatever its octets, and so does each maximal subpart of ill-formed UTF-8 (section 3.9 of the
Unicode Standard): a text of 1,023 characters of four octets after a `/` is a pointer of 1,024 and
is read, and one of 1,024 is refused. A caller raises the maximum to at most 8 times it, 8,192 and
65,536, with a parser made from options. The length is judged first, by ltr8-unicode-units, and
reads no more of the text than the answer needs: a text of more than four times the maximum in
bytes, or of fewer bytes than a minimum, is refused unread, and one of up to the maximum in bytes is
within it unread. Whatever else is wrong with a text, it is refused for its length first.

```go
parser, err := jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(8192)})
if err != nil {
	panic(err)
}
long := "/" + strings.Repeat("a", 4000)
_, err = jsonpointer.Parse(long) // Past the default of 1,024.
fmt.Println(err)
_, err = parser.Parse(long)
fmt.Println(err)
_, err = jsonpointer.NewParser(jsonpointer.ParserOptions{MaxLength: new(8193)})
fmt.Println(err)
// Output:
// jsonpointer: the text is longer than MaxLength, 1024 code points
// <nil>
// jsonpointer: MaxLength is 8193, above 8192
```

A text past the maximum is refused with a `*ConstraintError`, which names the option, `MinLength`
or `MaxLength`, and holds the figure the text was held to as `Bound`, in code points, and no index.
Either refusal is a `ParserError`, an interface that `*SyntaxError` and `*ConstraintError` alone
implement, so `errors.As` finds either by it and a type switch over one has a `default`: a later
version may add a kind. An option is a pointer, `nil` where it is not set, since a
`MaxLength` of 0 is a number that a caller sets: it admits the empty text alone. `NewParser`
refuses options that admit nothing: one below 0, a `MaxLength` past its upper bound, and a
`MinLength` past the maximum, which is the default where `MaxLength` is not set. **The error is
not to be ignored.** The `Parser` beside it is the zero one, which reads nothing and panics where
it is used, so a caller who ignores the error is told where the parser is used, and no text is
read under no option.

Making a pointer from tokens, and writing one, are not limited: the maximum is on a text that is
read. A pointer that a fragment of 65,536 code points stands for may be longer than a pointer's
upper bound.

### A token

| Read | Answers |
|---|---|
| `IsArrayIndex(token)` | whether the token is `0`, or ASCII digits that `0` does not lead, of any length |
| `ArrayIndex(token)` | its value, 0 to 2^53 - 1, an `int64`, and whether there is one |
| `IsAfterLast(token)` | whether the token is `-` |

A token beyond 2^53 - 1 is an array index that has no value: the library's choice is the greatest
integer that every port holds exactly. `007`, `+1`, `1 `, `1\n` and a digit of another script are
no array index. The host's `strconv.Atoi` takes `+1`, `strconv.ParseInt` takes `007`, and with base
0 `1_0`, so neither is called.

The value is an `int64`, so compare it with the length of the array before converting it to an
`int`. Where an `int` has 32 bits the conversion drops the rest: 4294967296 becomes 0, the first
element.

## Cost

Measured on an Apple M3 Max with Go 1.27.5, by `go test -run '^$' -bench .`. A benchmark checks the
reason and the index of each refusal it times before its clock starts, and times the call alone.
The largest texts that the options admit:

| Call | Text | Time | Allocations |
|---|---|---:|---|
| `Parse` of a pointer | 32 octets | 15 ns | none |
| `Parse` of a pointer | 8,192 octets, ASCII | 0.22 us | none |
| `Parse` of a pointer | 8,192 octets, characters of 2 to 4 octets | 4.7 us | none |
| `ParseFragment` | 65,536 octets, no `%` | 125 us | none |
| `ParseFragment` | 65,536 octets of `%C3%A9%E2%82%AC` | 165 us | 24,576 B, once |
| `ParseFragment` | 65,536 octets, every one of them encoded (`%41%42%43` and so on) | 108 us | 24,576 B, once |
| `ParseFragment` | 65,536 octets of `a%7E0b~1c` repeated, plain octets among the encoded and the escapes: the dearest read found | 232 us | 57,344 B, once |
| a pointer refused at its last character, `ESCAPE` | 8,192 octets | 0.22 us | the 24 B of the error |
| a pointer refused at its last character, `ENCODING` | 8,192 octets | 3.7 us | 48 B in two allocations: the error, and ltr8-unicode-units' refusal for the index |
| the same, of characters cut at the end | 8,192 octets | 22 us | 48 B in two allocations |
| a fragment refused at its last character, `ESCAPE` or `ENCODING` | 65,536 octets | 115 us | the 24 B of the error |
| a fragment refused at its last character, `CHARACTER` or `PERCENT` | 65,536 octets | 31 us | the 24 B of the error |
| a pointer of 8,193 octets refused for its length | 8,193 octets, ASCII | 4.6 us | the 16 B of the error |
| a fragment of 65,537 octets refused for its length | 65,537 octets | 36 us | the 16 B of the error |
| a text of more than four times the maximum in octets, refused for its length | any | 7 to 8 ns | the 16 B of the error |

A read costs about 0.03 ns an octet for a pointer of ASCII and 1.9 ns for a fragment, whatever the
size, and the dearest read, of a fragment that mixes plain octets with encoded ones and escapes, 3.5
ns an octet. A text between the maximum and four times it in octets is counted to find its length
too: about 0.55 ns an octet of ASCII. The dearest refusal costs what a read of the text costs,
since the text is scanned to its end for a fault of the encoding before any other. `Valid` makes
nothing. A parsed pointer keeps
the bytes of its text and a 16-byte header, and Go rounds a block up to its size class, so what a
fragment makes is a little more than the octets that it stands for.

## Requirements

Go 1.27 or later, the first in which `encoding/json/jsontext` builds with no experiment set, and
one dependency, [ltr8-unicode-units](https://github.com/ltr8-io/ltr8-unicode-units) v1.0.1, which
counts the length in code points. It is fetched from GitHub through `ltr8.io`'s `go-import` tag:
set `GOPRIVATE=ltr8.io/*,github.com/ltr8-io/*` so that Go asks no proxy or checksum database
for it.

## Building

```sh
export GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*
./scripts/fetch-references.sh    # the conformance suite the tests read, from the hub
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...         # where an int has 32 bits; it runs on x86 alone
```

## Issues and contributions

Every port of the project answers the same questions, and the ports agree on `MAJOR.MINOR`, and the
patch is each port's own: every port at one `MAJOR.MINOR` gives the same answers, but for the
[differences the hub lists](https://github.com/ltr8-io/ltr8-jsonpointer/blob/main/docs/differences.md).

A problem with this library, or with the project, is reported at the hub's
[issues](https://github.com/ltr8-io/ltr8-jsonpointer/issues), whichever port it concerns. Pull
requests are not accepted here: the ports must answer alike, so a change is made by the project
across every port at once, from an issue at the hub, which a pull request to one port cannot do.
The hub's [CONTRIBUTING.md](https://github.com/ltr8-io/ltr8-jsonpointer/blob/main/CONTRIBUTING.md)
gives the policy in full.

## Origin

ltr8-jsonpointer is written for [TSON](https://tson.io) (Typed Schema Object Notation), whose
implementations read the text of a pointer. It knows nothing of TSON and is useful without it.

## Licence

Copyright (c) 2026, [Litterat Pty Ltd](https://litterat.io).

Apache License 2.0; see [LICENSE](LICENSE).
