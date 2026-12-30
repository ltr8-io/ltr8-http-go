package httpfield

import "strconv"

// A MediaTypeReason is why a text is refused as a media type. The reasons are the same in every
// port of the library, and their text is the suite's. A later version may add one, so a switch over
// a MediaTypeReason has a default.
type MediaTypeReason string

const (
	// MediaTypeReasonNoSlash: the text holds no "/". The index is -1.
	MediaTypeReasonNoSlash MediaTypeReason = "NO_SLASH"
	// MediaTypeReasonMediaRange: the type or the subtype is "*", which is the pattern of an Accept
	// field and no media type. The index is the "*" that is the type, or else the one that is the
	// subtype.
	MediaTypeReasonMediaRange MediaTypeReason = "MEDIA_RANGE"
	// MediaTypeReasonTypeLength: the type is empty, or longer than 127 characters. The index is 0.
	MediaTypeReasonTypeLength MediaTypeReason = "TYPE_LENGTH"
	// MediaTypeReasonTypeCharacter: a character that RFC 6838's restricted-name does not admit
	// where it stands in the type. The index is that character's first byte.
	MediaTypeReasonTypeCharacter MediaTypeReason = "TYPE_CHARACTER"
	// MediaTypeReasonSubtypeLength: the subtype is empty, or longer than 127 characters. The index
	// is its first byte.
	MediaTypeReasonSubtypeLength MediaTypeReason = "SUBTYPE_LENGTH"
	// MediaTypeReasonSubtypeCharacter: as [MediaTypeReasonTypeCharacter], in the subtype.
	MediaTypeReasonSubtypeCharacter MediaTypeReason = "SUBTYPE_CHARACTER"
	// MediaTypeReasonTrailingWhitespace: the text ends in spaces or tabs that no ";" precedes. The
	// index is the first of them.
	MediaTypeReasonTrailingWhitespace MediaTypeReason = "TRAILING_WHITESPACE"
	// MediaTypeReasonSeparator: a character other than ";" where a ";" or the end belongs. The
	// index is that character.
	MediaTypeReasonSeparator MediaTypeReason = "SEPARATOR"
	// MediaTypeReasonParameter: RefuseParameters is true, and a parameter stands after a ";" and
	// the spaces and tabs that follow it: a character other than ";" there. The index is that
	// character, the parameter's first, which is judged before any fault of the parameter's own.
	// A write of a media type with a parameter is refused for it at the first parameter's first
	// character of its canonical text, as the read of that text is.
	MediaTypeReasonParameter MediaTypeReason = "PARAMETER"
	// MediaTypeReasonParameterName: a parameter that is not a name of token characters followed by
	// "=". The index is the first byte after the name's token characters, or the text's length
	// where it ends there.
	MediaTypeReasonParameterName MediaTypeReason = "PARAMETER_NAME"
	// MediaTypeReasonUnclosedQuote: a quoted value with no closing quote. The index is the opening
	// quote.
	MediaTypeReasonUnclosedQuote MediaTypeReason = "UNCLOSED_QUOTE"
	// MediaTypeReasonQuotedPair: a "\" in a quoted value that no tab, space or visible ASCII
	// character follows. The index is the "\".
	MediaTypeReasonQuotedPair MediaTypeReason = "QUOTED_PAIR"
	// MediaTypeReasonQuotedCharacter: a character that a quoted value may not hold: a control, DEL
	// or a character beyond ASCII. The index is its first byte.
	MediaTypeReasonQuotedCharacter MediaTypeReason = "QUOTED_CHARACTER"
	// MediaTypeReasonNoValue: a "=" followed by neither a quoted value nor a token character. The
	// index is the byte after the "=", or the text's length where it ends there.
	MediaTypeReasonNoValue MediaTypeReason = "NO_VALUE"
	// MediaTypeReasonDuplicateParameter: a parameter named, without ASCII case, as an earlier one
	// is. The index is the later name's first byte.
	MediaTypeReasonDuplicateParameter MediaTypeReason = "DUPLICATE_PARAMETER"
)

