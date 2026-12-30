package httpfield

import (
	"fmt"
	"iter"
	"slices"
	"strings"
)

// A MediaRange is one element of an Accept field, RFC 9110 section 12.5.1: "*/*", "type/*" or
// "type/subtype", its parameters, and its weight. It is read by an [AcceptFormat] and by nothing
// else, never changes, and holds nothing of the text it was read from.
//
// The type and the subtype are in lower case, "*" where the range leaves them open, and the
// parameters are a media type's, in ascending order of their names; a parameter named "q", in any
// case, is the weight and none of them. The weight is in thousandths, 0 to 1,000: "q=0.5" is 500,
// and a range with no "q" is 1,000. A MediaRange has no suffix: it is no media type, and is matched
// against one.
//
// The zero MediaRange is none, since no read gives one: its text, type and subtype are empty. ==
// does not compile, and [MediaRange.Equal] is the comparison.
type MediaRange struct {
	text          string
	slash, subEnd int
	params        []param
	weight        int
}

// Type is the type, in lower case, or "*".
func (r MediaRange) Type() string { return r.text[:r.slash] }

// Subtype is the subtype, in lower case, or "*".
func (r MediaRange) Subtype() string {
	if r.text == "" {
		return ""
	}
	return r.text[r.slash+1 : r.subEnd]
}

// Parameters yields each parameter's name, in lower case, and its value, as a media type's do, in
// ascending order of the names. The weight is none of them.
func (r MediaRange) Parameters() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, p := range r.params {
			if !yield(p.name, p.value) {
				return
			}
		}
	}
}

// Parameter is the value of the parameter that name names, in any ASCII case, and whether there is
// one. "q" names none: the weight is [MediaRange.Weight].
func (r MediaRange) Parameter(name string) (string, bool) {
	i, found := slices.BinarySearchFunc(r.params, name, func(p param, name string) int {
		return compareFolded(p.name, name)
	})
	if !found {
		return "", false
	}
	return r.params[i].value, true
}

// Weight is RFC 9110 section 12.4.2's qvalue in thousandths, 0 to 1,000.
func (r MediaRange) Weight() int { return r.weight }

// Matches reports whether the range covers the media type: the type it names, or "*"; the subtype
// it names, or "*"; and each of its parameters, with an equal value. The media type may have
// others. Names compare without ASCII case, and values as the two hold them: a quoted value equal
// to its token, charset's without case, and every other value exactly.
func (r MediaRange) Matches(m MediaType) bool {
	if r.text == "" || m.text == "" {
		return false
	}
	if typ := r.Type(); typ != "*" && typ != m.Type() {
		return false
	}
	if sub := r.Subtype(); sub != "*" && sub != m.Subtype() {
		return false
	}
	for _, p := range r.params {
		if value, ok := m.Parameter(p.name); !ok || value != p.value {
			return false
		}
	}
	return true
}

// precedes reports whether r is more specific than other: by its kind, "type/subtype" over
// "type/*" over "*/*", and then by the number of its parameters.
func (r MediaRange) precedes(other MediaRange) bool {
	if a, b := r.kind(), other.kind(); a != b {
		return a > b
	}
	return len(r.params) > len(other.params)
}

func (r MediaRange) kind() int {
	switch {
	case r.Type() == "*":
		return 0
	case r.Subtype() == "*":
		return 1
	}
	return 2
}

// Equal reports whether r and other are the same range: the same type, subtype, parameters and
// weight, whatever the spelling of the texts they were read from.
func (r MediaRange) Equal(other MediaRange) bool { return r.text == other.text }

// String is the canonical text: as a media type's canonical text is written, "*" as the type or the
// subtype where it is one, then, where the weight is not 1,000, ";q=" and the weight in the fewest
// digits that spell it: "0", "0.5", "0.05", "0.001". It is the value's own text.
func (r MediaRange) String() string { return r.text }

