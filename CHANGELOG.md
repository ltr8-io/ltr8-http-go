# Changelog

What each version of `ltr8.io/http` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## 1.1.0 - YYYY-MM-DD

The parser becomes a format, which reads and writes a media type under one set of options, for
ltr8-io/ltr8-io-standards#99, by the family's rule of a format. Against 1.0.0 it removes released
names; each break is listed here.

What a caller of 1.0.0 loses:

- `ParseMediaType` and `ValidMediaType`; `NewMediaTypeParser`, `MediaTypeParser` with its `Parse`,
  `Valid` and `Violation`, and `MediaTypeParserOptions`.
- The option `AllowParameters`, a `*bool` that was true where unset, with no alias and nothing
  deprecated, and with it the constraint `MediaTypeConstraintAllowParameters` and its message
  (ltr8-io/ltr8-http#56). A format of no option reads as 1.0.0's parser of no option did: a
  parameter is read. A caller who set `AllowParameters` to `false` sets `RefuseParameters` to
  `true`, and where it caught the `*MediaTypeConstraintError` of `AllowParameters` it catches the
  `*MediaTypeSyntaxError` and matches `MediaTypeReasonParameter`, whose `Index` is the parameter's
  first character, of a write the first parameter's of the canonical text.

What it gains:

- `MediaTypeFormat`, used as a `*MediaTypeFormat`: one immutable value that reads a media type and
  writes one, made by `NewMediaTypeFormat` from `MediaTypeOptions`: `MinLength` and `MaxLength`,
  each an `*int64`, `RefuseParameters`, a `bool`, `Types`, `Suffixes`, and `ReadRefusal` and
  `WriteRefusal`. `StandardMediaType` is the format of no option. `MinLength()`, `MaxLength()`,
  `RefuseParameters()`, `Types()` and `Suffixes()` answer what holds in a format, the defaults
  among it.
- `RefuseParameters`, false where unset, which is the standard's reading. Where it is true a media
  type with a parameter is no text of the format, refused as its syntax for the new reason
  `MediaTypeReasonParameter`, `PARAMETER`, at the parameter's first character, after a `;` and the
  spaces and tabs that follow it, before any fault of the parameter's own; an empty parameter is
  none, so `a/b;` and `a/b; ;` are read. A length refusal and a fault of the type or the subtype
  come first. A write of a media type with a parameter under it is refused as the read of its
  canonical text is, for `PARAMETER` at the first parameter's first character, after the length
  and before `Types` and `Suffixes`. The media range and `Accept`
  take no such option. A media type has fifteen reasons.
- Its reads, each of a `string`, a range of one and a range of a `[]byte`: `Parse`, `ParseRange`
  and `ParseBytes`; `TryParse` and its two, which answer `false` and make no error where the read
  refuses; `ParseString` and its two, which answer the text as given, judged as `Parse` judges it,
  and `TryParseString` and its two; and `Valid`, `ValidRange` and `ValidBytes`. An index of a range
  counts from the start of the text given. A read of octets judges them where they are.
- `ParseMediaTypeValue`, `ParseMediaTypeValueRange` and `ParseMediaTypeValueBytes`, and a
  `TryParseMediaTypeValue` of each, of the type `MediaTypeValue`: a caller's own value made of the
  text and where the parts of the media type stand in it, called only once the text and the
  options are judged.
- Its writes, which append to a `[]byte`: `Append` of a media type, `AppendParts` of the parts a
  value function is handed, and `AppendString` of a text, with `Writable`, `WritableParts` and
  `WritableString`. What a format writes its read reads back as an equal media type, and what its
  read would refuse of the text it would write the write refuses alike; a length bound is the one
  exception. A refused write answers the destination as it was. A refusal of `AppendParts` is the
  read's of its range: the library's own error counts its index from the start of the text, and a
  caller's refusal is handed the range's text, with its index from that text's start.
- `MediaTypeReadRefusal` and `MediaTypeWriteRefusal`, interfaces whose methods make the error a
  refused read or write returns, each handed the format: a read's `Syntax`, `Length` and
  `Constraint` the very string the read was given and its range, `Length` the count in code points
  and the bound, and `Constraint` where the parts stand; a write's `Syntax` and `Constraint` the
  text written, and `Length` no text. A nil one is the library's errors. A refusal that answers a
  nil error panics.

What it must change:

- Each removed call becomes a call on a format, and the README's table, From 1.0.0, gives the one
  for each. `new(8192)` of an option becomes `new(int64(8192))`. The format beside an error of
  `NewMediaTypeFormat` is nil, where the `MediaTypeParser` beside one was the zero one, which read
  as no option does.
- `Violation` has no successor of its own: `f.Writable(m)` answers whether the options admit a media
  type, and the `*MediaTypeConstraintError` of `f.Append(nil, m)` names the option it breaks.
- `MediaTypeConstraintError.Bound` is an `int64`, and was an `int`.
- `MediaTypeConstraintError` has `Count`, an `int64` before `Bound`: the code points of the text a
  length refusal judged, of a read the text or the range read and of a write the text it would have
  written, and -1 where the constraint is no length. The error counts the text whole once it is
  refused, so a refused read or write that answers the library's error reads a text whose octets
  alone settled the refusal; `Valid`, the quiet reads and the checks read it no further than the
  judgement needs. A composite literal of the error by position no longer compiles.

No answer of a read of a media type changed: every text is read or refused as 1.0.0 read or
refused it, for the same reason at the same index. `MarshalText`, `String` and `UnmarshalText`
answer as at 1.0.0: `MarshalText` is the value's own text, held to no length, and `UnmarshalText`
reads as `StandardMediaType` does.

What it gains besides, as the hub's `docs/surface.md` and its suite state them, at
ltr8-io/ltr8-http@adb5e5b (ltr8-io/ltr8-http#52, ltr8-io/ltr8-http#53):

- RFC 9110 section 5's grammar of a field, as functions over a text, a range of one or a range of a
  `[]byte`: `IsTchar`, `ValidToken`, `TokenEnd` and `TokenStart` of a token; `IsOWSChar`, `OWSEnd`
  and `OWSStart` of a field's whitespace; `ValidFieldName`; `ParseQuotedString`, its `TryParse` and
  `Valid` of a quoted string; `AppendTokenOrQuotedString`, which writes a value as a token or
  quoted; `ParseFieldValue`, its `TryParse` and `Valid` of a field value; and `ListElementStart` and
  `ListElementEnd`, section 5.6.1's list walked in place. Nothing beyond ASCII is read. A refusal is
  a `*FieldSyntaxError`, of a `FieldReason` of ten and an index, and is no `MediaTypeParserError`.
- A media type reads and writes its parameters through the same code. No answer changes.
- `Accept`, the value of RFC 9110's `Accept` field, its `MediaRange`s in the field's order, read by
  the list rule; `Weight(m)` is the weight it gives a media type by section 12.5.1, 0 where no range
  matches. `MediaRange` is `*/*`, `type/*` or `type/subtype` with parameters and its weight, a
  `qvalue` in thousandths, and `Matches(m)` says whether it covers a media type.
- `AcceptFormat`, made by `NewAcceptFormat` from `AcceptOptions`, `MinLength`, `MaxLength`,
  `ReadRefusal` and `WriteRefusal`, and `StandardAccept`: the reads of a media type's shapes, of an
  `Accept`, of one `MediaRange` and of the text as given, and the writes `Append`,
  `AppendMediaRange` and `AppendString`, with `Writable`, `WritableMediaRange` and
  `WritableString`. `AcceptReadRefusal` and `AcceptWriteRefusal` have `Syntax` and `Length`.
- The refusals of `Accept`: `*AcceptSyntaxError`, of an `AcceptReason` of fourteen and an index, and
  `*AcceptConstraintError`, of an `AcceptConstraint`, the text's `Count` and its `Bound`, each an
  `int64`, as the media type's; the interface `AcceptParserError` that the two alone implement. A
  refusal holds nothing of the text.
- A media type answers as it did: it refuses a media range with `MEDIA_RANGE`, and a parameter named
  `q` is its parameter like any other.

The tests ask the suite through the reader of version 3 of the case format, pinned at
ltr8-io/ltr8-http at `9faa4a5`, which states `refuse_parameters` in place of `allow_parameters`.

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