// A MediaTypeSyntaxError is the refusal of a text that is no media type. It holds nothing of the
// text, and its message quotes none of it, so it is safe to log. Where a text has several faults
// the reason is the first that the contract's order meets: the "/", then a media range, then the
// type, then the subtype, then each parameter from the left.
type MediaTypeSyntaxError struct {
	// Reason is why the text is refused.
	Reason MediaTypeReason
	// Index counts bytes from the start of the text given, and the bytes before it are the text's,
	// whatever they are. It is -1 for [MediaTypeReasonNoSlash], which names no position. A
	// write's is the index the read of the text it would write gives.
	Index int
}

var syntaxMessages = map[MediaTypeReason]string{
	MediaTypeReasonNoSlash:            `the text holds no "/"`,
	MediaTypeReasonMediaRange:         `the type or the subtype is "*"`,
	MediaTypeReasonTypeLength:         "the type is empty or longer than 127 characters",
	MediaTypeReasonTypeCharacter:      "a character that a type may not hold",
	MediaTypeReasonSubtypeLength:      "the subtype is empty or longer than 127 characters",
	MediaTypeReasonSubtypeCharacter:   "a character that a subtype may not hold",
	MediaTypeReasonTrailingWhitespace: `spaces or tabs end the text after no ";"`,
	MediaTypeReasonSeparator:          `a character other than ";" where a ";" or the end belongs`,
	MediaTypeReasonParameter:          "a parameter, which RefuseParameters refuses",
	MediaTypeReasonParameterName:      `a parameter that is not a name followed by "="`,
	MediaTypeReasonUnclosedQuote:      "a quoted value with no closing quote",
	MediaTypeReasonQuotedPair:         `a "\" that no tab, space or visible ASCII character follows`,
	MediaTypeReasonQuotedCharacter:    "a character that a quoted value may not hold",
	MediaTypeReasonNoValue:            `a "=" followed by neither a quoted value nor a token character`,
	MediaTypeReasonDuplicateParameter: "a parameter named as an earlier one is",
}

// Error says what is wrong and where, and quotes none of the text.
func (e *MediaTypeSyntaxError) Error() string {
	what, ok := syntaxMessages[e.Reason]
	if !ok {
		what = string(e.Reason)
	}
	msg := "httpfield: not a media type: " + what
	if e.Index >= 0 {
		msg += ", at byte " + strconv.Itoa(e.Index)
	}
	return msg
}

// A MediaTypeConstraint is an option that a text or a media type breaks. Its text is the name of
// the option's field in [MediaTypeOptions]. A later version may add one, so a switch over a
// MediaTypeConstraint has a default.
type MediaTypeConstraint string

const (
	// MediaTypeConstraintMinLength: the text holds fewer code points than MinLength.
	MediaTypeConstraintMinLength MediaTypeConstraint = "MinLength"
	// MediaTypeConstraintMaxLength: the text holds more code points than MaxLength, or than 1,024
	// where MaxLength is not set.
	MediaTypeConstraintMaxLength MediaTypeConstraint = "MaxLength"
	// MediaTypeConstraintTypes: the type is none of those in Types.
	MediaTypeConstraintTypes MediaTypeConstraint = "Types"
	// MediaTypeConstraintSuffixes: the subtype is none of those in Suffixes, and ends in none of
	// them after a "+".
	MediaTypeConstraintSuffixes MediaTypeConstraint = "Suffixes"
)

// A MediaTypeConstraintError is the refusal of a text, or of a media type, by an option. The
// refusal of a length is of the text, judged before the text is parsed, so the text may be a
// media type or not. The error holds nothing of the text and no media type, so it is safe to log:
// a caller who wants the media type that an option refused reads the text with no option on the
// media type, or makes the format with a [MediaTypeReadRefusal], whose Constraint is handed the
// text and where its parts stand.
type MediaTypeConstraintError struct {
	// Constraint is the option that is broken.
	Constraint MediaTypeConstraint
	// Count is the length in code points of the text a length refusal judged: of a read, the text
	// or the range read; of a write, the text it would have written. It is -1 where the constraint
	// is no length. A count is no part of the text. A refused read counts the text whole once it is
	// refused, though its judgement read no more than the bound needed.
	Count int64
	// Bound is the MinLength or the MaxLength, in code points, that a length refusal held the text
	// to, and -1 where the constraint has none. It is the option's figure and nothing of the text.
	// A caller that builds the error sets Count and Bound, since Go's zero value is 0, and -1 means
	// none.
	Bound int64
}

