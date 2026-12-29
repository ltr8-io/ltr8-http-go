package httpfield

// This file is RFC 9110 section 5's grammar of a field, as questions a caller asks of a text apart
// from any media type. A media type's parameters are read by the same classes of a byte, in
// scan.go. No question takes options, and none has a length bound: each reads its text once, and
// the reader of a field bounds the field. Nothing beyond ASCII is read, obs-text among it, as in a
// media type: a text is octets, and an octet of 0x80 or more is outside every class.

// IsTchar reports whether c is RFC 9110 section 5.6.2's tchar: a letter or a digit of ASCII, or one
// of "!#$%&'*+-.^_`|~".
func IsTchar(c rune) bool { return 0 <= c && c < 0x80 && class[c]&cToken != 0 }

// IsOWSChar reports whether c is a field's whitespace, a space or a tab: the characters of RFC 9110
// section 5.6.3's OWS, RWS and BWS.
func IsOWSChar(c rune) bool { return c == ' ' || c == '\t' }

func validToken[T text](t T, from, to int) bool { return from < to && tokenEnd(t, from, to) == to }

func tokenEnd[T text](t T, i, to int) int {
	for i < to && class[t[i]]&cToken != 0 {
		i++
	}
	return i
}

func tokenStart[T text](t T, from, end int) int {
	for end > from && class[t[end-1]]&cToken != 0 {
		end--
	}
	return end
}

func owsEnd[T text](t T, i, to int) int {
	for i < to && isOWS(t[i]) {
		i++
	}
	return i
}

func owsStart[T text](t T, from, end int) int {
	for end > from && isOWS(t[end-1]) {
		end--
	}
	return end
}

// ValidToken reports whether text is RFC 9110 section 5.6.2's token: one or more tchar. It is not
// RFC 9651's Token, which must begin with a letter or "*" and may hold ":" and "/".
func ValidToken(text string) bool { return validToken(text, 0, len(text)) }

// ValidTokenRange reports whether text[from:to] is a token. A range out of order or past len(text)
// panics, with the library's message, as it does in every function of a range here; a range of
// octets past len(text) panics though it be within cap(text).
func ValidTokenRange(text string, from, to int) bool {
	_ = ranged(text, from, to)
	return validToken(text, from, to)
}

// ValidTokenBytes reports whether text[from:to] is a token, judged where the octets are.
func ValidTokenBytes(text []byte, from, to int) bool {
	_ = ranged(text, from, to)
	return validToken(text, from, to)
}

// ValidFieldName reports whether text is RFC 9110 section 5.1's field-name, which is a token. A
// field name compares without ASCII case, which this does not judge.
func ValidFieldName(text string) bool { return ValidToken(text) }

// ValidFieldNameRange reports whether text[from:to] is a field-name.
func ValidFieldNameRange(text string, from, to int) bool { return ValidTokenRange(text, from, to) }

// ValidFieldNameBytes reports whether text[from:to] is a field-name, judged where the octets are.
func ValidFieldNameBytes(text []byte, from, to int) bool { return ValidTokenBytes(text, from, to) }

// TokenEnd answers where the run of tchar that begins text[from:to] ends: from where the range does
// not begin with one. The index counts bytes from the start of text.
func TokenEnd(text string, from, to int) int {
	_ = ranged(text, from, to)
	return tokenEnd(text, from, to)
}

// TokenStart answers where the run of tchar that ends text[from:end] begins: end where the range
// does not end with one. The index counts bytes from the start of text.
func TokenStart(text string, from, end int) int {
	_ = ranged(text, from, end)
	return tokenStart(text, from, end)
}

// OWSEnd answers where the run of spaces and tabs that begins text[from:to] ends.
func OWSEnd(text string, from, to int) int {
	_ = ranged(text, from, to)
	return owsEnd(text, from, to)
}

// OWSStart answers where the run of spaces and tabs that ends text[from:end] begins.
func OWSStart(text string, from, end int) int {
	_ = ranged(text, from, end)
	return owsStart(text, from, end)
}

