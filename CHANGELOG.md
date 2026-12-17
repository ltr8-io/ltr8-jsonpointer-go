# Changelog

What each version of `ltr8.io/jsonpointer` changed. Its `MAJOR.MINOR` is the project's, the same in
every port; its patch is this port's own.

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
