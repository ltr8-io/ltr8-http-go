# ltr8-http-go

`httpfield` is a Go package that reads the media type of an HTTP field, as
[RFC 9110](https://www.rfc-editor.org/rfc/rfc9110) section 8.3.1 writes it, with the names of
[RFC 6838](https://www.rfc-editor.org/rfc/rfc6838) section 4.2 and the structured syntax suffix of
[RFC 6839](https://www.rfc-editor.org/rfc/rfc6839): `application/ld+json; charset=utf-8`. It reads a
text strictly, tells a caller why and where a text is refused, writes one canonical text for a
media type, and holds a read and a write to a length and to options. It answers the questions of
RFC 9110 section 5's grammar of a field, and reads and writes an `Accept` field, section 12.5.1:
`text/html, application/json;q=0.9, */*;q=0.1`.

The standard library's `mime.ParseMediaType` reads texts that these RFCs refuse, and gives no reason
or place for one it refuses. The package never hands a text to it: see What `mime` reads.

A media type is a `MediaType` of this package, since the standard library has no type that holds one
with nothing lost. It holds a slice, so `==` on one does not compile, and `Equal` is the comparison.

It is the Go port of the ltr8-http project, one library in several languages, whose hub is
[ltr8-io/ltr8-http](https://github.com/ltr8-io/ltr8-http). The documentation of the ltr8 libraries
is published at https://ltr8.io.

```
go get ltr8.io/http@v1.0.0
```

## Use

The package's name is `httpfield`, and its import path ends in `http`, so the import names it. The
name is not `http`, since a caller imports `net/http` too, and each name in the package says
`MediaType`, since the fields of other kinds are to join it:

```
import httpfield "ltr8.io/http"
```

A **format** reads a text to a media type and writes a media type as text, under the options it was
made of. It is immutable and safe for any number of goroutines. `httpfield.StandardMediaType` is the
format of no option, and `httpfield.NewMediaTypeFormat` makes one of other options.

A read gives a `MediaType` and an error. Beside an error the value is the zero `MediaType`, which is
no media type: no read gives it, and its text, type and subtype are empty.

```go
mediaType, err := httpfield.StandardMediaType.Parse(`Application/LD+JSON; Profile="https://example.com/p"; Charset=UTF-8`)
if err != nil {
	panic(err)
}
fmt.Println(mediaType)
fmt.Println(mediaType.Type(), mediaType.Subtype())
suffix, ok := mediaType.Suffix()
fmt.Println(suffix, ok)
charset, ok := mediaType.Parameter("CHARSET")
fmt.Println(charset, ok)
for name, value := range mediaType.Parameters() {
	fmt.Printf("%s=%s\n", name, value)
}
// Output:
// application/ld+json;charset=utf-8;profile="https://example.com/p"
// application ld+json
// json true
// utf-8 true
// charset=utf-8
// profile=https://example.com/p
```

The type, the subtype and the names of the parameters are in lower case, and so is the value of
`charset`, since RFC 9110 section 8.3.2 makes its values case-insensitive. Parameters stand in
ascending order of their names, and no name comes twice. A value is read to the characters it
stands for: a quoted string has no quotes, and each `\` and the character after it is that
character. `Suffix` is the text after the last `+` of the subtype, which is empty where the subtype
ends in `+`.

### The canonical text

`String` is the one text of a media type: the type, `/`, the subtype, and for each parameter `;`,
the name, `=` and the value, written as a token where it is a non-empty run of token characters and
otherwise as a quoted string with `"` and `\` escaped by `\`. It holds no whitespace. RFC 9110
section 5.6.6 makes names case-insensitive and lets a value that is a token be sent as a quoted
string, and RFC 6838 section 4.3 makes the order of parameters mean nothing. Neither of them chooses
a spelling, so the spelling is the library's. A text that is written reads again as an equal media
type.

Two media types are equal where their texts are, so `Equal` compares them, and the `String` of one
is the key of a map. The zero `MediaType` is equal to itself and to no other.

```go
a, _ := httpfield.StandardMediaType.Parse("Text/HTML; Charset=UTF-8")
b, _ := httpfield.StandardMediaType.Parse(`text/html;charset="utf-8";`)
fmt.Println(a.Equal(b), a.String() == b.String())
// Output:
// true true
```

A `MediaType` never changes, and holds none of the text it was read from. The value is made again:
the canonical text is one string of at most as many octets as the text read, and each parameter adds
32 octets, as two string headers. A value that is made from part of a larger text keeps no part of
it in memory, which a test holds by reading the end of a text of 64 MiB.

### JSON and text

A `MediaType` is an `encoding.TextMarshaler`, and a `*MediaType` is an `encoding.TextUnmarshaler`,
so `encoding/json` writes one as a string and reads one from a string, as a field, an element of a
slice and a value of a map. It is no key of a map, since it is not comparable: the `String` of one
is.

- `MarshalText` gives the canonical text, as `String` does: the value's own text, which takes no
  format and is held to no length, as at 1.0.0. It refuses the zero `MediaType`, which is no media
  type, with the error of 1.0.0, and so a field that may hold none is `omitzero`, or a pointer. A
  media type is written under a format's options by that format's `Append`.
- `UnmarshalText` is `StandardMediaType.ParseBytes(text, 0, len(text))`: it reads exactly as
  `StandardMediaType.Parse` does, to the default length of 1,024 code points. It judges the length
  before it copies any octet. A refusal is the same `*MediaTypeSyntaxError` or
  `*MediaTypeConstraintError`, and leaves the receiver as it was. A JSON `null` is no text, and
  `encoding/json` leaves the field as it was without calling it. It keeps nothing of the octets it
  is given.
- **A media type of more than 1,024 code points, which a format with a raised `MaxLength` can
  read, is written by `MarshalText` and refused by `UnmarshalText`**, as at 1.0.0. A length past
  the default is a developer's explicit choice, and decoding a stranger's text makes none. A field
  that may hold one is a `string`, which that format reads. The same goes for a field that takes
  text from a stranger under a lower limit.
- `encoding/json` turns a lone surrogate, and an octet that is no UTF-8, into U+FFFD before it
  gives the text to `UnmarshalText`, and no media type holds that character, so the read refuses
  it: `"text/\ud800"` is refused as `SUBTYPE_CHARACTER` at 5.
- `encoding/json/v2`, from Go 1.27, answers otherwise. `null` sets the field to the zero
  `MediaType`. A lone surrogate or an octet that is no UTF-8 is refused by the package itself, with
  a `*jsontext.SyntacticError`, and never reaches `UnmarshalText`. A refusal of the read comes
  inside a `*json.SemanticError`, so it is found with `errors.AsType` or `errors.As`, and not with
  a type assertion.

### What a media type is

The text is `type "/" subtype parameters`:

- The type and the subtype are each RFC 6838 section 4.2's `restricted-name`: 1 to 127
  characters, the first a letter or a digit, each other a letter, a digit or one of
  `! # $ & - ^ _ . +`. RFC 9110 alone reads each as a `token`, which admits more. The first `/`
  ends the type, and the subtype runs from it to the first `;`, space, tab or the end, so a second
  `/` is a character of the subtype.
- Parameters are RFC 9110's `*( OWS ";" OWS [ parameter ] )`: a `;` with spaces and tabs about it,
  and a parameter, `token "=" ( token / quoted-string )`, or nothing. So `text/plain;` and
  `text/plain;;a=b` are media types, and whitespace that ends the text after no `;` is refused.
  Under the option `RefuseParameters` they are `*( OWS ";" OWS )`, so `text/plain;` and
  `text/plain; ;` are still read (Options and the length of a text).
- A parameter's name is RFC 9110's `token`, of any length, and not RFC 6838's `restricted-name`,
  which has no place for the `*` of `title*` and `name*0` (RFC 2231, RFC 8187). Such a name is a
  name, and its value is the text as written: nothing is joined or decoded.
- A quoted string is RFC 9110 section 5.6.4's without `obs-text`: a character beyond ASCII,
  quoted or escaped, is refused. A control character is refused, and so is a `\` that no tab,
  space or visible ASCII character follows.
- A parameter named twice, without ASCII case, is refused (RFC 6838 section 4.3).
- A media range, a type or a subtype that is `*`, is refused: it is `Accept`'s pattern.

A text is a `string`, which holds any bytes, and an index counts bytes. One read serves a text and
its octets: an octet beyond ASCII is outside every part of a media type, whether it begins a
character, continues one or neither, and the library never asks whether the text is UTF-8. A name of
126 letters and an `é` is refused for the `é` and not for its length. A text that holds a lone
surrogate has no bytes in Go, so this port does not ask the cases of one.

### What it refuses

A text that is no media type gives a `*MediaTypeSyntaxError`, which `errors.AsType` or `errors.As`
finds. Its `Reason` is one of fifteen, the same in every port of the project, and its `Index`
counts bytes from the start of the text given, and is -1 where the reason names none. A text that
breaks two rules is refused for the first that this order meets: the `/`, a media range, the type by
its length and then its characters, the subtype the same way, then each parameter from the left, a
name that repeats an earlier one being found after its own value and before whatever follows it.
Under `RefuseParameters` the first parameter is refused at its first character, before any fault of
its own.

| `MediaTypeReason` | What is wrong | `Index` |
|---|---|---|
| `MediaTypeReasonNoSlash` | the text holds no `/` | -1 |
| `MediaTypeReasonMediaRange` | the type or the subtype is `*` | the `*` that is the type, or else the one that is the subtype |
| `MediaTypeReasonTypeLength` | the type is empty, or longer than 127 characters | 0 |
| `MediaTypeReasonTypeCharacter` | a character of the type that a `restricted-name` may not hold where it stands | that character |
| `MediaTypeReasonSubtypeLength` | the subtype is empty, or longer than 127 characters | its first octet |
| `MediaTypeReasonSubtypeCharacter` | as `TypeCharacter`, in the subtype | that character |
| `MediaTypeReasonTrailingWhitespace` | the text ends in spaces or tabs after no `;` | the first of them |
| `MediaTypeReasonSeparator` | a character other than `;` where a `;` or the end belongs | that character |
| `MediaTypeReasonParameter` | under `RefuseParameters`, a parameter: after a `;` and the spaces and tabs that follow it, a character other than `;` | that character, the parameter's first |
| `MediaTypeReasonParameterName` | a parameter that is not a token name followed by `=` | the first octet after the name's token characters, or the text's length |
| `MediaTypeReasonUnclosedQuote` | a quoted value with no closing `"` | the opening `"` |
| `MediaTypeReasonQuotedPair` | a `\` in a quoted value that no tab, space or visible ASCII character follows | the `\` |
| `MediaTypeReasonQuotedCharacter` | a control character, DEL or a character beyond ASCII in a quoted value | that character |
| `MediaTypeReasonNoValue` | a `=` that neither a quoted value nor a token character follows | the octet after the `=`, or the text's length |
| `MediaTypeReasonDuplicateParameter` | a parameter named, without case, as an earlier one is | the later name's first octet |

A minor version may add a reason; a caller that matches every reason keeps a default arm.

A character beyond ASCII is counted as characters only to judge a name's length, and a text's, by
ltr8-unicode-units: a well-formed character is one code point, and each maximal subpart of an
ill-formed sequence is one (Unicode section 3.9), whether or not the octets are UTF-8. An index is
that of the first octet of the character refused.

The message of an error says what is wrong and where, and **quotes none of the text**. The error
holds no text, and no media type, so it is safe to log:

```go
_, err := httpfield.StandardMediaType.Parse("text/html;charset")
if refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
	fmt.Println(refusal.Reason, refusal.Index)
}
_, err = httpfield.StandardMediaType.Parse("text/" + strings.Repeat("a", 1024))
fmt.Println(err)
// Output:
// PARAMETER_NAME 17
// httpfield: the text is longer than MaxLength, which is 1024 code points
```

`StandardMediaType.Valid(text)` answers whether the text is read, and allocates nothing, for a text
refused as for one read. `ValidMediaTypeName(text)` answers whether a text is a `restricted-name`: 1
to 127 characters, all ASCII.

### The reads

Each read takes a whole `string`, a range of one, or a range of a `[]byte`:

| Read | Of a text | Of a range of a text | Of a range of octets | Answers |
|---|---|---|---|---|
| The media type | `Parse(text)` | `ParseRange(text, from, to)` | `ParseBytes(octets, from, to)` | a `MediaType` and an `error` |
| Quiet | `TryParse` | `TryParseRange` | `TryParseBytes` | the media type and `false` where `Parse` refuses |
| The text as given | `ParseString` | `ParseStringRange` | `ParseStringBytes` | the text itself, judged as `Parse` judges it, and an `error` |
| Quiet | `TryParseString` | `TryParseStringRange` | `TryParseStringBytes` | the text and `false` where it refuses |
| The check | `Valid` | `ValidRange` | `ValidBytes` | whether `Parse` reads it |
| A value of the caller's | `ParseMediaTypeValue(f, text, value)` | `ParseMediaTypeValueRange` | `ParseMediaTypeValueBytes` | the caller's value and an `error` |
| Quiet | `TryParseMediaTypeValue` | `TryParseMediaTypeValueRange` | `TryParseMediaTypeValueBytes` | the value and `false` where it refuses |

Every read of one format reads a text exactly where `Parse` does, and refuses it for the same reason
at the same index. **An index counts bytes from the start of the text given**, and not from `from`:
a range is read where it lies, so that an index is one into the caller's whole text. What stands
before and after the range changes no answer, and the length is the range's.

```go
field := "Content-Type: text/html;charset"
_, err := httpfield.StandardMediaType.ParseRange(field, 14, len(field))
fmt.Println(err)
mediaType, ok := httpfield.StandardMediaType.TryParseBytes([]byte(field), 14, 23)
fmt.Println(mediaType, ok)
// Output:
// httpfield: not a media type: a parameter that is not a name followed by "=", at byte 31
// text/html true
```

A read of octets judges them where they are, and copies them once into the media type it answers.
The quiet reads and the checks make no error and call no refusal. A range out of order, or past
`len(text)`, panics with the library's message, before any octet is read: of a `[]byte`, a range
within `cap(text)` and past its length panics too, since the octets past the length are none the
caller passed.

The reads by a value function are functions of the package, since a method of Go 1.26 cannot take a
type parameter. The function is handed the text and where the parts of the media type stand in it:
the type is `text[from:slash]`, the subtype `text[slash+1:subtypeEnd]`, and the parameters, where
there are any, `text[subtypeEnd:to]`. It is called once, only once the whole text and every option
are judged, and never for a text refused, and no `MediaType` is made. A read of a string hands it
the very string given; a read of octets copies the range alone to a new string and hands it that,
from 0.

```go
isJSON := func(text string, from, to, slash, subtypeEnd int) bool {
	return strings.HasSuffix(strings.ToLower(text[slash+1:subtypeEnd]), "json")
}
json, err := httpfield.ParseMediaTypeValue(httpfield.StandardMediaType, "application/LD+JSON; a=b", isJSON)
fmt.Println(json, err)
// Output:
// true <nil>
```

### The writes

A format writes by appending to the caller's `[]byte`, as Go's own writers do, and answers the
longer slice:

| Write | Of | Its check |
|---|---|---|
| `Append(dst, mediaType)` | a `MediaType`, as its canonical text | `Writable(mediaType)` |
| `AppendParts(dst, text, from, to, slash, subtypeEnd)` | a caller's own value, as the parts a value function is handed | `WritableParts(text, from, to, slash, subtypeEnd)` |
| `AppendString(dst, text)` | a text, as it is, where `ParseString` reads it | `WritableString(text)` |

```go
mediaType, _ := httpfield.StandardMediaType.Parse("Text/HTML; Charset=UTF-8; A=\"b c\"")
dst, err := httpfield.StandardMediaType.Append([]byte("Content-Type: "), mediaType)
fmt.Println(string(dst), err)
images, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{Types: []string{"image"}})
dst, err = images.Append(nil, mediaType)
fmt.Println(len(dst), err)
// Output:
// Content-Type: text/html;a="b c";charset=utf-8 <nil>
// 0 httpfield: the type of the media type is none of Types
```

**What a format writes, its read reads back as an equal media type, and what its read would refuse
of the text it would write, the write refuses**, with the same reason and index, or the same
constraint and bound. A refused write answers `dst` as it was, and writes nothing past its length
either. A write is held to the format's lengths and options, as a read is: `StandardMediaType`
writes a media type of at most 1,024 code points. **The one exception to the rule is a length
bound**: the canonical text may be shorter than the text read, so `Text/HTML ; a=b` under a
`MinLength` of 14 is read, and the write of `text/html;a=b` is refused. `ParseString` and
`AppendString` go both ways under every option. The zero `MediaType` is no media type, and its
write is refused for `NO_SLASH` at -1, the refusal of its text, the empty one, after the length. A
media type with a parameter, written under `RefuseParameters`, is refused for `PARAMETER` at the
first parameter's first character of its canonical text, the index the read of that text gives,
after the length and before `Types` and `Suffixes`.

`AppendParts` writes `text[from:to]` as it is, and judges it as the read of the range would. The
parts must be where a read of the range finds them, since no read hands others: parts that are not
panic, after the length is judged, and `WritableParts` answers `false` of them. Where the range
holds no `/`, `slash` and `subtypeEnd` are each `to`, and the write is refused for `NO_SLASH`. A
refusal is the read's of the range: the library's own error counts its index from the start of
`text`, as `ParseRange` does, and a caller's `WriteRefusal` is handed the range's text,
`text[from:to]`, with each index and each part counted from its start.

To a `bytes.Buffer`, `buf.Write(f.Append(buf.AvailableBuffer(), mediaType))` copies nothing. There
is no write to an `io.Writer`: a write to one may fail half done, and a refused write writes
nothing.

### Options and the length of a text

`NewMediaTypeFormat` makes a format of `MediaTypeOptions`, or refuses options that admit nothing:

| Option | Admits | Unset |
|---|---|---|
| `MinLength`, a `*int64` | a text of at least this many code points, 0 or more | any length |
| `MaxLength`, a `*int64` | a text of at most this many code points, 1 to 8,192 | 1,024 |
| `RefuseParameters`, a `bool` | where true, a media type with no parameter; `text/plain;` and `text/plain; ;` have none | false |
| `Types`, a `[]string` | a media type whose type is one of the names, compared without ASCII case | any type |
| `Suffixes`, a `[]string` | a subtype that is one of the names or ends in `+` and one of them, without case | any subtype |
| `ReadRefusal`, a `MediaTypeReadRefusal` | the error of a refused read, made by the caller | the library's errors |
| `WriteRefusal`, a `MediaTypeWriteRefusal` | the error of a refused write, made by the caller | the library's errors |

A length is a pointer, and a list a slice, each unset where it is `nil`: `0` is a value a caller
sets, and `new(int64(64))` writes one. `RefuseParameters` is a plain `bool`, and its zero value,
`false`, is the standard's reading. A `Types` or `Suffixes` that is empty and not `nil` admits
nothing, and so it is refused, as is a `MinLength` below 0, a `MaxLength` below 1 or above 8,192, a
`MinLength` above the maximum (which is 1,024 where none is set), a `Types` name that is no
`restricted-name` and a `Suffixes` name that is none or holds a `+`. A list is a set: a name twice
admits what it admits once.

**The error is not to be ignored**: the `*MediaTypeFormat` beside it is nil. A format keeps its own
copy of the lists, and changing a list afterwards changes nothing. Its accessors, `MinLength()`,
`MaxLength()`, `RefuseParameters()`, `Types()` and `Suffixes()`, answer what holds in it, the
defaults among it, so a format made again from them reads and writes as it does; `Types()` and
`Suffixes()` answer a copy, and `false` where the option is unset. The zero `MediaTypeFormat` is
none that a caller made, and panics where it is used.

The length is the code points of the text as it is written, whitespace and quoting included, and is
judged before the text is parsed: a text that is too long is refused for that, whatever else is
wrong with it, with a `*MediaTypeConstraintError` that names `MinLength` or `MaxLength`.
The default is 1,024, and a caller raises it to 8,192 at most. The limits are the library's and no
standard's: RFC 9110 bounds no field value, and RFC 6838 only a name. A longer text takes a parser
of one's own.

A `*MediaTypeConstraintError` holds the figure the text was held to as `Bound`, an `int64`: the
`MinLength` or the `MaxLength` in code points, and -1 for `Types` and `Suffixes`, which have
none. Before it, `Count` holds the text's length in code points, of a read
the text or the range read and of a write the text it would have written, and -1 where the
constraint is no length. A caller who sets its own `MaxLength` tells by it which setting refused
a text. A `*MediaTypeSyntaxError` and a `*MediaTypeConstraintError` are each a
`MediaTypeParserError`, an interface that these two types alone implement: `errors.As` finds either
by it, and a type switch over one has a `default`, since a later version may add a kind. The
interface keeps its name of 1.0.0, and is the refusal of a write as of a read.

`RefuseParameters` changes what the grammar reads: the parameters are `*( OWS ";" OWS )`, every
`;` and no parameter. A media type with a parameter is no text of the format, and is refused as its
syntax, a `*MediaTypeSyntaxError` for `PARAMETER`, at the parameter's first character: the first
after a `;` and the spaces and tabs that follow it that is no `;`. It is judged where the read meets
the first parameter, after the type and the subtype and before any fault of the parameter's own, so
`text/html; a` is refused for `PARAMETER` at 11, and not for `PARAMETER_NAME` at 12. It names no
constraint. A text that is a media type is then judged by `Types` and `Suffixes` in that order, and
the first it breaks is the refusal, a `*MediaTypeConstraintError` whose `Constraint` is that
option's name:

```go
format, err := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
	MaxLength:        new(int64(256)),
	RefuseParameters: true,
	Types:            []string{"application"},
	Suffixes:         []string{"json"},
})
if err != nil {
	panic(err)
}
texts := []string{"application/ld+json", "application/json;a=b", "text/json", "application/xml"}
for _, text := range texts {
	_, err := format.Parse(text)
	if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); ok {
		fmt.Println(text, refusal.Constraint)
		continue
	}
	if refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
		fmt.Println(text, refusal.Reason, refusal.Index)
		continue
	}
	fmt.Println(text, err)
}
// Output:
// application/ld+json <nil>
// application/json;a=b PARAMETER 17
// text/json Types
// application/xml Suffixes
```

**A refusal by an option holds no media type**, and neither does its message, in any port. The
error holds nothing of the text, so that logging it, or printing it with `%+v`, shows none. A
caller who wants the media type, or the text, has a refusal of its own handed them.

### A caller's own refusal

A format made with a `ReadRefusal` or a `WriteRefusal` returns the error that it answers, as it
is, where a read or a write refuses, and makes none of the library's. Each method is handed what
was read or written, then the format that refused, then why:

| Method | Reached by | Handed |
|---|---|---|
| `ReadRefusal.Syntax(text, from, to, f, reason, index)` | every read of a text that is no media type, a parameter under `RefuseParameters` among them | the very string the read was given and the range; the index into it, -1 for `NO_SLASH` |
| `ReadRefusal.Length(text, from, to, f, constraint, count, bound)` | every read of a text outside the lengths | the same, the code points of the range, counted for the call alone, and the bound in force |
| `ReadRefusal.Constraint(text, from, to, f, constraint, slash, subtypeEnd)` | every read of a media type that `Types` or `Suffixes` refuses | the same, and where the parts stand in the text, as a value function is handed them |
| `WriteRefusal.Syntax(text, f, reason, index)` | `AppendString` and `AppendParts` of a text the read refuses, `Append` of the zero `MediaType`, and `Append` of a media type with a parameter under `RefuseParameters` | the caller's own string, or its range, or the empty text, or the canonical text; the index into it, -1 for `NO_SLASH` |
| `WriteRefusal.Length(f, constraint, count, bound)` | every write whose text is outside the lengths | no text: the count of the text it would write, and the bound |
| `WriteRefusal.Constraint(text, f, constraint, slash, subtypeEnd)` | every write of a media type that an option refuses | the text it would write, and where its parts stand in it |

A read of octets hands its refusal the array up to the range's end as a new string, made for the
call alone, whose every byte is the array's, so that an index into it is one into the array, and a
short range of a large array copies little. A method is called only where a read or a write refuses:
never by a quiet read, a check, or a read or a write that succeeds. Each answers an error and never
a value; a nil error panics. A refusal that is a typed nil pointer in the interface is the caller's,
and is called as Go calls a method of a nil pointer: the library does not look inside it, and a
panic in such a method is the caller's. The library's own errors are what a format of a nil
refusal returns, and a caller that answers some kinds itself makes the library's for the rest,
`&httpfield.MediaTypeSyntaxError{Reason: reason, Index: index}`, since their fields are exported.

```go
format, _ := httpfield.NewMediaTypeFormat(httpfield.MediaTypeOptions{
	MaxLength: new(int64(16)), Types: []string{"text"}, ReadRefusal: quoting{}})