// ListElementStart answers where the next element of RFC 9110 section 5.6.1's list begins in
// text[from:to], past the commas, the whitespace beside them and the empty elements a recipient
// ignores, or to where none is left. Whitespace at the start of the text, beside no comma, is the
// element's, for its reader to refuse. The list is split and not judged, and is not RFC 9651's
// List.
func ListElementStart(text string, from, to int) int {
	_ = ranged(text, from, to)
	return listElementStart(text, from, to)
}

// ListElementEnd answers where the element that begins at from ends, before the whitespace before
// the comma after it, or to. A quoted string is found and not judged: a comma in it separates
// nothing, a "\" takes the character after it, and one never closed runs to the end. Every other
// character is the element's. A field whose element may hold a quote that opens no quoted string,
// as an entity-tag's may, is not read by this rule.
func ListElementEnd(text string, from, to int) int {
	_ = ranged(text, from, to)
	return listElementEnd(text, from, to)
}

func listElementStart[T text](t T, from, to int) int {
	i, afterComma := from, false
	for {
		next := owsEnd(t, i, to)
		if next < to && t[next] == ',' {
			i, afterComma = next+1, true
			continue
		}
		// After a comma the whitespace is the list's; at the list's start it is not, and the
		// element has it.
		if afterComma || next == i {
			return next
		}
		return i
	}
}

func listElementEnd[T text](t T, from, to int) int {
	for i := from; i < to; {
		switch t[i] {
		case ',':
			return owsStart(t, from, i)
		case '"':
			end := skipQuoted(t, i, to)
			if end < 0 {
				return to
			}
			i = end
		default:
			i++
		}
	}
	return to
}

// skipQuoted answers the end of the quoted string that opens at open, read as the list rule finds
// one, or -1 where none closes it.
func skipQuoted[T text](t T, open, to int) int {
	for i := open + 1; i < to; {
		switch {
		case t[i] == '"':
			return i + 1
		case t[i] == '\\' && i+1 < to:
			i += 2
		default:
			i++
		}
	}
	return -1
}

// quotedEnd judges the quoted string that opens at open, and answers its end, after the closing
// quote, and whether it holds a quoted pair; or the fault met first.
func quotedEnd[T text](t T, open, to int) (end int, escaped bool, reason FieldReason, index int) {
	for i := open + 1; ; {
		if i >= to {
			return 0, false, FieldReasonUnclosedQuote, open
		}
		c := t[i]
		switch {
		case c == '"':
			return i + 1, escaped, "", 0
		case c == '\\':
			if i+1 >= to || class[t[i+1]]&cPair == 0 {
				return 0, false, FieldReasonQuotedPair, i
			}
			escaped = true
			i += 2
		case class[c]&cQdtext != 0:
			i++
		default:
			return 0, false, FieldReasonQuotedCharacter, i
		}
	}
}

func quotedString[T text](t T, from, to int) (escaped bool, reason FieldReason, index int) {
	if from == to || t[from] != '"' {
		return false, FieldReasonNoOpeningQuote, from
	}
	end, escaped, reason, index := quotedEnd(t, from, to)
	if reason == "" && end != to {
		return false, FieldReasonAfterClosingQuote, end
	}
	return escaped, reason, index
}

func parseQuoted[T text](t T, from, to int) (string, error) {
	escaped, reason, index := quotedString(t, from, to)
	if reason != "" {
		return "", &FieldSyntaxError{Reason: reason, Index: index}
	}
	return quoted(t, from, to, escaped), nil
}

func tryParseQuoted[T text](t T, from, to int) (string, bool) {
	escaped, reason, _ := quotedString(t, from, to)
	if reason != "" {
		return "", false
	}
	return quoted(t, from, to, escaped), true
}

// quoted is what a quoted string that the scan passed quotes: a slice of a string where it holds no
// quoted pair, and else a string of its own.
func quoted[T text](t T, from, to int, escaped bool) string {
	inner := t[from+1 : to-1]
	if !escaped {
		return stringOf(inner)
	}
	out := make([]byte, 0, len(inner))
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' {
			i++
		}
		out = append(out, inner[i])
	}
	return string(out)
}