// An Accept is the value of an Accept field, RFC 9110 section 12.5.1: its media ranges, in the
// order the field lists them, two alike both kept. A field of no range, the empty text among them,
// is an Accept of none, by which every media type has the weight 0. It is read by an
// [AcceptFormat] and by nothing else, never changes, and holds nothing of the text it was read
// from. The zero Accept is the Accept of no range. == does not compile, and [Accept.Equal] is the
// comparison.
type Accept struct {
	ranges []MediaRange
}

// Ranges yields the media ranges in the order the field lists them.
func (a Accept) Ranges() iter.Seq[MediaRange] {
	return func(yield func(MediaRange) bool) {
		for _, r := range a.ranges {
			if !yield(r) {
				return
			}
		}
	}
}

// Weight is the weight the field gives the media type, in thousandths, by RFC 9110 section
// 12.5.1: that of the most specific range that matches it, by kind and then by the number of its
// parameters, the first in the field of two alike; and 0 where none matches, by section 12.4.3.
func (a Accept) Weight(m MediaType) int {
	decides, found := MediaRange{}, false
	for _, r := range a.ranges {
		if (!found || r.precedes(decides)) && r.Matches(m) {
			decides, found = r, true
		}
	}
	if !found {
		return 0
	}
	return decides.weight
}

// Equal reports whether a and other hold the same ranges in the same order.
func (a Accept) Equal(other Accept) bool {
	return slices.EqualFunc(a.ranges, other.ranges, MediaRange.Equal)
}

// String is the canonical text: each range's, joined by ", ". The text written reads back to the
// same ranges.
func (a Accept) String() string { return string(a.appendTo(nil)) }

func (a Accept) appendTo(dst []byte) []byte {
	for i, r := range a.ranges {
		if i > 0 {
			dst = append(dst, ", "...)
		}
		dst = append(dst, r.text...)
	}
	return dst
}

func (a Accept) length() int64 {
	if len(a.ranges) == 0 {
		return 0
	}
	n := int64(2 * (len(a.ranges) - 1))
	for _, r := range a.ranges {
		n += int64(len(r.text))
	}
	return n
}

// A rangeShape is what a scan of a text that is a media range finds.
type rangeShape struct {
	slash, subEnd int
	params        parameters
	weight        int
}

// scanRange judges text as one media range, by the order of the contract's section Of accept and
// media-range, and answers a reason and an index into text where it is refused. It allocates
// nothing; the table is as scan's.
func scanRange[T text](text T, table []uint16) (rs rangeShape, reason AcceptReason, index int) {
	n := len(text)
	slash := -1
	for i := 0; i < n; i++ {
		if text[i] == '/' {
			slash = i
			break
		}
	}
	if slash < 0 {
		return rs, AcceptReasonNoSlash, 0
	}
	subEnd := slash + 1
	for subEnd < n && text[subEnd] != ';' && !isOWS(text[subEnd]) {
		subEnd++
	}
	// A star type stands only before a star subtype: "*/html" is no range, and its "*" is no
	// character of a type.
	anySub := subEnd == slash+2 && text[slash+1] == '*'
	anyType := anySub && slash == 1 && text[0] == '*'
	if !anyType {
		if r, i := scanName(text, 0, slash, MediaTypeReasonTypeLength, MediaTypeReasonTypeCharacter); r != "" {
			return rs, AcceptReason(r), i
		}
	}
	if !anySub {
		if r, i := scanName(text, slash+1, subEnd, MediaTypeReasonSubtypeLength, MediaTypeReasonSubtypeCharacter); r != "" {
			return rs, AcceptReason(r), i
		}
	}
	ps, r, i := scanParameters(text, subEnd, table, true, false)
	if r != "" {
		// The reasons of parameters are the media type's, of the same text.
		return rs, AcceptReason(r), i
	}
	rs = rangeShape{slash: slash, subEnd: subEnd, params: ps, weight: 1000}
	if ps.weightName >= 0 {
		w, at := qvalue(text, ps.weightFrom, ps.weightTo)
		if at >= 0 {
			return rs, AcceptReasonWeight, at
		}
		rs.weight = w
	}
	return rs, "", 0
}

