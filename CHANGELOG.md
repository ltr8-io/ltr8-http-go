# Changelog

What each version of `github.com/ltr8-io/ltr8-http-go` changed. The versions are the project's, the
same in every port.

## Unreleased

- Added: the first implementation of the media type for Go (`Refs ltr8-io/ltr8-http#18`). The
  package `httpfield` reads the media type of RFC 9110 section 8.3.1 with the names of RFC 6838 and
  the suffix of RFC 6839, strictly, and gives a `MediaType`, whose canonical text is the key of a
  map and which `Equal` compares. A text that is no media type is refused with a reason and an
  index. A `MediaTypeParser` holds a read to a length, 1,024 octets by default and 8,192 at most,
  and to whether parameters are allowed and to the types and suffixes that are. It answers whether
  a text is a media type or a `restricted-name` without allocating.
  `MediaType` writes and reads as text, so `encoding/json` gives it as a string. Reading is to the
  default length of 1,024 octets, as `ParseMediaType` is: a media type of more than 1,024 octets,
  which a parser with a raised `MaxLength` reads, is written and refused when read as text, and its
  field is a `string`.