// ParseQuotedString reads text as the whole of one RFC 9110 section 5.6.4 quoted-string, without
// obs-text, and answers the text it quotes: the characters between the quotes, each quoted pair
// read as the character after its "\". A refusal is a [*FieldSyntaxError], of the first fault from
// the left. It is not RFC 9651's String, which admits no tab and whose "\" escapes '"' and "\"
// alone. Where the string holds no quoted pair the text answered is a slice of text.
func ParseQuotedString(text string) (string, error) { return parseQuoted(text, 0, len(text)) }

// ParseQuotedStringRange reads text[from:to] as [ParseQuotedString] reads a text. An index of a
// refusal counts bytes from the start of text.
func ParseQuotedStringRange(text string, from, to int) (string, error) {
	_ = ranged(text, from, to)
	return parseQuoted(text, from, to)
}

// ParseQuotedStringBytes reads text[from:to] as [ParseQuotedString] reads a text, judging the
// octets where they are and copying the text quoted.
func ParseQuotedStringBytes(text []byte, from, to int) (string, error) {
	_ = ranged(text, from, to)
	return parseQuoted(text, from, to)
}

// TryParseQuotedString reads text as [ParseQuotedString] does, and answers false where it refuses,
// with no error made.
func TryParseQuotedString(text string) (string, bool) { return tryParseQuoted(text, 0, len(text)) }

// TryParseQuotedStringRange reads text[from:to] as [ParseQuotedStringRange] does, and answers false
// where it refuses.
func TryParseQuotedStringRange(text string, from, to int) (string, bool) {
	_ = ranged(text, from, to)
	return tryParseQuoted(text, from, to)
}

// TryParseQuotedStringBytes reads text[from:to] as [ParseQuotedStringBytes] does, and answers false
// where it refuses.
func TryParseQuotedStringBytes(text []byte, from, to int) (string, bool) {
	_ = ranged(text, from, to)
	return tryParseQuoted(text, from, to)
}

// ValidQuotedString reports whether [ParseQuotedString] reads text. It allocates nothing.
func ValidQuotedString(text string) bool {
	_, reason, _ := quotedString(text, 0, len(text))
	return reason == ""
}

// ValidQuotedStringRange reports whether [ParseQuotedStringRange] reads text[from:to].
func ValidQuotedStringRange(text string, from, to int) bool {
	_ = ranged(text, from, to)
	_, reason, _ := quotedString(text, from, to)
	return reason == ""
}

// ValidQuotedStringBytes reports whether [ParseQuotedStringBytes] reads text[from:to].
func ValidQuotedStringBytes(text []byte, from, to int) bool {
	_ = ranged(text, from, to)
	_, reason, _ := quotedString(text, from, to)
	return reason == ""
}

// AppendTokenOrQuotedString appends value to dst as RFC 9110 section 5.6.6 writes a parameter's
// value, and answers the longer slice: as a token where it is one, and otherwise as a quoted
// string, '"', the value with a "\" before each '"' and "\" and before nothing else, and '"'. The
// empty value is written `""`. A value that holds a character no quoted string can hold, quoted or
// escaped, an ASCII control other than a tab, DEL among them, or an octet beyond ASCII, is refused
// with a [*FieldSyntaxError] of [FieldReasonQuotedCharacter] at the first such byte, and dst is
// answered as it was. A media type writes each parameter's value by this rule.
func AppendTokenOrQuotedString(dst []byte, value string) ([]byte, error) {
	for i := 0; i < len(value); i++ {
		if class[value[i]]&cPair == 0 {
			return dst, &FieldSyntaxError{Reason: FieldReasonQuotedCharacter, Index: i}
		}
	}
	if isToken(value) {
		return append(dst, value...), nil
	}
	dst = append(dst, '"')
	for i := 0; i < len(value); i++ {
		if value[i] == '"' || value[i] == '\\' {
			dst = append(dst, '\\')
		}
		dst = append(dst, value[i])
	}
	return append(dst, '"'), nil
}

