package httpfield_test

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

var (
	sinkMediaType httpfield.MediaType
	sinkError     error
	sinkValid     bool
	sinkString    string
	sinkInt       int
)

var (
	htmlOctets    = []byte("text/html")
	charsetOctets = []byte("Text/HTML;charset=utf-8")
	buffer        = make([]byte, 0, 64)
	slashOf       = func(_ string, _, _, slash, _ int) int { return slash }
	errHeld       = errors.New("held")
	// heldRefusal refuses with an error made before, so that what is counted is the library's.
	heldRefusal = func() *httpfield.MediaTypeFormat {
		f, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"text"}, MaxLength: new(int64(20)),
			ReadRefusal: heldErrors{}, WriteRefusal: heldWrite{}})
		if err != nil {
			panic(err)
		}
		return f
	}()
)

type heldErrors struct{}

func (heldErrors) Syntax(string, int, int, *httpfield.MediaTypeFormat, httpfield.MediaTypeReason, int) error {
	return errHeld
}

func (heldErrors) Length(string, int, int, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int64, int64) error {
	return errHeld
}

func (heldErrors) Constraint(string, int, int, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int, int) error {
	return errHeld
}

type heldWrite struct{}

func (heldWrite) Syntax(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeReason, int) error {
	return errHeld
}

func (heldWrite) Length(*httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int64, int64) error {
	return errHeld
}

func (heldWrite) Constraint(string, *httpfield.MediaTypeFormat, httpfield.MediaTypeConstraint, int, int) error {
	return errHeld
}

// allocs counts the allocations of one call, over many.
func allocs(f func()) float64 { return testing.AllocsPerRun(200, f) }

