package hubsuite_test

// The adapter of ltr8-http: the one file of the reader that names the library, stating it as the
// shared files ask it (adapter.md of the reader's notes lists what an adapter states).

import (
	"errors"
	"fmt"
	"iter"
	"reflect"
	"strings"
	"unicode/utf8"

	httpfield "ltr8.io/http"
)

// The commit of the hub the figures are of, which scripts/fetch-references.sh fetches.
const httpHubPin = "b81f1a3eb38ead9aeca222514820086dd2bed141"

func httpIsInt(v any) bool  { _, ok := v.(int64); return ok }
func httpIsBool(v any) bool { _, ok := v.(bool); return ok }

// httpIsText is a text as a case writes it: a string, or the code points of one that holds a lone
// surrogate.
func httpIsText(v any) bool {
	switch v.(type) {
	case string, Lone:
		return true
	}
	return false
}

func httpIsNames(v any) bool {
	l, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range l {
		if !httpIsText(x) {
			return false
		}
	}
	return true
}

// httpParams is a value's parameters: an object of texts.
func httpParams(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	for _, x := range m {
		if !httpIsText(x) {
			return false
		}
	}
	return true
}

// httpMediaTypeShape is a media type's value: type, subtype, parameters, and a suffix where the
// subtype holds a "+".
func httpMediaTypeShape(v any) bool {
	m, ok := v.(map[string]any)
	if !ok || !httpIsText(m["type"]) || !httpIsText(m["subtype"]) || !httpParams(m["parameters"]) {
		return false
	}
	_, hasSuffix := m["suffix"]
	return len(m) == 3 || (len(m) == 4 && hasSuffix && httpIsText(m["suffix"]))
}

func httpRangeShape(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) == 4 && httpIsText(m["type"]) && httpIsText(m["subtype"]) && httpParams(m["parameters"]) &&
		httpIsInt(m["weight"])
}

func httpAcceptShape(v any) bool {
	l, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range l {
		if !httpRangeShape(x) {
			return false
		}
	}
	return true
}

func httpElementsShape(v any) bool {
	l, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range l {
		m, ok := x.(map[string]any)
		if !ok || len(m) != 2 || !httpIsInt(m["from"]) || !httpIsInt(m["to"]) {
			return false
		}
	}
	return true
}

func httpWeightShape(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) == 2 && httpIsText(m["accept"]) && httpIsText(m["media_type"])
}

func httpReasons(indexed bool, names ...string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = indexed
	}
	return out
}

var (
	httpLengths       = map[string]Shape{"min_length": httpIsInt, "max_length": httpIsInt}
	httpMediaReasons  = httpReasons(true, "MEDIA_RANGE", "TYPE_LENGTH", "TYPE_CHARACTER", "SUBTYPE_LENGTH", "SUBTYPE_CHARACTER", "TRAILING_WHITESPACE", "SEPARATOR", "PARAMETER_NAME", "UNCLOSED_QUOTE", "QUOTED_PAIR", "QUOTED_CHARACTER", "NO_VALUE", "DUPLICATE_PARAMETER")
	httpAcceptReasons = httpReasons(true, "NO_SLASH", "TYPE_LENGTH", "TYPE_CHARACTER", "SUBTYPE_LENGTH", "SUBTYPE_CHARACTER", "TRAILING_WHITESPACE", "SEPARATOR", "PARAMETER_NAME", "UNCLOSED_QUOTE", "QUOTED_PAIR", "QUOTED_CHARACTER", "NO_VALUE", "DUPLICATE_PARAMETER", "WEIGHT")
)

func httpMediaListing() Listing {
	r := map[string]bool{"NO_SLASH": false}
	for k, v := range httpMediaReasons {
		r[k] = v
	}
	return Listing{
		Options: map[string]Shape{"min_length": httpIsInt, "max_length": httpIsInt, "allow_parameters": httpIsBool,
			"types": httpIsNames, "suffixes": httpIsNames},
		Reasons:         r,
		Constraints:     []string{"min_length", "max_length", "allow_parameters", "types", "suffixes"},
		Value:           httpMediaTypeShape,
		Defaults:        []string{"max_length"},
		Writes:          true,
		WritesValue:     true,
		TextConstraints: []string{"min_length", "max_length"},
	}
}

func httpAcceptListing(value Shape) Listing {
	return Listing{
		Options: httpLengths, Reasons: httpAcceptReasons, Constraints: []string{"min_length", "max_length"},
		Value: value, Defaults: []string{"max_length"}, Writes: true, WritesValue: true,
		TextConstraints: []string{"min_length", "max_length"},
	}
}

func httpWhether() Listing { return Listing{Value: httpIsBool, AnswersWhether: true} }

var httpListings = map[string]Listing{
	"media-type":      httpMediaListing(),
	"restricted-name": httpWhether(),
	"tchar":           httpWhether(),
	"ows-char":        httpWhether(),
	"token":           httpWhether(),
	"field-name":      httpWhether(),
	"token-end":       {Value: httpIsInt},
	"token-start":     {Value: httpIsInt},
	"ows-end":         {Value: httpIsInt},
	"ows-start":       {Value: httpIsInt},
	"quoted-string": {Value: httpIsText, Reasons: httpReasons(true, "NO_OPENING_QUOTE", "UNCLOSED_QUOTE",
		"QUOTED_PAIR", "QUOTED_CHARACTER", "AFTER_CLOSING_QUOTE")},
	"token-or-quoted-string": {Value: httpIsText, WritesValue: true, NoText: true,
		WriterReasons: []string{"QUOTED_CHARACTER"}},
	"field-value": {Value: httpIsText, Reasons: httpReasons(true, "LEADING_WHITESPACE", "CR_LF_OR_NUL", "CONTROL",
		"BEYOND_ASCII", "TRAILING_WHITESPACE")},
	"list-elements": {Value: httpElementsShape},
	"media-range":   httpAcceptListing(httpRangeShape),
	"accept":        httpAcceptListing(httpAcceptShape),
	"accept-text":   {Value: httpIsText},
	"accept-weight": {Value: httpWeightShape, WritesValue: true, NoText: true},
}

// ── the values ──────────────────────────────────────────────────────────────────────────────

func httpMust[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// The formats of the upper bound, which read a value's canonical text to make the value: a
// MediaType, a MediaRange and an Accept are made by a read alone.
var (
	httpWideMedia  = httpMust(httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))}))
	httpWideAccept = httpMust(httpfield.NewAcceptFormat(httpfield.AcceptOptions{MaxLength: new(int64(8192))}))
)

// httpTchar is RFC 9110's tchar, by the README's words, for the adapter's own spelling.
func httpTchar(c byte) bool {
	return c < 0x80 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0)
}