// qvalue reads RFC 9110 section 12.4.2's qvalue, ( "0" [ "." 0*3DIGIT ] ) / ( "1" [ "." 0*3("0") ]
// ), from text[from:to], and answers it in thousandths, or the index of the first character the
// grammar does not admit where it stands, and -1 where none.
func qvalue[T text](text T, from, to int) (weight, at int) {
	if from == to || text[from] != '0' && text[from] != '1' {
		return 0, from
	}
	one := text[from] == '1'
	i := from + 1
	if one {
		weight = 1000
	}
	if i == to {
		return weight, -1
	}
	if text[i] != '.' {
		return 0, i
	}
	i++
	top := byte('9')
	if one {
		top = '0'
	}
	for place := 100; place > 0 && i < to; place, i = place/10, i+1 {
		d := text[i]
		if d < '0' || d > top {
			return 0, i
		}
		weight += int(d-'0') * place
	}
	if i != to {
		return 0, i
	}
	return weight, -1
}

// writeWeight writes a weight that is not 1,000 in the fewest digits that spell it.
func writeWeight(b *strings.Builder, weight int) {
	if weight == 0 {
		b.WriteByte('0')
		return
	}
	b.WriteString("0.")
	for place := 100; weight > 0; place /= 10 {
		b.WriteByte(byte('0' + weight/place))
		weight %= place
	}
}

func weightLength(weight int) int {
	switch weight {
	case 1000:
		return 0
	case 0:
		return len(";q=0")
	}
	digits := 3
	for weight%10 == 0 {
		weight /= 10
		digits--
	}
	return len(";q=0.") + digits
}

// buildRange makes the value of a media range that scanRange has passed. As build does, it copies
// octets only where a parameter is read from them.
func buildRange[T text](text T, rs rangeShape) MediaRange {
	var b strings.Builder
	b.Grow(rs.subEnd + rs.params.canonical + weightLength(rs.weight))
	writeFolded(&b, text[:rs.slash])
	b.WriteByte('/')
	writeFolded(&b, text[rs.slash+1:rs.subEnd])
	var params []param
	if rs.params.count > 0 {
		params = appendParameters(&b, stringOf(text), rs.subEnd, rs.params.count, rs.params.weightName)
	}
	if rs.weight != 1000 {
		b.WriteString(";q=")
		writeWeight(&b, rs.weight)
	}
	return MediaRange{text: b.String(), slash: rs.slash, subEnd: rs.subEnd, params: params, weight: rs.weight}
}

// judgeRange scans a media range on a table in this call's frame, sized as judge sizes one.
func judgeRange[T text](text T) (rangeShape, AcceptReason, int) {
	switch n := len(text); {
	case n <= 128:
		return judgeRange128(text)
	case n <= 1024:
		return judgeRange1024(text)
	default:
		return judgeRange8192(text)
	}
}

// As judge128, judge1024 and judge8192 are, and for the same reason, which
// TestTheTablesAreNotInlined holds.
//
//go:noinline
func judgeRange128[T text](text T) (rangeShape, AcceptReason, int) {
	var table [128]uint16
	return scanRange(text, table[:])
}

//go:noinline
func judgeRange1024[T text](text T) (rangeShape, AcceptReason, int) {
	var table [1024]uint16
	return scanRange(text, table[:])
}

//go:noinline
func judgeRange8192[T text](text T) (rangeShape, AcceptReason, int) {
	var table [8192]uint16
	return scanRange(text, table[:])
}

