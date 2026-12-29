package httpfield

import (
	"errors"
	"iter"
	"slices"
	"strings"
)

// A param is one parameter of a media type. Its name and its value are parts of the media type's
// canonical text where they can be, and a value that holds a quote or a backslash is a string of
// its own, which no text but this value holds.
type param struct{ name, value string }

// A MediaType is a media type as RFC 9110 section 8.3.1 and RFC 6838 write it: a type, a subtype
// and parameters, read from a text by a [MediaTypeFormat] and by nothing else.
// A value never changes, and holds nothing of the text it was read from: it is made again, so a
// value read from part of a larger text keeps no part of that text in memory.
//
// The type, the subtype and the names of the parameters are in lower case, and so is the value of
// charset (RFC 9110 section 8.3.2 makes its values case-insensitive). The parameters stand in
// ascending order of their names. Two media types are equal where they have the same type,
// subtype, and parameters, so [MediaType.Equal] is the comparison and [MediaType.String], the
// canonical text, is a key of a map. == does not compile, since a MediaType holds a slice.
//
// The zero MediaType is no media type, since no read gives one: its type, subtype and canonical
// text are empty, and it has no parameter. It is the value beside an error.
type MediaType struct {
	text          string
	slash, subEnd int
	params        []param
}

// Type is the type, in lower case: "text" of "text/html".
func (m MediaType) Type() string { return m.text[:m.slash] }

// Subtype is the subtype, in lower case: "ld+json" of "application/ld+json".
func (m MediaType) Subtype() string {
	if m.text == "" {
		return ""
	}
	return m.text[m.slash+1 : m.subEnd]
}

// Suffix is the structured syntax suffix of RFC 6839: the text after the last "+" of the subtype,
// which is empty where the subtype ends in "+". It answers false where the subtype holds no "+".
func (m MediaType) Suffix() (string, bool) {
	sub := m.Subtype()
	i := strings.LastIndexByte(sub, '+')
	if i < 0 {
		return "", false
	}
	return sub[i+1:], true
}

// Parameters yields each parameter's name, in lower case, and its value, with each quoted pair read
// to the character it escapes, in ascending order of the names. No name comes twice.
func (m MediaType) Parameters() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, p := range m.params {
			if !yield(p.name, p.value) {
				return
			}
		}
	}
}

// Parameter is the value of the parameter that name names, in any ASCII case, and whether there is
// one. A name that is no token, or is beyond ASCII, names none.
func (m MediaType) Parameter(name string) (string, bool) {
	i, found := slices.BinarySearchFunc(m.params, name, func(p param, name string) int {
		return compareFolded(p.name, name)
	})
	if !found {
		return "", false
	}
	return m.params[i].value, true
}

// Equal reports whether m and other are the same media type: the same type, subtype and
// parameters, whatever the spelling of the texts they were read from.
func (m MediaType) Equal(other MediaType) bool { return m.text == other.text }

// String is the canonical text: the type, "/", the subtype, and for each parameter in ascending
// order of its name ";", the name, "=" and the value, written as a token where it is a non-empty
// run of token characters and otherwise as a quoted string whose quote and backslash are escaped
// by a backslash. There is no whitespace. It is the value's own text, and writes nothing.
func (m MediaType) String() string { return m.text }

// MarshalText gives the canonical text, as [MediaType.String] does, so that encoding/json writes
// a MediaType as a string. It is the value's own text: it takes no format, is held to no length,
// and so writes a media type that a format with a raised MaxLength read, as 1.0.0 wrote it. It
// refuses the zero MediaType, which is no media type, as 1.0.0 did, and a JSON field that may hold
// none is `omitzero`. A media type is written under a format's options by that format's
// [MediaTypeFormat.Append].
func (m MediaType) MarshalText() ([]byte, error) {
	if m.text == "" {
		return nil, errors.New("httpfield: the zero MediaType is no media type")
	}
	return []byte(m.text), nil
}

// UnmarshalText is the read of [StandardMediaType], ParseBytes(text, 0, len(text)): it reads text
// as that format does, to the default length of 1,024 code points. A refusal is a
// [*MediaTypeSyntaxError] or a [*MediaTypeConstraintError], and leaves m as it was. The length is
// judged before any octet is copied, and the error of a length counts the text whole. m keeps
// nothing of text.
//
// A media type of more than 1,024 code points, which a format with a raised MaxLength reads, is
// written by [MediaType.MarshalText] and refused by UnmarshalText, as at 1.0.0: a length past the
// default is a developer's explicit choice, and decoding a stranger's text makes none. A field that
// may hold one is a string, which that format reads.
//
// encoding/json turns a lone surrogate, and an octet that is no UTF-8, into U+FFFD before it calls
// UnmarshalText, and no media type holds that character, so the read refuses it.
func (m *MediaType) UnmarshalText(text []byte) error {
	read, err := StandardMediaType.ParseBytes(text, 0, len(text))
	if err != nil {
		return err
	}
	*m = read
	return nil
}

// compareFolded orders two names by their bytes with the ASCII capitals taken as lower case.
func compareFolded[A, B text](a A, b B) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if x, y := fold(a[i]), fold(b[i]); x != y {
			return int(x) - int(y)
		}
	}
	return len(a) - len(b)
}

