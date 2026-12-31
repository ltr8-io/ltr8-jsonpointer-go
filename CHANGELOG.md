# Changelog

What each version of `ltr8.io/jsonpointer` changed. Its `MAJOR.MINOR` is the project's, the same in
every port; its patch is this port's own.

## 1.1.0 - YYYY-MM-DD

The parsers become a format, which reads and writes a pointer under one set of options, by the
family's rules for a format, ltr8-io/ltr8-io-standards#99. The suite's pin moves to
ltr8-io/ltr8-jsonpointer at `2c12bae`, which is written to version 3 of the case format. Against
1.0.0 it removes released names; each break is listed here.

What a caller of 1.0.0 loses:

- `Parse`, `Valid`, `ParseFragment` and `ValidFragment`; `NewParser`, `NewFragmentParser`,
  `Parser` with its `Parse` and `Valid`, and `ParserOptions`.

What it gains:

- `Format`, used as a `*Format`: one immutable value that reads a pointer's text, or a fragment's,
  and writes one, made by `NewFormat` from `Options`: `Form`, `FormText` or `FormFragment`,
  `MinLength` and `MaxLength`, each an `*int64`, and `ReadRefusal` and `WriteRefusal`. `Standard`
  and `StandardFragment` are the formats of no other option. `Form()`, `MinLength()` and
  `MaxLength()` answer what holds in a format, the defaults among it.
- Its reads, each of a `string`, a range of one and a range of a `[]byte`: `Parse`, `ParseRange`
  and `ParseBytes`; `TryParse` and its two, which answer `false` and make no error where the read
  refuses; `ParseString` and its two, which answer the text as given, judged as `Parse` judges it,
  and `TryParseString` and its two; and `Valid`, `ValidRange` and `ValidBytes`. An index of a range
  counts from the start of the text given. A read of octets judges them where they are.
- `ParseValue`, `ParseValueRange` and `ParseValueBytes`, and a `TryParseValue` of each: a fold of
  the reference tokens, decoded, into a value of the caller's from a start it gives, called only
  once the text is judged.
- Its writes, which append to a `[]byte`: `Append` of a pointer, `AppendTokens` of a caller's
  tokens and `AppendString` of a text, with `Writable`, `WritableTokens` and `WritableString`. What
  a format writes its read reads back as the same pointer, and what its read would refuse of the
  text it would write the write refuses alike; a length bound is the one exception. A refused write
  answers the destination as it was.
- `ReadRefusal` and `WriteRefusal`, interfaces whose methods make the error a refused read or write
  returns, each handed the format: a read's `Syntax` and `Length` the very string the read was
  given and its range, and `Length` the count in code points and the bound; a write's `Syntax` the
  text written, `Length` no text, and `Unwritable` the reason and the token's position. A nil one
  is the library's errors. A refusal that answers a nil error panics.
- `TokenReason`, the reason of a `*TokenError`, of its one member `TokenReasonEncoding`.
- `ConstraintError.Count`, the text's length in code points, of a read or of the text a write
  would have written, beside its `Bound`. A read that refuses a text for its length counts it whole
  to make the error; `Valid`, the quiet reads and the checks count no more than the judgement
  needs.

What it must change:

- Each removed call becomes a call on a format, and the README's table, From 1.0.0, gives the one
  for each. `new(8192)` of an option becomes `new(int64(8192))`. The format beside an error of
  `NewFormat` is nil, where the `Parser` beside one was the zero one.
- `ConstraintError.Bound` is an `int64`, and was an `int`. The error is 32 bytes, and was 24 (24
  and 12 under `GOARCH=386`). A text far past the maximum, which 1.0.0 refused in a few
  nanoseconds unread, is counted whole for the error's `Count`: from 0.24 ns an octet of ASCII to
  3.3 ns of ill-formed octets, as the README's cost table measures.
- `TokenError.Reason` is a `TokenReason`, and was a `Reason`: a token that has no text is no fault
  of a text. Its text is `ENCODING`, as it was.
- A format's write is held to the format's `MinLength` and `MaxLength`, as its read is:
  `Standard.Append` refuses a pointer of more than 1,024 code points. `FromTokens`, `Child` and
  `Fragment` are unchanged, and hold no length.
- The write of a fragment by a format, `StandardFragment.Append`, refuses a value that is no pointer
  at the index of the fault in the fragment it would write, the `%` where an octet is encoded; the
  unchanged `Fragment` refuses it at the index in the pointer's text, as 1.0.0 did.

No answer of a read changed: every text is read or refused as 1.0.0 read or refused it, for the
same reason at the same index.

## 1.0.0 - 2026-12-17

The first release. The package `jsonpointer` reads and writes the JSON Pointers of RFC 6901, as a
pointer's text and as a URI fragment identifier without its `#`, strictly (`Refs
ltr8-io/ltr8-jsonpointer#19`). A pointer is the standard library's `jsontext.Pointer`, and the
package adds what that type lacks.

- `Parse`, `Valid`, `ParseFragment` and `ValidFragment`. A text is a `string`, which holds any
  bytes, so one read serves a text and its octets, and an index counts bytes.
- `FromTokens`, `Child` and `Fragment`, which make and write a pointer. A token that is no UTF-8 is
  refused with a `*TokenError`.
- `NewParser` and `NewFragmentParser`, of `ParserOptions` with `MinLength` and `MaxLength`. Every
  read holds its text to a length in code points: 1,024 for a pointer and 8,192 for a fragment by
  default, and 8,192 and 65,536 at most. Each maximal subpart of ill-formed UTF-8 counts one (`Refs
  ltr8-io/ltr8-jsonpointer#12`, `Refs ltr8-io/ltr8-jsonpointer#28`).
- `*SyntaxError`, with a `Reason` and an `Index`, and `*ConstraintError`, with a `Constraint` and
  its `Bound`, the figure the length was held to. Both are a `ParserError`, the target of
  `errors.As` for either; a later version may add a kind, so a switch over it has a default (`Refs
  ltr8-io/ltr8-jsonpointer#42`). No refusal holds anything of the text, and each is safe to log
  (`Refs ltr8-io/ltr8-jsonpointer#31`).
- `IsArrayIndex`, `ArrayIndex`, to 2^53 - 1, and `IsAfterLast`, the questions RFC 6901 section 4
  asks of a token.
- It requires Go 1.27 and ltr8-unicode-units v1.0.1, its one dependency, which counts the length and
  judges UTF-8.