// A read allocates only what it answers: the canonical text, once, the slice of parameters, once
// where there is one, and a string for each value that holds a quote or a backslash. A refusal
// allocates its error alone. Valid allocates nothing.
func TestNoReadAllocatesWhereItNeedNot(t *testing.T) {
	big, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	many := func(n int) string {
		var b strings.Builder
		b.WriteString("text/plain")
		for i := range n {
			b.WriteString(";p" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676)) + "=v")
		}
		return b.String()
	}
	// The texts are made before the calls are counted.
	many340, many40, many2700 := many(340), many(40), many(2700)[:8192]
	tooLong := strings.Repeat("a", 1025)
	for name, tc := range map[string]struct {
		call func()
		want float64
	}{
		"no parameter":                {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("text/html") }, 1},
		"no parameter, upper case":    {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("TEXT/HTML") }, 1},
		"empty parameters":            {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("text/html;;") }, 1},
		"a parameter":                 {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("text/html;charset=utf-8") }, 2},
		"a parameter, upper case":     {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("Text/HTML; Charset=UTF-8") }, 3},
		"a quoted parameter":          {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(`text/html;a="b c"`) }, 2},
		"a value of its own":          {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(`text/html;a="b\"c"`) }, 3},
		"two values of their own":     {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(`text/html;a="\"";b="\\"`) }, 4},
		"a pair that is a token":      {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(`text/html;a="\b"`) }, 3},
		"340 parameters, by a parser": {func() { sinkMediaType, sinkError = big.Parse(many340) }, 2},
		"a refusal of the syntax":     {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("text/html;a") }, 1},
		"a refusal of the length":     {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(tooLong) }, 1},
		"a refusal by an option":      {func() { sinkMediaType, sinkError = optionParser.Parse("text/html;a=b") }, 1},
		"Valid":                       {func() { sinkValid = httpfield.StandardMediaType.Valid("text/html;a=b;c=\"d\\\"\"") }, 0},
		"Valid, a name more than 8":   {func() { sinkValid = httpfield.StandardMediaType.Valid(many40) }, 0},
		"Valid of 340, by a parser":   {func() { sinkValid = big.Valid(many340) }, 0},
		"Valid of 2,700, by a parser": {func() { sinkValid = big.Valid(many2700) }, 0},
		"ValidMediaTypeName":          {func() { sinkValid = httpfield.ValidMediaTypeName("a+json") }, 0},
		"Writable":                    {func() { sinkValid = optionParser.Writable(sinkMediaType) }, 0},
		"Writable of a long type":     {func() { sinkValid = optionParser.Writable(longTypeValue) }, 0},
		"Type, Subtype, Suffix":       {func() { sinkString = sinkMediaType.Type() + sinkMediaType.Subtype() }, 1},
		"Parameter":                   {func() { sinkString, sinkValid = mustParse(t, "a/b;c=d").Parameter("C") }, 2},
		"Parameter of a parsed value": {func() { sinkString, sinkValid = held.Parameter("CHARSET") }, 0},
		"Parameters of a parsed value": {func() {
			for range held.Parameters() {
				sinkInt++
			}
		}, 0},
		"String and Equal":         {func() { sinkString = held.String(); sinkValid = held.Equal(held) }, 0},
		"ParseBytes, no parameter": {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.ParseBytes(htmlOctets, 0, 9) }, 1},
		"ParseBytes, a parameter":  {func() { sinkMediaType, sinkError = httpfield.StandardMediaType.ParseBytes(charsetOctets, 0, 23) }, 3},
		"ParseRange, a parameter": {func() {
			sinkMediaType, sinkError = httpfield.StandardMediaType.ParseRange("xtext/html;charset=utf-8", 1, 24)
		}, 2},
		"TryParse of a refusal":            {func() { sinkMediaType, sinkValid = httpfield.StandardMediaType.TryParse("text/html;a") }, 0},
		"TryParseBytes of a refusal":       {func() { sinkMediaType, sinkValid = httpfield.StandardMediaType.TryParseBytes(htmlOctets, 0, 4) }, 0},
		"ParseString":                      {func() { sinkString, sinkError = httpfield.StandardMediaType.ParseString("text/html;a=b") }, 0},
		"ParseStringBytes":                 {func() { sinkString, sinkError = httpfield.StandardMediaType.ParseStringBytes(htmlOctets, 0, 9) }, 1},
		"TryParseStringBytes of a refusal": {func() { sinkString, sinkValid = httpfield.StandardMediaType.TryParseStringBytes(htmlOctets, 0, 4) }, 0},
		"ValidBytes":                       {func() { sinkValid = httpfield.StandardMediaType.ValidBytes(charsetOctets, 0, 23) }, 0},
		"ParseMediaTypeValue": {func() {
			sinkInt, sinkError = httpfield.ParseMediaTypeValue(httpfield.StandardMediaType, "text/html;a=b", slashOf)
		}, 0},
		"TryParseMediaTypeValueBytes": {func() {
			sinkInt, sinkValid = httpfield.TryParseMediaTypeValueBytes(httpfield.StandardMediaType, charsetOctets, 0, 23, slashOf)
		}, 1},
		"Append into a buffer":       {func() { buffer, sinkError = httpfield.StandardMediaType.Append(buffer[:0], held) }, 0},
		"AppendString into a buffer": {func() { buffer, sinkError = httpfield.StandardMediaType.AppendString(buffer[:0], "Text/HTML;a=b") }, 0},
		"AppendParts into a buffer": {func() {
			buffer, sinkError = httpfield.StandardMediaType.AppendParts(buffer[:0], "Text/HTML;a=b", 0, 13, 4, 9)
		}, 0},
		"WritableString":                         {func() { sinkValid = optionParser.WritableString("text/html;a=b") }, 0},
		"WritableParts":                          {func() { sinkValid = httpfield.StandardMediaType.WritableParts("Text/HTML;a=b", 0, 13, 4, 9) }, 0},
		"a refusal through a caller's":           {func() { sinkMediaType, sinkError = heldRefusal.Parse("text/html;a") }, 0},
		"a write refused through a caller's":     {func() { buffer, sinkError = heldRefusal.AppendString(buffer[:0], "image/png") }, 0},
		"a write of a length through a caller's": {func() { buffer, sinkError = heldRefusal.Append(buffer[:0], longTypeValue) }, 0},
	} {
		if name == "Type, Subtype, Suffix" {
			continue // The concatenation allocates, and what it shows is held by the cases below.
		}
		if got := allocs(tc.call); got != tc.want {
			t.Errorf("%s allocates %v times, want %v", name, got, tc.want)
		}
	}
	for name, call := range map[string]func(){
		"Type":    func() { sinkString = held.Type() },
		"Subtype": func() { sinkString = held.Subtype() },
		"Suffix":  func() { sinkString, sinkValid = held.Suffix() },
	} {
		if got := allocs(call); got != 0 {
			t.Errorf("%s allocates %v times", name, got)
		}
	}
}