// AcceptOptions are what an [AcceptFormat] is made of: the length of a text in code points and the
// two refusals. The zero AcceptOptions are the standard's reading with the library's errors, which
// is [StandardAccept]. A length is unset where it is nil.
type AcceptOptions struct {
	// MinLength admits a text of at least this many code points, 0 or more. Unset admits any
	// length.
	MinLength *int64
	// MaxLength admits a text of at most this many code points, 1 to 8,192. Unset is 1,024. A text
	// is judged by its length before it is parsed. Each ill-formed subpart of UTF-8 is one.
	MaxLength *int64
	// ReadRefusal makes the error that a refused read returns. Where it is nil a read returns the
	// library's own, an [*AcceptSyntaxError] or an [*AcceptConstraintError]. A typed nil pointer
	// in it is the caller's refusal and is called, as Go calls a method of a nil pointer.
	ReadRefusal AcceptReadRefusal
	// WriteRefusal makes the error that a refused write returns. Where it is nil a write returns
	// the library's own. A typed nil pointer in it is the caller's refusal and is called, as Go
	// calls a method of a nil pointer.
	WriteRefusal AcceptWriteRefusal
}

// An AcceptFormat reads the value of an Accept field to an [Accept], and one element of it to a
// [MediaRange], and writes either, under the options it was made of. It is immutable, and any
// number of goroutines may share one. [NewAcceptFormat] makes one, and [StandardAccept] is the one
// of no option. The zero AcceptFormat is none that a caller made, and panics where it is used.
//
// A field is read by RFC 9110 section 5.6.1's list rule, as [ListElementStart] and
// [ListElementEnd] walk it, and each element as a media range: a media type's grammar, but that the
// type may be "*" before the subtype "*" and the subtype "*" alone, and a parameter "q" is the
// weight. The text is the field's combined value: a caller with several lines joins them with ", ".
// A text whose length the options refuse is refused for that first; then the first element refused
// decides, and within one the first fault from the left, the weight's value last.
type AcceptFormat struct {
	_ [0]func()

	made     bool
	min, max int64
	read     AcceptReadRefusal
	write    AcceptWriteRefusal
}

// StandardAccept is the format of no option: a length of 1,024 code points at most, and the
// library's errors.
var StandardAccept = func() *AcceptFormat {
	f, err := NewAcceptFormat(AcceptOptions{})
	if err != nil {
		panic(err)
	}
	return f
}()

// NewAcceptFormat makes the format of the options. It refuses a MinLength below 0, a MaxLength
// below 1 or above 8,192, and a MinLength above the MaxLength, which is 1,024 where it is not set,
// with an error that is neither of the errors of a text. Beside an error it is nil.
func NewAcceptFormat(o AcceptOptions) (*AcceptFormat, error) {
	f := &AcceptFormat{made: true, max: defaultMaxLength, read: o.ReadRefusal, write: o.WriteRefusal}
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
	return f, nil
}

// MinLength answers the least length of a text in code points, 0 where none was given.
func (f *AcceptFormat) MinLength() int64 {
	f.check()
	return f.min
}

// MaxLength answers the greatest length of a text in code points: the one given, or 1,024.
func (f *AcceptFormat) MaxLength() int64 {
	f.check()
	return f.max
}

func (f *AcceptFormat) check() {
	if !f.made {
		panic("httpfield: the zero AcceptFormat reads and writes nothing; NewAcceptFormat makes one")
	}
}

// An AcceptReadRefusal makes the error that a refused read of an [AcceptFormat] returns, as a
// [MediaTypeReadRefusal] does of a media type: it is handed the very string the read was given, or
// of a read of a []byte the array up to the range's end as a new string, and the range. A nil
// error answered panics.
type AcceptReadRefusal interface {
	// Syntax is the error for text[from:to], which is no Accept or no media range: why, and where,
	// a byte index into text, counted from its start.
	Syntax(text string, from, to int, f *AcceptFormat, reason AcceptReason, index int) error
	// Length is the error for text[from:to], whose length in code points the constraint refuses,
	// judged before anything else of the text. The count is the range's, counted for the call
	// alone; the bound is the format's MinLength or MaxLength.
	Length(text string, from, to int, f *AcceptFormat, constraint AcceptConstraint, count, bound int64) error
}

