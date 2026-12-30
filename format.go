package httpfield

import (
	"fmt"
	"slices"
	"strings"
)

const (
	// The default and the greatest maximum length, in code points of the text. They are the
	// library's, and no standard's: RFC 9110 bounds no field value, and RFC 6838 only a name.
	defaultMaxLength = 1024
	maxLengthBound   = 8 * defaultMaxLength
)

// MediaTypeOptions are what a [MediaTypeFormat] is made of: the length of a text in code points,
// the options on the media type, and the two refusals. The zero MediaTypeOptions are the
// standard's reading with the library's errors, which is [StandardMediaType]. A length is unset
// where it is nil, since 0 is a value a caller sets; a caller writes one as new(int64(8192)).
type MediaTypeOptions struct {
	// MinLength admits a text of at least this many code points, 0 or more. Unset admits any
	// length.
	MinLength *int64
	// MaxLength admits a text of at most this many code points, 1 to 8,192. Unset is 1,024. A text
	// is judged by its length before it is parsed. Each ill-formed subpart of UTF-8 is one.
	MaxLength *int64
	// RefuseParameters, where true, admits a media type with no parameter alone, and refuses one
	// with a parameter as its syntax, for [MediaTypeReasonParameter] at the parameter's first
	// character. A text such as "text/plain;" or "text/plain; ;" holds none. False is the
	// standard's reading.
	RefuseParameters bool
	// Types admits a media type whose type is one of these names, compared without ASCII case.
	// Each is a restricted-name. Unset is nil, and a list that is empty and not nil admits
	// nothing, so no format is made.
	Types []string
	// Suffixes admits a media type whose subtype is one of these names, or ends in "+" and one of
	// them, compared without ASCII case. Each is a restricted-name that holds no "+". A list that
	// is empty and not nil admits nothing.
	Suffixes []string
	// ReadRefusal makes the error that a refused read returns. Where it is nil a read returns the
	// library's own, a [*MediaTypeSyntaxError] or a [*MediaTypeConstraintError]. A typed nil
	// pointer in it is the caller's refusal and is called, as Go calls a method of a nil pointer.
	ReadRefusal MediaTypeReadRefusal
	// WriteRefusal makes the error that a refused write returns. Where it is nil a write returns
	// the library's own, a [*MediaTypeSyntaxError] or a [*MediaTypeConstraintError]. A typed nil
	// pointer in it is the caller's refusal and is called, as Go calls a method of a nil pointer.
	WriteRefusal MediaTypeWriteRefusal
}

// A MediaTypeFormat reads a text to a [MediaType], and writes one, under the options it was made
// of. It is immutable and keeps nothing of what it reads or writes, so any number of goroutines may
// share one, as they may share its refusals: the library's own are safe.
//
// [NewMediaTypeFormat] makes one, and [StandardMediaType] is the one of no option. The zero
// MediaTypeFormat is none that a caller made, and panics where it is used. Two MediaTypeFormats
// cannot be compared with ==, which does not compile, since formats made from different options
// may admit the same texts; two *MediaTypeFormat are equal where they are the same format.
type MediaTypeFormat struct {
	// Formats made from different options may admit the same texts, and == would tell them apart.
	_ [0]func()

	made     bool
	min, max int64
	noParams bool
	// Each nil where it is unset: the list as given, and the set of its names in lower case.
	types, suffixes    []string
	typeSet, suffixSet map[string]struct{}
	read               MediaTypeReadRefusal
	write              MediaTypeWriteRefusal
}

// StandardMediaType is the format of no option: RFC 9110 section 8.3.1 with the names of RFC 6838,
// a length of 1,024 code points at most, and the library's errors.
var StandardMediaType = mustMediaTypeFormat(MediaTypeOptions{})

func mustMediaTypeFormat(o MediaTypeOptions) *MediaTypeFormat {
	f, err := NewMediaTypeFormat(o)
	if err != nil {
		panic(err)
	}
	return f
}