// A MediaTypeParserError is a refusal of a read or a write of a [MediaTypeFormat]: a
// [*MediaTypeSyntaxError] or a [*MediaTypeConstraintError], and no other type implements it. It
// keeps its name from 1.0.0, though no parser is left. A caller finds either with
// errors.As and a pointer to a MediaTypeParserError. A later version may add a kind of refusal, so
// a type switch over a MediaTypeParserError has a default.
type MediaTypeParserError interface {
	error
	mediaTypeParserError()
}

func (*MediaTypeSyntaxError) mediaTypeParserError()     {}
func (*MediaTypeConstraintError) mediaTypeParserError() {}

// Error names the option that is broken.
func (e *MediaTypeConstraintError) Error() string {
	switch e.Constraint {
	case MediaTypeConstraintMinLength:
		if e.Bound >= 0 {
			return "httpfield: the text is shorter than MinLength, which is " + strconv.FormatInt(e.Bound, 10) + " code points"
		}
		return "httpfield: the text is shorter than MinLength, in code points"
	case MediaTypeConstraintMaxLength:
		if e.Bound >= 0 {
			return "httpfield: the text is longer than MaxLength, which is " + strconv.FormatInt(e.Bound, 10) + " code points"
		}
		return "httpfield: the text is longer than MaxLength, in code points"
	case MediaTypeConstraintTypes:
		return "httpfield: the type of the media type is none of Types"
	case MediaTypeConstraintSuffixes:
		return "httpfield: the subtype of the media type is none of Suffixes, and has none of them as its suffix"
	}
	return "httpfield: the text breaks " + string(e.Constraint)
}

// A FieldReason is why a text is refused by a question of the field grammar: as a quoted string, as
// a field value, or as a value that no quoted string can write. The reasons are the same in every
// port of the library, and their text is the suite's. A later version may add one, so a switch over
// a FieldReason has a default.
type FieldReason string

const (
	// FieldReasonNoOpeningQuote: the text does not begin with '"', the empty text among them. The
	// index is the text's start.
	FieldReasonNoOpeningQuote FieldReason = "NO_OPENING_QUOTE"
	// FieldReasonUnclosedQuote: no '"' closes the quoted string. The index is the opening '"'.
	FieldReasonUnclosedQuote FieldReason = "UNCLOSED_QUOTE"
	// FieldReasonQuotedPair: a "\" that no tab, space or visible ASCII character follows, the end
	// of the text among them. The index is the "\".
	FieldReasonQuotedPair FieldReason = "QUOTED_PAIR"
	// FieldReasonQuotedCharacter: a character that no qdtext is, an ASCII control other than a tab,
	// DEL among them, or an octet beyond ASCII; or, of a value written, one that no quoted pair
	// escapes either. The index is that byte.
	FieldReasonQuotedCharacter FieldReason = "QUOTED_CHARACTER"
	// FieldReasonAfterClosingQuote: the text goes on after the closing '"'. The index is the byte
	// after it.
	FieldReasonAfterClosingQuote FieldReason = "AFTER_CLOSING_QUOTE"
	// FieldReasonLeadingWhitespace: a field value begins with a space or a tab. The index is the
	// text's start.
	FieldReasonLeadingWhitespace FieldReason = "LEADING_WHITESPACE"
	// FieldReasonTrailingWhitespace: a field value ends in spaces or tabs. The index is the first
	// of them.
	FieldReasonTrailingWhitespace FieldReason = "TRAILING_WHITESPACE"
	// FieldReasonCRLFOrNUL: a field value holds a CR, an LF or a NUL. The index is that byte.
	FieldReasonCRLFOrNUL FieldReason = "CR_LF_OR_NUL"
	// FieldReasonControl: a field value holds an ASCII control other than a tab, a CR, an LF or a
	// NUL, DEL among them. The index is that byte.
	FieldReasonControl FieldReason = "CONTROL"
	// FieldReasonBeyondASCII: a field value holds an octet beyond ASCII, obs-text and a C1 control
	// among them. The index is that byte.
	FieldReasonBeyondASCII FieldReason = "BEYOND_ASCII"
)

// A FieldSyntaxError is the refusal of a question of the field grammar. It holds nothing of the
// text, and its message quotes none of it, so it is safe to log. It is no [MediaTypeParserError].
type FieldSyntaxError struct {
	// Reason is why the text is refused.
	Reason FieldReason
	// Index counts bytes from the start of the text given.
	Index int
}

