# Changelog

What each version of `ltr8.io/http` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## 1.0.0 - 2026-12-17

- Added: the first release, of the media type for Go (`Refs ltr8-io/ltr8-http#18`). The package
  `httpfield` reads the media type of RFC 9110 section 8.3.1 with the names of RFC 6838 and the
  suffix of RFC 6839, strictly, and gives a `MediaType`, whose canonical text is the key of a map
  and which `Equal` compares. `ValidMediaType` and `ValidMediaTypeName` answer whether, without
  allocating. `MediaType` writes and reads as text, so `encoding/json` gives it as a string.
- Added: `MediaTypeParser`, made by `NewMediaTypeParser`, holds a read to a length, 1,024 code
  points by default and 8,192 at most, each ill-formed subpart of UTF-8 one, and to whether
  parameters are allowed and to the types and suffixes that are. `Violation` judges a media type by
  them. `UnmarshalText` reads to the default length, as `ParseMediaType` does: a media type of more
  than 1,024 code points, which a parser with a raised `MaxLength` reads, is written and refused
  when read as text, and its field is a `string`. (`Refs ltr8-io/ltr8-http#28`)
- Added: the refusals. `*MediaTypeSyntaxError` has a reason and an index in bytes;
  `*MediaTypeConstraintError` has the constraint and its `Bound`, the `MinLength` or `MaxLength` a
  length was held to, and -1 for the other options. `MediaTypeParserError` is an interface that the
  two alone implement, the target of `errors.As` for either. A later version may add a kind of
  refusal, so a switch over it has a default. A refusal holds nothing of the text, and is safe to
  log. (`Refs ltr8-io/ltr8-http#42`)
- Added: the module requires `ltr8.io/unicode-units` v1.0.1, which counts the code points and has
  no dependency of its own.