// An AcceptWriteRefusal makes the error that a refused write of an [AcceptFormat] returns, with the
// destination unchanged. A nil error answered panics.
type AcceptWriteRefusal interface {
	// Syntax is the error for text, which the format's read refuses for the reason at the byte
	// index into text: the caller's own string of [AcceptFormat.AppendString], or the empty text of
	// the zero MediaRange, refused for [AcceptReasonNoSlash] at 0.
	Syntax(text string, f *AcceptFormat, reason AcceptReason, index int) error
	// Length is the error for a write whose text the constraint refuses. It is handed no text: the
	// count is the length in code points of the text the write would append.
	Length(f *AcceptFormat, constraint AcceptConstraint, count, bound int64) error
}

// acceptJudged is why a text is refused, or nothing.
type acceptJudged struct {
	constraint AcceptConstraint
	reason     AcceptReason
	index      int
}

func (j acceptJudged) ok() bool { return j.constraint == "" && j.reason == "" }

func assessAcceptLength[T text](f *AcceptFormat, part T) acceptJudged {
	f.check()
	switch {
	case f.min > 0 && shorterThan(part, f.min):
		return acceptJudged{constraint: AcceptConstraintMinLength}
	case longerThan(part, f.max):
		return acceptJudged{constraint: AcceptConstraintMaxLength}
	}
	return acceptJudged{}
}

// assessField judges text[from:to] as a field, its length first, and answers the number of its
// elements. An index is into text. It allocates nothing, so that a refusal costs its error alone.
func assessField[T text](f *AcceptFormat, text T, from, to int) (acceptJudged, int) {
	if j := assessAcceptLength(f, ranged(text, from, to)); !j.ok() {
		return j, 0
	}
	n := 0
	for start := listElementStart(text, from, to); start < to; n++ {
		end := listElementEnd(text, start, to)
		if _, reason, index := judgeRange(text[start:end]); reason != "" {
			return acceptJudged{reason: reason, index: start + index}, 0
		}
		start = listElementStart(text, end, to)
	}
	return acceptJudged{}, n
}

// assessRange judges text[from:to] as one media range, its length first.
func assessRange[T text](f *AcceptFormat, text T, from, to int) (rangeShape, acceptJudged) {
	if j := assessAcceptLength(f, ranged(text, from, to)); !j.ok() {
		return rangeShape{}, j
	}
	rs, reason, index := judgeRange(text[from:to])
	if reason != "" {
		return rs, acceptJudged{reason: reason, index: from + index}
	}
	return rs, acceptJudged{}
}

func (f *AcceptFormat) bound(c AcceptConstraint) int64 {
	if c == AcceptConstraintMinLength {
		return f.min
	}
	return f.max
}

func refuseAccept[T text](f *AcceptFormat, text T, from, to int, j acceptJudged) error {
	if f.read == nil {
		if j.constraint != "" {
			// The judgement read no more than the bound needed; the error counts the range whole.
			return &AcceptConstraintError{Constraint: j.constraint, Count: codePoints(text[from:to]),
				Bound: f.bound(j.constraint)}
		}
		return &AcceptSyntaxError{Reason: j.reason, Index: j.index}
	}
	whole := handed(text, to)
	if j.constraint != "" {
		return answered(f.read.Length(whole, from, to, f, j.constraint, codePoints(text[from:to]), f.bound(j.constraint)),
			"AcceptReadRefusal", "Length")
	}
	return answered(f.read.Syntax(whole, from, to, f, j.reason, j.index), "AcceptReadRefusal", "Syntax")
}

func (f *AcceptFormat) refuseWrite(text string, count int64, j acceptJudged) error {
	if f.write == nil {
		if j.constraint != "" {
			return &AcceptConstraintError{Constraint: j.constraint, Count: count, Bound: f.bound(j.constraint)}
		}
		return &AcceptSyntaxError{Reason: j.reason, Index: j.index}
	}
	if j.constraint != "" {
		return answered(f.write.Length(f, j.constraint, count, f.bound(j.constraint)), "AcceptWriteRefusal", "Length")
	}
	return answered(f.write.Syntax(text, f, j.reason, j.index), "AcceptWriteRefusal", "Syntax")
}