for _, text := range []string{"text/html;a", "image/png", "text/html;charset=utf-8"} {
	_, err := format.Parse(text)
	fmt.Println(err)
}
// Output:
// field "text/html;a": PARAMETER_NAME at 11
// field "image/png": the type "image" breaks Types
// field: 23 code points, and MaxLength is 16
```

`quoting` is the example's own type, whose `Syntax` and `Constraint` quote the caller's text, which
no error of the library does (`example_test.go`).

### Binding one read and one write

A method value is a function: `f.Parse` is a `func(string) (MediaType, error)`, `f.ParseRange` a
`func(string, int, int) (MediaType, error)` and `f.Append` a `func([]byte, MediaType) ([]byte,
error)`, and of a `string` there are `f.ParseString`, `f.ParseStringRange` and `f.AppendString`. A
format has one read of each of those shapes and one write for each type, so a caller that binds a
field's type finds them by signature. A caller's own type binds through a value function closed
over when the binding is made, and `AppendParts`. The test `tie/tie_test.go` binds so.

### The grammar of a field

RFC 9110 section 5's grammar is a set of functions over a text, a range of one or a range of a
`[]byte`, which any field's reader may call:

| Function | Answers |
|---|---|
| `IsTchar(c)`, `IsOWSChar(c)` | whether a code point is a `tchar`, or a space or a tab |
| `ValidToken`, `ValidFieldName` and their `Range` and `Bytes` | whether a text is a `token`, or a `field-name`, which is one |
| `TokenEnd(text, from, to)`, `TokenStart(text, from, end)` | where a run of `tchar` that begins, or ends, the range ends, or begins |
| `OWSEnd`, `OWSStart` | the same of a run of spaces and tabs |
| `ListElementStart(text, from, to)`, `ListElementEnd(text, from, to)` | where the next element of section 5.6.1's list begins, past commas, whitespace and empty elements, and where the element that begins there ends |
| `ParseQuotedString` and its `Range`, `Bytes`, `TryParse` and `Valid` | the value of a whole `quoted-string`, each `\` taken away |
| `AppendTokenOrQuotedString(dst, value)` | the value written as a `token` where it is one, and otherwise quoted |
| `ParseFieldValue` and its `Range`, `Bytes`, `TryParse` and `Valid` | the text, where it is a `field-value` |

`IsOWSChar`, `OWSEnd` and `OWSStart` await the owner's ruling, as the hub's `docs/surface.md` says
of them: their answers are RFC 9110's, and they may change or go in a later minor version.

A refusal is a `*FieldSyntaxError`, with a `FieldReason` and an index in bytes, and holds nothing
of the text. Nothing beyond ASCII is read, `obs-text` among it, as in a media type. A token and a
quoted string are not RFC 9651's Token and String. The list is split and not judged: a comma in a
quoted string separates nothing, and a quoted string never closed runs to the end.

```go
text := `a=1, b="x,y" ,, c`
for start := httpfield.ListElementStart(text, 0, len(text)); start < len(text); {
	end := httpfield.ListElementEnd(text, start, len(text))
	fmt.Println(text[start:end])
	start = httpfield.ListElementStart(text, end, len(text))
}
// Output:
// a=1
// b="x,y"
// c
```

### Accept

An `AcceptFormat` reads an `Accept` field to an `Accept`, its media ranges in the field's order,
and one element to a `MediaRange`. `StandardAccept` is the format of no option, and
`NewAcceptFormat` makes one of `AcceptOptions`: `MinLength` and `MaxLength`, 1,024 code points by
default and 8,192 at most, and a `ReadRefusal` and a `WriteRefusal`, as a media type's are: a
typed nil pointer in either is the caller's, and is called. The text is the field's combined
value: a caller with several lines joins them with `", "`. That the list rule is a public question
is the owner's ruling; its names and shape, and the other choices `Accept` rests on, await one, as
the hub's `docs/surface.md` says, and may change.

```go
accept, err := httpfield.StandardAccept.Parse("Text/HTML, text/*;q=0.50, */*;q=0.1")
if err != nil {
	panic(err)
}
fmt.Println(accept)
for _, text := range []string{"text/html", "text/plain", "image/png"} {
	mediaType, _ := httpfield.StandardMediaType.Parse(text)
	fmt.Println(text, accept.Weight(mediaType))
}
// Output:
// text/html, text/*;q=0.5, */*;q=0.1
// text/html 1000
// text/plain 500
// image/png 100
```

A media range is a media type's grammar, but that the type may be `*` before the subtype `*`, and
the subtype `*` alone; anywhere else a `*` is a character the name may not hold. A parameter named
`q`, in any case, is the weight, RFC 9110 section 12.4.2's `qvalue`, held in thousandths as an
`int` from 0 to 1,000, and is none of the parameters; its value is judged after every parameter, and
refused with `WEIGHT` at the first character a `qvalue` does not admit. `Weight(m)` is the weight of
the most specific range that matches the media type, by section 12.5.1: `type/subtype` over
`type/*` over `*/*`, then the range of more parameters, then the first in the field; and 0 where
none matches. A range matches a media type of its type and subtype, or `*`, that holds each of its
parameters with an equal value.

A field is split by the list rule, and the first element refused decides, its index into the whole
field. `ParseMediaRange` reads one element alone, with the same reasons and indexes. The reads are
those of a media type: `Parse`, `ParseRange` and `ParseBytes`, `ParseMediaRange` and its two,
`ParseString` and its two, a `TryParse` of each, and `Valid` and `ValidMediaRange` and their two.

The canonical text of a range is a media type's, with `;q=` and the weight in the fewest digits
where the weight is not 1,000; of an `Accept`, the ranges joined by `", "`. `Append` and
`AppendMediaRange` write it, judged by its length alone, which may be longer than the text read;
the zero `MediaRange` is refused with `NO_SLASH` at 0. `AppendString` writes a text as it is, where
`ParseString` reads it. A refusal is an `*AcceptSyntaxError`, with an `AcceptReason` and an index
in bytes, or an `*AcceptConstraintError`, with an `AcceptConstraint`, the text's `Count` in code
points and its `Bound`, both an `AcceptParserError`.

### From 1.0.0

| 1.0.0 | Now |
|---|---|
| `ParseMediaType(text)` | `StandardMediaType.Parse(text)` |
| `ValidMediaType(text)` | `StandardMediaType.Valid(text)` |
| `NewMediaTypeParser(MediaTypeParserOptions{MaxLength: new(n)})` | `NewMediaTypeFormat(MediaTypeOptions{MaxLength: new(int64(n))})` |
| `MediaTypeParser`, `parser.Parse`, `parser.Valid` | `*MediaTypeFormat`, `f.Parse`, `f.Valid` |
| `MediaTypeParserOptions` | `MediaTypeOptions` |
| `parser.Violation(mediaType)` | `f.Writable(mediaType)`, or the `*MediaTypeConstraintError` of `f.Append(nil, mediaType)` |
| the zero `MediaTypeParser`, the parser beside an error | `StandardMediaType`; the format beside an error is nil |
| `MediaTypeConstraintError.Bound`, an `int` | an `int64` |
| `MediaTypeConstraintError{Constraint, Bound}` | `MediaTypeConstraintError{Constraint, Count, Bound}`: `Count` is new, before `Bound` |
| `MediaTypeParserOptions{AllowParameters: new(false)}` | `MediaTypeOptions{RefuseParameters: true}` |
| the `*MediaTypeConstraintError` of `MediaTypeConstraintAllowParameters` | the `*MediaTypeSyntaxError` of `MediaTypeReasonParameter`, at the parameter's first character, of a write that of the canonical text |

### What `mime` reads

The standard library's `mime.ParseMediaType`, read at Go 1.27.5 and run by `host_test.go`, takes
texts that this library refuses, refuses texts that it reads, and reads others to another value. Of
the 2,265 texts of the hub's suite that hold no option and no octet beyond UTF-8, this library reads
1,046 and refuses 1,219; `mime` takes 331 of the 1,219, refuses 12 of the 1,046 and gives another
value for 97 of the rest.

| Text | `mime` | This library |
|---|---|---|
| `texthtml` | takes it, as a media type of no slash | refused, `NoSlash` |
| `*/*` | takes it | refused, `MediaRange` |
| a type of 128 characters | takes it | refused, `TypeLength` |
| `a/{b}` | takes it | refused, `SubtypeCharacter` |
| `text/plain` and a line feed, `;a=b` | takes it | refused, `SubtypeCharacter` |
| `text/plain;a =b`, `text/plain;a= b` | takes them | refused, `ParameterName`, `NoValue` |
| `text/plain;a=b` and a space | takes it | refused, `TrailingWhitespace` |
| `text/plain;a="` and a control character `"` | takes it | refused, `QuotedCharacter` |
| `text/plain;a=1;a=1` | takes it, since the values are equal | refused, `DuplicateParameter` |
| `text/html;;a=b` | refused, an invalid parameter | read, with the parameter `a` |
| `text/plain;a="\b"` | the value `\b` | the value `b` |
| `Text/Plain;Charset=UTF-8` | the value `UTF-8` | the value `utf-8` |
| `text/plain;title*=utf-8''%C3%A9` | the parameter `title` of the value `é` | the parameter `title*` of the value as written |
| `text/plain;name*0=a;name*1=b` | the parameter `name` of `ab` | the parameters `name*0` and `name*1` |

`mime.ParseMediaType` gives a map, so its parameters have no order, and `FormatMediaType` writes
`; ` before each and an RFC 2231 form for a value beyond ASCII. It says why in words and never
where.

### Cost

Measured on an Apple M3 Max with Go 1.27.5, by `go test -run '^$' -bench .`. A benchmark checks the
answer it times before its clock starts, the reason and the index of a refusal among them, and times
the call alone. The text is read to its end, and the answer is formatted after the clock stops.

| Call | Text | Time | Allocations |
|---|---|---:|---|
| `StandardMediaType.Parse` | `text/html`, 9 octets | 54 ns | the 16 B of the text, once |
| `StandardMediaType.Parse` | `application/json`, 16 octets | 67 ns | the 16 B of the text, once |
| `StandardMediaType.Parse` | `text/html; charset=UTF-8`, 24 octets | 167 to 174 ns | 64 B, 3 times |
| `StandardMediaType.Parse` | `multipart/form-data; boundary="----WebKitFormBoundary7MA4YWxkTrZu0gW"` | 234 to 238 ns | 112 B, twice |
| `StandardMediaType.Valid` | the four above | 23 to 95 ns | none |
| `Parse` | 1,023 octets of 204 parameters, in name order | 8.2 to 8.3 us | 7,808 B, twice |
| `Parse` | 1,023 octets of 204 parameters, in random order | 13.3 to 13.5 us | 7,808 B, twice |
| `Parse` | 1,024 octets of 214 parameters, the names of one and two characters, any order: the dearest at the default | 14.2 to 14.5 us | 7,936 B, twice |
| `Parse` | 8,187 octets of 1,364 parameters, in name order | 60 to 61 us | 57,344 B, twice |
| `Parse` | 8,187 octets of 1,364 parameters, in random order | 114 us | 57,344 B, twice |
| `Parse` | 8,192 octets of 1,648 parameters, the names of one and two characters, any order: the dearest read found | 127 to 133 us | 65,536 B, twice |
| `Parse` | 8,184 octets of 909 values that each hold a `"`: the dearest in allocations | 87 to 88 us | 48,232 B, 911 times |
| `Valid` | 1,024 octets of 214 parameters | 2.5 to 2.9 us | none |
| `Valid` | 8,192 octets of 1,648 parameters | 19.7 to 20.0 us | none |
| a text refused at its last octet, whatever the reason | 1,024 octets | 2.5 us | the 24 B of the error |
| a text refused at its last octet, whatever the reason | 8,192 octets | 16.4 to 16.6 us | the 24 B of the error |
| a text with no `/` | 8,192 octets | 2.5 to 2.6 us | the 24 B of the error |
| a text refused for its length | 1,025 characters of ASCII | 0.81 to 0.84 us | the 32 B of the error |
| a text refused for its length | 8,193 characters of ASCII | 6.5 to 6.8 us | the 32 B of the error |
| a text refused for its length | 1,025 characters of 2 octets | 4.0 us | the 32 B of the error |
| a text refused for its length | 8,193 characters of 2 octets | 33 to 37 us | the 32 B of the error |
| a text refused for its length | 1,025 characters of 3 octets | 6.2 to 6.4 us | the 32 B of the error |
| a text refused for its length | 8,193 characters of 3 octets | 51 to 53 us | the 32 B of the error |
| a text refused for its length, which its octets settle, and then counted | 1,025 characters of 4 octets | 2.5 us | the 32 B of the error |
| a text refused for its length, which its octets settle, and then counted | 8,193 characters of 4 octets | 21 to 23 us | the 32 B of the error |
| a text of 4-octet characters at the maximum, with no `/`: the dearest refusal found | 1,024 characters, 4,096 octets | 7.6 us | the 24 B of the error |
| a text of 4-octet characters at the maximum, with no `/`: the dearest refusal found | 8,192 characters, 32,768 octets | 58 us | the 24 B of the error |
| a text of 3-octet characters at the maximum, with no `/` | 8,192 characters, 24,576 octets | 40 us | the 24 B of the error |
| a text of 4-octet characters in a quote, at the maximum | 8,192 characters, 32,768 octets | 49 us | the 24 B of the error |

The time of a read is the judging and then the building. A text of no more octets than the maximum
is not counted, since it cannot hold more code points than it has octets, and every media type that
is read is ASCII, so no read row above holds a count. Judging costs about 2.5 us for 1,024 octets of
parameters and 16.5 us for 8,192, the rows of a text refused at its last octet, since each name is
hashed and found in the table. A text one octet past the maximum is counted to the bound, and then
whole by the error, which costs 0.8 us for 1,025 octets of ASCII and 6.5 to 6.8 us for 8,193: what
the refusal of such a text costs. Building sorts the parameters, so a text of parameters out of
order costs more than the same in order: 8,192 octets are 7.4 times 1,024 in order, and 8.5 times in
random order, not eight times, since a sort of 1,364 names takes more than 6.7 times the time of a
sort of 204.

What a call allocates is what it answers. A read makes the canonical text once, the parameters once,
and a string for each value that holds a quote or a backslash. A read of octets with parameters
copies the range once more, and `ParseMediaTypeValueBytes` hands its function one copy of the range.
A read of an `Accept` of octets copies each element it reads, once. A refusal allocates its error
alone, and a caller's refusal that answers a held error allocates nothing, but the string of the
array to the range's end that a read of octets hands it. A quiet read, a check and a write into a
buffer that holds it allocate nothing.

A text refused for its length is counted and not scanned. Its judgement reads none of it where its
octets settle the answer: a text of more than four times the maximum in octets, since a code point
is at most four of them, and a text of fewer octets than the least. `Valid`, the quiet reads and the
checks read no more than that. The library's own error counts the text whole once it is refused, so
a read or a write that answers one reads the text by that count too. A text between is read by the
count, at about 1.7 GB/s for ASCII and 0.7 to 0.8 GB/s for characters of two or three octets, so it
costs more than the refusal of one of the same octets in ASCII. The dearest refusal found is a text
of the most code points that the maximum admits, in characters of four octets, which the count reads
whole and the scan then refuses for its form: 58 us at the upper bound, against 16.5 us for a text
of ASCII refused at its last octet. A text of more than four times the maximum is refused by its
octets alone, but the library's error then counts it, so the refusal costs as the text grows, by
the width of its characters, and most where its octets are no UTF-8, each of which is a code point
of its own. `Valid` of each of these reads none of it, in 6 to 8 ns. A caller that reads text of no
bound asks `Valid` or a `TryParse` first. The library's error of a MiB, by
`BenchmarkTheCountOfARefusedText`, the median of five:

| A MiB of | Code points | `Parse`, refused | A MiB counted at |
|---|---|---|---|
| ASCII | 1,048,576 | 0.24 ms | 4.5 GB/s |
| characters of 2, 3 or 4 octets | 262,144 to 524,288 | 0.63 to 0.78 ms | 1.3 to 1.7 GB/s |
| octets that are no UTF-8, each `0xFF` | 1,048,576 | 3.2 ms | 0.33 GB/s |

A name that repeats an earlier one is found in one step a name, by a table that stands on the
stack, and not by comparing each name with every other. The table is of 128, 1,024 or 8,192 slots,
by the length of the text, and no text fills it by more than a quarter. The hash is `hash/maphash`
with a seed that the program makes when it starts, over the name with its ASCII capitals folded,
and nothing is allocated by it. `hash/maphash` promises a hash that is uniform and of a seed that
the process chooses, and no more: it is not a cryptographic hash.

What it costs where every name falls in one slot, which is the worst a table can do, was measured at
1.0.0 by fixing the slot in a copy of the package: a text of 214 parameters of 1,024 octets is read
in 46 us and checked in 36 us, and one of 1,648 parameters of 8,192 octets is read in 2.0 ms and
checked in 1.9 ms: a read costs 3.5 and 17 times what it did, and a check 14 and 100 times. That is
time in the square of the number of parameters, and its bound is the length limit.

A `MediaType` holds its canonical text, 56 octets of its own, and 32 octets for each parameter,
and the string of each value that holds a `"` or a `\`. That string is in a block sized by the text
between the quotes as it is written, and not by the value it reads to: 4,000 characters written as
4,000 pairs hold 8,192 octets. Go rounds a block up to its size class, so
`text/html;charset=utf-8` holds a text of 24 octets and a slice of 32, besides the 56.

## Origin

This port is written from the hub's documents, its
[`docs/surface.md`](https://github.com/ltr8-io/ltr8-http/blob/main/docs/surface.md) and
[`docs/differences.md`](https://github.com/ltr8-io/ltr8-http/blob/main/docs/differences.md), from
its conformance suite, [`conformance/cases/`](https://github.com/ltr8-io/ltr8-http/tree/main/conformance/cases)
and the contract in its README, and from the RFC Editor's text of RFC 9110 sections 5.1, 5.5, 5.6,
8.3, 12.4.2 and 12.5.1 with its verified erratum 7138, RFC 6838 sections 4.2 and 4.3, and RFC 6839.
No other port is its reference. Like every port of the project, it knows nothing of TSON and is
useful without it.

## Requirements

Go 1.26 or later. The package uses the standard library and one module of the ltr8 family,
[`ltr8.io/unicode-units`](https://github.com/ltr8-io/ltr8-unicode-units-go) v1.0.1, which counts a
text's code points against a limit. That module has no dependency of its own. A caller sets
nothing for either, and nor does this module's own build: Go reads each module's `go-import` tag
and fetches it through the proxy and the checksum database.

## Building

```sh
./scripts/fetch-references.sh    # the conformance suite the tests read, from the hub
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
go test -race -run 'Goroutines' .  # the tests that share a format, under the race detector
GOARCH=386 go test ./...         # where an int has 32 bits; it runs on x86 alone
```

`go test ./...` asks every case of the suite through `hubsuite/`, the reader of version 3 of the
hub's case format, whose plants run the hub's own tool on `python3` of 3.13 or later, or on the
interpreter that `LTR8_HUB_TOOLS_PYTHON` names.

## Issues and contributions

Every port of the project answers the same questions, and the ports agree on `MAJOR.MINOR`, and the
patch is each port's own: every port at one `MAJOR.MINOR` gives the same answers, but for the
[differences the hub lists](https://github.com/ltr8-io/ltr8-http/blob/main/docs/differences.md).

A problem with this library, or with the project, is reported at the hub's
[issues](https://github.com/ltr8-io/ltr8-http/issues), whichever port it concerns. Pull requests
are not accepted here: the ports must answer alike, so a change is made by the project across every
port at once, from an issue at the hub, which a pull request to one port cannot do. The hub's
[CONTRIBUTING.md](https://github.com/ltr8-io/ltr8-http/blob/main/CONTRIBUTING.md) gives the policy
in full.

## Licence

Copyright (c) 2026, [Litterat Pty Ltd](https://litterat.io).

Apache License 2.0; see [LICENSE](LICENSE).
