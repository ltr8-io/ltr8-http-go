package httpfield_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	httpfield "ltr8.io/http"
)

// Each reason has a text that is refused for it, and its message is compared whole. The text is
// read alone and as part of a larger one, which starts with a character beyond ASCII: the index is
// then counted from the start of the slice, and a message quotes none of the text.
func TestMessages(t *testing.T) {
	const secret = "SECRETSECRET"
	for _, tc := range []struct {
		reason  httpfield.MediaTypeReason
		text    string
		index   int
		message string
	}{
		{httpfield.MediaTypeReasonNoSlash, secret, -1, `httpfield: not a media type: the text holds no "/"`},
		{httpfield.MediaTypeReasonMediaRange, "*/" + secret, 0, `httpfield: not a media type: the type or the subtype is "*", at byte 0`},
		{httpfield.MediaTypeReasonMediaRange, secret + "/*", 13, `httpfield: not a media type: the type or the subtype is "*", at byte 13`},
		{httpfield.MediaTypeReasonTypeLength, "/" + secret, 0, "httpfield: not a media type: the type is empty or longer than 127 characters, at byte 0"},
		{httpfield.MediaTypeReasonTypeCharacter, secret + "\u00e9/b", 12, "httpfield: not a media type: a character that a type may not hold, at byte 12"},
		{httpfield.MediaTypeReasonSubtypeLength, secret + "/;a=b", 13, "httpfield: not a media type: the subtype is empty or longer than 127 characters, at byte 13"},
		{httpfield.MediaTypeReasonSubtypeCharacter, secret + "/\u00e9", 13, "httpfield: not a media type: a character that a subtype may not hold, at byte 13"},
		{httpfield.MediaTypeReasonTrailingWhitespace, secret + "/b \t", 14, `httpfield: not a media type: spaces or tabs end the text after no ";", at byte 14`},
		{httpfield.MediaTypeReasonSeparator, secret + "/b;a=c\"", 18, `httpfield: not a media type: a character other than ";" where a ";" or the end belongs, at byte 18`},
		{httpfield.MediaTypeReasonParameterName, secret + "/b;\u00e9=", 15, `httpfield: not a media type: a parameter that is not a name followed by "=", at byte 15`},
		{httpfield.MediaTypeReasonUnclosedQuote, secret + "/b;a=\"x", 17, "httpfield: not a media type: a quoted value with no closing quote, at byte 17"},
		{httpfield.MediaTypeReasonQuotedPair, secret + "/b;a=\"\\\x01\"", 18, `httpfield: not a media type: a "\" that no tab, space or visible ASCII character follows, at byte 18`},
		{httpfield.MediaTypeReasonQuotedCharacter, secret + "/b;a=\"\u00e9\"", 18, "httpfield: not a media type: a character that a quoted value may not hold, at byte 18"},
		{httpfield.MediaTypeReasonNoValue, secret + "/b;a=;", 17, `httpfield: not a media type: a "=" followed by neither a quoted value nor a token character, at byte 17`},
		{httpfield.MediaTypeReasonDuplicateParameter, secret + "/b;a=1;A=2", 19, "httpfield: not a media type: a parameter named as an earlier one is, at byte 19"},
	} {
		// The text is the larger one's part, so that the bytes before it count nothing. The secret
		// stands in each text but the one that is refused for the type or the "/".
		for _, larger := range []string{"", "\u00e9/\u00e9;a=b;"} {
			whole := larger + tc.text
			_, err := httpfield.StandardMediaType.Parse(whole[len(larger):])
			refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
			if !ok || refusal.Reason != tc.reason || refusal.Index != tc.index {
				t.Errorf("%q: %v, want %s at %d", tc.text, err, tc.reason, tc.index)
				continue
			}
			if refusal.Error() != tc.message {
				t.Errorf("the message of %s:\n got %q\nwant %q", tc.reason, refusal.Error(), tc.message)
			}
			if strings.Contains(refusal.Error(), secret) || strings.Contains(refusal.Error(), "SECRET") {
				t.Errorf("the message of %s quotes the text", tc.reason)
			}
		}
	}
	// A parameter is refused only under RefuseParameters, at its first character.
	for _, larger := range []string{"", "\u00e9/\u00e9;a=b;"} {
		whole := larger + secret + "/b ; \u00e9=c"
		_, err := refusing.Parse(whole[len(larger):])
		refusal, ok := err.(*httpfield.MediaTypeSyntaxError)
		if !ok || refusal.Reason != httpfield.MediaTypeReasonParameter || refusal.Index != 17 ||
			refusal.Error() != "httpfield: not a media type: a parameter, which RefuseParameters refuses, at byte 17" {
			t.Errorf("a parameter under RefuseParameters: %v", err)
		}
	}
	// Every reason is asked.
	if len(mediaTypeReasons) != 15 {
		t.Fatal(len(mediaTypeReasons))
	}
}

