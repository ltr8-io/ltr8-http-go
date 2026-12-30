// Package httpfield reads the media type of an HTTP field, as RFC 9110 section 8.3.1 writes it,
// with the names of RFC 6838 section 4.2 and the structured syntax suffix of RFC 6839; the grammar
// of a field, RFC 9110 section 5; and an Accept field, section 12.5.1.
//
// A [MediaTypeFormat] reads a text strictly, and gives a [MediaType]: a type and a subtype in lower
// case, parameters in the order of their names, and a canonical text that [MediaType.String]
// returns, which is a key of a map. It writes a media type as that text, and a text as it is.
// [StandardMediaType] is the format of no option, and [NewMediaTypeFormat] makes one of options: a
// length, whether parameters are refused, and the types and suffixes that are admitted. A text
// that is no media type, a media type with a parameter under RefuseParameters among them, is
// refused with a [*MediaTypeSyntaxError], which says why and where. A media type that Types or
// Suffixes refuses, and a text of a length that it refuses, are refused with a
// [*MediaTypeConstraintError], which names the option. A [MediaTypeReadRefusal] or a
// [MediaTypeWriteRefusal] of the caller's makes its own error in their place.
//
// A text is a string, a range of one, or a range of a []byte, and an index counts bytes from the
// start of the text given. One read serves a text and its octets: an octet beyond ASCII is outside
// every part of a media type, whether or not the text is UTF-8.
//
// A read and a write hold the text to a length: 1,024 code points by default, which a format raises
// to 8,192 at most, each ill-formed subpart of UTF-8 counting one. The length is judged before any
// byte of the text is parsed.
//
// The grammar of a field is a set of functions, such as [ValidToken], [ListElementStart] and
// [ParseQuotedString], which refuse with a [*FieldSyntaxError]. An [AcceptFormat] reads an
// [Accept] field, its [MediaRange] elements in order, and [Accept.Weight] is the weight it gives a
// media type. [StandardAccept] is the format of no option.
//
// The package never hands a text to the standard library's [mime.ParseMediaType], which takes texts
// that RFC 9110 and RFC 6838 refuse. The README names them.
//
// This is the Go port of ltr8-http, a library that answers alike in several languages:
// https://github.com/ltr8-io/ltr8-http.
package httpfield