// NewMediaTypeFormat makes the format of the options. It refuses options that admit no text, with
// an error that is neither of the errors of a text:
//
//   - a MinLength below 0;
//   - a MaxLength below 1 or above 8,192;
//   - a MinLength above the MaxLength, which is 1,024 where it is not set;
//   - a Types or a Suffixes that is empty and not nil;
//   - a Types name that is no restricted-name, or a Suffixes name that is none or holds a "+".
//
// The format keeps its own copy of the lists, and none of the caller's pointers, so that a caller
// who changes a list afterwards changes nothing. Beside an error it is nil.
func NewMediaTypeFormat(o MediaTypeOptions) (*MediaTypeFormat, error) {
	f := &MediaTypeFormat{made: true, max: defaultMaxLength, read: o.ReadRefusal, write: o.WriteRefusal}
	if m := o.MinLength; m != nil {
		if *m < 0 {
			return nil, fmt.Errorf("httpfield: MinLength is %d, below 0", *m)
		}
		f.min = *m
	}
	if m := o.MaxLength; m != nil {
		if *m < 1 || *m > maxLengthBound {
			return nil, fmt.Errorf("httpfield: MaxLength is %d, outside 1 to %d", *m, maxLengthBound)
		}
		f.max = *m
	}
	if f.min > f.max {
		return nil, fmt.Errorf("httpfield: MinLength is %d, above the MaxLength, %d", f.min, f.max)
	}
	f.noParams = o.RefuseParameters
	var err error
	if f.typeSet, err = nameSet("Types", o.Types, false); err != nil {
		return nil, err
	}
	if f.suffixSet, err = nameSet("Suffixes", o.Suffixes, true); err != nil {
		return nil, err
	}
	f.types, f.suffixes = clonedNames(o.Types), clonedNames(o.Suffixes)
	return f, nil
}

