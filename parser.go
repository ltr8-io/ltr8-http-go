package httpfield

import (
	"fmt"
	"strings"

	"ltr8.io/unicode-units"
)

const (
	// The default and the greatest maximum length, in code points of the text. They are the
	// library's, and no standard's: RFC 9110 bounds no field value, and RFC 6838 only a name.
	defaultMaxLength = 1024
	maxLengthBound   = 8 * defaultMaxLength
)

// A MediaTypeParserOptions holds the options of a [MediaTypeParser]. An option is unset where it
// is nil, since 0 and false are values a caller sets.
type MediaTypeParserOptions struct {
	// MinLength admits a text of at least this many code points, 0 or more. Unset admits any
	// length.
	MinLength *int
	// MaxLength admits a text of at most this many code points, 1 to 8,192. Unset is 1,024. A text
	// is judged by its length before any of it is read. Each ill-formed subpart of UTF-8 is one.
	MaxLength *int
	// AllowParameters, where false, admits a media type with no parameter alone. A text such as
	// "text/plain;" holds none. Unset is true.
	AllowParameters *bool
	// Types admits a media type whose type is one of these names, compared without ASCII case.
	// Each is a restricted-name. Unset is nil, and a list that is empty and not nil admits
	// nothing, so no parser is made.
	Types []string
	// Suffixes admits a media type whose subtype is one of these names, or ends in "+" and one of
	// them, compared without ASCII case. Each is a restricted-name that holds no "+". A list that
	// is empty and not nil admits nothing.
	Suffixes []string
}

// A MediaTypeParser reads a media type as [ParseMediaType] does, and holds the text to the options
// that made it. It changes nothing that a read uses, so any number of goroutines may use one.
//
// The zero MediaTypeParser is the one that [NewMediaTypeParser] makes of no option: it reads any
// media type of at most 1,024 code points. It is also the value beside the error of options that
// make no parser, so a caller who ignores that error has no option at all.
type MediaTypeParser struct {
	min, max int // max is 0 where it is unset, which no caller can set.
	noParams bool
	types    map[string]struct{}
	suffixes map[string]struct{}
}

// NewMediaTypeParser makes a parser of the options. It refuses options that admit no text, with an
// error that quotes none of the options' names:
//
//   - a MinLength below 0;
//   - a MaxLength below 1 or above 8,192;
//   - a MinLength above the MaxLength, which is 1,024 where it is not set;
//   - a Types or a Suffixes that is empty and not nil;
//   - a Types name that is no restricted-name, or a Suffixes name that is none or holds a "+".
//
// The parser keeps its own copy of the lists, so that a caller who changes a list afterwards
// changes nothing. The MediaTypeParser beside an error is the zero one, which admits every media
// type up to 1,024 code points, so the error is never to be ignored.
func NewMediaTypeParser(options MediaTypeParserOptions) (MediaTypeParser, error) {
	var p MediaTypeParser
	if m := options.MinLength; m != nil {
		if *m < 0 {
			return MediaTypeParser{}, fmt.Errorf("httpfield: MinLength is %d, below 0", *m)
		}
		p.min = *m
	}
	max := defaultMaxLength
	if m := options.MaxLength; m != nil {
		if *m < 1 || *m > maxLengthBound {
			return MediaTypeParser{}, fmt.Errorf("httpfield: MaxLength is %d, outside 1 to %d", *m, maxLengthBound)
		}
		max, p.max = *m, *m
	}
	if p.min > max {
		return MediaTypeParser{}, fmt.Errorf("httpfield: MinLength is %d, above the MaxLength, %d", p.min, max)
	}
	p.noParams = options.AllowParameters != nil && !*options.AllowParameters
	var err error
	if p.types, err = nameSet("Types", options.Types, false); err != nil {
		return MediaTypeParser{}, err
	}
	if p.suffixes, err = nameSet("Suffixes", options.Suffixes, true); err != nil {
		return MediaTypeParser{}, err
	}
	return p, nil
}

// nameSet makes the set of the names of a list, in lower case. A name is its own copy.
func nameSet(option string, names []string, suffixes bool) (map[string]struct{}, error) {
	if names == nil {
		return nil, nil
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("httpfield: %s is empty, and admits nothing", option)
	}
	set := make(map[string]struct{}, len(names))
	for i, name := range names {
		if !ValidMediaTypeName(name) {
			return nil, fmt.Errorf("httpfield: %s[%d] is not a restricted-name", option, i)
		}
		if suffixes && strings.IndexByte(name, '+') >= 0 {
			return nil, fmt.Errorf("httpfield: %s[%d] holds a +", option, i)
		}
		set[strings.ToLower(strings.Clone(name))] = struct{}{}
	}
	return set, nil
}

// ValidMediaTypeName reports whether text is a restricted-name, RFC 6838 section 4.2: 1 to 127
// characters, the first a letter or a digit and each other a letter, a digit or one of
// "! # $ & - ^ _ . +". Every character is ASCII, so text with any other octet is none, whether or
// not it is UTF-8.
func ValidMediaTypeName(text string) bool {
	if len(text) == 0 || len(text) > maxName {
		return false
	}
	_, reason := nameOf(text)
	return reason == ""
}

