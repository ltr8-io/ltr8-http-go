# ltr8-http-go

`httpfield` is a Go package that reads the media type of an HTTP field, as
[RFC 9110](https://www.rfc-editor.org/rfc/rfc9110) section 8.3.1 writes it, with the names of
[RFC 6838](https://www.rfc-editor.org/rfc/rfc6838) section 4.2 and the structured syntax suffix of
[RFC 6839](https://www.rfc-editor.org/rfc/rfc6839): `application/ld+json; charset=utf-8`. It reads a
text strictly, tells a caller why and where a text is refused, writes one canonical text for a
media type, and holds a read to a length and to options.

The standard library's `mime.ParseMediaType` reads texts that these RFCs refuse, and gives no reason
or place for one it refuses. The package never hands a text to it: see What `mime` reads.

A media type is a `MediaType` of this package, since the standard library has no type that holds one
with nothing lost. It holds a slice, so `==` on one does not compile, and `Equal` is the comparison.

It is the Go port of the ltr8-http project, one library in several languages, whose hub is
[ltr8-io/ltr8-http](https://github.com/ltr8-io/ltr8-http). The documentation of the ltr8 libraries
is published at https://ltr8.io.

Nothing is released yet.

## Use

The package's name is `httpfield`, and its import path ends in `http`, so the import names it. The
name is not `http`, since a caller imports `net/http` too, and each name in the package says
`MediaType`, since the fields of other kinds are to join it:

```
import httpfield "ltr8.io/http"
```

A read gives a `MediaType` and an error. Beside an error the value is the zero `MediaType`, which is
no media type: no read gives it, and its text, type and subtype are empty.

```go
mediaType, err := httpfield.ParseMediaType(`Application/LD+JSON; Profile="https://example.com/p"; Charset=UTF-8`)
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
a, _ := httpfield.ParseMediaType("Text/HTML; Charset=UTF-8")
b, _ := httpfield.ParseMediaType(`text/html;charset="utf-8";`)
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

- `MarshalText` gives the canonical text. It refuses the zero `MediaType`, which is no media type,
  and so a field that may hold none is `omitzero`, or a pointer.
- `UnmarshalText` reads exactly as `ParseMediaType` does, to the default length of 1,024 code
  points. It judges the length before it copies any octet. A refusal is the same
  `*MediaTypeSyntaxError` or `*MediaTypeConstraintError`, and leaves the receiver as it was. A JSON
  `null` is no text, and `encoding/json` leaves the field as it was without calling it. It keeps
  nothing of the octets it is given.
- **A media type of more than 1,024 code points, which a parser with a raised `MaxLength` can
  read, is written by `MarshalText` and refused by `UnmarshalText`.** A length past the default is a
  developer's explicit choice, and decoding a stranger's text makes none. A field that may hold one
  is a `string`, which that parser reads. The same goes for a field that takes text from a stranger
  under a lower limit.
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
finds. Its `Reason` is one of fourteen, the same in every port of the project, and its `Index`
counts bytes from the start of the text given, and is -1 where the reason names none. A text that
breaks two rules is refused for the first that this order meets: the `/`, a media range, the type by
its length and then its characters, the subtype the same way, then each parameter from the left, a
name that repeats an earlier one being found after its own value and before whatever follows it.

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
_, err := httpfield.ParseMediaType("text/html;charset")
if refusal, ok := errors.AsType[*httpfield.MediaTypeSyntaxError](err); ok {
	fmt.Println(refusal.Reason, refusal.Index)
}
_, err = httpfield.ParseMediaType("text/" + strings.Repeat("a", 1024))
fmt.Println(err)
// Output:
// PARAMETER_NAME 17
// httpfield: the text is longer than MaxLength, which is 1024 code points
```

`ValidMediaType(text)` answers whether the text is read, and allocates nothing, for a text refused
as for one read. `ValidMediaTypeName(text)` answers whether a text is a `restricted-name`: 1 to 127
characters, all ASCII.

### Options and the length of a text

A `MediaTypeParser` holds a read to options. `NewMediaTypeParser` makes one, or refuses options that
admit nothing:

| Option | Admits | Unset |
|---|---|---|
| `MinLength`, a `*int` | a text of at least this many code points, 0 or more | any length |
| `MaxLength`, a `*int` | a text of at most this many code points, 1 to 8,192 | 1,024 |
| `AllowParameters`, a `*bool` | where false, a media type with no parameter; `text/plain;` has none | true |
| `Types`, a `[]string` | a media type whose type is one of the names, compared without ASCII case | any type |
| `Suffixes`, a `[]string` | a subtype that is one of the names or ends in `+` and one of them, without case | any subtype |

An option is a pointer or a slice, and unset where it is `nil`: `0` and `false` are values a caller
sets, and `new(64)` writes one. A `Types` or `Suffixes` that is empty and not `nil` admits nothing,
and so it is refused, as is a `MinLength` below 0, a `MaxLength` of 0 or above 8,192, a `MinLength`
above the maximum (which is 1,024 where none is set), a `Types` name that is no `restricted-name`
and a `Suffixes` name that is none or holds a `+`. A list is a set: a name twice admits what it
admits once.

The parser keeps its own copy of the lists, and changing a list afterwards changes nothing. **The
parser beside an error of options is the zero `MediaTypeParser`**, which is also what
`NewMediaTypeParser` makes of no option: it reads any media type of up to 1,024
code points. A caller who ignores the error has no option at all.

The length is the code points of the text as it is written, whitespace and quoting included, and is
judged before the text is parsed: a text that is too long is refused for that, whatever else is
wrong with it, with a `*MediaTypeConstraintError` that names `MinLength` or `MaxLength`.
The default is 1,024, and a caller raises it to 8,192 at most. The limits are the library's and no
standard's: RFC 9110 bounds no field value, and RFC 6838 only a name. A longer text takes a parser
of one's own.

A `*MediaTypeConstraintError` holds the figure the text was held to as `Bound`: the `MinLength` or
the `MaxLength` in code points, and -1 for `AllowParameters`, `Types` and `Suffixes`, which have
none. A caller who sets its own `MaxLength` tells by it which setting refused a text. A
`*MediaTypeSyntaxError` and a `*MediaTypeConstraintError` are each a `MediaTypeParserError`, an
interface that these two types alone implement: `errors.As` finds either by it, and a type switch
over one has a `default`, since a later version may add a kind.

A text that is a media type is then judged by `AllowParameters`, `Types` and `Suffixes` in that
order, and the first it breaks is the refusal, a `*MediaTypeConstraintError` whose `Constraint` is
that option's name:

```go
parser, err := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{
	MaxLength:       new(256),
	AllowParameters: new(false),
	Types:           []string{"application"},
	Suffixes:        []string{"json"},
})
if err != nil {
	panic(err)
}
texts := []string{"application/ld+json", "application/json;a=b", "text/json", "application/xml"}
for _, text := range texts {
	_, err := parser.Parse(text)
	if refusal, ok := errors.AsType[*httpfield.MediaTypeConstraintError](err); ok {
		fmt.Println(text, refusal.Constraint)
		continue
	}
	fmt.Println(text, err)
}
// Output:
// application/ld+json <nil>
// application/json;a=b AllowParameters
// text/json Types
// application/xml Suffixes
```

**A refusal by an option holds no media type**, and neither does its message. The Java and the
TypeScript ports hand it to a caller who takes it after all; this port's error holds nothing of the
text, so that logging it, or printing it with `%+v`, shows none. A caller who wants the media type
reads the text with no option on the media type, and asks `Violation` which option it breaks:

```go
parser, _ := httpfield.NewMediaTypeParser(httpfield.MediaTypeParserOptions{Types: []string{"image"}})
_, err := parser.Parse("text/plain")
fmt.Println(err)
// A caller who wants the media type that an option refused reads it with no option on it.
mediaType, _ := httpfield.ParseMediaType("text/plain")
constraint, broken := parser.Violation(mediaType)
fmt.Println(mediaType, constraint, broken)
// Output:
// httpfield: the type of the media type is none of Types
// text/plain Types true
```

A read of part of a larger text is a read of a slice of it: `ParseMediaType(text[from:to])`. What
stands before and after the slice changes no answer, the length is the slice's, and an index counts
from the slice's start.

### What `mime` reads

The standard library's `mime.ParseMediaType`, read at Go 1.27.5 and run by `host_test.go`, takes
texts that this library refuses, refuses texts that it reads, and reads others to another value. Of
the 2,254 texts of the hub's suite that hold no option and no octet beyond UTF-8, this library reads
1,039 and refuses 1,215; `mime` takes 330 of the 1,215, refuses 10 of the 1,039 and gives another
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
| `ParseMediaType` | `text/html`, 9 octets | 47 ns | the 16 B of the text, once |
| `ParseMediaType` | `application/json`, 16 octets | 60 ns | the 16 B of the text, once |
| `ParseMediaType` | `text/html; charset=UTF-8`, 24 octets | 155 ns | 64 B, 3 times |
| `ParseMediaType` | `multipart/form-data; boundary="----WebKitFormBoundary7MA4YWxkTrZu0gW"` | 227 ns | 112 B, twice |
| `ValidMediaType` | the four above | 21 to 92 ns | none |
| `Parse` | 1,023 octets of 204 parameters, in name order | 7.4 to 7.7 us | 7,808 B, twice |
| `Parse` | 1,023 octets of 204 parameters, in random order | 12.6 to 13.0 us | 7,808 B, twice |
| `Parse` | 1,024 octets of 214 parameters, the names of one and two characters, any order: the dearest at the default | 13.1 to 13.7 us | 7,936 B, twice |
| `Parse` | 8,187 octets of 1,364 parameters, in name order | 55 to 56 us | 57,344 B, twice |
| `Parse` | 8,187 octets of 1,364 parameters, in random order | 109 to 113 us | 57,344 B, twice |
| `Parse` | 8,192 octets of 1,648 parameters, the names of one and two characters, any order: the dearest read found | 116 to 125 us | 65,536 B, twice |
| `Parse` | 8,184 octets of 909 values that each hold a `"`: the dearest in allocations | 84 us | 48,232 B, 911 times |
| `Valid` | 1,024 octets of 214 parameters | 2.5 to 2.9 us | none |
| `Valid` | 8,192 octets of 1,648 parameters | 20.1 to 20.4 us | none |
| a text refused at its last octet, whatever the reason | 1,024 octets | 2.4 to 2.5 us | the 24 B of the error |
| a text refused at its last octet, whatever the reason | 8,192 octets | 17.2 to 17.6 us | the 24 B of the error |
| a text with no `/` | 8,192 octets | 2.6 us | the 24 B of the error |
| a text refused for its length | 1,025 characters of ASCII | 0.59 us | the 24 B of the error |
| a text refused for its length | 8,193 characters of ASCII | 4.6 us | the 24 B of the error |
| a text refused for its length | 1,025 characters of 2 octets | 2.6 us | the 24 B of the error |
| a text refused for its length | 8,193 characters of 2 octets | 20.6 us | the 24 B of the error |
| a text refused for its length | 1,025 characters of 3 octets | 4.3 us | the 24 B of the error |
| a text refused for its length | 8,193 characters of 3 octets | 34 us | the 24 B of the error |
| a text refused for its length, which its octets settle | 1,025 or 8,193 characters of 4 octets | 14 ns | the 24 B of the error |
| a text of 4-octet characters at the maximum, with no `/`: the dearest refusal found | 1,024 characters, 4,096 octets | 7.6 us | the 24 B of the error |
| a text of 4-octet characters at the maximum, with no `/`: the dearest refusal found | 8,192 characters, 32,768 octets | 59 us | the 24 B of the error |
| a text of 3-octet characters at the maximum, with no `/` | 8,192 characters, 24,576 octets | 41 us | the 24 B of the error |
| a text of 4-octet characters in a quote, at the maximum | 8,192 characters, 32,768 octets | 50 us | the 24 B of the error |

The time of a read is the judging and then the building. A text of no more octets than the maximum
is not counted, since it cannot hold more code points than it has octets, and every media type that
is read is ASCII, so no read row above holds a count. Judging costs about 2.4 us for 1,024 octets of
parameters and 17.4 us for 8,192, the rows of a text refused at its last octet, since each name is
hashed and found in the table. A text one octet past the maximum is counted, which costs 0.6 us for
1,024 octets of ASCII and 4.6 us for 8,192: what the refusal of such a text costs. Building sorts
the parameters, so a text of parameters out of order costs more than the same in order: 8,192 octets
are 7.4 times 1,024 in order, and 8.7 times in random order, not eight times, since a sort of 1,364
names takes more than 6.7 times the time of a sort of 204.

A text refused for its length is counted and not scanned. It is not read at all where its octets
settle the answer: a text of more than four times the maximum in octets, since a code point is at
most four of them, and a text of fewer octets than the least. A text between is read by the count,
at about 1.7 GB/s for ASCII and 0.7 to 0.8 GB/s for characters of two or three octets, so it costs
more than the refusal of one of the same octets in ASCII. The dearest refusal found is a text of
the most code points that the maximum admits, in characters of four octets, which the count reads
whole and the scan then refuses for its form: 59 us at the upper bound, against 17 us for a text of
ASCII refused at its last octet.

A name that repeats an earlier one is found in one step a name, by a table that stands on the
stack, and not by comparing each name with every other. The table is of 128, 1,024 or 8,192 slots,
by the length of the text, and no text fills it by more than a quarter. The hash is `hash/maphash`
with a seed that the program makes when it starts, over the name with its ASCII capitals folded,
and nothing is allocated by it. `hash/maphash` promises a hash that is uniform and of a seed that
the process chooses, and no more: it is not a cryptographic hash.

What it costs where every name falls in one slot, which is the worst a table can do, was measured
by fixing the slot in a copy of the package: a text of 214 parameters of 1,024 octets is read in
46 us and checked in 36 us, and one of 1,648 parameters of 8,192 octets is read in 2.0 ms and
checked in 1.9 ms: a read costs 3.5 and 17 times what it did, and a check 14 and 100 times. That
is time in the square of the number of parameters, and its bound is the length limit.

A `MediaType` holds its canonical text, 56 octets of its own, and 32 octets for each parameter,
and the string of each value that holds a `"` or a `\`. That string is in a block sized by the text
between the quotes as it is written, and not by the value it reads to: 4,000 characters written as
4,000 pairs hold 8,192 octets. Go rounds a block up to its size class, so
`text/html;charset=utf-8` holds a text of 24 octets and a slice of 32, besides the 56.

## Requirements

Go 1.26 or later. The package uses the standard library and one module of the ltr8 family,
[`ltr8.io/unicode-units`](https://github.com/ltr8-io/ltr8-unicode-units-go) v1.0.0, which counts a
text's code points against a limit. That module has no dependency of its own. A build of this
module sets `GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*`, so that Go reads the module's `go-import`
tag and clones it from GitHub, and asks no proxy about it.

## Building

```sh
./scripts/fetch-references.sh    # the conformance suite the tests read, from the hub
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...         # where an int has 32 bits; it runs on x86 alone
```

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