// readAccept judges the field whole before it makes anything, and then scans each element again to
// build it: the second scan costs less than a list of shapes, which a refusal would make for
// nothing.
func readAccept[T text](f *AcceptFormat, text T, from, to int, quiet bool) (Accept, error) {
	j, n := assessField(f, text, from, to)
	if !j.ok() {
		if quiet {
			return Accept{}, errQuiet
		}
		return Accept{}, refuseAccept(f, text, from, to, j)
	}
	if n == 0 {
		return Accept{}, nil
	}
	ranges := make([]MediaRange, 0, n)
	for start := listElementStart(text, from, to); start < to; {
		end := listElementEnd(text, start, to)
		rs, _, _ := judgeRange(text[start:end])
		ranges = append(ranges, buildRange(text[start:end], rs))
		start = listElementStart(text, end, to)
	}
	return Accept{ranges: ranges}, nil
}

func readRange[T text](f *AcceptFormat, text T, from, to int, quiet bool) (MediaRange, error) {
	rs, j := assessRange(f, text, from, to)
	if !j.ok() {
		if quiet {
			return MediaRange{}, errQuiet
		}
		return MediaRange{}, refuseAccept(f, text, from, to, j)
	}
	return buildRange(text[from:to], rs), nil
}

func readAcceptString[T text](f *AcceptFormat, text T, from, to int, quiet bool) (string, error) {
	if j, _ := assessField(f, text, from, to); !j.ok() {
		if quiet {
			return "", errQuiet
		}
		return "", refuseAccept(f, text, from, to, j)
	}
	return stringOf(text[from:to]), nil
}

// errQuiet stands for a refusal that a quiet read makes no error of, and is never returned.
var errQuiet = &AcceptSyntaxError{}

// Parse reads text as the value of an Accept field. A refusal is the format's AcceptReadRefusal's,
// by default an [*AcceptConstraintError] for the length or an [*AcceptSyntaxError], and the value
// beside it is the zero Accept. An index counts bytes from the start of the text, into the whole
// field. A field never refuses for its list: every text splits, and its elements are judged.
func (f *AcceptFormat) Parse(text string) (Accept, error) {
	return readAccept(f, text, 0, len(text), false)
}

// ParseRange reads text[from:to] as [AcceptFormat.Parse] reads a text. An index counts from the
// start of text. A range out of order or past len(text) panics, with the library's message; so
// does a range of octets past len(text), though it be within cap(text), in every read of a range.
func (f *AcceptFormat) ParseRange(text string, from, to int) (Accept, error) {
	return readAccept(f, text, from, to, false)
}

// ParseBytes reads text[from:to] as [AcceptFormat.Parse] reads a text, judging the octets where
// they are and copying each element read.
func (f *AcceptFormat) ParseBytes(text []byte, from, to int) (Accept, error) {
	return readAccept(f, text, from, to, false)
}

// TryParse reads text as [AcceptFormat.Parse] does, and answers false where Parse refuses. It calls
// no refusal and makes no error.
func (f *AcceptFormat) TryParse(text string) (Accept, bool) {
	a, err := readAccept(f, text, 0, len(text), true)
	return a, err == nil
}

// TryParseRange reads text[from:to] as [AcceptFormat.ParseRange] does, and answers false where it
// refuses.
func (f *AcceptFormat) TryParseRange(text string, from, to int) (Accept, bool) {
	a, err := readAccept(f, text, from, to, true)
	return a, err == nil
}

// TryParseBytes reads text[from:to] as [AcceptFormat.ParseBytes] does, and answers false where it
// refuses.
func (f *AcceptFormat) TryParseBytes(text []byte, from, to int) (Accept, bool) {
	a, err := readAccept(f, text, from, to, true)
	return a, err == nil
}