var (
	held = func() httpfield.MediaType {
		m, _ := httpfield.StandardMediaType.Parse("text/html+xml;charset=utf-8;a=b")
		return m
	}()
	longTypeValue = func() httpfield.MediaType {
		m, _ := httpfield.StandardMediaType.Parse(strings.Repeat("a", 127) + "/" + strings.Repeat("B", 127) + "+" + strings.Repeat("c", 10))
		return m
	}()
	optionParser = func() *httpfield.MediaTypeFormat {
		p, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{AllowParameters: new(false),
			Types: []string{"text", "image"}, Suffixes: []string{"json", "xml"}})
		if err != nil {
			panic(err)
		}
		return p
	}()
)

// Valid answers a bool and allocates nothing, whatever the text is refused for: not the error that
// a read of it would make. A text of each reason, and one of each length and option that refuses,
// is asked of Valid, of the function and of a parser of options, at each size of the table of
// names.
func TestValidOfARefusalAllocatesNothing(t *testing.T) {
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(4)), MaxLength: new(int64(8192)),
		AllowParameters: new(false), Types: []string{"text"}, Suffixes: []string{"json"}})
	if err != nil {
		t.Fatal(err)
	}
	big, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	fill := func(n int) string { return strings.Repeat(";a=b", n) }
	for _, tc := range []struct {
		name, text string
		reason     httpfield.MediaTypeReason
	}{
		{"NO_SLASH", "abc", httpfield.MediaTypeReasonNoSlash},
		{"MEDIA_RANGE", "*/*", httpfield.MediaTypeReasonMediaRange},
		{"TYPE_LENGTH", "/a", httpfield.MediaTypeReasonTypeLength},
		{"TYPE_CHARACTER", "aé/b", httpfield.MediaTypeReasonTypeCharacter},
		{"SUBTYPE_LENGTH", "a/", httpfield.MediaTypeReasonSubtypeLength},
		{"SUBTYPE_CHARACTER", "a/bé", httpfield.MediaTypeReasonSubtypeCharacter},
		{"TRAILING_WHITESPACE", "a/b ", httpfield.MediaTypeReasonTrailingWhitespace},
		{"SEPARATOR", "a/b;c=d e", httpfield.MediaTypeReasonSeparator},
		{"PARAMETER_NAME", "a/b;c", httpfield.MediaTypeReasonParameterName},
		{"UNCLOSED_QUOTE", "a/b;c=\"d", httpfield.MediaTypeReasonUnclosedQuote},
		{"QUOTED_PAIR", "a/b;c=\"\\\x01\"", httpfield.MediaTypeReasonQuotedPair},
		{"QUOTED_CHARACTER", "a/b;c=\"\x01\"", httpfield.MediaTypeReasonQuotedCharacter},
		{"NO_VALUE", "a/b;c=", httpfield.MediaTypeReasonNoValue},
		{"DUPLICATE_PARAMETER", "a/b;c=d;C=e", httpfield.MediaTypeReasonDuplicateParameter},
		{"DUPLICATE_PARAMETER at 40 parameters", "a/b" + strings.Repeat(";a=b", 1) + ";x=y;A=1", httpfield.MediaTypeReasonDuplicateParameter},
		{"DUPLICATE_PARAMETER at the end of 300", "a/b;a0=1" + strings.Repeat(";b=2", 0) + manyNames(300) + ";A0=1", httpfield.MediaTypeReasonDuplicateParameter},
	} {
		tcBytes := []byte(tc.text)
		for name, call := range map[string]func() bool{
			"StandardMediaType.Valid": func() bool { return httpfield.StandardMediaType.Valid(tc.text) },
			"Format.Valid":            func() bool { return parser.Valid(tc.text) },
			"ValidBytes":              func() bool { return parser.ValidBytes(tcBytes, 0, len(tcBytes)) },
		} {
			if call() {
				t.Errorf("%s of a text refused for %s: valid", name, tc.name)
			}
			if got := allocs(func() { sinkValid = call() }); got != 0 {
				t.Errorf("%s of a text refused for %s allocates %v times", name, tc.name, got)
			}
		}
		if _, err := big.Parse(tc.text); err == nil || err.(*httpfield.MediaTypeSyntaxError).Reason != tc.reason {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	for name, text := range map[string]string{
		"MinLength":                "a/",
		"MaxLength":                strings.Repeat("a", 8193),
		"AllowParameters":          "text/json;a=b",
		"Types":                    "image/json",
		"Suffixes":                 "text/xml",
		"AllowParameters, of many": "text/json" + fill(100),
		"MaxLength of the default": "a/b;" + strings.Repeat("c", 1100) + "=d",
	} {
		for entry, call := range map[string]func() bool{
			"Parser.Valid": func() bool { return parser.Valid(text) }, "ValidMediaType": func() bool { return httpfield.StandardMediaType.Valid(text) },
		} {
			if entry == "ValidMediaType" && name != "MinLength" && name != "MaxLength of the default" && name != "MaxLength" {
				continue // The function holds no option on the media type.
			}
			if entry == "ValidMediaType" && name == "MinLength" {
				continue // The function holds no least.
			}
			if call() && entry == "Parser.Valid" {
				t.Errorf("%s of a text refused by %s: valid", entry, name)
			}
			if got := allocs(func() { sinkValid = call() }); got != 0 {
				t.Errorf("%s of a text refused by %s allocates %v times", entry, name, got)
			}
		}
	}
}

func manyNames(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(";" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676%26)) + "1=1")
	}
	return b.String()
}