func nameOf(text string) (int, MediaTypeReason) {
	reason, index := scanName(text, 0, len(text), MediaTypeReasonTypeLength, MediaTypeReasonTypeCharacter)
	return index, reason
}

var plain MediaTypeParser

// ParseMediaType reads a media type as RFC 9110 section 8.3.1 writes it, with the type and the
// subtype as RFC 6838 section 4.2's restricted-names: the first "/" ends the type, and the
// subtype runs to the first ";", space, tab or the end. Parameters are
// *( OWS ";" OWS [ parameter ] ), so an empty one is read and ignored, and a parameter's value is
// a token or a quoted string without obs-text. A parameter named twice, a media range such as
// "*/*" and a text of more than 1,024 code points are refused. [NewMediaTypeParser] raises the
// length to 8,192, and sets other options.
//
// A refusal is a [*MediaTypeSyntaxError] or a [*MediaTypeConstraintError], and the value beside it
// is the zero MediaType. The text is read as the octets that it holds, whether or not they are
// UTF-8, and an index counts them.
func ParseMediaType(text string) (MediaType, error) { return plain.Parse(text) }

// ValidMediaType reports whether [ParseMediaType] reads text. It makes nothing and allocates
// nothing.
func ValidMediaType(text string) bool { return plain.Valid(text) }

func (p MediaTypeParser) maxLength() int {
	if p.max == 0 {
		return defaultMaxLength
	}
	return p.max
}

// length judges the length of a text in code points, by ltr8-unicode-units, which reads no more of
// the text than the answer needs: a text that its octets settle is not read. Each ill-formed
// subpart of UTF-8 is one code point.
// It answers the option broken, the limit in code points that the option set, and whether one is.
func (p MediaTypeParser) length(text string) (MediaTypeConstraint, int, bool) {
	switch {
	case p.min > 0 && units.ShorterThanCodePoints(text, int64(p.min)):
		return MediaTypeConstraintMinLength, p.min, true
	case units.LongerThanCodePoints(text, int64(p.maxLength())):
		return MediaTypeConstraintMaxLength, p.maxLength(), true
	}
	return "", 0, false
}

// Parse reads text as [ParseMediaType] does, under the options. A text whose length breaks one is
// refused first, for that and before any of it is read, with a [*MediaTypeConstraintError]. A text
// that is no media type is refused with a [*MediaTypeSyntaxError]. A media type that an option
// refuses is refused with a [*MediaTypeConstraintError], in the order AllowParameters, Types and
// Suffixes. The value beside an error is the zero one.
func (p MediaTypeParser) Parse(text string) (MediaType, error) {
	if c, limit, bad := p.length(text); bad {
		return MediaType{}, &MediaTypeConstraintError{Constraint: c, Bound: limit}
	}
	sh, reason, index := judge(text)
	if reason != "" {
		return MediaType{}, &MediaTypeSyntaxError{Reason: reason, Index: index}
	}
	if c, bad := p.violation(text[:sh.slash], text[sh.slash+1:sh.subEnd], sh.parameters); bad {
		return MediaType{}, &MediaTypeConstraintError{Constraint: c, Bound: -1}
	}
	return build(text, sh), nil
}

// Valid reports whether [MediaTypeParser.Parse] reads text. It makes nothing and allocates nothing,
// for a text that is refused as for one that is read.
func (p MediaTypeParser) Valid(text string) bool {
	if _, _, bad := p.length(text); bad {
		return false
	}
	sh, reason, _ := judge(text)
	if reason != "" {
		return false
	}
	_, bad := p.violation(text[:sh.slash], text[sh.slash+1:sh.subEnd], sh.parameters)
	return !bad
}

// Violation answers the first option in the order AllowParameters, Types and Suffixes that the
// media type breaks, and whether it breaks one. It judges the media type alone and never a length,
// which is the text's. It allocates nothing.
func (p MediaTypeParser) Violation(m MediaType) (MediaTypeConstraint, bool) {
	return p.violation(m.Type(), m.Subtype(), len(m.params))
}

// violation judges the type and the subtype of a media type, in any case, and the number of its
// parameters.
func (p MediaTypeParser) violation(typ, sub string, parameters int) (MediaTypeConstraint, bool) {
	switch {
	case p.noParams && parameters > 0:
		return MediaTypeConstraintAllowParameters, true
	case p.types != nil && !inSet(p.types, typ):
		return MediaTypeConstraintTypes, true
	case p.suffixes != nil:
		// A name of Suffixes holds no "+", so the subtype is one of them, or ends in "+" and one of
		// them, exactly where what follows its last "+", or all of it, is one.
		if i := strings.LastIndexByte(sub, '+'); i >= 0 {
			sub = sub[i+1:]
		}
		if !inSet(p.suffixes, sub) {
			return MediaTypeConstraintSuffixes, true
		}
	}
	return "", false
}

// inSet reports whether name, in lower case, is in set. The name is folded into a buffer on the
// stack, and a lookup by a string made of bytes allocates nothing.
func inSet(set map[string]struct{}, name string) bool {
	if len(name) > maxName {
		return false
	}
	var buf [maxName]byte
	for i := 0; i < len(name); i++ {
		buf[i] = fold(name[i])
	}
	_, ok := set[string(buf[:len(name)])]
	return ok
}