// ParseMediaRange reads text as one element of an Accept field alone, as [AcceptFormat.Parse]
// reads each, with the same reasons and indexes, so that a caller who splits a list by
// [ListElementStart] and [ListElementEnd] and reads each element gets the field's answer. A comma
// is a character a name or a token may not hold, and whitespace at either end is refused.
func (f *AcceptFormat) ParseMediaRange(text string) (MediaRange, error) {
	return readRange(f, text, 0, len(text), false)
}

// ParseMediaRangeRange reads text[from:to] as [AcceptFormat.ParseMediaRange] reads a text. An index
// counts from the start of text.
func (f *AcceptFormat) ParseMediaRangeRange(text string, from, to int) (MediaRange, error) {
	return readRange(f, text, from, to, false)
}

// ParseMediaRangeBytes reads text[from:to] as [AcceptFormat.ParseMediaRange] reads a text.
func (f *AcceptFormat) ParseMediaRangeBytes(text []byte, from, to int) (MediaRange, error) {
	return readRange(f, text, from, to, false)
}

// TryParseMediaRange reads text as [AcceptFormat.ParseMediaRange] does, and answers false where it
// refuses.
func (f *AcceptFormat) TryParseMediaRange(text string) (MediaRange, bool) {
	r, err := readRange(f, text, 0, len(text), true)
	return r, err == nil
}

// TryParseMediaRangeRange reads text[from:to] as [AcceptFormat.ParseMediaRangeRange] does, and
// answers false where it refuses.
func (f *AcceptFormat) TryParseMediaRangeRange(text string, from, to int) (MediaRange, bool) {
	r, err := readRange(f, text, from, to, true)
	return r, err == nil
}

// TryParseMediaRangeBytes reads text[from:to] as [AcceptFormat.ParseMediaRangeBytes] does, and
// answers false where it refuses.
func (f *AcceptFormat) TryParseMediaRangeBytes(text []byte, from, to int) (MediaRange, bool) {
	r, err := readRange(f, text, from, to, true)
	return r, err == nil
}

// ParseString reads text as [AcceptFormat.Parse] does, judged alike, and answers the text as it was
// given, the same string. It is not the canonical text.
func (f *AcceptFormat) ParseString(text string) (string, error) {
	return readAcceptString(f, text, 0, len(text), false)
}

// ParseStringRange reads text[from:to] as [AcceptFormat.ParseString] does, and answers that slice.
func (f *AcceptFormat) ParseStringRange(text string, from, to int) (string, error) {
	return readAcceptString(f, text, from, to, false)
}

// ParseStringBytes reads text[from:to] as [AcceptFormat.ParseString] does, and answers its octets
// as a new string.
func (f *AcceptFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return readAcceptString(f, text, from, to, false)
}

// TryParseString reads text as [AcceptFormat.ParseString] does, and answers false where it
// refuses.
func (f *AcceptFormat) TryParseString(text string) (string, bool) {
	s, err := readAcceptString(f, text, 0, len(text), true)
	return s, err == nil
}

// TryParseStringRange reads text[from:to] as [AcceptFormat.ParseStringRange] does, and answers
// false where it refuses.
func (f *AcceptFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	s, err := readAcceptString(f, text, from, to, true)
	return s, err == nil
}

// TryParseStringBytes reads text[from:to] as [AcceptFormat.ParseStringBytes] does, and answers
// false where it refuses.
func (f *AcceptFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	s, err := readAcceptString(f, text, from, to, true)
	return s, err == nil
}

// Valid reports whether [AcceptFormat.Parse] reads text. It makes nothing and calls no refusal.
func (f *AcceptFormat) Valid(text string) bool { return fieldOK(f, text, 0, len(text)) }

// ValidRange reports whether [AcceptFormat.ParseRange] reads text[from:to].
func (f *AcceptFormat) ValidRange(text string, from, to int) bool {
	return fieldOK(f, text, from, to)
}

// ValidBytes reports whether [AcceptFormat.ParseBytes] reads text[from:to].
func (f *AcceptFormat) ValidBytes(text []byte, from, to int) bool {
	return fieldOK(f, text, from, to)
}