func TestConstraintMessages(t *testing.T) {
	two, one := new(int64(2)), new(int64(8))
	for _, tc := range []struct {
		options httpfield.MediaTypeOptions
		text    string
		want    httpfield.MediaTypeConstraint
		message string
	}{
		{httpfield.MediaTypeOptions{MinLength: one}, "a/b", httpfield.MediaTypeConstraintMinLength,
			"httpfield: the text is shorter than MinLength, which is 8 code points"},
		{httpfield.MediaTypeOptions{MaxLength: two}, "a/b", httpfield.MediaTypeConstraintMaxLength,
			"httpfield: the text is longer than MaxLength, which is 2 code points"},
		{httpfield.MediaTypeOptions{Types: []string{"x"}}, "a/b", httpfield.MediaTypeConstraintTypes,
			"httpfield: the type of the media type is none of Types"},
		{httpfield.MediaTypeOptions{Suffixes: []string{"x"}}, "a/b", httpfield.MediaTypeConstraintSuffixes,
			"httpfield: the subtype of the media type is none of Suffixes, and has none of them as its suffix"},
	} {
		parser, err := httpfield.NewMediaTypeFormat(tc.options)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parser.Parse(tc.text)
		refusal, ok := err.(*httpfield.MediaTypeConstraintError)
		if !ok || refusal.Constraint != tc.want || refusal.Error() != tc.message {
			t.Errorf("%s: %v", tc.want, err)
		}
	}
}

// No error holds the text, the value or a pointer or slice into either: each field of an error is a
// string type or an int, which a printed error shows. The refusal by an option holds no media
// type.
func TestErrorsHoldNoText(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[httpfield.MediaTypeSyntaxError](),
		reflect.TypeFor[httpfield.MediaTypeConstraintError]()} {
		for field := range typ.Fields() {
			switch field.Type.Kind() {
			case reflect.Int, reflect.Int64:
			case reflect.String:
				if field.Type != reflect.TypeFor[httpfield.MediaTypeReason]() &&
					field.Type != reflect.TypeFor[httpfield.MediaTypeConstraint]() {
					t.Errorf("%s.%s is a string that no reason or constraint names", typ.Name(), field.Name)
				}
			default:
				t.Errorf("%s.%s is a %s", typ.Name(), field.Name, field.Type)
			}
		}
	}
	// Printed whole, the refusal by an option shows the option and nothing of the media type.
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"image"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = parser.Parse("text/SECRET;q=SECRET")
	if got := fmtAll(err); strings.Contains(got, "SECRET") || !strings.Contains(got, "Types") {
		t.Errorf("the refusal printed: %s", got)
	}
}