func fieldValue[T text](t T, from, to int) (FieldReason, int) {
	if from < to && isOWS(t[from]) {
		return FieldReasonLeadingWhitespace, from
	}
	end := from
	for i := from; i < to; i++ {
		c := t[i]
		switch {
		case isOWS(c):
			continue
		case c == '\r' || c == '\n' || c == 0:
			return FieldReasonCRLFOrNUL, i
		case c < 0x20 || c == 0x7f:
			return FieldReasonControl, i
		case c > 0x7f:
			return FieldReasonBeyondASCII, i
		}
		end = i + 1
	}
	if end < to {
		return FieldReasonTrailingWhitespace, end
	}
	return "", 0
}

func parseFieldValue[T text](t T, from, to int) (string, error) {
	if reason, index := fieldValue(t, from, to); reason != "" {
		return "", &FieldSyntaxError{Reason: reason, Index: index}
	}
	return stringOf(t[from:to]), nil
}

// ParseFieldValue reads text as RFC 9110 section 5.5's field-value, and answers the text itself,
// unchanged: the empty text, or visible ASCII characters, spaces and tabs that begin and end with a
// visible one. Whitespace at either end is refused, and so is every ASCII control but a tab, and
// every octet beyond ASCII, obs-text and a C1 control among them. A refusal is a
// [*FieldSyntaxError].
func ParseFieldValue(text string) (string, error) { return parseFieldValue(text, 0, len(text)) }

// ParseFieldValueRange reads text[from:to] as [ParseFieldValue] reads a text, and answers that
// slice. An index of a refusal counts bytes from the start of text.
func ParseFieldValueRange(text string, from, to int) (string, error) {
	_ = ranged(text, from, to)
	return parseFieldValue(text, from, to)
}

// ParseFieldValueBytes reads text[from:to] as [ParseFieldValue] reads a text, and answers its
// octets as a new string.
func ParseFieldValueBytes(text []byte, from, to int) (string, error) {
	_ = ranged(text, from, to)
	return parseFieldValue(text, from, to)
}

// TryParseFieldValue reads text as [ParseFieldValue] does, and answers false where it refuses.
func TryParseFieldValue(text string) (string, bool) {
	if reason, _ := fieldValue(text, 0, len(text)); reason != "" {
		return "", false
	}
	return text, true
}

// TryParseFieldValueRange reads text[from:to] as [ParseFieldValueRange] does, and answers false
// where it refuses.
func TryParseFieldValueRange(text string, from, to int) (string, bool) {
	_ = ranged(text, from, to)
	if reason, _ := fieldValue(text, from, to); reason != "" {
		return "", false
	}
	return text[from:to], true
}

// TryParseFieldValueBytes reads text[from:to] as [ParseFieldValueBytes] does, and answers false
// where it refuses.
func TryParseFieldValueBytes(text []byte, from, to int) (string, bool) {
	_ = ranged(text, from, to)
	if reason, _ := fieldValue(text, from, to); reason != "" {
		return "", false
	}
	return string(text[from:to]), true
}

// ValidFieldValue reports whether [ParseFieldValue] reads text. It allocates nothing.
func ValidFieldValue(text string) bool {
	reason, _ := fieldValue(text, 0, len(text))
	return reason == ""
}

// ValidFieldValueRange reports whether [ParseFieldValueRange] reads text[from:to].
func ValidFieldValueRange(text string, from, to int) bool {
	_ = ranged(text, from, to)
	reason, _ := fieldValue(text, from, to)
	return reason == ""
}

// ValidFieldValueBytes reports whether [ParseFieldValueBytes] reads text[from:to].
func ValidFieldValueBytes(text []byte, from, to int) bool {
	_ = ranged(text, from, to)
	reason, _ := fieldValue(text, from, to)
	return reason == ""
}
