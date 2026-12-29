package jsonpointer

import "strconv"

// A Reason is why a text is refused. The reasons are the same in every port of the library, and
// their text is the suite's. A later version may add one, so a switch over a Reason has a default.
type Reason string

const (
	// ReasonCharacter: a character that a fragment's grammar does not admit. It is a fragment's
	// reason alone. The index is the first byte of the character.
	ReasonCharacter Reason = "CHARACTER"
	// ReasonPercent: a "%" of a fragment that two hexadecimal digits do not follow, the end of the
	// text included. The index is the "%".
	ReasonPercent Reason = "PERCENT"
	// ReasonEncoding: the text, or the octets that a fragment stands for, are not well-formed
	// UTF-8. The index is the first octet of the sequence that is not, which in a fragment is the
	// byte that writes it: the "%" where it is encoded. A token to write that is no UTF-8 is a
	// [*TokenError], of [TokenReasonEncoding].
	ReasonEncoding Reason = "ENCODING"
	// ReasonStart: a pointer that is not empty and does not begin with "/". The index is 0.
	ReasonStart Reason = "START"
	// ReasonEscape: a "~" that "0" or "1" does not follow, the end of the text included. The index
	// is the "~", which in a fragment is the byte that writes it, the "%" of a "%7E".
	ReasonEscape Reason = "ESCAPE"
)

// A SyntaxError is the refusal of a text that is no pointer, or no fragment. It holds nothing of
// the text, and its message quotes none of it. Where a text has several faults the reason is the
// first of the lowest layer that refuses: the fragment's grammar, then the encoding, then the
// pointer's START and then ESCAPE.
type SyntaxError struct {
	// Reason is why the text is refused.
	Reason Reason
	// Index counts bytes from the start of the text given. The bytes before it are the text's,
	// whatever they are.
	Index int
}

// Error says what is wrong and where, and quotes none of the text.
func (e *SyntaxError) Error() string {
	at := ", at byte " + strconv.Itoa(e.Index)
	switch e.Reason {
	case ReasonCharacter:
		return "jsonpointer: a character that a fragment does not admit" + at
	case ReasonPercent:
		return "jsonpointer: a % that two hexadecimal digits do not follow" + at
	case ReasonEncoding:
		return "jsonpointer: the text is not well-formed UTF-8" + at
	case ReasonStart:
		return "jsonpointer: a pointer that is not empty does not begin with /" + at
	case ReasonEscape:
		return "jsonpointer: a ~ that 0 or 1 does not follow" + at
	}
	return "jsonpointer: " + string(e.Reason) + at
}

// A Constraint is an option that a text breaks. Its text is the name of the option's field in
// [Options]. A later version may add one, so a switch over a Constraint has a default.
type Constraint string

const (
	// ConstraintMinLength: the text holds fewer code points than MinLength.
	ConstraintMinLength Constraint = "MinLength"
	// ConstraintMaxLength: the text holds more code points than MaxLength, or than the default
	// where MaxLength is not set: 1,024 for a pointer and 8,192 for a fragment.
	ConstraintMaxLength Constraint = "MaxLength"
)

// A ConstraintError is the refusal of a text for its length, judged before its form is, so the text
// may be a pointer or not, or of a write whose text would break it. The judgement reads no more of
// the text than the answer needs, and the text is counted whole only once it is refused. It holds
// nothing of the text but its length, and its message quotes none of it.
type ConstraintError struct {
	// Constraint is the option that the length breaks.
	Constraint Constraint
	// Count is the length of the text in code points: of the text read, or of the text a write
	// would have written, a fragment as it is spelt, so "%C3%A9" counts six. -1 says that the error
	// states none. A caller that builds the error sets Count, since Go's zero value is 0.
	Count int64
	// Bound is the MinLength or the MaxLength that the text was held to, in code points. It is a
	// figure of the option and nothing of the text. A bound of 0 is a real one, and -1 says that
	// the error states none. A caller that builds the error sets Bound, since Go's zero value is 0.
	Bound int64
}

// A ParserError is a refusal of a read or a write that the library makes: a [*SyntaxError] or a
// [*ConstraintError], and no other type implements it. Its name is the one it was released with. A
// caller finds either with errors.As and a pointer to a ParserError. A later version may add a kind
// of refusal, so a type switch over a ParserError has a default.
type ParserError interface {
	error
	parserError()
}

func (*SyntaxError) parserError()     {}
func (*ConstraintError) parserError() {}

// Error names the option that the text's length breaks, and its Bound in code points where that is
// 0 or more.
func (e *ConstraintError) Error() string {
	switch e.Constraint {
	case ConstraintMinLength:
		if e.Bound >= 0 {
			return "jsonpointer: the text is shorter than MinLength, " +
				strconv.FormatInt(e.Bound, 10) + " code points"
		}
		return "jsonpointer: the text is shorter than MinLength"
	case ConstraintMaxLength:
		if e.Bound >= 0 {
			return "jsonpointer: the text is longer than MaxLength, " +
				strconv.FormatInt(e.Bound, 10) + " code points"
		}
		return "jsonpointer: the text is longer than MaxLength"
	}
	return "jsonpointer: the text breaks " + string(e.Constraint)
}

// A TokenReason is why a reference token to write has no text in any form. It is a reason of its
// own, and no [Reason] of a text. Its text is the suite's. A later version may add one, so a switch
// over a TokenReason has a default.
type TokenReason string

// TokenReasonEncoding: the token is not well-formed UTF-8. A pointer's text is, and a pointer made
// of such a token would hold another character in its place, or none.
const TokenReasonEncoding TokenReason = "ENCODING"

// A TokenError is the refusal of a reference token that is no UTF-8, given to [FromTokens], to
// [Child] or to [Format.AppendTokens]: a value that no form spells. It names no index of a text,
// since there is none, and holds nothing of the token.
type TokenError struct {
	// Reason is why the token has no text: [TokenReasonEncoding], the only reason there is.
	Reason TokenReason
	// Token is the position, from 0, of the first such token among those given to [FromTokens]
	// or to [Format.AppendTokens]. It is -1 for the one token that [Child] is given, which has no
	// position among others.
	Token int
}

// Error says which token is refused, and quotes none of it.
func (e *TokenError) Error() string {
	if e.Token < 0 {
		return "jsonpointer: the token is not well-formed UTF-8"
	}
	return "jsonpointer: token " + strconv.Itoa(e.Token) + " is not well-formed UTF-8"
}