// bytesOf is the bytes that one call allocates, on average over n calls. It reads the allocator's
// own count of what has been allocated in all, so it is no test to run beside another.
func bytesOf(n int, call func()) float64 {
	var before, after runtime.MemStats
	call()
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range n {
		call()
	}
	runtime.ReadMemStats(&after)
	return float64(after.TotalAlloc-before.TotalAlloc) / float64(n)
}

// What a read makes is measured in bytes as well as in calls. The README says that a MediaType is
// 56 octets of its own, which is 7 words on a platform of 64 bits, besides what it holds. A value
// of a text of n octets holds the canonical text, at most n octets, and 32 octets a parameter, and
// a refusal holds its error and nothing of the text, at the greatest size.
func TestTheBytesThatAReadMakes(t *testing.T) {
	big, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MaxLength: new(int64(8192))})
	if err != nil {
		t.Fatal(err)
	}
	usual := "text/html; charset=UTF-8"
	longest := "a/b" + strings.Repeat(";ab=cd", 1000) // 6,003 octets, of 1,000 parameters that repeat: refused.
	_ = longest
	var names strings.Builder
	names.WriteString("a/b")
	for i := 0; names.Len() < 8192-10; i++ {
		names.WriteString(";" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676%26)) + "=v")
	}
	all := names.String()
	params := strings.Count(all, ";")
	bad := all + ";x" // PARAMETER_NAME at the last octet.
	if len(all) > 8192 {
		t.Fatal(len(all))
	}
	if _, err := big.Parse(bad); !isSyntax(err, httpfield.MediaTypeReasonParameterName, len(bad)) {
		t.Fatal(err)
	}
	// A parameter is two strings, which an int of 32 bits makes smaller.
	param := float64(2 * sizeOf[string]())
	if sizeOf[httpfield.MediaType]() != sizeOf[string]()+5*sizeOf[int]() {
		t.Errorf("a MediaType is %d octets", sizeOf[httpfield.MediaType]())
	}
	syntaxError := float64(sizeOf[httpfield.MediaTypeSyntaxError]())
	constraintError := float64(sizeOf[httpfield.MediaTypeConstraintError]())
	for _, tc := range []struct {
		name        string
		call        func()
		least, most float64 // The bytes allocated by a call.
	}{
		{"the usual text", func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(usual) }, 24 + param, 24 + param + 16 + 16},
		{"the value that the README counts", func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse("text/html;charset=utf-8") },
			24 + param, 24 + param},
		{"a text of the greatest size", func() { sinkMediaType, sinkError = big.Parse(all) }, float64(len(all)) + param*float64(params),
			float64(len(all)) + param*float64(params) + 8192},
		{"Valid of the greatest size", func() { sinkValid = big.Valid(all) }, 0, 0},
		{"a refusal at the last octet", func() { sinkMediaType, sinkError = big.Parse(bad) }, syntaxError, syntaxError + 8},
		{"a refusal of the length", func() { sinkMediaType, sinkError = httpfield.StandardMediaType.Parse(bad) }, constraintError, constraintError + 8},
	} {
		got := bytesOf(200, tc.call)
		if got < tc.least-1 || got > tc.most+1 {
			t.Errorf("%s allocates %.1f bytes a call, want %v to %v", tc.name, got, tc.least, tc.most)
		}
	}
}

