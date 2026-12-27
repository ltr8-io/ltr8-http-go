package httpfield_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	httpfield "ltr8.io/http"
)

// This file asks the cases of the field grammar's formats and of list-elements, through every read
// the port has for each: of the text, of a range of a larger text and of octets.

// byteIndex is the byte index of a code-point index into text, which a case states in code points.
func byteIndex(text string, points int) (int, error) {
	i := 0
	for n := 0; n < points; n++ {
		if i >= len(text) {
			return 0, fmt.Errorf("the index %d is past the text", points)
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		i += size
	}
	return i, nil
}

// padsOf are what stands before and after a range, so that a read past either end changes the
// answer, and a character beyond the Basic Multilingual Plane first, so that an index in another
// unit parts from one in bytes: a tchar about a token, a space about whitespace and a field value,
// a quote about a quoted string, a comma and a letter about a list (the contract's A read of a
// range).
func padsOf(format string) (before, after string) {
	switch format {
	case "ows-end", "ows-start", "field-value":
		return "\U0001f600 ", " "
	case "quoted-string":
		return "\U0001f600\"", "\""
	case "list-elements":
		return "\U0001f600z,", ",z"
	case "media-range", "accept":
		return "\U0001f600z", "z"
	}
	return "\U0001f600x", "x"
}

// fieldRefusal holds a refusal of the field grammar to the case, its index moved by from.
func fieldRefusal(c suiteCase, err error, from int) error {
	refusal, ok := err.(*httpfield.FieldSyntaxError)
	if !ok {
		return fmt.Errorf("got %T %v, want a *FieldSyntaxError for %s", err, err, c.reason)
	}
	if string(refusal.Reason) != c.reason || refusal.Index != c.index+from {
		return fmt.Errorf("refused for %s at %d, want %s at %d", refusal.Reason, refusal.Index, c.reason, c.index+from)
	}
	return nil
}

func askField(c suiteCase) error {
	before, after := padsOf(c.format)
	padded := before + c.text + after
	from, to := len(before), len(before)+len(c.text)
	octets := []byte(padded)
	switch c.format {
	case "tchar", "ows-char":
		var want bool
		if err := json.Unmarshal(c.accepted, &want); err != nil {
			return err
		}
		r, size := utf8.DecodeRuneInString(c.text)
		if size != len(c.text) || r == utf8.RuneError && size < 2 {
			return errors.New("the input is no one code point")
		}
		got := httpfield.IsTchar(r)
		if c.format == "ows-char" {
			got = httpfield.IsOWSChar(r)
		}
		if got != want {
			return fmt.Errorf("answers %v", got)
		}
	case "token", "field-name":
		var want bool
		if err := json.Unmarshal(c.accepted, &want); err != nil {
			return err
		}
		valid, ranged, ofOctets := httpfield.ValidToken, httpfield.ValidTokenRange, httpfield.ValidTokenBytes
		if c.format == "field-name" {
			valid, ranged, ofOctets = httpfield.ValidFieldName, httpfield.ValidFieldNameRange, httpfield.ValidFieldNameBytes
		}
		if valid(c.text) != want || ranged(padded, from, to) != want || ofOctets(octets, from, to) != want {
			return fmt.Errorf("answers %v, %v and %v", valid(c.text), ranged(padded, from, to), ofOctets(octets, from, to))
		}
	case "token-end", "token-start", "ows-end", "ows-start":
		var points int
		if err := json.Unmarshal(c.accepted, &points); err != nil {
			return err
		}
		want, err := byteIndex(c.text, points)
		if err != nil {
			return err
		}
		read := map[string]func(string, int, int) int{"token-end": httpfield.TokenEnd,
			"token-start": httpfield.TokenStart, "ows-end": httpfield.OWSEnd, "ows-start": httpfield.OWSStart}[c.format]
		if got := read(c.text, 0, len(c.text)); got != want {
			return fmt.Errorf("answers %d, want %d", got, want)
		}
		if got := read(padded, from, to); got != want+from {
			return fmt.Errorf("of a range answers %d, want %d", got, want+from)
		}
	case "quoted-string":
		return askQuotedString(c, padded, octets, from, to)
	case "field-value":
		return askFieldValue(c, padded, octets, from, to)
	case "token-or-quoted-string":
		return askTokenOrQuoted(c)
	case "list-elements":
		return askListElements(c, padded, from, to)
	default:
		return fmt.Errorf("a format %q that this reader does not ask", c.format)
	}
	return nil
}

func askQuotedString(c suiteCase, padded string, octets []byte, from, to int) error {
	type answer struct {
		by   string
		from int
		text string
		err  error
		ok   bool
	}
	got := func(by string, at int, text string, err error) answer {
		return answer{by: by, from: at, text: text, err: err, ok: err == nil}
	}
	quiet := func(by string, text string, ok bool) answer { return answer{by: by, text: text, ok: ok, from: -1} }
	q, err1 := httpfield.ParseQuotedString(c.text)
	qr, err2 := httpfield.ParseQuotedStringRange(padded, from, to)
	qb, err3 := httpfield.ParseQuotedStringBytes(octets, from, to)
	t1, ok1 := httpfield.TryParseQuotedString(c.text)
	t2, ok2 := httpfield.TryParseQuotedStringRange(padded, from, to)
	t3, ok3 := httpfield.TryParseQuotedStringBytes(octets, from, to)
	answers := []answer{got("ParseQuotedString", 0, q, err1), got("ParseQuotedStringRange", from, qr, err2),
		got("ParseQuotedStringBytes", from, qb, err3), quiet("TryParseQuotedString", t1, ok1),
		quiet("TryParseQuotedStringRange", t2, ok2), quiet("TryParseQuotedStringBytes", t3, ok3),
		quiet("ValidQuotedString", "", httpfield.ValidQuotedString(c.text)),
		quiet("ValidQuotedStringRange", "", httpfield.ValidQuotedStringRange(padded, from, to)),
		quiet("ValidQuotedStringBytes", "", httpfield.ValidQuotedStringBytes(octets, from, to))}
	var want string
	if c.accepted != nil {
		points, err := readText(c.accepted)
		if err != nil {
			return err
		}
		want = string(points)
	}
	for _, a := range answers {
		if a.ok != (c.accepted != nil) {
			return fmt.Errorf("%s: answers %v, %v", a.by, a.ok, a.err)
		}
		switch {
		case a.ok && !strings.HasPrefix(a.by, "Valid") && a.text != want:
			return fmt.Errorf("%s: answers %q, want %q", a.by, a.text, want)
		case !a.ok && a.from >= 0:
			if err := fieldRefusal(c, a.err, a.from); err != nil {
				return fmt.Errorf("%s: %w", a.by, err)
			}
		case !a.ok && a.text != "":
			return fmt.Errorf("%s: a text beside a refusal", a.by)
		}
	}
	return nil
}

func askFieldValue(c suiteCase, padded string, octets []byte, from, to int) error {
	type answer struct {
		by   string
		from int
		text string
		err  error
		ok   bool
	}
	v1, err1 := httpfield.ParseFieldValue(c.text)
	v2, err2 := httpfield.ParseFieldValueRange(padded, from, to)
	v3, err3 := httpfield.ParseFieldValueBytes(octets, from, to)
	t1, ok1 := httpfield.TryParseFieldValue(c.text)
	t2, ok2 := httpfield.TryParseFieldValueRange(padded, from, to)
	t3, ok3 := httpfield.TryParseFieldValueBytes(octets, from, to)
	answers := []answer{{"ParseFieldValue", 0, v1, err1, err1 == nil},
		{"ParseFieldValueRange", from, v2, err2, err2 == nil}, {"ParseFieldValueBytes", from, v3, err3, err3 == nil},
		{"TryParseFieldValue", -1, t1, nil, ok1}, {"TryParseFieldValueRange", -1, t2, nil, ok2},
		{"TryParseFieldValueBytes", -1, t3, nil, ok3},
		{"ValidFieldValue", -1, c.text, nil, httpfield.ValidFieldValue(c.text)},
		{"ValidFieldValueRange", -1, c.text, nil, httpfield.ValidFieldValueRange(padded, from, to)},
		{"ValidFieldValueBytes", -1, c.text, nil, httpfield.ValidFieldValueBytes(octets, from, to)}}
	var want string
	if c.accepted != nil {
		points, err := readText(c.accepted)
		if err != nil {
			return err
		}
		if want = string(points); want != c.text {
			return errors.New("a field value accepted as another text, which the contract does not allow")
		}
	}
	for _, a := range answers {
		if a.ok != (c.accepted != nil) {
			return fmt.Errorf("%s: answers %v, %v", a.by, a.ok, a.err)
		}
		switch {
		case a.ok && a.text != want:
			return fmt.Errorf("%s: answers %q, want %q", a.by, a.text, want)
		case !a.ok && a.from >= 0:
			if err := fieldRefusal(c, a.err, a.from); err != nil {
				return fmt.Errorf("%s: %w", a.by, err)
			}
		}
	}
	return nil
}

func askTokenOrQuoted(c suiteCase) error {
	points, err := readText(c.value)
	if err != nil {
		return fmt.Errorf("value: %w", err)
	}
	value := string(points)
	const head = "head:"
	out, err := httpfield.AppendTokenOrQuotedString([]byte(head), value)
	if c.reason != "" {
		refusal, ok := err.(*httpfield.FieldSyntaxError)
		if !ok || string(refusal.Reason) != c.reason || string(out) != head {
			return fmt.Errorf("writes %q, %v, want a refusal for %s", out, err, c.reason)
		}
		// The suite states no index of a value; the first byte that no quoted string holds is the
		// port's, and held here.
		at := strings.IndexFunc(value, func(r rune) bool { return r != '\t' && (r < 0x20 || r > 0x7e) })
		if refusal.Index != at {
			return fmt.Errorf("refused at %d, want the first such byte, %d", refusal.Index, at)
		}
		return nil
	}
	if err != nil || string(out) != head+*c.written {
		return fmt.Errorf("writes %q, %v, want %q", out, err, *c.written)
	}
	if strings.HasPrefix(*c.written, `"`) {
		if back, err := httpfield.ParseQuotedString(*c.written); err != nil || back != value {
			return fmt.Errorf("the text written reads back as %q, %v", back, err)
		}
	}
	return nil
}

func askListElements(c suiteCase, padded string, from, to int) error {
	var want []struct {
		From int `json:"from"`
		To   int `json:"to"`
	}
	if err := json.Unmarshal(c.accepted, &want); err != nil {
		return err
	}
	walk := func(text string, a, b int) (got [][2]int) {
		for start := httpfield.ListElementStart(text, a, b); start < b; {
			end := httpfield.ListElementEnd(text, start, b)
			got = append(got, [2]int{start, end})
			start = httpfield.ListElementStart(text, end, b)
		}
		return got
	}
	whole, ranged := walk(c.text, 0, len(c.text)), walk(padded, from, to)
	if len(whole) != len(want) || len(ranged) != len(want) {
		return fmt.Errorf("%d elements, and %d of a range, want %d", len(whole), len(ranged), len(want))
	}
	for i, w := range want {
		a, err := byteIndex(c.text, w.From)
		if err != nil {
			return err
		}
		b, err := byteIndex(c.text, w.To)
		if err != nil {
			return err
		}
		if whole[i] != [2]int{a, b} || ranged[i] != [2]int{a + from, b + from} {
			return fmt.Errorf("element %d is %v, and %v of a range, want %v", i, whole[i], ranged[i], [2]int{a, b})
		}
	}
	return nil
}
