# Changelog

What each version of `github.com/ltr8-io/ltr8-jsonpointer-go` changed. The versions are the
project's, the same in every port.

## Unreleased

- Added: the first implementation of RFC 6901's JSON Pointer for Go (`Refs
  ltr8-io/ltr8-jsonpointer#19`). A pointer is the standard library's `jsontext.Pointer`. The package
  `jsonpointer` reads a pointer's text and a URI fragment identifier strictly, with a reason and an
  index for a refusal, makes a pointer of reference tokens, writes it as a fragment, answers
  whether a token is an array index, and holds a read to a length: 1,024 octets for a pointer and
  8,192 for a fragment, which a parser raises to 8,192 and 65,536 at most. It evaluates a pointer
  against no document.