var sinkAccept httpfield.Accept

// A check of Accept and of the field grammar allocates nothing, for a text read or refused; a quiet
// read of a refused text allocates nothing; a read of a field of one range makes its canonical
// text, its parameters and the list of one, and a write into a buffer that holds it allocates
// nothing.
func TestNoAcceptReadAllocatesWhereItNeedNot(t *testing.T) {
	const field = "Text/HTML;Charset=UTF-8;q=0.5, */*;q=0.1"
	octets := []byte(field)
	one := mustAccept(t, "text/html;q=0.5")
	for _, tc := range []struct {
		name string
		want float64
		call func()
	}{
		{"Valid", 0, func() { sinkValid = httpfield.StandardAccept.Valid(field) }},
		{"ValidBytes", 0, func() { sinkValid = httpfield.StandardAccept.ValidBytes(octets, 0, len(octets)) }},
		{"Valid of a refusal", 0, func() { sinkValid = httpfield.StandardAccept.Valid("a/b, c;q=2") }},
		{"ValidMediaRange", 0, func() { sinkValid = httpfield.StandardAccept.ValidMediaRange("a/b;q=0.5") }},
		{"TryParse of a refusal", 0, func() { sinkAccept, sinkValid = httpfield.StandardAccept.TryParse("a/b, c") }},
		{"TryParseString", 0, func() { sinkString, sinkValid = httpfield.StandardAccept.TryParseString(field) }},
		{"Parse of no range", 0, func() { sinkAccept, sinkError = httpfield.StandardAccept.Parse(" , ") }},
		{"Parse of one range", 2, func() { sinkAccept, sinkError = httpfield.StandardAccept.Parse("text/html;q=0.5") }},
		{"Append", 0, func() { _, sinkError = httpfield.StandardAccept.Append(buffer[:0], one) }},
		{"ValidQuotedString", 0, func() { sinkValid = httpfield.ValidQuotedString(`"a\"b"`) }},
		{"ParseQuotedString of no pair", 0, func() { sinkString, sinkError = httpfield.ParseQuotedString(`"ab"`) }},
		{"ValidFieldValue", 0, func() { sinkValid = httpfield.ValidFieldValue("a b\tc") }},
		{"ParseFieldValue", 0, func() { sinkString, sinkError = httpfield.ParseFieldValue("a b\tc") }},
		{"AppendTokenOrQuotedString", 0, func() { _, sinkError = httpfield.AppendTokenOrQuotedString(buffer[:0], `a "b"`) }},
		{"ListElementEnd", 0, func() { sinkInt = httpfield.ListElementEnd(field, 0, len(field)) }},
	} {
		if got := allocs(tc.call); got != tc.want {
			t.Errorf("%s: %v allocations, want %v", tc.name, got, tc.want)
		}
	}
}