// No path of a refusal shows any of the text: not a character, not the name of one by its code
// point, not an octet. Each reason and each constraint is reached by the function, by a parser and
// by UnmarshalText, over texts that hold a marker and a character beyond ASCII, and what is
// printed of the error whole by each verb holds neither.
func TestNoPathOfARefusalShowsTheText(t *testing.T) {
	const secret = "SECRETx"
	texts := map[string]string{
		"NO_SLASH": secret, "MEDIA_RANGE": secret + "/*", "TYPE_LENGTH": "/" + secret,
		"TYPE_CHARACTER": secret + "\u00e9/b", "SUBTYPE_LENGTH": secret + "/",
		"SUBTYPE_CHARACTER": secret + "/b\u00e9", "TRAILING_WHITESPACE": secret + "/b \t",
		"SEPARATOR": secret + "/b c", "PARAMETER": secret + "/b;\u00e9", "PARAMETER_NAME": secret + "/b;c",
		"UNCLOSED_QUOTE": secret + "/b;c=\"d", "QUOTED_PAIR": secret + "/b;c=\"\\\x01\"",
		"QUOTED_CHARACTER": secret + "/b;c=\"\u00e9\"", "NO_VALUE": secret + "/b;c=;",
		"DUPLICATE_PARAMETER": secret + "/b;c=1;C=2",
	}
	if len(texts) != len(mediaTypeReasons) {
		t.Fatalf("%d texts for %d reasons", len(texts), len(mediaTypeReasons))
	}
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		MaxLength: new(int64(8192)), MinLength: new(int64(2))})
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s: no refusal", what)
			return
		}
		got := fmtAll(err)
		for _, held := range []string{"SECRET", "\u00e9", "U+", "\xc3"} {
			if strings.Contains(got, held) {
				t.Errorf("%s: the refusal shows %q: %s", what, held, got)
			}
		}
	}
	for reason, text := range texts {
		if reason == "PARAMETER" {
			// A parameter is refused only under RefuseParameters, which UnmarshalText never reads.
			_, err := refusing.Parse(text)
			check(reason+", a parser", err)
			continue
		}
		_, err := httpfield.StandardMediaType.Parse(text)
		check(reason+", the function", err)
		_, err = parser.Parse(text)
		check(reason+", a parser", err)
		var m httpfield.MediaType
		check(reason+", UnmarshalText", m.UnmarshalText([]byte(text)))
	}
	long := secret + "/" + strings.Repeat("\u00e9", 1100)
	_, err = httpfield.StandardMediaType.Parse(long)
	check("past the default", err)
	var m httpfield.MediaType
	check("past the default, UnmarshalText", m.UnmarshalText([]byte(long)))
	short, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{MinLength: new(int64(40))})
	if err != nil {
		t.Fatal(err)
	}
	_, err = short.Parse(secret + "/\u00e9")
	check("below the least", err)
	options, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		Types: []string{"image"}, Suffixes: []string{"json"}, RefuseParameters: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{secret + "/b", "image/" + secret, "image/a+json;" + secret + "=\u00e9"} {
		_, err = options.Parse(text)
		check("an option, "+text[:3], err)
	}
}

// A refusal is the pointer of its type, and never wrapped in another.
func TestErrorsAreFoundByType(t *testing.T) {
	_, err := httpfield.StandardMediaType.Parse("abc")
	var syntax *httpfield.MediaTypeSyntaxError
	if !errors.As(err, &syntax) || err != error(syntax) || errors.Unwrap(err) != nil {
		t.Errorf("a syntax refusal is %T", err)
	}
	_, err = httpfield.StandardMediaType.Parse(strings.Repeat("a", 1025))
	var constraint *httpfield.MediaTypeConstraintError
	if !errors.As(err, &constraint) || err != error(constraint) || errors.Unwrap(err) != nil {
		t.Errorf("a constraint refusal is %T", err)
	}
}

