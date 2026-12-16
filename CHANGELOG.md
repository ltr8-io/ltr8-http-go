# Changelog

What each version of `ltr8.io/http` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## Unreleased

- Added: `Bound`, an exported field of `*MediaTypeConstraintError`: the `MinLength` or `MaxLength`
  in code points that a length refusal held the text to, and -1 for the other options. It replaces
  the unexported figure that only the message stated. `MediaTypeParserError` is an interface that
  `*MediaTypeSyntaxError` and `*MediaTypeConstraintError` alone implement, the target of `errors.As`
  for either. A later version may add a kind of refusal, so a switch over it has a default. The
  conformance suite is pinned to the hub's `main` of 2026-12-16, which lists no limit of this
  library. (`Refs ltr8-io/ltr8-http#42`)
- Changed: **a text's length counts code points.** `MinLength` and `MaxLength` counted octets, and
  count code points, each ill-formed subpart of UTF-8 one and a character beyond U+FFFF one. The
  figures stay: 1,024 by default, 8,192 at most. A text of characters beyond ASCII that was
  refused for its length is now refused for its form, since no part of a media type is beyond
  ASCII, and a name of 127 letters and an octet from 0x80 to 0xBF is now refused for its length,
  since that octet is a 128th code point. `UnmarshalText` reads to 1,024 code points. A length
  refusal's message states the limit in code points, and holds nothing of the text.
  (`Refs ltr8-io/ltr8-http#28`)
- Changed: **the module requires `ltr8.io/unicode-units` v1.0.0**, which counts the code points and
  has no dependency of its own. Builds set `GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*`.
  (`Refs ltr8-io/ltr8-http#28`)
- The conformance suite is pinned at the hub's commit that counts a limit in code points.
  (`Refs ltr8-io/ltr8-http#28`)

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
