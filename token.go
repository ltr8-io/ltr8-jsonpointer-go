package jsonpointer

// maxArrayIndex is the greatest index that has a value, 2^53 - 1: the greatest integer that every
// port holds exactly, and no array that a JSON document holds reaches it.
const maxArrayIndex = 1<<53 - 1

// IsArrayIndex reports whether a reference token, decoded, is an array index of RFC 6901 section 4:
// "0", or ASCII digits that "0" does not lead, of any length. "01", "+1", "-1", "1.0", a digit of
// another script and a token with a line feed after the digits are none.
func IsArrayIndex(token string) bool {
	if token == "0" {
		return true
	}
	if token == "" || token[0] < '1' || '9' < token[0] {
		return false
	}
	for i := 1; i < len(token); i++ {
		if token[i] < '0' || '9' < token[i] {
			return false
		}
	}
	return true
}

// ArrayIndex answers the value of an array index, 0 to 2^53 - 1, and whether it has one. A token
// that is no array index has none, and neither has one that is greater: section 4 bounds no index,
// and this library's choice is the greatest integer that every port holds exactly.
//
// A caller compares the value with the length of the array before converting it to an int. Where an
// int has 32 bits the conversion drops the rest: 4294967296 becomes 0, the first element.
func ArrayIndex(token string) (int64, bool) {
	// Sixteen digits are at most 9,999,999,999,999,999, which an int64 holds; seventeen are more
	// than 2^53 - 1 whatever they are, since the first is not 0.
	if !IsArrayIndex(token) || len(token) > 16 {
		return 0, false
	}
	var value int64
	for i := 0; i < len(token); i++ {
		value = value*10 + int64(token[i]-'0')
	}
	if value > maxArrayIndex {
		return 0, false
	}
	return value, true
}

// IsAfterLast reports whether a reference token, decoded, is "-": section 4's reference to the
// element after the last of an array.
func IsAfterLast(token string) bool {
	return token == "-"
}
