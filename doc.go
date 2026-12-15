// Package httpfield reads the media type of an HTTP field, as RFC 9110 section 8.3.1 writes it,
// with the names of RFC 6838 section 4.2 and the structured syntax suffix of RFC 6839.
//
// [ParseMediaType] reads a text strictly, and gives a [MediaType]: a type and a subtype in lower
// case, parameters in the order of their names, and a canonical text that [MediaType.String]
// returns, which is a key of a map. A text that is no media type is refused with a
// [*MediaTypeSyntaxError], which says why and where. A [MediaTypeParser] holds the read to options:
// a length, whether parameters are allowed, and the types and suffixes that are. A media type that
// an option refuses, and a text of a length that it refuses, are refused with a
// [*MediaTypeConstraintError], which names the option.
//
// A text is a string, which holds any bytes, and an index counts bytes. One read serves a text and
// its octets: an octet beyond ASCII is outside every part of a media type, whether or not the text
// is UTF-8. A read of part of a larger text is a read of a slice of it, and an index counts from
// the slice's start.
//
// A read holds the text to a length: 1,024 code points by default, which a parser raises to 8,192
// at most, each ill-formed subpart of UTF-8 counting one. The length is judged before any byte of
// the text is parsed.
//
// The package never hands a text to the standard library's [mime.ParseMediaType], which takes texts
// that RFC 9110 and RFC 6838 refuse. The README names them.
//
// This is the Go port of ltr8-http, a library that answers alike in several languages:
// https://github.com/ltr8-io/ltr8-http.
package httpfield
