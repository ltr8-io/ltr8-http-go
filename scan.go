package httpfield

import (
	"hash/maphash"
	"strconv"

	"ltr8.io/unicode-units"
)

// A text is what a scan reads: a string, or the octets of a read of a []byte, which are judged
// where they are and never copied to a string to be judged.
type text interface{ string | []byte }

func shorterThan[T text](t T, min int64) bool {
	if s, ok := any(t).(string); ok {
		return units.ShorterThanCodePoints(s, min)
	}
	return units.ShorterThanCodePointsBytes(any(t).([]byte), min)
}

func longerThan[T text](t T, max int64) bool {
	if s, ok := any(t).(string); ok {
		return units.LongerThanCodePoints(s, max)
	}
	return units.LongerThanCodePointsBytes(any(t).([]byte), max)
}

// codePoints counts a text as its length is judged, each maximal subpart of ill-formed UTF-8 one.
// Only a length refusal counts it whole, once the judgement, which stops at the bound, refused it.
func codePoints[T text](t T) int64 {
	if s, ok := any(t).(string); ok {
		return int64(units.CodePointsInString(s))
	}
	return int64(units.CodePoints(any(t).([]byte)))
}

// ranged answers text[from:to], and panics where the range is out of the text: from below 0, to
// below from, or to past len(text). A []byte slice expression checks to against the capacity and
// not the length, so the check is made here, for a string and a []byte alike, before any octet is
// read: a read never reaches octets past the length that the caller passed.
func ranged[T text](text T, from, to int) T {
	if from < 0 || to < from || to > len(text) {
		panic("httpfield: the range [" + strconv.Itoa(from) + ":" + strconv.Itoa(to) +
			"] is out of a text of " + strconv.Itoa(len(text)) + " bytes")
	}
	return text[from:to]
}

// handed is the text a caller's read refusal is handed: a string as it is, and octets copied to
// the range's end and no further, so that every index is one into the caller's array and a short
// range of a large one copies little.
func handed[T text](text T, to int) string {
	if s, ok := any(text).(string); ok {
		return s
	}
	return string(any(text).([]byte)[:to])
}

// stringOf is the text as a string: a string itself, and octets copied once.
func stringOf[T text](t T) string {
	if s, ok := any(t).(string); ok {
		return s
	}
	return string(any(t).([]byte))
}

// The classes of a byte, each a bit. They are built from the RFCs' lists of characters, and
// TestEveryByteIsClassifiedAsTheRFCsSay holds each row.
const (
	// cToken: a tchar of RFC 9110 section 5.6.2.
	cToken = 1 << iota
	// cNameFirst: the first character of a restricted-name, RFC 6838 section 4.2: a letter or a
	// digit.
	cNameFirst
	// cNameRest: any other character of a restricted-name.
	cNameRest
	// cQdtext: a character a quoted string holds as itself, RFC 9110 section 5.6.4's qdtext
	// without obs-text.
	cQdtext
	// cPair: a character that "\" may escape: a tab, a space or a visible ASCII character.
	cPair
)

var class = func() (c [256]uint8) {
	for b := range 256 {
		switch {
		case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9':
			c[b] |= cToken | cNameFirst | cNameRest
		}
	}
	for _, b := range []byte("!#$%&'*+-.^_`|~") {
		c[b] |= cToken
	}
	for _, b := range []byte("!#$&-^_.+") {
		c[b] |= cNameRest
	}
	for b := range 256 {
		switch {
		case b == '\t', b == ' ', b == 0x21, 0x23 <= b && b <= 0x5b, 0x5d <= b && b <= 0x7e:
			c[b] |= cQdtext
		}
		if b == '\t' || 0x20 <= b && b <= 0x7e {
			c[b] |= cPair
		}
	}
	return c
}()

const (
	// maxName is the characters that a restricted-name holds, RFC 6838 section 4.2.
	maxName = 127
	// scanLimit is the greatest MaxLength, 8,192 code points. A name starts only after octets that
	// the scan has accepted, and it accepts no character beyond ASCII before a name: each octet
	// before a name is ASCII, so one code point. A name starts at an offset no greater than the
	// text's code points, at most 8,192, though the text may hold up to four times as many octets.
	// The table of names holds an offset in 16 bits, and 8,192 is far within it.
	scanLimit = 8192
)

// hashSeed seeds the hash of a name. It is made when the program starts, so that the places of
// names in the table differ from one run to the next. hash/maphash promises a hash that is
// uniform over the 64 bits and is of a seed that the process chooses; it promises no more, and
// is no cryptographic hash. A text whose names all meet in one place costs time in the square of
// its parameters, and the README gives that cost.
var hashSeed = maphash.MakeSeed()