func writeFolded[T text](b *strings.Builder, s T) {
	for i := 0; i < len(s); i++ {
		b.WriteByte(fold(s[i]))
	}
}

func hasUpper(s string) bool {
	for i := 0; i < len(s); i++ {
		if 'A' <= s[i] && s[i] <= 'Z' {
			return true
		}
	}
	return false
}

// unquote reads the content of a quoted string that scan has passed, each quoted pair to the
// character it escapes. Where the content holds no backslash it is the content.
func unquote(inner string) string {
	if strings.IndexByte(inner, '\\') < 0 {
		return inner
	}
	var b strings.Builder
	b.Grow(len(inner))
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' {
			i++
		}
		b.WriteByte(inner[i])
	}
	return b.String()
}

// isToken reports whether s is a non-empty run of token characters.
func isToken(s string) bool {
	for i := 0; i < len(s); i++ {
		if class[s[i]]&cToken == 0 {
			return false
		}
	}
	return s != ""
}

// build makes the value of a text that scan has passed, whose shape it is given. It allocates the
// canonical text once, the slice of parameters once where there is one, and a string of its own for
// each value that holds a quote or a backslash. Octets of no parameter are read where they are;
// octets with parameters are copied once to a string, whose slices the parameters are read as.
func build[T text](text T, sh shape) MediaType {
	if sh.parameters > 0 {
		return buildParameters(stringOf(text), sh)
	}
	var b strings.Builder
	b.Grow(sh.canonical)
	writeFolded(&b, text[:sh.slash])
	b.WriteByte('/')
	writeFolded(&b, text[sh.slash+1:sh.subEnd])
	return MediaType{text: b.String(), slash: sh.slash, subEnd: sh.subEnd}
}

// buildParameters is build of a text that holds a parameter.
func buildParameters(text string, sh shape) MediaType {
	var b strings.Builder
	b.Grow(sh.canonical)
	writeFolded(&b, text[:sh.slash])
	b.WriteByte('/')
	writeFolded(&b, text[sh.slash+1:sh.subEnd])
	params := appendParameters(&b, text, sh.subEnd, sh.parameters, -1)
	return MediaType{text: b.String(), slash: sh.slash, subEnd: sh.subEnd, params: params}
}

// appendParameters writes to b the count parameters of text from p, which a scan has passed, in
// the canonical order and spelling, and answers them as views of what b holds. The parameter whose
// name begins at skip, a media range's weight, is left out; -1 leaves none out. b is grown to its
// whole length before, so that it never moves what it holds.
func appendParameters(b *strings.Builder, text string, p, count, skip int) []param {
	// The parameters again, now that they are known to be well formed: each name, and each value as
	// written, quotes and all.
	params := make([]param, 0, count)
	for {
		for p < len(text) && (isOWS(text[p]) || text[p] == ';') {
			p++
		}
		if p == len(text) {
			break
		}
		start := p
		for class[text[p]]&cToken != 0 {
			p++
		}
		name := text[start:p]
		p++ // The "=".
		vstart := p
		if text[p] == '"' {
			p++
			for text[p] != '"' {
				if text[p] == '\\' {
					p++
				}
				p++
			}
			p++
		} else {
			for p < len(text) && class[text[p]]&cToken != 0 {
				p++
			}
		}
		if start != skip {
			params = append(params, param{name, text[vstart:p]})
		}
	}
	slices.SortFunc(params, func(a, b param) int { return compareFolded(a.name, b.name) })

	for i := range params {
		name, raw := params[i].name, params[i].value
		value := raw
		if raw[0] == '"' {
			value = unquote(raw[1 : len(raw)-1])
		}
		if len(name) == len("charset") && compareFolded(name, "charset") == 0 && hasUpper(value) {
			value = strings.ToLower(value) // ASCII alone: a value holds no byte beyond ASCII.
		}
		b.WriteByte(';')
		nameAt := b.Len()
		writeFolded(b, name)
		b.WriteByte('=')
		valueAt := b.Len()
		quoted := !isToken(value)
		if quoted {
			valueAt++
		}
		// The value as section 5.6.6 writes it, by the rule of AppendTokenOrQuotedString, which a
		// scan has passed: no error is left to answer.
		writeValue(b, value, quoted)
		// Each is a view of the bytes written so far, which the buffer, made of the length it
		// needs, never moves or changes.
		written := b.String()
		params[i].name = written[nameAt : nameAt+len(name)]
		if !strings.ContainsAny(value, `"\`) {
			params[i].value = written[valueAt : valueAt+len(value)]
		} else {
			params[i].value = value
		}
	}
	return params
}

// writeValue writes a value that a quoted string can hold as itself, a token, or quoted, with a
// "\" before each '"' and "\". The caller has judged which, since it needs to know too.
func writeValue(b *strings.Builder, value string, quoted bool) {
	if !quoted {
		b.WriteString(value)
		return
	}
	b.WriteByte('"')
	for j := 0; j < len(value); j++ {
		if value[j] == '"' || value[j] == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(value[j])
	}
	b.WriteByte('"')
}
