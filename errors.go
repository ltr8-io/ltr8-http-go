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
	// whatever they are. It is -1 for [MediaTypeReasonNoSlash], which names no position.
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
	// MediaTypeConstraintAllowParameters: AllowParameters is false, and the media type has a
	// parameter.
	MediaTypeConstraintAllowParameters MediaTypeConstraint = "AllowParameters"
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
	// Bound is the MinLength or the MaxLength, in code points, that a length refusal held the text
	// to, and -1 where the constraint has none. It is the option's figure and nothing of the text.
	// A caller that builds the error sets Bound, since Go's zero value is 0, and -1 means none.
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
	case MediaTypeConstraintAllowParameters:
		return "httpfield: the media type holds a parameter, and AllowParameters is false"
	case MediaTypeConstraintTypes:
		return "httpfield: the type of the media type is none of Types"
	case MediaTypeConstraintSuffixes:
		return "httpfield: the subtype of the media type is none of Suffixes, and has none of them as its suffix"
	}
	return "httpfield: the text breaks " + string(e.Constraint)
}