// slotOf hashes a name without ASCII case. The octets are folded into a buffer on the stack, since
// maphash has no fold, and nothing is allocated.
func slotOf[T text](name T) uint64 {
	var buf [64]byte
	if len(name) <= len(buf) {
		for i := 0; i < len(name); i++ {
			buf[i] = fold(name[i])
		}
		return maphash.Bytes(hashSeed, buf[:len(name)])
	}
	var h maphash.Hash
	h.SetSeed(hashSeed)
	for len(name) > 0 {
		n := min(len(name), len(buf))
		for i := 0; i < n; i++ {
			buf[i] = fold(name[i])
		}
		h.Write(buf[:n])
		name = name[n:]
	}
	return h.Sum64()
}

func fold(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b | 0x20
	}
	return b
}

// equalName reports whether the names that begin at a and at b of text are the same without ASCII
// case. Each is a run of token characters that "=" ends.
func equalName[T text](text T, a, b int) bool {
	for i := 0; ; i++ {
		x, y := fold(text[a+i]), fold(text[b+i])
		if x != y {
			return false
		}
		if x == '=' {
			return true
		}
	}
}

// A shape is what a scan of a text that is a media type finds: where its parts stand, and what
// building the value needs to know, so that it allocates what it holds and no more.
type shape struct {
	slash, subEnd int
	// parameters is the number of parameters, empty ones not counted.
	parameters int
	// canonical is the length of the canonical text, which is never more than the text's.
	canonical int
}

// scanName judges the type or the subtype that stands in text[from:to], from its length and then
// its characters. It answers a reason and an index, or no reason.
func scanName[T text](text T, from, to int, length, character MediaTypeReason) (MediaTypeReason, int) {
	if from == to {
		return length, from
	}
	// A name of at most 127 octets has at most 127 code points, so only a longer one is counted, by
	// ltr8-unicode-units: each ill-formed subpart is one, whether or not the text is UTF-8.
	if to-from > maxName && longerThan(text[from:to], maxName) {
		return length, from
	}
	if class[text[from]]&cNameFirst == 0 {
		return character, from
	}
	for i := from + 1; i < to; i++ {
		if class[text[i]]&cNameRest == 0 {
			return character, i
		}
	}
	return "", 0
}

func isOWS(b byte) bool { return b == ' ' || b == '\t' }

// scan judges the syntax of a text that its length has passed, by the order of the contract's
// section The reasons, and answers a reason and an index where it is refused. Under refuse, the
// option RefuseParameters, the grammar of the parameters is *( OWS ";" OWS ), and a parameter is
// refused at its first character. It allocates nothing. The table finds a name that repeats an
// earlier one, in one step a name: its length is a power of two, at least twice the number of
// parameters that the text can hold, and every slot of it is zero when the scan starts.
func scan[T text](text T, table []uint16, refuse bool) (sh shape, reason MediaTypeReason, index int) {
	n := len(text)
	slash := -1
	for i := 0; i < n; i++ {
		if text[i] == '/' {
			slash = i
			break
		}
	}
	if slash < 0 {
		return sh, MediaTypeReasonNoSlash, -1
	}
	subEnd := slash + 1
	for subEnd < n && text[subEnd] != ';' && !isOWS(text[subEnd]) {
		subEnd++
	}
	switch {
	case slash == 1 && text[0] == '*':
		return sh, MediaTypeReasonMediaRange, 0
	case subEnd == slash+2 && text[slash+1] == '*':
		return sh, MediaTypeReasonMediaRange, slash + 1
	}
	if reason, index := scanName(text, 0, slash, MediaTypeReasonTypeLength, MediaTypeReasonTypeCharacter); reason != "" {
		return sh, reason, index
	}
	if reason, index := scanName(text, slash+1, subEnd, MediaTypeReasonSubtypeLength,
		MediaTypeReasonSubtypeCharacter); reason != "" {
		return sh, reason, index
	}
	ps, reason, index := scanParameters(text, subEnd, table, false, refuse)
	if reason != "" {
		return sh, reason, index
	}
	return shape{slash: slash, subEnd: subEnd, parameters: ps.count, canonical: subEnd + ps.canonical}, "", 0
}

// What a scan of the parameters of a media type or a media range finds.
type parameters struct {
	// count is the number of parameters, empty ones and a weight not counted.
	count int
	// canonical is the octets that the parameters add to the canonical text.
	canonical int
	// weightName is where the name of a parameter "q" begins, a media range's weight, and -1 where
	// there is none; weightFrom and weightTo are where its value stands as written, quotes and all.
	weightName, weightFrom, weightTo int
}