// The reasons and the constraints are named as the suite names them: a reason's text, and an
// option's name in the field of the options.
func TestTheNamesAreTheSuites(t *testing.T) {
	got := []string{
		string(httpfield.MediaTypeReasonNoSlash), string(httpfield.MediaTypeReasonMediaRange),
		string(httpfield.MediaTypeReasonTypeLength), string(httpfield.MediaTypeReasonTypeCharacter),
		string(httpfield.MediaTypeReasonSubtypeLength), string(httpfield.MediaTypeReasonSubtypeCharacter),
		string(httpfield.MediaTypeReasonTrailingWhitespace), string(httpfield.MediaTypeReasonSeparator),
		string(httpfield.MediaTypeReasonParameter), string(httpfield.MediaTypeReasonParameterName), string(httpfield.MediaTypeReasonUnclosedQuote),
		string(httpfield.MediaTypeReasonQuotedPair), string(httpfield.MediaTypeReasonQuotedCharacter),
		string(httpfield.MediaTypeReasonNoValue), string(httpfield.MediaTypeReasonDuplicateParameter),
	}
	if !reflect.DeepEqual(got, mediaTypeReasons) {
		t.Errorf("the reasons:\n got %q\nwant %q", got, mediaTypeReasons)
	}
	fields := map[string]bool{}
	for field := range reflect.TypeFor[httpfield.MediaTypeOptions]().Fields() {
		fields[field.Name] = true
	}
	for _, c := range []httpfield.MediaTypeConstraint{httpfield.MediaTypeConstraintMinLength,
		httpfield.MediaTypeConstraintMaxLength, httpfield.MediaTypeConstraintTypes, httpfield.MediaTypeConstraintSuffixes} {
		if !fields[string(c)] {
			t.Errorf("the constraint %q names no option", c)
		}
		delete(fields, string(c))
	}
	// RefuseParameters says how a text is read, and is refused as its syntax; the refusals are the
	// two fields that are no option on a text.
	delete(fields, "RefuseParameters")
	delete(fields, "ReadRefusal")
	delete(fields, "WriteRefusal")
	if len(fields) != 0 {
		t.Errorf("options that no constraint names: %v", fields)
	}
}

// A reason or a constraint that the package does not know is shown by its own text. The types are
// strings, so a caller can make one, and a message that says nothing of it would hide it in a log.
func TestMessagesOfWhatIsNotKnown(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&httpfield.MediaTypeSyntaxError{Reason: "SOMETHING_NEW", Index: 7}, "httpfield: not a media type: SOMETHING_NEW, at byte 7"},
		{&httpfield.MediaTypeSyntaxError{Reason: "SOMETHING_NEW", Index: -1}, "httpfield: not a media type: SOMETHING_NEW"},
		{&httpfield.MediaTypeSyntaxError{}, "httpfield: not a media type: , at byte 0"},
		{&httpfield.MediaTypeConstraintError{Constraint: "SomethingNew"}, "httpfield: the text breaks SomethingNew"},
		{&httpfield.MediaTypeConstraintError{}, "httpfield: the text breaks "},
	} {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
}

// A MediaTypeParserError is a *MediaTypeSyntaxError or a *MediaTypeConstraintError, and a
// length refusal holds its figure as Bound and the text's code points as Count, any other
// constraint -1 for each.
func TestParserErrorAndBound(t *testing.T) {
	// A Bound of 0 is a figure, and -1 is none.
	if got := (&httpfield.MediaTypeConstraintError{Constraint: httpfield.MediaTypeConstraintMaxLength}).Error(); got !=
		"httpfield: the text is longer than MaxLength, which is 0 code points" {
		t.Errorf("a Bound of 0: %s", got)
	}
	if got := (&httpfield.MediaTypeConstraintError{Constraint: httpfield.MediaTypeConstraintMaxLength, Bound: -1}).Error(); got !=
		"httpfield: the text is longer than MaxLength, in code points" {
		t.Errorf("a Bound of -1: %s", got)
	}
	parser, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
		MinLength: new(int64(5)), MaxLength: new(int64(9)), Types: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string][2]int64{"a/b": {3, 5}, "abc/defghi": {10, 9}, "b/cdefgh": {-1, -1}} {
		_, err := parser.Parse(text)
		var pe httpfield.MediaTypeParserError
		if !errors.As(err, &pe) {
			t.Fatalf("%q: %v is no MediaTypeParserError", text, err)
		}
		ce, ok := pe.(*httpfield.MediaTypeConstraintError)
		if !ok || ce.Count != want[0] || ce.Bound != want[1] {
			t.Errorf("%q: %#v, want Count %d and Bound %d", text, pe, want[0], want[1])
		}
	}
	_, err = parser.Parse("nonsense")
	var pe httpfield.MediaTypeParserError
	if !errors.As(err, &pe) {
		t.Fatalf("%v", err)
	}
	if _, ok := pe.(*httpfield.MediaTypeSyntaxError); !ok {
		t.Errorf("a %T", pe)
	}
}