// ValidMediaRange reports whether [AcceptFormat.ParseMediaRange] reads text.
func (f *AcceptFormat) ValidMediaRange(text string) bool {
	_, j := assessRange(f, text, 0, len(text))
	return j.ok()
}

// ValidMediaRangeRange reports whether [AcceptFormat.ParseMediaRangeRange] reads text[from:to].
func (f *AcceptFormat) ValidMediaRangeRange(text string, from, to int) bool {
	_, j := assessRange(f, text, from, to)
	return j.ok()
}

// ValidMediaRangeBytes reports whether [AcceptFormat.ParseMediaRangeBytes] reads text[from:to].
func (f *AcceptFormat) ValidMediaRangeBytes(text []byte, from, to int) bool {
	_, j := assessRange(f, text, from, to)
	return j.ok()
}

func (f *AcceptFormat) lengthOf(n int64) acceptJudged {
	f.check()
	switch {
	case n < f.min:
		return acceptJudged{constraint: AcceptConstraintMinLength}
	case n > f.max:
		return acceptJudged{constraint: AcceptConstraintMaxLength}
	}
	return acceptJudged{}
}

// Append appends the field's canonical text, [Accept.String], to dst, and answers the longer slice.
// Every Accept is one the format reads, so the write is judged by its length alone, of the
// canonical text, which every octet of is ASCII; a refused write answers dst unchanged. A field the
// format reads is one it writes, but for its length: the canonical text may be shorter than
// MinLength, or longer than MaxLength, though the text read was within them, since each ", " is
// two.
func (f *AcceptFormat) Append(dst []byte, a Accept) ([]byte, error) {
	n := a.length()
	if j := f.lengthOf(n); !j.ok() {
		return dst, f.refuseWrite("", n, j)
	}
	return a.appendTo(dst), nil
}

// Writable reports whether [AcceptFormat.Append] writes the field.
func (f *AcceptFormat) Writable(a Accept) bool { return f.lengthOf(a.length()).ok() }

// AppendMediaRange appends the range's canonical text, [MediaRange.String], to dst, judged by its
// length; the zero MediaRange, whose text is the empty one, is refused for [AcceptReasonNoSlash] at
// 0, after the length.
func (f *AcceptFormat) AppendMediaRange(dst []byte, r MediaRange) ([]byte, error) {
	if j := f.assessMediaRange(r); !j.ok() {
		return dst, f.refuseWrite(r.text, int64(len(r.text)), j)
	}
	return append(dst, r.text...), nil
}

func (f *AcceptFormat) assessMediaRange(r MediaRange) acceptJudged {
	if j := f.lengthOf(int64(len(r.text))); !j.ok() {
		return j
	}
	if r.text == "" {
		return acceptJudged{reason: AcceptReasonNoSlash, index: 0}
	}
	return acceptJudged{}
}

// WritableMediaRange reports whether [AcceptFormat.AppendMediaRange] writes the range.
func (f *AcceptFormat) WritableMediaRange(r MediaRange) bool { return f.assessMediaRange(r).ok() }

// AppendString appends text as it is to dst, where [AcceptFormat.ParseString] reads it, and refuses
// it where that read does, through the AcceptWriteRefusal: its Length, handed no text, or its
// Syntax, handed the caller's own string.
func (f *AcceptFormat) AppendString(dst []byte, text string) ([]byte, error) {
	if j, _ := assessField(f, text, 0, len(text)); !j.ok() {
		var count int64
		if j.constraint != "" {
			count = codePoints(text)
		}
		return dst, f.refuseWrite(text, count, j)
	}
	return append(dst, text...), nil
}

// WritableString reports whether [AcceptFormat.AppendString] writes text, which is where
// [AcceptFormat.Valid] reads it.
func (f *AcceptFormat) WritableString(text string) bool { return f.Valid(text) }

func fieldOK[T text](f *AcceptFormat, text T, from, to int) bool {
	j, _ := assessField(f, text, from, to)
	return j.ok()
}