// scanParameters judges the parameters of text from p, the end of the subtype, by the order of the
// contract's section The reasons: each wholly before the next, a name that repeats an earlier one
// found after its own value. Of a media range, weight is true, and a parameter named "q" in any
// case is its weight, judged where it stands as any other and found in the table as any other, so
// that a second one repeats it, but counted in neither count nor canonical. Where refuse is true a
// parameter is refused for MediaTypeReasonParameter at its first character, before any fault of
// its own; an empty one is none, and is read.
func scanParameters[T text](text T, p int, table []uint16, weight, refuse bool) (ps parameters, reason MediaTypeReason, index int) {
	n := len(text)
	ps.weightName = -1
	mask := uint32(len(table) - 1)
	for {
		q := p
		for q < n && isOWS(text[q]) {
			q++
		}
		switch {
		case q == n && p == q:
			return ps, "", 0
		case q == n:
			return ps, MediaTypeReasonTrailingWhitespace, p
		case text[q] != ';':
			return ps, MediaTypeReasonSeparator, q
		}
		r := q + 1
		for r < n && isOWS(text[r]) {
			r++
		}
		switch {
		case r == n:
			return ps, "", 0
		case text[r] == ';':
			p = r
			continue
		case refuse:
			return ps, MediaTypeReasonParameter, r
		}

		start := r
		for r < n && class[text[r]]&cToken != 0 {
			r++
		}
		if r == start || r == n || text[r] != '=' {
			return ps, MediaTypeReasonParameterName, r
		}
		nameLen := r - start
		r++

		vstart := r
		written := 0
		if r < n && text[r] == '"' {
			open := r
			r++
			decoded, escapes, bare := 0, 0, true
			for closed := false; !closed; {
				if r == n {
					return ps, MediaTypeReasonUnclosedQuote, open
				}
				c := text[r]
				switch {
				case c == '"':
					closed = true
					r++
				case c == '\\':
					if r+1 == n || class[text[r+1]]&cPair == 0 {
						return ps, MediaTypeReasonQuotedPair, r
					}
					d := text[r+1]
					if d == '"' || d == '\\' {
						escapes++
					}
					bare = bare && class[d]&cToken != 0
					decoded++
					r += 2
				case class[c]&cQdtext == 0:
					return ps, MediaTypeReasonQuotedCharacter, r
				default:
					bare = bare && class[c]&cToken != 0
					decoded++
					r++
				}
			}
			written = decoded
			if !bare || decoded == 0 {
				written = 2 + decoded + escapes
			}
		} else {
			first := r
			for r < n && class[text[r]]&cToken != 0 {
				r++
			}
			if r == first {
				return ps, MediaTypeReasonNoValue, r
			}
			written = r - first
		}

		// The name is found after its own value, and before whatever follows the value.
		for slot := uint32(slotOf(text[start:start+nameLen])) & mask; ; slot = (slot + 1) & mask {
			held := table[slot]
			if held == 0 {
				if start >= scanLimit {
					panic("httpfield: a name starts past the greatest length")
				}
				table[slot] = uint16(start + 1)
				break
			}
			if equalName(text, int(held)-1, start) {
				return ps, MediaTypeReasonDuplicateParameter, start
			}
		}
		if weight && nameLen == 1 && fold(text[start]) == 'q' {
			ps.weightName, ps.weightFrom, ps.weightTo = start, vstart, r
		} else {
			ps.count++
			ps.canonical += 1 + nameLen + 1 + written
		}
		p = r
	}
}

// judge scans text on a table that stands in this call's frame, of the least size that the text
// can fill by under a quarter: at most 31 names of 128, 214 of 1,024 and 1,648 of 8,192. A text of
// more than 8,192 octets holds a character beyond ASCII, which the scan refuses before it stores a
// name that starts after it, so the largest table serves it. Each size is a function of its own, so
// that a short text pays for a short table to clear, and none of them leaves the stack.
func judge[T text](text T, refuse bool) (shape, MediaTypeReason, int) {
	switch n := len(text); {
	case n <= 128:
		return judge128(text, refuse)
	case n <= 1024:
		return judge1024(text, refuse)
	default:
		return judge8192(text, refuse)
	}
}

// The three are not inlined, and TestTheTablesAreNotInlined holds it. Inlined into judge, they
// give every read a frame of 18,744 octets, whatever the text's length. The compiler does not
// inline judge128 now, by six units of cost, 86 where its limit is 80 on Go 1.26.0 and 1.27, so a
// small change to scan could turn it on without a word.
//
//go:noinline
func judge128[T text](text T, refuse bool) (shape, MediaTypeReason, int) {
	var table [128]uint16
	return scan(text, table[:], refuse)
}

//go:noinline
func judge1024[T text](text T, refuse bool) (shape, MediaTypeReason, int) {
	var table [1024]uint16
	return scan(text, table[:], refuse)
}

//go:noinline
func judge8192[T text](text T, refuse bool) (shape, MediaTypeReason, int) {
	var table [8192]uint16
	return scan(text, table[:], refuse)
}