var fieldMessages = map[FieldReason]string{
	FieldReasonNoOpeningQuote:     `the text does not begin with '"', and a quoted string does`,
	FieldReasonUnclosedQuote:      `a quoted string with no closing '"'`,
	FieldReasonQuotedPair:         `a "\" that no tab, space or visible ASCII character follows`,
	FieldReasonQuotedCharacter:    "a character that a quoted string may not hold",
	FieldReasonAfterClosingQuote:  `the text goes on after the closing '"'`,
	FieldReasonLeadingWhitespace:  "whitespace begins the text, and a field value does not",
	FieldReasonTrailingWhitespace: "whitespace ends the text, and a field value does not",
	FieldReasonCRLFOrNUL:          "a CR, an LF or a NUL, which no field value may hold",
	FieldReasonControl:            "a control character, which no field value may hold",
	FieldReasonBeyondASCII:        "a character beyond ASCII, which this library admits in no field value",
}

// Error says what is wrong and where, and quotes none of the text.
func (e *FieldSyntaxError) Error() string {
	what, ok := fieldMessages[e.Reason]
	if !ok {
		what = string(e.Reason)
	}
	return "httpfield: " + what + ", at byte " + strconv.Itoa(e.Index)
}

// An AcceptReason is why a text is refused as an Accept field or a media range. The reasons a media
// type has keep their names and their meaning where they are a range's, and their text is the
// suite's. A later version may add one, so a switch over an AcceptReason has a default.
type AcceptReason string

const (
	// AcceptReasonNoSlash: an element holds no "/". The index is the element's first byte.
	AcceptReasonNoSlash AcceptReason = "NO_SLASH"
	// AcceptReasonTypeLength: the type is empty or longer than 127 characters. The index is the
	// element's first byte.
	AcceptReasonTypeLength AcceptReason = "TYPE_LENGTH"
	// AcceptReasonTypeCharacter: a character of the type that a restricted-name may not hold where
	// it stands, a "*" that is not the type of "*/*" among them. The index is that character's
	// first byte.
	AcceptReasonTypeCharacter AcceptReason = "TYPE_CHARACTER"
	// AcceptReasonSubtypeLength: the subtype is empty or longer than 127 characters. The index is
	// its first byte, after the "/".
	AcceptReasonSubtypeLength AcceptReason = "SUBTYPE_LENGTH"
	// AcceptReasonSubtypeCharacter: as [AcceptReasonTypeCharacter], in the subtype, a "*" that is
	// not the whole subtype among them.
	AcceptReasonSubtypeCharacter AcceptReason = "SUBTYPE_CHARACTER"
	// AcceptReasonTrailingWhitespace: an element ends in spaces or tabs after no ";": the last of a
	// field, or a range read alone. The index is the first of them.
	AcceptReasonTrailingWhitespace AcceptReason = "TRAILING_WHITESPACE"
	// AcceptReasonSeparator: a character other than ";" where a ";" or the element's end belongs.
	AcceptReasonSeparator AcceptReason = "SEPARATOR"
	// AcceptReasonParameterName: a parameter that is not a token name followed by "=". The index
	// is the first byte after the name's token characters, or the element's end.
	AcceptReasonParameterName AcceptReason = "PARAMETER_NAME"
	// AcceptReasonUnclosedQuote: a quoted value with no closing quote. The index is the opening
	// quote.
	AcceptReasonUnclosedQuote AcceptReason = "UNCLOSED_QUOTE"
	// AcceptReasonQuotedPair: a "\" in a quoted value that no tab, space or visible ASCII character
	// follows.
	AcceptReasonQuotedPair AcceptReason = "QUOTED_PAIR"
	// AcceptReasonQuotedCharacter: a character that a quoted value may not hold.
	AcceptReasonQuotedCharacter AcceptReason = "QUOTED_CHARACTER"
	// AcceptReasonNoValue: a "=" followed by neither a quoted value nor a token character.
	AcceptReasonNoValue AcceptReason = "NO_VALUE"
	// AcceptReasonDuplicateParameter: a parameter named, without ASCII case, as an earlier one is,
	// a second "q" among them. The index is the later name's first byte.
	AcceptReasonDuplicateParameter AcceptReason = "DUPLICATE_PARAMETER"
	// AcceptReasonWeight: the value of "q" is no qvalue, 0 to 1 with up to three decimal digits: a
	// quoted value, or a token it does not spell. The index is the first character the grammar does
	// not admit where it stands: the quote, the "e" of "1e0", the "4" of "0.1234".
	AcceptReasonWeight AcceptReason = "WEIGHT"
)

