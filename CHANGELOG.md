# Changelog

What each version of `ltr8.io/jsonpointer` changed. Its `MAJOR.MINOR` is the project's, the same in
every port; its patch is this port's own.

## Unreleased

- Changed: `*ParseError` is `*SyntaxError`. `ParserError` is an interface that `*SyntaxError` and
  `*ConstraintError` alone implement, the target of `errors.As` for either; a later version may add
  a kind, so a switch over it has a default. `*ConstraintError` holds the figure its text was held
  to as `Bound`, in code points, which only its message stated. The conformance suite is pinned to
  the hub's `main` of 2026-12-16, which lists no limit of this library. (`Refs
  ltr8-io/ltr8-jsonpointer#42`)
- Changed: a length limit counts code points, and not octets, with the figures as they were: 1,024
  for a pointer and 8,192 for a fragment, raised to 8,192 and 65,536 at most. A character counts
  one whatever its octets, and each maximal subpart of ill-formed UTF-8 counts one. A text of
  characters beyond ASCII that was over a `MaxLength` in octets may now be read, and one that met
  a `MinLength` in octets may now be refused for it (`Refs ltr8-io/ltr8-jsonpointer#28`).
- Changed: the library requires ltr8-unicode-units v1.0.0, the one dependency. It counts the
  length, and finds the index of a fault of the encoding of a pointer's text. The library's own
  scan of a pointer's UTF-8 is gone. A pointer refused for `ENCODING` makes two allocations, where
  it made one. A fragment's octets are judged where they are written, as before.
- No refusal holds anything of the text: a message states the reason and the index, or the option
  and its limit in code points, and a test holds every path (`Refs ltr8-io/ltr8-jsonpointer#31`).
- Added: the first implementation of RFC 6901's JSON Pointer for Go (`Refs
  ltr8-io/ltr8-jsonpointer#19`). A pointer is the standard library's `jsontext.Pointer`. The package
  `jsonpointer` reads a pointer's text and a URI fragment identifier strictly, with a reason and an
  index for a refusal, makes a pointer of reference tokens, writes it as a fragment, answers
  whether a token is an array index, and holds a read to a length: 1,024 octets for a pointer and
  8,192 for a fragment, which a parser raises to 8,192 and 65,536 at most. It evaluates a pointer
  against no document.