// clonedNames is a list of the caller's own, each name its own copy, and nil where it is nil.
func clonedNames(names []string) []string {
	if names == nil {
		return nil
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = strings.Clone(name)
	}
	return out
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

// MinLength answers the least length of a text in code points, 0 where none was given.
func (f *MediaTypeFormat) MinLength() int64 {
	f.check()
	return f.min
}

// MaxLength answers the greatest length of a text in code points: the one given, or 1,024.
func (f *MediaTypeFormat) MaxLength() int64 {
	f.check()
	return f.max
}

// RefuseParameters answers whether a media type with a parameter is refused: false unless it was
// given true.
func (f *MediaTypeFormat) RefuseParameters() bool {
	f.check()
	return f.noParams
}

// Types answers the types admitted, as they were given, and false where none was given and every
// type is admitted. The list is the caller's own copy.
func (f *MediaTypeFormat) Types() ([]string, bool) {
	f.check()
	return slices.Clone(f.types), f.types != nil
}

// Suffixes answers the suffixes admitted, as they were given, and false where none was given and
// every subtype is admitted. The list is the caller's own copy.
func (f *MediaTypeFormat) Suffixes() ([]string, bool) {
	f.check()
	return slices.Clone(f.suffixes), f.suffixes != nil
}

func (f *MediaTypeFormat) check() {
	if !f.made {
		panic("httpfield: the zero MediaTypeFormat reads and writes nothing; NewMediaTypeFormat makes one")
	}
}

// ValidMediaTypeName reports whether text is a restricted-name, RFC 6838 section 4.2: 1 to 127
// characters, the first a letter or a digit and each other a letter, a digit or one of
// "! # $ & - ^ _ . +". Every character is ASCII, so text with any other octet is none, whether or
// not it is UTF-8.
func ValidMediaTypeName(text string) bool {
	if len(text) == 0 || len(text) > maxName {
		return false
	}
	reason, _ := scanName(text, 0, len(text), MediaTypeReasonTypeLength, MediaTypeReasonTypeCharacter)
	return reason == ""
}

// A MediaTypeReadRefusal makes the error that a refused read of a [MediaTypeFormat] returns, and
// the read returns it as it is. A format is made with one, or with nil for the library's own. A
// method is called only where a read refuses: never by a TryParse or a Valid. Each is handed the
// very string the read was given, the same string, and the range read; a read of a []byte hands
// the array up to the range's end as a new string, made for the call alone, whose every byte is
// the array's. Then the format that refused, and why. An error answered must not be nil: a nil one
// panics.
type MediaTypeReadRefusal interface {
	// Syntax is the error for text[from:to], which is no media type: why, and where, as a byte
	// index into text, counted from its start and not from from, or -1 where the reason names no
	// position.
	Syntax(text string, from, to int, f *MediaTypeFormat, reason MediaTypeReason, index int) error
	// Length is the error for text[from:to], whose length in code points the constraint,
	// MinLength or MaxLength, refuses. It is judged before anything else of the text, which may be
	// no media type. The count is the length of the range, counted for the call alone; the bound
	// is the format's MinLength or MaxLength, which the constraint names.
	Length(text string, from, to int, f *MediaTypeFormat, constraint MediaTypeConstraint, count, bound int64) error
	// Constraint is the error for text[from:to], a media type whose type is text[from:slash] and
	// whose subtype is text[slash+1:subtypeEnd], which breaks the constraint: the first of Types
	// and Suffixes it breaks, and never a length.
	Constraint(text string, from, to int, f *MediaTypeFormat, constraint MediaTypeConstraint, slash, subtypeEnd int) error
}

// A MediaTypeWriteRefusal makes the error that a refused write of a [MediaTypeFormat] returns, and
// the write returns it as it is, with the destination unchanged. A format is made with one, or
// with nil for the library's own. A method is called only where a write refuses: never by a
// Writable. Each is handed text and never the value, then the format that refused, and why. An
// error answered must not be nil: a nil one panics.
type MediaTypeWriteRefusal interface {
	// Syntax is the error for text, which the format's read refuses for the reason at the byte
	// index into text, counted from its start, or -1. Of [MediaTypeFormat.AppendString] it is the
	// caller's own string, and of [MediaTypeFormat.AppendParts] the range of the parts. Of
	// [MediaTypeFormat.Append] it is the canonical text, which the read refuses as the write does:
	// the empty text of the zero MediaType, which is no media type, for [MediaTypeReasonNoSlash] at
	// -1, or the text of a media type with a parameter under RefuseParameters, for
	// [MediaTypeReasonParameter] at its first parameter's first character.
	Syntax(text string, f *MediaTypeFormat, reason MediaTypeReason, index int) error
	// Length is the error for a write whose text the constraint, MinLength or MaxLength, refuses,
	// of any write. It is handed no text: the count is the length in code points of the text the
	// write would append, and the bound the format's MinLength or MaxLength.
	Length(f *MediaTypeFormat, constraint MediaTypeConstraint, count, bound int64) error
	// Constraint is the error for text, a media type whose type is text[:slash] and whose subtype
	// ends at subtypeEnd, which breaks the constraint: Types or Suffixes. The text
	// is the caller's of AppendString and AppendParts, and the canonical text of Append.
	Constraint(text string, f *MediaTypeFormat, constraint MediaTypeConstraint, slash, subtypeEnd int) error
}

// judged is why a text is refused, or the shape of one that is read. Beside a constraint the index
// is nothing; beside a reason and in the shape every index is into the text judged.
type judged struct {
	constraint MediaTypeConstraint
	reason     MediaTypeReason
	index      int
	sh         shape
}

func (j judged) ok() bool { return j.constraint == "" && j.reason == "" }

// assess says why a text is refused, in the contract's order: its length in code points first,
// read no further than the answer needs, then its syntax, RefuseParameters with it, then the
// options on the media type.
func assess[T text](f *MediaTypeFormat, part T) judged {
	f.check()
	switch {
	case f.min > 0 && shorterThan(part, f.min):
		return judged{constraint: MediaTypeConstraintMinLength}
	case longerThan(part, f.max):
		return judged{constraint: MediaTypeConstraintMaxLength}
	}
	sh, reason, index := judge(part, f.noParams)
	if reason != "" {
		return judged{reason: reason, index: index}
	}
	if c, bad := violation(f, part[:sh.slash], part[sh.slash+1:sh.subEnd]); bad {
		return judged{constraint: c, sh: sh}
	}
	return judged{sh: sh}
}

// violation judges the type and the subtype of a media type, in any case, by the options Types
// and Suffixes, in that order.
func violation[T text](f *MediaTypeFormat, typ, sub T) (MediaTypeConstraint, bool) {
	switch {
	case f.typeSet != nil && !inSet(f.typeSet, typ):
		return MediaTypeConstraintTypes, true
	case f.suffixSet != nil:
		// A name of Suffixes holds no "+", so the subtype is one of them, or ends in "+" and one of
		// them, exactly where what follows its last "+", or all of it, is one.
		for i := len(sub) - 1; i >= 0; i-- {
			if sub[i] == '+' {
				sub = sub[i+1:]
				break
			}
		}
		if !inSet(f.suffixSet, sub) {
			return MediaTypeConstraintSuffixes, true
		}
	}
	return "", false
}

func (f *MediaTypeFormat) violation(typ, sub string) (MediaTypeConstraint, bool) {
	return violation(f, typ, sub)
}

// inSet reports whether name, in lower case, is in set. The name is folded into a buffer on the
// stack, and a lookup by a string made of bytes allocates nothing.
func inSet[T text](set map[string]struct{}, name T) bool {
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

func (f *MediaTypeFormat) bound(c MediaTypeConstraint) int64 {
	switch c {
	case MediaTypeConstraintMinLength:
		return f.min
	case MediaTypeConstraintMaxLength:
		return f.max
	}
	return -1
}

func isLength(c MediaTypeConstraint) bool {
	return c == MediaTypeConstraintMinLength || c == MediaTypeConstraintMaxLength
}

// shifted is an index of a part, counted from the start of the text it is part of. -1 names no
// position, and stays so.
func shifted(index, from int) int {
	if index < 0 {
		return index
	}
	return from + index
}

// refuseRead makes the error of a read of text[from:to] refused. The library's own is made with
// nothing copied, and a length's counts the range whole, which the judgement did not need to.
func refuseRead[T text](f *MediaTypeFormat, text T, from, to int, j judged) error {
	if f.read == nil {
		switch {
		case isLength(j.constraint):
			return &MediaTypeConstraintError{Constraint: j.constraint, Count: codePoints(text[from:to]),
				Bound: f.bound(j.constraint)}
		case j.constraint != "":
			return &MediaTypeConstraintError{Constraint: j.constraint, Count: -1, Bound: -1}
		}
		return &MediaTypeSyntaxError{Reason: j.reason, Index: shifted(j.index, from)}
	}
	whole := handed(text, to)
	switch {
	case isLength(j.constraint):
		return answered(f.read.Length(whole, from, to, f, j.constraint, codePoints(ranged(text, from, to)),
			f.bound(j.constraint)), "MediaTypeReadRefusal", "Length")
	case j.constraint != "":
		return answered(f.read.Constraint(whole, from, to, f, j.constraint, from+j.sh.slash, from+j.sh.subEnd),
			"MediaTypeReadRefusal", "Constraint")
	}
	return answered(f.read.Syntax(whole, from, to, f, j.reason, shifted(j.index, from)),
		"MediaTypeReadRefusal", "Syntax")
}

// refuseWrite makes the error of a write of text refused, where the write's text is text: the
// caller's own, or the canonical text. count is its length in code points, which a length's
// refusal is handed, and which is not read for any other.
func (f *MediaTypeFormat) refuseWrite(text string, count int64, j judged) error {
	if f.write == nil {
		switch {
		case isLength(j.constraint):
			return &MediaTypeConstraintError{Constraint: j.constraint, Count: count, Bound: f.bound(j.constraint)}
		case j.constraint != "":
			return &MediaTypeConstraintError{Constraint: j.constraint, Count: -1, Bound: -1}
		}
		return &MediaTypeSyntaxError{Reason: j.reason, Index: j.index}
	}
	switch {
	case isLength(j.constraint):
		return answered(f.write.Length(f, j.constraint, count, f.bound(j.constraint)), "MediaTypeWriteRefusal", "Length")
	case j.constraint != "":
		return answered(f.write.Constraint(text, f, j.constraint, j.sh.slash, j.sh.subEnd),
			"MediaTypeWriteRefusal", "Constraint")
	}
	return answered(f.write.Syntax(text, f, j.reason, j.index), "MediaTypeWriteRefusal", "Syntax")
}

func answered(err error, refusal, method string) error {
	if err == nil {
		panic("httpfield: the " + refusal + "'s " + method + " answered a nil error")
	}
	return err
}

func parse[T text](f *MediaTypeFormat, text T, from, to int) (MediaType, error) {
	part := ranged(text, from, to)
	j := assess(f, part)
	if !j.ok() {
		return MediaType{}, refuseRead(f, text, from, to, j)
	}
	return build(part, j.sh), nil
}

func tryParse[T text](f *MediaTypeFormat, text T, from, to int) (MediaType, bool) {
	part := ranged(text, from, to)
	j := assess(f, part)
	if !j.ok() {
		return MediaType{}, false
	}
	return build(part, j.sh), true
}

func parseString[T text](f *MediaTypeFormat, text T, from, to int) (string, error) {
	part := ranged(text, from, to)
	if j := assess(f, part); !j.ok() {
		return "", refuseRead(f, text, from, to, j)
	}
	return stringOf(part), nil
}

func tryParseString[T text](f *MediaTypeFormat, text T, from, to int) (string, bool) {
	part := ranged(text, from, to)
	if !assess(f, part).ok() {
		return "", false
	}
	return stringOf(part), true
}

// Parse reads text as RFC 9110 section 8.3.1 writes a media type, with the type and the subtype as
// RFC 6838 section 4.2's restricted-names: the first "/" ends the type, and the subtype runs to the
// first ";", space, tab or the end. Parameters are *( OWS ";" OWS [ parameter ] ), so an empty one
// is read and ignored, and a parameter's value is a token or a quoted string without obs-text. A
// parameter named twice and a media range such as "*/*" are refused.
//
// A text whose length breaks MinLength or MaxLength is refused first, before any of it is parsed;
// then a text that is no media type, for the first fault in the contract's order, a parameter
// under RefuseParameters among them; then a media type that an option refuses, in the order Types
// and Suffixes. The refusal is the
// format's MediaTypeReadRefusal's, by default a [*MediaTypeConstraintError] or a
// [*MediaTypeSyntaxError], and the value beside it is the zero MediaType. The text is read as the
// octets that it holds, whether or not they are UTF-8, and an index counts them.
func (f *MediaTypeFormat) Parse(text string) (MediaType, error) { return parse(f, text, 0, len(text)) }

// ParseRange reads text[from:to] as [MediaTypeFormat.Parse] reads a text. An index of a refusal
// counts from the start of text, and not from from. A range out of order or past len(text) panics,
// with the library's message.
func (f *MediaTypeFormat) ParseRange(text string, from, to int) (MediaType, error) {
	return parse(f, text, from, to)
}

// ParseBytes reads text[from:to] as [MediaTypeFormat.Parse] reads a text. It judges the octets
// where they are, and copies them into the media type it answers. An index counts octets from the
// start of text. A range out of order or past len(text) panics, though it be within cap(text).
func (f *MediaTypeFormat) ParseBytes(text []byte, from, to int) (MediaType, error) {
	return parse(f, text, from, to)
}

// TryParse reads text as [MediaTypeFormat.Parse] does, and answers false where Parse refuses, with
// the zero MediaType. It calls no refusal and makes no error.
func (f *MediaTypeFormat) TryParse(text string) (MediaType, bool) {
	return tryParse(f, text, 0, len(text))
}

// TryParseRange reads text[from:to] as [MediaTypeFormat.ParseRange] does, and answers false where
// it refuses.
func (f *MediaTypeFormat) TryParseRange(text string, from, to int) (MediaType, bool) {
	return tryParse(f, text, from, to)
}

// TryParseBytes reads text[from:to] as [MediaTypeFormat.ParseBytes] does, and answers false where
// it refuses.
func (f *MediaTypeFormat) TryParseBytes(text []byte, from, to int) (MediaType, bool) {
	return tryParse(f, text, from, to)
}

// ParseString reads text as [MediaTypeFormat.Parse] does, judged by every option alike, and answers
// the text as it was given, the same string. It is not the canonical text.
func (f *MediaTypeFormat) ParseString(text string) (string, error) {
	return parseString(f, text, 0, len(text))
}

// ParseStringRange reads text[from:to] as [MediaTypeFormat.ParseString] does, and answers that
// slice of the text.
func (f *MediaTypeFormat) ParseStringRange(text string, from, to int) (string, error) {
	return parseString(f, text, from, to)
}

// ParseStringBytes reads text[from:to] as [MediaTypeFormat.ParseString] does, and answers its
// octets as a new string.
func (f *MediaTypeFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseString(f, text, from, to)
}

// TryParseString reads text as [MediaTypeFormat.ParseString] does, and answers false where it
// refuses.
func (f *MediaTypeFormat) TryParseString(text string) (string, bool) {
	return tryParseString(f, text, 0, len(text))
}

// TryParseStringRange reads text[from:to] as [MediaTypeFormat.ParseStringRange] does, and answers
// false where it refuses.
func (f *MediaTypeFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseString(f, text, from, to)
}

// TryParseStringBytes reads text[from:to] as [MediaTypeFormat.ParseStringBytes] does, and answers
// false where it refuses.
func (f *MediaTypeFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseString(f, text, from, to)
}

// Valid reports whether [MediaTypeFormat.Parse] reads text. It makes nothing, allocates nothing,
// and calls no refusal, for a text that is refused as for one that is read.
func (f *MediaTypeFormat) Valid(text string) bool { return assess(f, text).ok() }

// ValidRange reports whether [MediaTypeFormat.ParseRange] reads text[from:to].
func (f *MediaTypeFormat) ValidRange(text string, from, to int) bool {
	return assess(f, ranged(text, from, to)).ok()
}

// ValidBytes reports whether [MediaTypeFormat.ParseBytes] reads text[from:to].
func (f *MediaTypeFormat) ValidBytes(text []byte, from, to int) bool {
	return assess(f, ranged(text, from, to)).ok()
}

// A MediaTypeValue makes a caller's own value of a media type that a read admits, from the text and
// where its parts stand: its type is text[from:slash], its subtype text[slash+1:subtypeEnd], and
// its parameters, where it has any, text[subtypeEnd:to]. The parts are those that
// [MediaTypeFormat.AppendParts] writes.
type MediaTypeValue[V any] func(text string, from, to, slash, subtypeEnd int) V

func parseValue[T text, V any](f *MediaTypeFormat, text T, from, to int, value MediaTypeValue[V]) (V, judged) {
	if value == nil {
		panic("httpfield: the value function is nil")
	}
	part := ranged(text, from, to)
	j := assess(f, part)
	if !j.ok() {
		var zero V
		return zero, j
	}
	if s, ok := any(text).(string); ok {
		return value(s, from, to, from+j.sh.slash, from+j.sh.subEnd), j
	}
	s := stringOf(part)
	return value(s, 0, len(s), j.sh.slash, j.sh.subEnd), j
}

func readValue[T text, V any](f *MediaTypeFormat, text T, from, to int, value MediaTypeValue[V]) (V, error) {
	v, j := parseValue(f, text, from, to, value)
	if !j.ok() {
		return v, refuseRead(f, text, from, to, j)
	}
	return v, nil
}

// ParseMediaTypeValue reads text as [MediaTypeFormat.Parse] does, and answers what value makes of
// it, with no MediaType made: value is called once, only once the whole text and the options are
// judged, and never for a text refused, with the very text given and where its parts stand. What
// it answers is the read's. Beside a refusal the value is V's zero. A nil value panics.
func ParseMediaTypeValue[V any](f *MediaTypeFormat, text string, value MediaTypeValue[V]) (V, error) {
	return readValue(f, text, 0, len(text), value)
}

// ParseMediaTypeValueRange reads text[from:to] as [ParseMediaTypeValue] reads a text: value is
// handed the very text, and the positions of the parts in it, from its start.
func ParseMediaTypeValueRange[V any](f *MediaTypeFormat, text string, from, to int, value MediaTypeValue[V]) (V, error) {
	return readValue(f, text, from, to, value)
}

// ParseMediaTypeValueBytes reads text[from:to] as [ParseMediaTypeValue] reads a text. The octets of
// the range are copied once, to a new string, and value is handed that string, 0, its length and
// the positions of the parts in it. A refusal's index counts octets from the start of text.
func ParseMediaTypeValueBytes[V any](f *MediaTypeFormat, text []byte, from, to int, value MediaTypeValue[V]) (V, error) {
	return readValue(f, text, from, to, value)
}

// TryParseMediaTypeValue reads text as [ParseMediaTypeValue] does, and answers false where it
// refuses, never calling value then.
func TryParseMediaTypeValue[V any](f *MediaTypeFormat, text string, value MediaTypeValue[V]) (V, bool) {
	v, j := parseValue(f, text, 0, len(text), value)
	return v, j.ok()
}

// TryParseMediaTypeValueRange reads text[from:to] as [ParseMediaTypeValueRange] does, and answers
// false where it refuses.
func TryParseMediaTypeValueRange[V any](f *MediaTypeFormat, text string, from, to int, value MediaTypeValue[V]) (V, bool) {
	v, j := parseValue(f, text, from, to, value)
	return v, j.ok()
}

// TryParseMediaTypeValueBytes reads text[from:to] as [ParseMediaTypeValueBytes] does, and answers
// false where it refuses.
func TryParseMediaTypeValueBytes[V any](f *MediaTypeFormat, text []byte, from, to int, value MediaTypeValue[V]) (V, bool) {
	v, j := parseValue(f, text, from, to, value)
	return v, j.ok()
}

// assessValue judges the write of a media type, its canonical text of n code points, as a read of
// that text would judge it: its length, then the zero MediaType, whose text is empty and no media
// type, then a parameter under RefuseParameters, then the options. Every octet of a canonical text
// is ASCII, so its octets are its code points.
func (f *MediaTypeFormat) assessValue(m MediaType) judged {
	f.check()
	n := int64(len(m.text))
	switch {
	case n < f.min:
		return judged{constraint: MediaTypeConstraintMinLength}
	case n > f.max:
		return judged{constraint: MediaTypeConstraintMaxLength}
	case m.text == "":
		return judged{reason: MediaTypeReasonNoSlash, index: -1}
	case f.noParams && len(m.params) > 0:
		// The read of the canonical text meets its first parameter just after the ";" that ends
		// the subtype, since a canonical text holds no whitespace.
		return judged{reason: MediaTypeReasonParameter, index: m.subEnd + 1}
	}
	sh := shape{slash: m.slash, subEnd: m.subEnd}
	if c, bad := f.violation(m.Type(), m.Subtype()); bad {
		return judged{constraint: c, sh: sh}
	}
	return judged{sh: sh}
}

// Append appends the media type's canonical text, [MediaType.String], to dst, and answers the
// longer slice: the type, "/", the subtype, and each parameter in ascending order of its name, ";",
// the name, "=" and the value as a token where it is one and quoted otherwise, all in lower case
// but the values, charset's apart, with no whitespace. The format's read reads it back to an equal
// media type. The text is judged as that read would judge it: its length first, then its syntax,
// then the options, through the MediaTypeWriteRefusal. A refusal is the one the read of the
// canonical text gives, with its index into that text: the zero MediaType, whose text is the empty
// one, is refused for [MediaTypeReasonNoSlash] at -1, and a media type with a parameter under
// RefuseParameters for [MediaTypeReasonParameter] at its first parameter's first character. A
// refused write answers dst unchanged, with nothing written past its length either, and the
// refusal's error.
//
// A media type that the format reads is one that it writes, for every option but the length: the
// canonical text may be shorter than MinLength, though the text read was not.
func (f *MediaTypeFormat) Append(dst []byte, m MediaType) ([]byte, error) {
	if j := f.assessValue(m); !j.ok() {
		return dst, f.refuseWrite(m.text, int64(len(m.text)), j)
	}
	return append(dst, m.text...), nil
}

// Writable reports whether [MediaTypeFormat.Append] writes the media type. It makes nothing and
// calls no refusal.
func (f *MediaTypeFormat) Writable(m MediaType) bool { return f.assessValue(m).ok() }

// AppendString appends text as it is to dst, where [MediaTypeFormat.ParseString] reads it, and
// refuses it where that read does, through the MediaTypeWriteRefusal: its Length, handed no text,
// or its Syntax or its Constraint, handed the caller's own string. A refused write answers dst
// unchanged.
func (f *MediaTypeFormat) AppendString(dst []byte, text string) ([]byte, error) {
	if j := assess(f, text); !j.ok() {
		var count int64
		if isLength(j.constraint) {
			count = codePoints(text)
		}
		return dst, f.refuseWrite(text, count, j)
	}
	return append(dst, text...), nil
}

// WritableString reports whether [MediaTypeFormat.AppendString] writes text, which is where
// [MediaTypeFormat.Valid] reads it.
func (f *MediaTypeFormat) WritableString(text string) bool { return f.Valid(text) }

// partsAt reports whether a read of text[from:to] finds its "/" at slash and the end of its
// subtype at subtypeEnd, as a [MediaTypeValue] is handed them; slash and subtypeEnd are each to
// where the range holds no "/".
func partsAt(text string, from, to, slash, subtypeEnd int) bool {
	part := ranged(text, from, to)
	at := strings.IndexByte(part, '/')
	if at < 0 {
		return slash == to && subtypeEnd == to
	}
	end := at + 1
	for end < len(part) && part[end] != ';' && !isOWS(part[end]) {
		end++
	}
	return slash == from+at && subtypeEnd == from+end
}

// AppendParts appends text[from:to] as it is to dst, where its type is text[from:slash] and its
// subtype text[slash+1:subtypeEnd]: the parts that a [MediaTypeValue] is handed, which
// [ParseMediaTypeValueRange] reads back to the same text. The range's length is judged first,
// counted no further than the bounds need; then the parts, which must be where a read of the range
// finds them, and a write of parts that are not panics, as no read hands them; then the rest, as a
// read of the range judges it. A caller's refusal is handed the range, text[from:to], with each
// index and each part counted from its start; the library's own [*MediaTypeSyntaxError] counts its
// index from the start of text, as a read of the range does. Where the range holds no "/", slash
// and subtypeEnd are each to, and the write is refused for [MediaTypeReasonNoSlash]. A refused
// write answers dst unchanged. A range out of the text panics.
func (f *MediaTypeFormat) AppendParts(dst []byte, text string, from, to, slash, subtypeEnd int) ([]byte, error) {
	part := ranged(text, from, to)
	f.check()
	if j := f.assessLength(part); !j.ok() {
		return dst, f.refuseWrite(part, codePoints(part), j)
	}
	if !partsAt(text, from, to, slash, subtypeEnd) {
		panic(fmt.Sprintf("httpfield: the text over [%d, %d) has no type over [%d, %d) and subtype over [%d, %d)",
			from, to, from, slash, slash+1, subtypeEnd))
	}
	if j := assess(f, part); !j.ok() {
		if f.write == nil {
			// The library's own error is read by a caller who holds the whole text, as a read's is.
			j.index = shifted(j.index, from)
		}
		return dst, f.refuseWrite(part, 0, j)
	}
	return append(dst, part...), nil
}

func (f *MediaTypeFormat) assessLength(part string) judged {
	switch {
	case f.min > 0 && shorterThan(part, f.min):
		return judged{constraint: MediaTypeConstraintMinLength}
	case longerThan(part, f.max):
		return judged{constraint: MediaTypeConstraintMaxLength}
	}
	return judged{}
}

// WritableParts reports whether [MediaTypeFormat.AppendParts] writes the parts, judged in that
// write's order: false where the range's length is outside the bounds, where slash or subtypeEnd is
// not where a read finds it, or where a read of the range refuses it. It makes nothing, calls no
// refusal, and panics only for a range out of the text.
func (f *MediaTypeFormat) WritableParts(text string, from, to, slash, subtypeEnd int) bool {
	part := ranged(text, from, to)
	f.check()
	return f.assessLength(part).ok() && partsAt(text, from, to, slash, subtypeEnd) && assess(f, part).ok()
}