// httpSpellValue is a parameter's value as the README's canonical text writes it: a token as
// itself, and otherwise quoted, with "\" before each '"' and "\".
func httpSpellValue(v string) string {
	token := v != ""
	for i := 0; i < len(v); i++ {
		token = token && httpTchar(v[i])
	}
	if token {
		return v
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range v {
		if r == '"' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

// httpParamsText is the parameters of a value's fields, in ascending order of their names.
func httpParamsText(m map[string]any) string {
	params, _ := m["parameters"].(map[string]any)
	var b strings.Builder
	for _, name := range sortedKeys(params) {
		b.WriteString(";" + name + "=" + httpSpellValue(params[name].(string)))
	}
	return b.String()
}

// httpWeightText is a weight in thousandths in the fewest digits, and nothing of 1,000.
func httpWeightText(w int64) string {
	switch w {
	case 1000:
		return ""
	case 0:
		return ";q=0"
	}
	return ";q=" + strings.TrimRight(fmt.Sprintf("0.%03d", w), "0")
}

// httpCanonical is the canonical text of a case's value, as the README spells it.
func httpCanonical(format string, fields any) string {
	switch format {
	case "media-type":
		m, _ := fields.(map[string]any)
		return fmt.Sprint(m["type"]) + "/" + fmt.Sprint(m["subtype"]) + httpParamsText(m)
	case "media-range":
		m, _ := fields.(map[string]any)
		w, _ := m["weight"].(int64)
		return fmt.Sprint(m["type"]) + "/" + fmt.Sprint(m["subtype"]) + httpParamsText(m) + httpWeightText(w)
	case "accept":
		l, _ := fields.([]any)
		parts := make([]string, len(l))
		for i, r := range l {
			parts[i] = httpCanonical("media-range", r)
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

// httpShortest is the shortest text that reads to a case's value: its canonical text, and of a
// field its ranges joined by "," alone, as RFC 9110's list rule reads them.
func httpShortest(format string, fields any) string {
	if format != "accept" {
		return httpCanonical(format, fields)
	}
	l, _ := fields.([]any)
	parts := make([]string, len(l))
	for i, r := range l {
		parts[i] = httpCanonical("media-range", r)
	}
	return strings.Join(parts, ",")
}

// httpPastUpperBound says whether every text that reads to a value is longer than the upper bound,
// 8,192 code points, which no read admits, so that the port can make no such value.
func httpPastUpperBound(format string, fields any) bool {
	return utf8.RuneCountInString(httpShortest(format, fields)) > 8192
}

// httpValueOf is the port's value of a case's value: its canonical text read by the format of
// the upper bound; nil where that text is past it, which each write of it then declines.
func httpValueOf(format string) func(fields any) (any, error) {
	return func(fields any) (any, error) {
		switch format {
		case "token-or-quoted-string":
			s, ok := fields.(string)
			if !ok {
				return nil, fmt.Errorf("a %T, and not a text", fields)
			}
			return s, nil
		case "accept-weight":
			return fields, nil
		}
		if httpPastUpperBound(format, fields) {
			return nil, nil
		}
		text := httpShortest(format, fields)
		var v any
		var err error
		switch format {
		case "media-type":
			v, err = httpWideMedia.Parse(text)
		case "media-range":
			v, err = httpWideAccept.ParseMediaRange(text)
		case "accept":
			v, err = httpWideAccept.Parse(text)
		}
		if err != nil {
			return nil, fmt.Errorf("the value's canonical text %q is not read: %v", text, err)
		}
		return v, nil
	}
}

// An httpAsk is the answers of a value's accessors through the Asker, and the first that is of
// another type than the accessor's own, which fails the read.
type httpAsk struct {
	ask *Asker
	err error
}

func (h *httpAsk) call(fn any, args ...any) []any {
	out, err := h.ask.Call(fn, args...)
	if err != nil && h.err == nil {
		h.err = err
	}
	if len(out) == 0 {
		out = []any{nil}
	}
	return out
}

func (h *httpAsk) wrong(name string, got []any) {
	if h.err == nil {
		h.err = fmt.Errorf("%s answered %v, of no type it answers", name, got)
	}
}

func (h *httpAsk) text(fn any, name string, v any) string {
	out := h.call(fn, v)
	if len(out) == 1 {
		if s, ok := out[0].(string); ok {
			return s
		}
	}
	h.wrong(name, out)
	return ""
}

// params is the parameters a value yields.
func (h *httpAsk) params(fn any, name string, v any) map[string]any {
	params := map[string]any{}
	out := h.call(fn, v)
	seq, ok := iter.Seq2[string, string](nil), len(out) == 1
	if ok {
		seq, ok = out[0].(iter.Seq2[string, string])
	}
	if !ok || seq == nil {
		h.wrong(name, out)
		return params
	}
	for k, x := range seq {
		params[k] = x
	}
	return params
}

func (h *httpAsk) rangeFields(r httpfield.MediaRange) map[string]any {
	weight := int64(0)
	out := h.call(httpfield.MediaRange.Weight, r)
	if w, ok := out[0].(int); len(out) == 1 && ok {
		weight = int64(w)
	} else {
		h.wrong("MediaRange.Weight", out)
	}
	return map[string]any{"type": h.text(httpfield.MediaRange.Type, "MediaRange.Type", r),
		"subtype":    h.text(httpfield.MediaRange.Subtype, "MediaRange.Subtype", r),
		"parameters": h.params(httpfield.MediaRange.Parameters, "MediaRange.Parameters", r), "weight": weight}
}

// httpFieldsOf is the case's fields of the library's value, read by its accessors through the
// Asker.
func httpFieldsOf(format string) func(v any, ask *Asker) (any, error) {
	return func(v any, ask *Asker) (any, error) {
		h := &httpAsk{ask: ask}
		var out any
		switch format {
		case "media-type":
			m, ok := v.(httpfield.MediaType)
			if !ok {
				return nil, fmt.Errorf("a %T, and not a MediaType", v)
			}
			fields := map[string]any{"type": h.text(httpfield.MediaType.Type, "MediaType.Type", m),
				"subtype":    h.text(httpfield.MediaType.Subtype, "MediaType.Subtype", m),
				"parameters": h.params(httpfield.MediaType.Parameters, "MediaType.Parameters", m)}
			got := h.call(httpfield.MediaType.Suffix, m)
			suffix, isText := got[0].(string)
			has, isBool := got[len(got)-1].(bool)
			switch {
			case len(got) != 2 || !isText || !isBool:
				h.wrong("MediaType.Suffix", got)
			case has:
				fields["suffix"] = suffix
			}
			out = fields
		case "media-range":
			r, ok := v.(httpfield.MediaRange)
			if !ok {
				return nil, fmt.Errorf("a %T, and not a MediaRange", v)
			}
			out = h.rangeFields(r)
		case "accept":
			a, ok := v.(httpfield.Accept)
			if !ok {
				return nil, fmt.Errorf("a %T, and not an Accept", v)
			}
			ranges := []any{}
			got := h.call(httpfield.Accept.Ranges, a)
			seq, ok := iter.Seq[httpfield.MediaRange](nil), len(got) == 1
			if ok {
				seq, ok = got[0].(iter.Seq[httpfield.MediaRange])
			}
			if !ok || seq == nil {
				h.wrong("Accept.Ranges", got)
			} else {
				for r := range seq {
					ranges = append(ranges, h.rangeFields(r))
				}
			}
			out = ranges
		case "accept-text":
			a, ok := v.(httpfield.Accept)
			if !ok {
				return nil, fmt.Errorf("a %T, and not an Accept", v)
			}
			out = h.text(httpfield.Accept.String, "Accept.String", a)
		default:
			switch x := v.(type) {
			case string, bool:
				return x, nil
			}
			return nil, fmt.Errorf("a %T, which no case of %s states", v, format)
		}
		if h.err != nil {
			return nil, h.err
		}
		return out, nil
	}
}

// ── the reads ───────────────────────────────────────────────────────────────────────────────

type httpAnswered struct{}

// httpValueFunction records what a media type's value function is handed.
func httpValueFunction(calls *Calls) []any {
	return []any{httpfield.MediaTypeValue[any](func(text string, from, to, slash, subtypeEnd int) any {
		calls.Of = append(calls.Of, []any{text, from, to, slash, subtypeEnd})
		return httpAnswered{}
	})}
}

// httpThroughParts is the fields of what a value function was handed: the range it was handed,
// read by the format of the upper bound, whose parts stand where the function was told.
func httpThroughParts(v any, calls *Calls) (any, error) {
	if _, ok := v.(httpAnswered); !ok || len(calls.Of) != 1 {
		return nil, fmt.Errorf("the value function was called %d times", len(calls.Of))
	}
	p := calls.Of[0]
	text, from, to, slash, end := p[0].(string), p[1].(int), p[2].(int), p[3].(int), p[4].(int)
	if from < 0 || to > len(text) || slash < from || end < slash || end > to {
		return nil, fmt.Errorf("the parts %d, %d, %d, %d are out of a text of %d", from, to, slash, end, len(text))
	}
	m, err := httpWideMedia.ParseRange(text, from, to)
	if err != nil {
		return nil, fmt.Errorf("the range handed is not read: %v", err)
	}
	if !strings.EqualFold(text[from:slash], m.Type()) || !strings.EqualFold(text[slash+1:end], m.Subtype()) {
		return nil, fmt.Errorf("the parts handed are not the type and the subtype")
	}
	params := map[string]any{}
	for k, x := range m.Parameters() {
		params[k] = x
	}
	out := map[string]any{"type": m.Type(), "subtype": m.Subtype(), "parameters": params}
	if s, ok := m.Suffix(); ok {
		out["suffix"] = s
	}
	return out, nil
}

func httpThroughString(v any, _ *Calls) (any, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	return nil, fmt.Errorf("the read answered a %T", v)
}

func httpAsGiven(_ any, text string) any { return text }

func httpReadsOf(format string) []Read {
	switch format {
	case "media-type":
		return []Read{
			{Name: "Parse", Kind: Raising},
			{Name: "TryParse", Kind: Quiet},
			{Name: "Valid", Kind: Whether},
			{Name: "ParseString", Kind: Raising, Answer: httpThroughString, Expected: httpAsGiven},
			{Name: "TryParseString", Kind: Quiet, Answer: httpThroughString, Expected: httpAsGiven},
			{Name: "ParseMediaTypeValue", Func: [3]any{httpfield.ParseMediaTypeValue[any], httpfield.ParseMediaTypeValueRange[any],
				httpfield.ParseMediaTypeValueBytes[any]}, Kind: Raising, Extra: httpValueFunction, Answer: httpThroughParts},
			{Name: "TryParseMediaTypeValue", Func: [3]any{httpfield.TryParseMediaTypeValue[any], httpfield.TryParseMediaTypeValueRange[any],
				httpfield.TryParseMediaTypeValueBytes[any]}, Kind: Quiet, Extra: httpValueFunction, Answer: httpThroughParts},
		}
	case "restricted-name":
		return []Read{{Name: "ValidMediaTypeName", Func: [3]any{httpfield.ValidMediaTypeName}, Kind: Whether}}
	case "token":
		return []Read{{Name: "ValidToken", Func: [3]any{httpfield.ValidToken, httpfield.ValidTokenRange, httpfield.ValidTokenBytes}, Kind: Whether}}
	case "field-name":
		return []Read{{Name: "ValidFieldName", Func: [3]any{httpfield.ValidFieldName, httpfield.ValidFieldNameRange,
			httpfield.ValidFieldNameBytes}, Kind: Whether}}
	case "quoted-string":
		return []Read{
			{Name: "ParseQuotedString", Func: [3]any{httpfield.ParseQuotedString, httpfield.ParseQuotedStringRange,
				httpfield.ParseQuotedStringBytes}, Kind: Raising, Answer: httpThroughString},
			{Name: "TryParseQuotedString", Func: [3]any{httpfield.TryParseQuotedString, httpfield.TryParseQuotedStringRange,
				httpfield.TryParseQuotedStringBytes}, Kind: Quiet, Answer: httpThroughString},
			{Name: "ValidQuotedString", Func: [3]any{httpfield.ValidQuotedString, httpfield.ValidQuotedStringRange,
				httpfield.ValidQuotedStringBytes}, Kind: Whether},
		}
	case "field-value":
		return []Read{
			{Name: "ParseFieldValue", Func: [3]any{httpfield.ParseFieldValue, httpfield.ParseFieldValueRange,
				httpfield.ParseFieldValueBytes}, Kind: Raising, Answer: httpThroughString},
			{Name: "TryParseFieldValue", Func: [3]any{httpfield.TryParseFieldValue, httpfield.TryParseFieldValueRange,
				httpfield.TryParseFieldValueBytes}, Kind: Quiet, Answer: httpThroughString},
			{Name: "ValidFieldValue", Func: [3]any{httpfield.ValidFieldValue, httpfield.ValidFieldValueRange,
				httpfield.ValidFieldValueBytes}, Kind: Whether},
		}
	case "media-range":
		return []Read{
			{Name: "ParseMediaRange", Kind: Raising},
			{Name: "TryParseMediaRange", Kind: Quiet},
			{Name: "ValidMediaRange", Kind: Whether},
		}
	case "accept":
		return []Read{
			{Name: "Parse", Kind: Raising},
			{Name: "TryParse", Kind: Quiet},
			{Name: "Valid", Kind: Whether},
			{Name: "ParseString", Kind: Raising, Answer: httpThroughString, Expected: httpAsGiven},
			{Name: "TryParseString", Kind: Quiet, Answer: httpThroughString, Expected: httpAsGiven},
		}
	case "accept-text":
		return []Read{
			{Name: "Parse", Kind: Raising},
			{Name: "TryParse", Kind: Quiet},
			{Name: "Valid", Kind: Whether},
		}
	}
	return nil
}

// ── the writes ──────────────────────────────────────────────────────────────────────────────

// httpParts is the canonical text of a media type and where its slash and its subtype's end
// stand, as a value function is handed them.
func httpParts(fields any) (string, int, int) {
	text := httpCanonical("media-type", fields)
	slash := strings.IndexByte(text, '/')
	end := strings.IndexByte(text, ';')
	if end < 0 {
		end = len(text)
	}
	return text, slash, end
}

func httpWritesOf(format string) []Write {
	held := func(_ any, v any) ([]any, bool) { return []any{v}, v != nil }
	switch format {
	case "media-type":
		return []Write{{Name: "Append", Args: held, Check: "Writable"},
			{Name: "AppendParts", Args: func(fields, v any) ([]any, bool) {
				text, slash, end := httpParts(fields)
				return []any{text, 0, len(text), slash, end}, v != nil
			}, Check: "WritableParts"}}
	case "media-range":
		return []Write{{Name: "AppendMediaRange", Args: held, Check: "WritableMediaRange"}}
	case "accept":
		return []Write{{Name: "Append", Args: held, Check: "Writable"}}
	case "token-or-quoted-string":
		return []Write{{Name: "AppendTokenOrQuotedString", Func: httpfield.AppendTokenOrQuotedString,
			Args: func(_, v any) ([]any, bool) { return []any{[]byte(nil), v}, true }}}
	}
	return nil
}

// The cause a write of a value declines it for: a canonical text past the upper bound, which no
// read admits, so that no value of the port's types holds it.
var httpPastBound = func(format string) Decline {
	return Decline{Why: "a canonical text longer than 8,192 code points, the upper bound: the port's " +
		"value is made by a read alone, and no read admits such a text",
		Of: func(fields, _ any) bool { return httpPastUpperBound(format, fields) }}
}

func httpPastBoundUnwritten(format string) func(c *Case) string {
	return func(c *Case) string {
		if c.HasValue && httpPastUpperBound(format, c.Value) {
			return "a value no text within the upper bound of 8,192 code points reads to, which the port's " +
				"types hold only as a read makes them"
		}
		return ""
	}
}

// ── the refusals ────────────────────────────────────────────────────────────────────────────

func httpRefusal(err error) (PortRefusal, bool) {
	bound := func(b int64) any {
		if b == -1 {
			return nil
		}
		return b
	}
	switch e := err.(type) {
	case *httpfield.MediaTypeSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *httpfield.MediaTypeConstraintError:
		return PortRefusal{Kind: KindConstraint, Name: string(e.Constraint), Index: -1, Count: e.Count, Bound: bound(e.Bound)}, true
	case *httpfield.AcceptSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *httpfield.AcceptConstraintError:
		return PortRefusal{Kind: KindConstraint, Name: string(e.Constraint), Index: -1, Count: e.Count, Bound: bound(e.Bound)}, true
	case *httpfield.FieldSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	}
	return PortRefusal{}, false
}

func httpHanded(method string, h map[string]any) PortRefusal {
	p := PortRefusal{Index: -1, Count: -1}
	switch method {
	case "Syntax":
		at, _ := h["index"].(int)
		p.Kind, p.Name, p.Index = KindSyntax, fmt.Sprint(h["reason"]), at
	case "Length":
		count, _ := h["count"].(int64)
		p.Kind, p.Name, p.Count, p.Bound = KindConstraint, fmt.Sprint(h["constraint"]), count, h["bound"]
	case "Constraint":
		p.Kind, p.Name = KindConstraint, fmt.Sprint(h["constraint"])
	default:
		p.Kind, p.Name = "no refusal of the library", method
	}
	return p
}

// ── the formats ─────────────────────────────────────────────────────────────────────────────

func httpNames(options map[string]any, name string) []string {
	l, ok := options[name].([]any)
	if !ok {
		return nil
	}
	out := []string{}
	for _, x := range l {
		out = append(out, x.(string))
	}
	return out
}

func httpIntOption(options map[string]any, name string) *int64 {
	if n, ok := options[name].(int64); ok {
		return &n
	}
	return nil
}

func httpMediaOptions(options map[string]any, callers *Callers) (any, error) {
	o := httpfield.MediaTypeOptions{MinLength: httpIntOption(options, "min_length"), MaxLength: httpIntOption(options, "max_length"),
		Types: httpNames(options, "types"), Suffixes: httpNames(options, "suffixes")}
	if b, ok := options["allow_parameters"].(bool); ok {
		o.AllowParameters = &b
	}
	if callers != nil {
		if r, ok := callers.Read.(httpfield.MediaTypeReadRefusal); ok {
			o.ReadRefusal = r
		}
		if w, ok := callers.Write.(httpfield.MediaTypeWriteRefusal); ok {
			o.WriteRefusal = w
		}
	}
	return o, nil
}

func httpAcceptOptions(options map[string]any, callers *Callers) (any, error) {
	o := httpfield.AcceptOptions{MinLength: httpIntOption(options, "min_length"), MaxLength: httpIntOption(options, "max_length")}
	if callers != nil {
		if r, ok := callers.Read.(httpfield.AcceptReadRefusal); ok {
			o.ReadRefusal = r
		}
		if w, ok := callers.Write.(httpfield.AcceptWriteRefusal); ok {
			o.WriteRefusal = w
		}
	}
	return o, nil
}

// ── what More asks: the questions of a code point and of an index ───────────────────────────

// httpPoints is the code points of an octet index into text.
func httpPoints(text string, at int) int64 {
	if at < 0 || at > len(text) {
		return -1
	}
	return int64(utf8.RuneCountInString(text[:at]))
}

// httpAround is what stands about a case's text in a range: a character beyond U+FFFF and one a
// read past the range would take, before; and one such after.
var httpAround = map[string][2]string{
	"token-end": {"\U0001F600a", "b"}, "token-start": {"\U0001F600a", "b"},
	"ows-end": {"\U0001F600 ", " "}, "ows-start": {"\U0001F600 ", " "},
	"list-elements": {"\U0001F600a,", ",b"},
}

var httpRuns = map[string]func(string, int, int) int{"token-end": httpfield.TokenEnd, "token-start": httpfield.TokenStart,
	"ows-end": httpfield.OWSEnd, "ows-start": httpfield.OWSStart}

// httpSubject is the text a case reads, of its input or its octets.
func httpSubject(c *Case) string {
	if c.HasOctets {
		return string(c.Octets)
	}
	return c.Text()
}

// httpReadValue is the value a case's text reads to by the format of its options, asked by no
// question of the run: the value More asks its texts and parameters of.
func httpReadValue(c *Case) (any, error) {
	text := httpSubject(c)
	switch c.Format {
	case "media-type":
		o, _ := httpMediaOptions(c.Options, nil)
		f, err := httpfield.NewMediaTypeFormat(o.(httpfield.MediaTypeOptions))
		if err != nil {
			return nil, err
		}
		return f.Parse(text)
	case "media-range", "accept":
		o, _ := httpAcceptOptions(c.Options, nil)
		f, err := httpfield.NewAcceptFormat(o.(httpfield.AcceptOptions))
		if err != nil {
			return nil, err
		}
		if c.Format == "accept" {
			return f.Parse(text)
		}
		return f.ParseMediaRange(text)
	}
	return nil, fmt.Errorf("no value of %s", c.Format)
}

// httpTextsAccepted says whether a case is a text accepted whose written text More holds.
func httpTextsAccepted(c *Case) bool {
	return (c.HasInput || c.HasOctets) && c.Refused == nil && c.HasAccepted && c.HasWritten
}

// httpUnmarshalAsked says whether More asks MediaType.UnmarshalText of a case: a text of no option,
// which UnmarshalText reads as the standard format does.
func httpUnmarshalAsked(c *Case) bool {
	return c.Format == "media-type" && c.HasInput && c.Options == nil && (c.Refused == nil || c.Refused["reason"] != nil ||
		c.Refused["constraint"] != nil)
}

// httpValueMore asks a value read of its own text, which is the case's written, and of each of its
// parameters by name; and of a media type's text of no option, UnmarshalText.
func httpValueMore(c *Case, ask *Asker) []string {
	var faults []string
	if httpTextsAccepted(c) {
		v, err := httpReadValue(c)
		if err != nil {
			return []string{fmt.Sprintf("the text is not read: %v", err)}
		}
		want := string(c.Written)
		var texts [][2]any
		var params map[string]any
		switch x := v.(type) {
		case httpfield.MediaType:
			texts = [][2]any{{httpfield.MediaType.String, "String"}, {httpfield.MediaType.MarshalText, "MarshalText"}}
			params, _ = c.Accepted.(map[string]any)["parameters"].(map[string]any)
			for _, name := range sortedKeys(params) {
				out, err := ask.Call(httpfield.MediaType.Parameter, x, name)
				if err != nil || len(out) != 2 || out[0] != params[name] || out[1] != true {
					faults = append(faults, fmt.Sprintf("Parameter(%q) answered %v, expected %s", name, out, shown(params[name])))
				}
			}
		case httpfield.MediaRange:
			texts = [][2]any{{httpfield.MediaRange.String, "String"}}
			params, _ = c.Accepted.(map[string]any)["parameters"].(map[string]any)
			for _, name := range sortedKeys(params) {
				out, err := ask.Call(httpfield.MediaRange.Parameter, x, name)
				if err != nil || len(out) != 2 || out[0] != params[name] || out[1] != true {
					faults = append(faults, fmt.Sprintf("Parameter(%q) answered %v, expected %s", name, out, shown(params[name])))
				}
			}
		case httpfield.Accept:
			texts = [][2]any{{httpfield.Accept.String, "String"}}
		}
		for _, t := range texts {
			out, err := ask.Call(t[0], v)
			if err != nil {
				return append(faults, err.Error())
			}
			got := ""
			switch w := out[0].(type) {
			case string:
				got = w
			case []byte:
				got = string(w)
				if len(out) == 2 && out[1] != nil {
					faults = append(faults, fmt.Sprintf("%s refused: %v", t[1], out[1]))
				}
			}
			if got != want {
				faults = append(faults, fmt.Sprintf("%s answered %q, expected %q", t[1], got, want))
			}
		}
	}
	if httpUnmarshalAsked(c) {
		var m httpfield.MediaType
		out, err := ask.Call((*httpfield.MediaType).UnmarshalText, &m, []byte(c.Text()))
		if err != nil {
			return append(faults, err.Error())
		}
		refusal, _ := out[0].(error)
		switch {
		case c.Refused == nil && refusal != nil:
			faults = append(faults, fmt.Sprintf("UnmarshalText refused: %v, expected accepted", refusal))
		case c.Refused == nil && c.HasWritten && m.String() != string(c.Written):
			faults = append(faults, fmt.Sprintf("UnmarshalText read %q, expected %q", m.String(), string(c.Written)))
		case c.Refused != nil && refusal == nil:
			faults = append(faults, "UnmarshalText accepted, expected refused")
		case c.Refused != nil:
			p, ok := httpRefusal(refusal)
			name, _ := c.Refused["reason"].(string)
			if name == "" {
				name, _ = c.Refused["constraint"].(string)
				name = httpCamel(name)
			}
			at := int64(-1)
			if p.Index >= 0 {
				at = httpPoints(c.Text(), p.Index)
			}
			wantAt, hasAt := c.Refused["index"].(int64)
			if !hasAt {
				wantAt = -1
			}
			if !ok || p.Name != name || at != wantAt {
				faults = append(faults, fmt.Sprintf("UnmarshalText refused with %s at %d, expected %s at %d", p.Name, at, name, wantAt))
			}
		}
	}
	return faults
}

// httpCamel is a constraint's name as the port spells it: min_length is MinLength.
func httpCamel(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

// httpMore asks a case of a code point, of a run's index, and of a list's elements: each of the
// whole text and of a range of a larger one, whose index counts from the larger one's start.
func httpMore(c *Case, ask *Asker) []string {
	text := c.Text()
	switch c.Format {
	case "media-type", "media-range", "accept":
		return httpValueMore(c, ask)
	case "tchar", "ows-char":
		fn := any(httpfield.IsTchar)
		if c.Format == "ows-char" {
			fn = httpfield.IsOWSChar
		}
		if len(c.Input) != 1 {
			return []string{fmt.Sprintf("the input is %d code points, not one", len(c.Input))}
		}
		out, err := ask.Call(fn, c.Input[0])
		if err != nil {
			return []string{err.Error()}
		}
		if out[0] != c.Accepted {
			return []string{fmt.Sprintf("answered %v, expected %v", out[0], c.Accepted)}
		}
		return nil
	case "token-end", "token-start", "ows-end", "ows-start":
		want, _ := c.Accepted.(int64)
		around := httpAround[c.Format]
		var faults []string
		for _, g := range []struct {
			text     string
			from, to int
		}{{text, 0, len(text)}, {around[0] + text + around[1], len(around[0]), len(around[0]) + len(text)}} {
			out, err := ask.Call(httpRuns[c.Format], g.text, g.from, g.to)
			if err != nil {
				return []string{err.Error()}
			}
			at := out[0].(int)
			if at < g.from || at > g.to {
				faults = append(faults, fmt.Sprintf("answered %d, outside %d to %d", at, g.from, g.to))
			} else if got := httpPoints(g.text[g.from:g.to], at-g.from); got != want {
				faults = append(faults, fmt.Sprintf("answered %d code points into the text, and of %d, expected %d",
					got, g.from, want))
			}
		}
		return faults
	case "list-elements":
		around := httpAround[c.Format]
		var faults []string
		for _, g := range []struct {
			text     string
			from, to int
		}{{text, 0, len(text)}, {around[0] + text + around[1], len(around[0]), len(around[0]) + len(text)}} {
			got := []any{}
			start, err := httpAskInt(ask, httpfield.ListElementStart, g.text, g.from, g.to)
			for err == nil && start < g.to {
				var end int
				if end, err = httpAskInt(ask, httpfield.ListElementEnd, g.text, start, g.to); err != nil {
					break
				}
				got = append(got, map[string]any{"from": httpPoints(g.text[g.from:], start-g.from),
					"to": httpPoints(g.text[g.from:], end-g.from)})
				start, err = httpAskInt(ask, httpfield.ListElementStart, g.text, end, g.to)
			}
			if err != nil {
				return []string{err.Error()}
			}
			if !sameJSON(got, c.Accepted) {
				faults = append(faults, fmt.Sprintf("the elements of a range from %d are %s, expected %s", g.from,
					shown(got), shown(c.Accepted)))
			}
		}
		return faults
	}
	return nil
}

func httpAskInt(ask *Asker, fn any, args ...any) (int, error) {
	out, err := ask.Call(fn, args...)
	if err != nil {
		return 0, err
	}
	return out[0].(int), nil
}

// httpMoreRequired is what httpMore asks of a case, each name once a call.
func httpMoreRequired(c *Case) []string {
	if c.OptionsRefused() || c.HasValue {
		return nil
	}
	switch c.Format {
	case "media-type", "media-range", "accept":
		var out []string
		typ := map[string]string{"media-type": "MediaType", "media-range": "MediaRange", "accept": "Accept"}[c.Format]
		if httpTextsAccepted(c) {
			out = append(out, typ+".String")
			if c.Format == "media-type" {
				out = append(out, "MediaType.MarshalText")
			}
			if c.Format != "accept" {
				params, _ := c.Accepted.(map[string]any)["parameters"].(map[string]any)
				for range params {
					out = append(out, typ+".Parameter")
				}
			}
		}
		if httpUnmarshalAsked(c) {
			out = append(out, "MediaType.UnmarshalText")
		}
		return out
	case "tchar":
		return []string{"IsTchar"}
	case "ows-char":
		return []string{"IsOWSChar"}
	case "token-end":
		return []string{"TokenEnd", "TokenEnd"}
	case "token-start":
		return []string{"TokenStart", "TokenStart"}
	case "ows-end":
		return []string{"OWSEnd", "OWSEnd"}
	case "ows-start":
		return []string{"OWSStart", "OWSStart"}
	case "list-elements":
		l, _ := c.Accepted.([]any)
		var out []string
		for range 2 {
			out = append(out, "ListElementStart")
			for range l {
				out = append(out, "ListElementEnd", "ListElementStart")
			}
		}
		return out
	}
	return nil
}

// httpUnasked is the methods of a format no question asks: each accessor of an option, which a
// case asks through the format its options make.
func httpUnasked(format string) map[string]string {
	const accessor = "an accessor of an option, which the format the case's options make holds; TestTheAccessorsAnswerWhatHolds"
	switch format {
	case "media-type":
		return map[string]string{"MinLength": accessor, "MaxLength": accessor, "AllowParameters": accessor,
			"Types": accessor, "Suffixes": accessor}
	case "media-range", "accept", "accept-text":
		return map[string]string{"MinLength": accessor, "MaxLength": accessor}
	}
	return nil
}

var httpFieldTypes = map[Kind]reflect.Type{KindSyntax: reflect.TypeFor[*httpfield.FieldSyntaxError]()}

func httpFormatAdapter(format string) *FormatAdapter {
	fa := &FormatAdapter{
		Listing:      httpListings[format],
		Reads:        httpReadsOf(format),
		Writes:       httpWritesOf(format),
		RefusalTypes: httpFieldTypes,
		Value:        httpValueOf(format),
		FieldsAsk:    httpFieldsOf(format),
		Around:       [2]string{"\U0001F40D\xff", "\xfe\U0001F980"},
		AroundOctets: [2][]byte{[]byte("\xc2\xa7\xff"), []byte("\xfe\xe2\x80\xa0")},
		Continues:    [2]string{"a", "b"},
	}
	switch format {
	case "media-type":
		fa.Factory, fa.Options = httpfield.NewMediaTypeFormat, httpMediaOptions
		fa.StandardName, fa.Standard = "StandardMediaType", httpfield.StandardMediaType
		fa.WriteText = &WriteText{"AppendString", "WritableString"}
		fa.Refusals = [2]reflect.Type{reflect.TypeFor[httpfield.MediaTypeReadRefusal](), reflect.TypeFor[httpfield.MediaTypeWriteRefusal]()}
		fa.Callers = func(r, w *Caller) (any, any) { return httpMediaRead{r}, httpMediaWrite{w} }
		fa.RefusalTypes = map[Kind]reflect.Type{KindSyntax: reflect.TypeFor[*httpfield.MediaTypeSyntaxError](),
			KindConstraint: reflect.TypeFor[*httpfield.MediaTypeConstraintError]()}
		fa.Spelling = func(_ *Case, fields any) (string, bool) { return httpCanonical(format, fields), true }
		fa.Declines = map[string]Decline{"Append": httpPastBound(format), "AppendParts": httpPastBound(format)}
		fa.Unwritten = httpPastBoundUnwritten(format)
	case "media-range", "accept", "accept-text":
		fa.Factory, fa.Options = httpfield.NewAcceptFormat, httpAcceptOptions
		fa.StandardName, fa.Standard = "StandardAccept", httpfield.StandardAccept
		fa.Refusals = [2]reflect.Type{reflect.TypeFor[httpfield.AcceptReadRefusal](), reflect.TypeFor[httpfield.AcceptWriteRefusal]()}
		fa.Callers = func(r, w *Caller) (any, any) { return httpAcceptRead{r}, httpAcceptWrite{w} }
		fa.RefusalTypes = map[Kind]reflect.Type{KindSyntax: reflect.TypeFor[*httpfield.AcceptSyntaxError](),
			KindConstraint: reflect.TypeFor[*httpfield.AcceptConstraintError]()}
		fa.Spelling = func(_ *Case, fields any) (string, bool) { return httpCanonical(format, fields), true }
		if format == "accept" {
			fa.WriteText = &WriteText{"AppendString", "WritableString"}
		}
		if format != "accept-text" {
			fa.Declines = map[string]Decline{fa.Writes[0].Name: httpPastBound(format)}
			fa.Unwritten = httpPastBoundUnwritten(format)
		}
		fa.Continues = [2]string{"z", "z"}
	}
	if fa.Factory != nil {
		fa.OptionsRefusal = reflect.TypeOf(errors.New(""))
		fa.Handed = httpHanded
		fa.Unasked = httpUnasked(format)
	}
	switch format {
	case "tchar", "ows-char", "token-end", "token-start", "ows-end", "ows-start", "list-elements",
		"media-type", "media-range", "accept":
		fa.More, fa.MoreRequired = httpMore, httpMoreRequired
	case "accept-weight":
		fa.Unwritten = func(*Case) string {
			return "the weight a field gives a media type is Accept.Weight, which answers an int and no " +
				"text, and a value's case asks no More"
		}
	case "token-or-quoted-string":
		fa.Continues = [2]string{"a", "b"}
	}
	return fa
}

func portAdapter() *Adapter {
	formats := map[string]*FormatAdapter{}
	for format := range httpListings {
		formats[format] = httpFormatAdapter(format)
	}
	return &Adapter{
		Hub: "ltr8-http", Pin: httpHubPin, Root: "..", Fetched: ".references/hubs/ltr8-http",
		Script: "../scripts/fetch-references.sh", Source: "..",
		Formats: formats,
		Counts:  httpCounts,
		FieldsAsks: []string{"MediaType.Type", "MediaType.Subtype", "MediaType.Parameters", "MediaType.Suffix",
			"MediaRange.Type", "MediaRange.Subtype", "MediaRange.Parameters", "MediaRange.Weight", "Accept.Ranges",
			"Accept.String"},
		SetAside: map[string]string{
			"MediaType.Equal":  "an equality of two values, which no case states; TestEqualityAndTheKeyOfAMap",
			"MediaRange.Equal": "an equality of two values, which no case states; TestEqualityOfRangesAndFields",
			"Accept.Equal":     "an equality of two values, which no case states; TestEqualityOfRangesAndFields",
			"MediaRange.Matches": "whether a range matches a media type, which no case states; " +
				"TestARangeMatches",
			"Accept.Weight": "the weight a field gives a media type, which accept-weight states of a value, " +
				"and a value's case asks no question that answers a figure; TestTheWeightOfAMediaType",
		},
		Sections: map[string]Section{
			"The choices": {Why: "the choices within families, asked through their cases"},
			"The tools":   {Why: "the hub's tools, of which the shared tests run the plants"},
		},
		Refusal: httpRefusal,
		Declared: map[string]string{
			capLone: "a Go string is of bytes, and holds no lone surrogate; the port reads octets",
		},
		Members: map[reflect.Type]map[string][]string{reflect.TypeFor[*httpfield.AcceptFormat](): httpAcceptMembers()},
	}
}

// httpAcceptMembers is each method of the AcceptFormat by the formats it serves: a range of
// media-range, and a field of accept and accept-text.
func httpAcceptMembers() map[string][]string {
	out := map[string][]string{}
	for _, m := range []string{"ParseMediaRange", "TryParseMediaRange", "ValidMediaRange"} {
		for _, form := range []string{"", "Range", "Bytes"} {
			out[m+form] = []string{"media-range"}
		}
	}
	out["AppendMediaRange"], out["WritableMediaRange"] = []string{"media-range"}, []string{"media-range"}
	for _, m := range []string{"Parse", "TryParse", "Valid"} {
		for _, form := range []string{"", "Range", "Bytes"} {
			out[m+form] = []string{"accept", "accept-text"}
		}
	}
	for _, m := range []string{"ParseString", "TryParseString"} {
		for _, form := range []string{"", "Range", "Bytes"} {
			out[m+form] = []string{"accept"}
		}
	}
	for _, m := range []string{"Append", "Writable", "AppendString", "WritableString"} {
		out[m] = []string{"accept"}
	}
	return out
}

// The figures at the pin: the cases judged, those each declaration skips, and each entry point's
// times.
var httpCounts = Counts{Run: 18040, Skipped: map[string]int{capLone: 385}, Asked: map[string]int{
	"Accept.Ranges":                                            191984,
	"Accept.String":                                            6280,
	"Append(into a full slice)":                                12330,
	"Append(into a full slice) again":                          354,
	"Append(into room)":                                        12330,
	"Append(into room) again":                                  354,
	"AppendMediaRange(into a full slice)":                      1225,
	"AppendMediaRange(into room)":                              1225,
	"AppendParts(into a full slice)":                           5357,
	"AppendParts(into a full slice) again":                     354,
	"AppendParts(into room)":                                   5357,
	"AppendParts(into room) again":                             354,
	"AppendString(into a full slice)":                          35217,
	"AppendString(into room)":                                  35217,
	"AppendTokenOrQuotedString":                                365,
	"IsOWSChar":                                                378,
	"IsTchar":                                                  378,
	"ListElementEnd":                                           15342,
	"ListElementStart":                                         17780,
	"MediaRange.Parameter":                                     90,
	"MediaRange.Parameters":                                    322522,
	"MediaRange.String":                                        256,
	"MediaRange.Subtype":                                       322522,
	"MediaRange.Type":                                          322522,
	"MediaRange.Weight":                                        322522,
	"MediaType.MarshalText":                                    1133,
	"MediaType.Parameter":                                      795,
	"MediaType.Parameters":                                     126648,
	"MediaType.String":                                         1133,
	"MediaType.Subtype":                                        126648,
	"MediaType.Suffix":                                         126648,
	"MediaType.Type":                                           126648,
	"MediaType.UnmarshalText":                                  2254,
	"NewAcceptFormat":                                          16,
	"NewAcceptFormat with the reader's read refusal alone":     16,
	"NewAcceptFormat with the reader's refusals":               16,
	"NewAcceptFormat with the reader's write refusal alone":    16,
	"NewMediaTypeFormat":                                       43,
	"NewMediaTypeFormat with the reader's read refusal alone":  43,
	"NewMediaTypeFormat with the reader's refusals":            43,
	"NewMediaTypeFormat with the reader's write refusal alone": 43,
	"OWSEnd":                                                      518,
	"OWSStart":                                                    518,
	"Parse(a string)":                                             36565,
	"ParseBytes(among octets of no UTF-8)":                        36565,
	"ParseBytes(among what it reads)":                             36565,
	"ParseBytes(cut at its end)":                                  36565,
	"ParseBytes(whole)":                                           36565,
	"ParseBytes(with room past it)":                               36565,
	"ParseFieldValue(a string)":                                   1011,
	"ParseFieldValueBytes(among octets of no UTF-8)":              1011,
	"ParseFieldValueBytes(among what it reads)":                   1011,
	"ParseFieldValueBytes(cut at its end)":                        1011,
	"ParseFieldValueBytes(whole)":                                 1011,
	"ParseFieldValueBytes(with room past it)":                     1011,
	"ParseFieldValueRange(among characters past U+FFFF)":          1011,
	"ParseFieldValueRange(among no UTF-8)":                        1011,
	"ParseFieldValueRange(among what it reads)":                   1011,
	"ParseMediaRange(a string)":                                   3300,
	"ParseMediaRangeBytes(among octets of no UTF-8)":              3300,
	"ParseMediaRangeBytes(among what it reads)":                   3300,
	"ParseMediaRangeBytes(cut at its end)":                        3300,
	"ParseMediaRangeBytes(whole)":                                 3300,
	"ParseMediaRangeBytes(with room past it)":                     3300,
	"ParseMediaRangeRange(among characters past U+FFFF)":          3300,
	"ParseMediaRangeRange(among no UTF-8)":                        3300,
	"ParseMediaRangeRange(among what it reads)":                   3300,
	"ParseMediaTypeValue(a string)":                               10977,
	"ParseMediaTypeValueBytes(among octets of no UTF-8)":          10977,
	"ParseMediaTypeValueBytes(among what it reads)":               10977,
	"ParseMediaTypeValueBytes(cut at its end)":                    10977,
	"ParseMediaTypeValueBytes(whole)":                             10977,
	"ParseMediaTypeValueBytes(with room past it)":                 10977,
	"ParseMediaTypeValueRange(among characters past U+FFFF)":      10977,
	"ParseMediaTypeValueRange(among no UTF-8)":                    10977,
	"ParseMediaTypeValueRange(among what it reads)":               10977,
	"ParseQuotedString(a string)":                                 1200,
	"ParseQuotedStringBytes(among octets of no UTF-8)":            1200,
	"ParseQuotedStringBytes(among what it reads)":                 1200,
	"ParseQuotedStringBytes(cut at its end)":                      1200,
	"ParseQuotedStringBytes(whole)":                               1200,
	"ParseQuotedStringBytes(with room past it)":                   1200,
	"ParseQuotedStringRange(among characters past U+FFFF)":        1200,
	"ParseQuotedStringRange(among no UTF-8)":                      1200,
	"ParseQuotedStringRange(among what it reads)":                 1200,
	"ParseRange(among characters past U+FFFF)":                    36565,
	"ParseRange(among no UTF-8)":                                  36565,
	"ParseRange(among what it reads)":                             36565,
	"ParseString(a string)":                                       36401,
	"ParseStringBytes(among octets of no UTF-8)":                  36401,
	"ParseStringBytes(among what it reads)":                       36401,
	"ParseStringBytes(cut at its end)":                            36401,
	"ParseStringBytes(whole)":                                     36401,
	"ParseStringBytes(with room past it)":                         36401,
	"ParseStringRange(among characters past U+FFFF)":              36401,
	"ParseStringRange(among no UTF-8)":                            36401,
	"ParseStringRange(among what it reads)":                       36401,
	"TokenEnd":                                                    518,
	"TokenStart":                                                  518,
	"TryParse(a string)":                                          36565,
	"TryParseBytes(among octets of no UTF-8)":                     36565,
	"TryParseBytes(among what it reads)":                          36565,
	"TryParseBytes(cut at its end)":                               36565,
	"TryParseBytes(whole)":                                        36565,
	"TryParseBytes(with room past it)":                            36565,
	"TryParseFieldValue(a string)":                                1011,
	"TryParseFieldValueBytes(among octets of no UTF-8)":           1011,
	"TryParseFieldValueBytes(among what it reads)":                1011,
	"TryParseFieldValueBytes(cut at its end)":                     1011,
	"TryParseFieldValueBytes(whole)":                              1011,
	"TryParseFieldValueBytes(with room past it)":                  1011,
	"TryParseFieldValueRange(among characters past U+FFFF)":       1011,
	"TryParseFieldValueRange(among no UTF-8)":                     1011,
	"TryParseFieldValueRange(among what it reads)":                1011,
	"TryParseMediaRange(a string)":                                3300,
	"TryParseMediaRangeBytes(among octets of no UTF-8)":           3300,
	"TryParseMediaRangeBytes(among what it reads)":                3300,
	"TryParseMediaRangeBytes(cut at its end)":                     3300,
	"TryParseMediaRangeBytes(whole)":                              3300,
	"TryParseMediaRangeBytes(with room past it)":                  3300,
	"TryParseMediaRangeRange(among characters past U+FFFF)":       3300,
	"TryParseMediaRangeRange(among no UTF-8)":                     3300,
	"TryParseMediaRangeRange(among what it reads)":                3300,
	"TryParseMediaTypeValue(a string)":                            10977,
	"TryParseMediaTypeValueBytes(among octets of no UTF-8)":       10977,
	"TryParseMediaTypeValueBytes(among what it reads)":            10977,
	"TryParseMediaTypeValueBytes(cut at its end)":                 10977,
	"TryParseMediaTypeValueBytes(whole)":                          10977,
	"TryParseMediaTypeValueBytes(with room past it)":              10977,
	"TryParseMediaTypeValueRange(among characters past U+FFFF)":   10977,
	"TryParseMediaTypeValueRange(among no UTF-8)":                 10977,
	"TryParseMediaTypeValueRange(among what it reads)":            10977,
	"TryParseQuotedString(a string)":                              1200,
	"TryParseQuotedStringBytes(among octets of no UTF-8)":         1200,
	"TryParseQuotedStringBytes(among what it reads)":              1200,
	"TryParseQuotedStringBytes(cut at its end)":                   1200,
	"TryParseQuotedStringBytes(whole)":                            1200,
	"TryParseQuotedStringBytes(with room past it)":                1200,
	"TryParseQuotedStringRange(among characters past U+FFFF)":     1200,
	"TryParseQuotedStringRange(among no UTF-8)":                   1200,
	"TryParseQuotedStringRange(among what it reads)":              1200,
	"TryParseRange(among characters past U+FFFF)":                 36565,
	"TryParseRange(among no UTF-8)":                               36565,
	"TryParseRange(among what it reads)":                          36565,
	"TryParseString(a string)":                                    36401,
	"TryParseStringBytes(among octets of no UTF-8)":               36401,
	"TryParseStringBytes(among what it reads)":                    36401,
	"TryParseStringBytes(cut at its end)":                         36401,
	"TryParseStringBytes(whole)":                                  36401,
	"TryParseStringBytes(with room past it)":                      36401,
	"TryParseStringRange(among characters past U+FFFF)":           36401,
	"TryParseStringRange(among no UTF-8)":                         36401,
	"TryParseStringRange(among what it reads)":                    36401,
	"Valid(a string)":                                             36565,
	"ValidBytes(among octets of no UTF-8)":                        36565,
	"ValidBytes(among what it reads)":                             36565,
	"ValidBytes(cut at its end)":                                  36565,
	"ValidBytes(whole)":                                           36565,
	"ValidBytes(with room past it)":                               36565,
	"ValidFieldName(a string)":                                    648,
	"ValidFieldNameBytes(among octets of no UTF-8)":               648,
	"ValidFieldNameBytes(among what it reads)":                    648,
	"ValidFieldNameBytes(cut at its end)":                         648,
	"ValidFieldNameBytes(whole)":                                  648,
	"ValidFieldNameBytes(with room past it)":                      648,
	"ValidFieldNameRange(among characters past U+FFFF)":           648,
	"ValidFieldNameRange(among no UTF-8)":                         648,
	"ValidFieldNameRange(among what it reads)":                    648,
	"ValidFieldValue(a string)":                                   1011,
	"ValidFieldValueBytes(among octets of no UTF-8)":              1011,
	"ValidFieldValueBytes(among what it reads)":                   1011,
	"ValidFieldValueBytes(cut at its end)":                        1011,
	"ValidFieldValueBytes(whole)":                                 1011,
	"ValidFieldValueBytes(with room past it)":                     1011,
	"ValidFieldValueRange(among characters past U+FFFF)":          1011,
	"ValidFieldValueRange(among no UTF-8)":                        1011,
	"ValidFieldValueRange(among what it reads)":                   1011,
	"ValidMediaRange(a string)":                                   3300,
	"ValidMediaRangeBytes(among octets of no UTF-8)":              3300,
	"ValidMediaRangeBytes(among what it reads)":                   3300,
	"ValidMediaRangeBytes(cut at its end)":                        3300,
	"ValidMediaRangeBytes(whole)":                                 3300,
	"ValidMediaRangeBytes(with room past it)":                     3300,
	"ValidMediaRangeRange(among characters past U+FFFF)":          3300,
	"ValidMediaRangeRange(among no UTF-8)":                        3300,
	"ValidMediaRangeRange(among what it reads)":                   3300,
	"ValidMediaTypeName(a string)":                                353,
	"ValidQuotedString(a string)":                                 1200,
	"ValidQuotedStringBytes(among octets of no UTF-8)":            1200,
	"ValidQuotedStringBytes(among what it reads)":                 1200,
	"ValidQuotedStringBytes(cut at its end)":                      1200,
	"ValidQuotedStringBytes(whole)":                               1200,
	"ValidQuotedStringBytes(with room past it)":                   1200,
	"ValidQuotedStringRange(among characters past U+FFFF)":        1200,
	"ValidQuotedStringRange(among no UTF-8)":                      1200,
	"ValidQuotedStringRange(among what it reads)":                 1200,
	"ValidRange(among characters past U+FFFF)":                    36565,
	"ValidRange(among no UTF-8)":                                  36565,
	"ValidRange(among what it reads)":                             36565,
	"ValidToken(a string)":                                        648,
	"ValidTokenBytes(among octets of no UTF-8)":                   648,
	"ValidTokenBytes(among what it reads)":                        648,
	"ValidTokenBytes(cut at its end)":                             648,
	"ValidTokenBytes(whole)":                                      648,
	"ValidTokenBytes(with room past it)":                          648,
	"ValidTokenRange(among characters past U+FFFF)":               648,
	"ValidTokenRange(among no UTF-8)":                             648,
	"ValidTokenRange(among what it reads)":                        648,
	"Writable":                                                    12330,
	"Writable again":                                              354,
	"WritableMediaRange":                                          1225,
	"WritableParts":                                               5357,
	"WritableParts again":                                         354,
	"WritableString":                                              35217,
	"by NewAcceptFormat":                                          335370,
	"by NewAcceptFormat with the reader's read refusal alone":     25347,
	"by NewAcceptFormat with the reader's refusals":               335370,
	"by NewAcceptFormat with the reader's write refusal alone":    310023,
	"by NewMediaTypeFormat":                                       193995,
	"by NewMediaTypeFormat with the reader's read refusal alone":  16839,
	"by NewMediaTypeFormat with the reader's refusals":            193995,
	"by NewMediaTypeFormat with the reader's write refusal alone": 177156,
	"by StandardAccept":                                           332364,
	"by StandardMediaType":                                        173211,
	"by the package":                                              72079,
	"held by no write: a value no text within the upper bound of 8,192 code points reads to, which the port's types hold only as a read makes them": 6,
	"held by no write: the weight a field gives a media type is Accept.Weight, which answers an int and no text, and a value's case asks no More":   262,
	"read again": 118,
	"read back":  3077,
}}

// ── the reader's caller refusals ────────────────────────────────────────────────────────────

type httpMediaRead struct{ c *Caller }

func (r httpMediaRead) Syntax(text string, from, to int, f *httpfield.MediaTypeFormat, reason httpfield.MediaTypeReason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r httpMediaRead) Length(text string, from, to int, f *httpfield.MediaTypeFormat, constraint httpfield.MediaTypeConstraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

func (r httpMediaRead) Constraint(text string, from, to int, f *httpfield.MediaTypeFormat, constraint httpfield.MediaTypeConstraint, slash, subtypeEnd int) error {
	return r.c.Call("Constraint", text, from, to, f, constraint, slash, subtypeEnd)
}

type httpMediaWrite struct{ c *Caller }

func (r httpMediaWrite) Syntax(text string, f *httpfield.MediaTypeFormat, reason httpfield.MediaTypeReason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r httpMediaWrite) Length(f *httpfield.MediaTypeFormat, constraint httpfield.MediaTypeConstraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r httpMediaWrite) Constraint(text string, f *httpfield.MediaTypeFormat, constraint httpfield.MediaTypeConstraint, slash, subtypeEnd int) error {
	return r.c.Call("Constraint", text, f, constraint, slash, subtypeEnd)
}

type httpAcceptRead struct{ c *Caller }

func (r httpAcceptRead) Syntax(text string, from, to int, f *httpfield.AcceptFormat, reason httpfield.AcceptReason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r httpAcceptRead) Length(text string, from, to int, f *httpfield.AcceptFormat, constraint httpfield.AcceptConstraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

type httpAcceptWrite struct{ c *Caller }

func (r httpAcceptWrite) Syntax(text string, f *httpfield.AcceptFormat, reason httpfield.AcceptReason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r httpAcceptWrite) Length(f *httpfield.AcceptFormat, constraint httpfield.AcceptConstraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}