// An AcceptSyntaxError is the refusal of a text that is no Accept field, or no media range. It
// holds nothing of the text, and its message quotes none of it, so it is safe to log.
type AcceptSyntaxError struct {
	// Reason is why the text is refused.
	Reason AcceptReason
	// Index counts bytes from the start of the text given, into the whole field.
	Index int
}

var acceptMessages = map[AcceptReason]string{
	AcceptReasonNoSlash:            `a media range with no "/"`,
	AcceptReasonTypeLength:         "a media range whose type is empty or longer than 127 characters",
	AcceptReasonTypeCharacter:      "a character that the type of a media range may not hold",
	AcceptReasonSubtypeLength:      "a media range whose subtype is empty or longer than 127 characters",
	AcceptReasonSubtypeCharacter:   "a character that the subtype of a media range may not hold",
	AcceptReasonTrailingWhitespace: `spaces or tabs end the text after no ";"`,
	AcceptReasonSeparator:          `a character other than ";" where a ";", a "," or the end belongs`,
	AcceptReasonParameterName:      `a parameter that is not a name followed by "="`,
	AcceptReasonUnclosedQuote:      "a quoted value with no closing quote",
	AcceptReasonQuotedPair:         `a "\" that no tab, space or visible ASCII character follows`,
	AcceptReasonQuotedCharacter:    "a character that a quoted value may not hold",
	AcceptReasonNoValue:            `a "=" followed by neither a quoted value nor a token character`,
	AcceptReasonDuplicateParameter: "a parameter named as an earlier one is",
	AcceptReasonWeight:             "a weight that is not 0 to 1 with up to three decimal digits",
}

// Error says what is wrong and where, and quotes none of the text.
func (e *AcceptSyntaxError) Error() string {
	what, ok := acceptMessages[e.Reason]
	if !ok {
		what = string(e.Reason)
	}
	return "httpfield: not an Accept: " + what + ", at byte " + strconv.Itoa(e.Index)
}

// An AcceptConstraint is an option that an Accept's text breaks. Its text is the name of the
// option's field in [AcceptOptions]. A later version may add one.
type AcceptConstraint string

const (
	// AcceptConstraintMinLength: the text holds fewer code points than MinLength.
	AcceptConstraintMinLength AcceptConstraint = "MinLength"
	// AcceptConstraintMaxLength: the text holds more code points than MaxLength, or than 1,024
	// where MaxLength is not set.
	AcceptConstraintMaxLength AcceptConstraint = "MaxLength"
)

// An AcceptConstraintError is the refusal of a text by its length, judged before the text is
// parsed. It holds nothing of the text, so it is safe to log.
type AcceptConstraintError struct {
	// Constraint is the option that is broken.
	Constraint AcceptConstraint
	// Count is the length in code points of the text judged: of a read, the text or the range read;
	// of a write, the text it would have written. A refused read counts the text whole once it is
	// refused, though its judgement read no more than the bound needed.
	Count int64
	// Bound is the MinLength or the MaxLength, in code points, that the text was held to.
	Bound int64
}

// Error names the option that is broken, and its figure.
func (e *AcceptConstraintError) Error() string {
	switch e.Constraint {
	case AcceptConstraintMinLength:
		return "httpfield: the text is shorter than MinLength, which is " + strconv.FormatInt(e.Bound, 10) +
			" code points"
	case AcceptConstraintMaxLength:
		return "httpfield: the text is longer than MaxLength, which is " + strconv.FormatInt(e.Bound, 10) +
			" code points"
	}
	return "httpfield: the text breaks " + string(e.Constraint)
}

// An AcceptParserError is a refusal of a read or a write of an [AcceptFormat]: an
// [*AcceptSyntaxError] or an [*AcceptConstraintError], and no other type implements it. A later
// version may add a kind of refusal, so a type switch over one has a default.
type AcceptParserError interface {
	error
	acceptParserError()
}

func (*AcceptSyntaxError) acceptParserError()     {}
func (*AcceptConstraintError) acceptParserError() {}
