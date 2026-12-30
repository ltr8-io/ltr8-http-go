# ltr8-http-go - HTTP field values: the media type, the field grammar and Accept

A Go package, `httpfield`, that reads the media type of RFC 9110 section 8.3.1 with the names of
RFC 6838 section 4.2 and the structured syntax suffix of RFC 6839, strictly, writes one canonical
text for it, and holds a read and a write to a length and to options. It answers the questions of
RFC 9110 section 5's grammar of a field, and reads and writes an Accept field, section 12.5.1.

`scan.go` judges a text by the contract's order, over a `string` or a `[]byte` alike, and answers a
reason and an index, and allocates nothing. `mediatype.go` holds the `MediaType` and `build`, which
makes one of a text that `scan` passed. `format.go` holds the options, the `MediaTypeFormat`, its
reads and writes, and the two refusal interfaces, and `errors.go` the library's errors. `field.go`
holds the field grammar: tokens, whitespace, quoted strings, the list rule and a field value.
`accept.go` holds the `MediaRange`, the `Accept` and the `AcceptFormat`, whose scan of an element is
the media type's parameters with the weight taken out. Its one dependency is
`ltr8.io/unicode-units`, which counts a text's code points against a limit and judges a name's
length; a text is a `string` or a `[]byte`, and the package never hands a read to the host's.
`mime.ParseMediaType` takes texts that the RFCs refuse, and refuses some that they allow
(`README.md`, What `mime` reads).

`README.md` is the account a consumer reads.

This repository is the Go port of the ltr8-http project, one library in several languages, managed
from its hub, `../ltr8-http` ([ltr8-io/ltr8-http](https://github.com/ltr8-io/ltr8-http)). The hub
holds what every port shares:

- the issues, for every port: this repository takes none and keeps no list of outstanding work;
- `conformance/` - the suite that says the ports agree;
- `docs/surface.md` - each question's name in each language;
- `docs/differences.md` - the differences that are deliberate;
- `docs/releasing.md` - the rules every release keeps.

Five rules are the project's:

- **No port is the reference.** Where two ports differ is settled by RFC 9110, RFC 6838 and
  RFC 6839, and never by what another port answers. What the hub does not answer is asked there.
- **The value's type is the host's, where it has one.** The standard library has none that holds a
  media type with nothing lost (`mime.ParseMediaType` gives a string and a map), so the package
  defines `MediaType`. It holds a slice, so that `==` does not compile and `Equal` is the
  comparison.
- **A read refuses with a typed error** that carries a stable reason and an index, or the option
  broken. They are the contract between ports; the message is this port's own.
- **A change starts from an issue at the hub**, which a commit and a pull request name as
  `Refs ltr8-io/ltr8-http#N` and never close: an issue that names ports is closed at the hub, when
  its fix is released in every port it names. No issue is opened here, and no pull request is taken
  from outside the project (`CONTRIBUTING.md`): a change is made in every port at once.
- **The `MAJOR.MINOR` is the project's**, the same in every port, and the patch is this port's own.
  No file of the build holds this module's version: a Go module's version is its tag, and the
  owner agrees one first.

## Build

**This list is the CI job, in order** (`.github/workflows/ci.yml`).

```bash
./scripts/fetch-references.sh      # the hub's suite, at its pinned commit
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
go test -race -run 'Goroutines' .  # the tests that share a format, under the race detector
GOARCH=386 go test ./...           # where an int has 32 bits; it runs on x86 alone
```

CI runs the job on Go 1.26.0, the oldest `go.mod` admits, named `Go 1.26`, and on the newest 1.27,
named `Go 1.27`. `GOTOOLCHAIN=go1.26.0 go test ./...` runs another Go than the one installed.
`go test -run '^$' -bench .` times a read of each shape at the greatest lengths that the options
admit, and a refusal at the last octet. A row of refusals checks the reason and the index of what
it times, before the clock, so that no row times another refusal. The call alone is in the clock.

The suite is pinned by its commit in `scripts/fetch-references.sh`, which writes it to the
checkout's `PIN`, and moving it is a change like any other. **A suite that is not fetched fails the
tests**, and is never skipped. The reader's plants run the hub's own tool on `python3`, or on the
interpreter that `LTR8_HUB_TOOLS_PYTHON` names, of 3.13 or later; a tool that fails fails the test.
`LTR8_HUB_HTTP` names another checkout of the hub, so that this port is tested on a change to the
suite before the pin moves. A text that the fuzzing finds at fault is written to `testdata/fuzz/`,
and is committed with the fix.

## A change

All work goes through a pull request: a branch off `main`, a pull request against `main`, and
nothing committed to `main` directly. A commit to a branch waits for nothing. A pull request of
code is assessed by an agent that did not write it. The manager merges it.

Before a pull request, run these and report the results:

1. **The CI job, every step and in its order** (Build), on both versions of Go. Count the cases the
   suite's reader ran, and those it skipped.
2. **A rule that an invariant names is broken, and its test is seen to fail.** A fix's test fails
   without the fix. A break that no test catches is looked at twice: the compiler takes out a loop
   whose result is not used. Breaks are planted in a copy, in a directory named for this port.
3. **Comments in every edited file say why, never what** (Conventions).
4. **`README.md`, `CHANGELOG.md` and the invariants below say what the library now does.** A figure
   of the README is measured again after the last change to the code.
5. **A change to the surface is a change to the hub's `docs/surface.md` too**, and a difference
   from the other ports is an entry of its `docs/differences.md`.

A commit ends with `Refs ltr8-io/ltr8-http#N`, where the hub has an issue, then the co-author line.
CI is matched to the head commit: `gh run list --commit "$(git rev-parse HEAD)"`.

## Releasing

A release waits for the owner's word. **A tag `vX.Y.Z` is the release**: there is no registry to
hold it for a review, and Go's module proxy keeps for good the first copy it is asked for. So no tag
is made here before that word. A Go port is tagged with a minor or major version only when every
port of the project is ready, and with a patch when it is ready itself.

1. A pull request, the release change, heads the changelog's `## Unreleased` section with the
   version and the day, `## <version> - <day>`, and gives the README its install line,
   `go get ltr8.io/http@v<version>`, in place of "Nothing is released yet". No file of the build
   changes, and `scripts/fetch-references.sh` already pins the hub commit tagged
   `vMAJOR.MINOR.0`. What is wrong in it cannot be mended after the tag, the day among it.
2. CI is green for the release change's merge commit on `main`, matched by its SHA, and that
   commit, and no other, is tagged `v<version>`, on the owner's word. Pushing the tag is the owner's
   own act. A workflow on the tag would come too late to refuse it, so there is none.
3. After the tag, the proxy is asked once, which lists the version and brings it to pkg.go.dev:
   `GOPROXY=proxy.golang.org go list -m ltr8.io/http@v<version>`. It is the one query of the proxy
   this module takes.
4. A tag is never moved or used again. A bad version is retracted, by a `retract` in the `go.mod`
   of a later version, and not removed.

## Conventions

- Go 1.26.0 and one dependency, `ltr8.io/unicode-units` at v1.0.1, for the tests too. It is of the
  ltr8 family, which the family's rule allows, and has none of its own. No `unsafe` but in
  `guard_test.go`, and no `reflect` outside the tests.
- **A comment says why, never what.** Present tense, current contract: no dates, no "used to", no
  "no longer". An edit deletes the comments it makes untrue. A doc comment of the public surface is
  the one place a comment says what.
- A behaviour is pinned by a test that asserts results exactly, and a message is compared whole.
- No test reads a clock: a rule that a read looks no further than a place is held by a text that
  faults where it is read. A time is measured by a benchmark, with the call alone in the clock.
- No literal control, BOM, NEL, LS or PS character in source or tests: an escape. A character
  beyond ASCII in a Go source is an escape too.
- Prose wraps at 100 columns, tables and URLs apart. `gofmt` wraps no line, so the length of a
  comment is held by `TestLinesAreWithin100Columns`.
- The least is public (`TestThePublicSurface`): a function can be added after 1.0.0 and not
  removed.
- A refusal of a read or a write is a `MediaTypeParserError`, which only the two error types
  implement, and a length refusal holds its figure as `Bound`, an `int64`, and the code points of
  the text as `Count`, placed before `Bound`, each -1 for the other options
  (`TestParserErrorAndBound`).

## Invariants

Each is easy to break silently; the test that holds it is named.

- **Every case of the hub's suite runs and passes**, but the 385 of a lone surrogate
  (`TestTheSuitePasses`). The port declares that it lacks `lone_surrogates`: its text is bytes,
  and a lone surrogate has none. It has `octets`, since a string holds any octets, and runs those
  471, and `QUOTED_CHARACTER`, since a string holds any control, and runs those 164. The suite is
  asked by the reader of case format version 3 in `hubsuite/`, of package `hubsuite_test`, of tests
  alone. Its `adapter_test.go` is the one file of it that names this library: it states the library
  as the reader asks it, and the figures of the run at the pin, each entry point's questions
  exactly. Every other file of `hubsuite/` is the same in every Go port of the family, and names no
  library (`TestTheSharedFilesNameNoLibrary`). Each case is asked of every read in each of its
  forms, a string, a range of one among octets of no UTF-8 and among characters the format reads,
  and octets whole, among others, with room past them and cut at their end; of the format of its
  options, of the standard one where it has none, and of one made with the reader's caller
  refusals; of `AppendString`; and an accepted value of every write, into a destination with room
  and into a full one. A media type, a range and a field read are asked their own text, which is
  the case's `written`, and each parameter by its name, and a media type of no option is asked of
  `UnmarshalText` too. A code point, a run's end and start and the elements of a list are asked of
  the text and of a range of a larger one. The line states every figure
  (`TestTheLineStatesEveryFigure`). The figures are those a count of the case files makes
  (`TestTheFiguresAreCountedFromTheCases`), and a run is held to them exactly
  (`TestTheFiguresOfTheAdapterAreHeld`). The suite is at its pin, and a checkout at another commit
  or of none is a fault, never a skip; a git checkout is held by its HEAD and its status
  (`TestACheckoutAtAnotherCommitOrNoneIsAFault`, `TestAGitCheckoutIsHeldByItsCommitAndItsStatus`,
  `TestTheEnvironmentNamesACheckoutHeldToThePin`, `TestTheScriptFetchesThePin`,
  `TestNoTestIsSkipped`). The shared `TestMain` refuses a `-run` or a `-skip` that leaves out
  `TestTheSuitePasses`, and `-short`, so that one test is run beside it, as
  `go test -run 'TestTheSuitePasses|TestName' ./hubsuite/`
  (`TestASelectionThatLeavesOutTheSuiteIsRefused`). An allowed difference is judged both ways
  (`TestAnAllowedDifferenceIsJudgedBothWays`). An export no case asks is set aside to a test of
  this package that fails where its answer is wrong: the equality of two values
  (`TestEqualityAndTheKeyOfAMap`, `TestEqualityOfRangesAndFields`), a range's match
  (`TestARangeMatches`) and the weight a field gives a media type (`TestTheWeightOfAMediaType`).
- **The reader fails what is wrong.** Each plant of the hub's own tool, of an answer, of a layout
  and of a write, fails it by the hold its note names (`TestEachPlantOfTheHubFailsByItsHold`), and
  so does each table of the README it reads, planted (`TestEachTableOfTheReadmeIsHeldBothWays`).
  Each entry point planted wrong, or left out, fails its case, and so does the library's refusal in
  place of the reader's caller refusal (`TestEachEntryPlantedWrongFails`,
  `TestEachEntryLeftOutFails`, `TestALibraryRefusalInPlaceOfACallersFails`). The reader's own tests
  ask a made-up library of `hubsuite/madeup_test.go` through a made-up hub, and plant a fault of
  each hold in it: an answer, a refusal held whole, nothing of the input in a refusal of a read or a
  write, a caller's refusal handed what the shape names, a spelling out of bounds and its read back,
  ranges and octets as Go has them, checks that agree, and a difference
  (`TestTheMadeUpSuitePasses`, `TestEachFaultOfTheLibraryFailsByItsHold`,
  `TestEveryPlantIsOfTheLibrary`, `TestAWritersReasonGivenAsALimitIsHeldByName`,
  `TestTheEntriesOfTheMadeUpLibraryAreHeld`, `TestTheMadeUpFiguresAreCountedFromTheCases`,
  `TestEachTableOfTheMadeUpReadmeIsHeldBothWays`, `TestTheListingIsHeldToTheReadmeBothWays`,
  `TestAMadeUpCheckoutAtAnotherCommitIsAFault`, `TestAMadeUpDifferenceIsHeldBothWays`,
  `TestEachExportIsAskedOrSetAside`, `TestWhatIsNotHeldIsListed`,
  `TestARefusalOfAnotherPackageIsAFault`, `TestTheSurroundingsOfARangeAreHeld`,
  `TestAQuestionTheShapeDoesNotAskIsAFault`, `TestEachArgumentTheShapeNamesIsHanded`,
  `TestAWriteThatIsAFunctionIsNamedForIt`, `TestARefusalThatWrapsIsHeldToWhatTheAdapterStates`,
  `TestACaseSkippedByTwoDeclarationsIsCountedOnce`,
  `TestAnAnswerPlantedOnASkippedCaseIsPlantedAgain`, `TestTheFormsOfAReadAreHeld`,
  `TestABoundHandedIsHeldThoughTheAdapterReadsItNot`, `TestTheFigureOfAnOptionIsHeld`,
  `TestContinuesAreHeldToCharactersTheFormatReads`, `TestAWriteWithNoSpellingIsListed`,
  `TestAFigureOfNoNameAskedIsAFault`, `TestOctetsAreCountedByMaximalSubparts`,
  `TestThePartsHiddenAreHeldOfAReadThatIsAFunction`, `TestAStringOfBase16IsReadAsOctets`,
  `TestAWriteThatIsAFunctionAnswersAText`, `TestTheProseOfTheLengthsIsHeldOfMaxLengthAlone`,
  `TestTheCountedFiguresHoldEachName`, `TestEachPartOfARefusalAndAValueIsHeld`,
  `TestALengthRowWithAnOptionHoldsTheCasesThatSetIt`,
  `TestALimitOfTwoEndsHoldsATextToTheEndItBreaks`, `TestTwoMapsOfJSONAreTheSameOnlyByEveryKey`,
  `TestALengthOfNeitherEndIsBrokenByAnyOtherCount`,
  `TestThePartnerOfACaseIsOfItsFormatOptionsAndBound`, `TestTheRefusalACaseAsksIsOfItsKind`,
  `TestTheSmallRulesOfAPortsRefusal`, `TestTheWordsOfARefusalAreHeldInEachForm`,
  `TestATextIsAlteredOnlyPastTheIndex`, `TestACapabilityIsKnownByEachThatNamesIt`,
  `TestTheFigureOfABoundIsOfItsOptionAndItsRow`,
  `TestARefusalInsideAnotherIsOfTheLibraryToADepth`, `TestTheToolsNoteOfNoPlantIsNoPlant`,
  `TestAWriteDeclinesOnlyForTheCauseStated`,
  `TestAWriteThatIsAFunctionTakesTheFormatOnlyWhereItsFirstParameterDoes`,
  `TestTheNotesAreOneLineOfEachKind`, `TestAConstraintInForceByARuleIsStated`,
  `TestAMemberOfATypeOfSeveralFormatsIsStatedOnce`, `TestACaseAskedInNoRangeIsListed`,
  `TestAnAnswerIsComparedByItsType`, `TestOneTypeMayBeTheRefusalOfSeveralKinds`,
  `TestAFigureOfSeveralValuesIsHeldByEach`, `TestAFigureOfTheReadmeIsReadWithItsUnit`,
  `TestTheDigitBoundOfAWriteIsHeld`, `TestARunIsJudgedByMovingItAndByTheWordsOfOtherCases`,
  `TestARunOfTheTextAWriteWouldWriteIsListed`, `TestARunOfAnOctetsCaseIsMovedInTheOctets`,
  `TestAFormatOfNoHiddenPartsIsListed`, `TestAReadWhoseReceiverTakesNoCallerIsStated`,
  `TestAFormIsNamedByItsFunction`, `TestAVariadicFunctionIsCalled`,
  `TestARefusalOfOptionsAtAStepIsStated`, `TestAWritersReasonGivenAsASyntaxRefusalIsStated`,
  `TestTheCaseOfAPlantThatNamesAFaultMayFail`, `TestACopyKeepsTheModeOfEachFile`,
  `TestEachWritePlantOfTheHubFailsTheMadeUpReaderByItsHold`, `TestARowOfNoIndexIsNoPlantOfAnIndex`,
  `TestAnEntryUnderNoOptionIsHeldToTheStandardFormat`,
  `TestAnAccessorOfFieldsIsCountedAndASetAsideNamesATest`). Each check of the suite's files and of
  its README, and each statement of the adapter, planted wrong in the made-up hub, is found
  (`TestEachFaultOfTheMadeUpSuiteIsFound`, `TestEachStatementOfTheMadeUpAdapterIsHeld`).
  `suitetexts_test.go` reads the suite's texts of a media type for `host_test.go`, and judges no
  case.
- **A text is read strictly, by this package**, by RFC 9110, RFC 6838 and the contract's order, and
  never by the host's reads. It is held to a second reading apart from the library: regular
  expressions of the ABNF, and a reader of its own that finds the first fault by the contract's
  order. Every short text over an alphabet that makes each fault, random texts, texts of many
  parameters, every byte in each place, random options and `FuzzRead` ask both
  (`TestEveryShortTextAgainstASecondReading`, `TestRandomTextsAgainstASecondReading`,
  `TestManyParametersAgainstASecondReading`, `TestEveryByteAgainstASecondReading`,
  `TestRandomOptionsAgainstASecondReading`). The table of character classes is held by an input of
  every byte in each place of a text (`TestEveryByteAgainstASecondReading`).
- **The refusal is the first fault in the contract's order**: the `/`, a media range, the type, the
  subtype, then each parameter from the left, a repeated name after its own value. An index counts
  bytes (`TestTheSuitePasses`, the families `first-fault` and `media-ranges`; the tests above).
- **`RefuseParameters` is the text's syntax**: under it a parameter is refused for `PARAMETER` at
  its first character, after a `;` and the spaces and tabs that follow it, before any fault of its
  own and after the type's, the subtype's and the length's; an empty parameter is none. False reads
  as a format of no option. A write of a media type with a parameter is refused for `PARAMETER`
  as the read of its canonical text is, at the same index, which a caller's refusal is handed with
  that text, after the length and before `Types` and `Suffixes`, and a write of a text or of parts
  as their read is (`TestAParameterUnderRefuseParameters`, `TestTheSuitePasses`, the family
  `options`; the second reading under it, `TestEveryShortTextAgainstASecondReading`,
  `TestRandomOptionsAgainstASecondReading`, `FuzzRead`).
- **The length counts code points as the text is written, and is judged first**, by
  ltr8-unicode-units, each ill-formed subpart of UTF-8 one. A text of more than four times the
  maximum in octets, or of fewer octets than the least, is judged from its length alone, before any
  byte is read. `Valid`, the quiet reads and the checks read no more than that judgement needs. The
  test maps memory that faults for every byte of the text, so a scan before the judgement or a
  count that reads the text there is a failed test and no crash
  (`TestNoQuietJudgementReadsATextThatTheOptionsRefuse`,
  `TestNoQuietJudgementOfAcceptReadsATextThatTheOptionsRefuse`,
  `TestTheGuardedTextFaultsWhereItIsRead`). A text between is counted
  (`TestATextBetweenIsCountedByCodePoints`). The file of the guard tests is built for darwin and
  linux, and holds `unsafe`, which no other file may. A text of at most 8,192 code points may be of
  32,768 octets, but a name starts only after octets that the scan has accepted, which are ASCII
  and one code point each, so no name starts past 8,192
  (`TestATextOfManyOctetsIsRefusedAtItsFirstCharacterBeyondASCII`). What a refusal for length costs
  is by the width of the characters, and the dearest refusal of a text within four times the
  maximum is one of the maximum's code points in four-octet characters, 58 us at 8,192 (README,
  Cost; `BenchmarkRefusal`). The error's count of a text its octets refuse is measured by the
  width of the characters and for octets that are no UTF-8 (`BenchmarkTheCountOfARefusedText`).
- **The library's own length refusal counts the text whole**, once it is refused: the
  `*MediaTypeConstraintError` and the `*AcceptConstraintError` of a length hold the text's code
  points as `Count` beside `Bound`, of a read the text or the range read and of a write the text it
  would have written, a text the judgement refused unread among them, so a refusal that answers one
  costs as the text grows; a constraint that is no length holds -1 for each. A caller's `Length` is
  handed the same count (`TestALengthRefusalCountsTheWholeText`, of texts that hold U+1F600,
  `TestParserErrorAndBound`, `TestTheLibrarysRefusals`).
- **An Accept field is its elements**: a field reads as each element that the list rule splits
  reads alone, with the same reason and an index moved by the element's start, and the text it
  writes reads back the same, for random fields (`TestAFieldIsItsElements`,
  `TestAFieldsIndexCountsFromItsStart`). A star is the whole type of `*/*` or the whole subtype, or
  a character refused (`TestWhereAStarStands`). The weight is read from `q` in either case and is no
  parameter, is judged after every parameter, and every weight is written in the fewest digits and
  reads back (`TestTheWeightOfARange`, `TestEveryWeightIsWrittenAndReadBack`). A media type's
  weight is the most specific range's that matches it, the first of two alike, and 0 where none
  matches (`TestTheWeightOfAMediaType`, `TestARangeMatches`).
- **A field's length is judged first, and a write by its canonical text's**, which may be longer
  than the text read (`TestTheLengthOfAField`). The zero `MediaRange` is written as no range
  (`TestTheZeroMediaRangeIsNotWritten`). A caller's refusal of Accept is handed the very text and an
  index into it, a quiet read calls none, and a nil answer and the zero format panic
  (`TestACallersAcceptRefusal`). A read of octets holds none of them
  (`TestAReadOfOctetsHoldsNoneOfThem`), an `AcceptFormat` is shared by goroutines
  (`TestAnAcceptFormatIsSharedByGoroutines`), and the errors quote nothing
  (`TestTheAcceptErrorsQuoteNothing`).
- **The field grammar's reads answer an index into the text given**, and its runs stay in their
  range (`TestAQuotedStringsIndex`, `TestTheRunsStayInTheirRange`, `TestAListSplits`,
  `TestAFieldValueIsTheText`). A value written as a token or a quoted string reads back as itself,
  and one that no quoted string holds is refused at its first such byte
  (`TestATokenOrQuotedStringReadsBack`).
- **The default is 1,024 code points and the upper bound 8,192**, and one more is refused
  (`TestTheDefaultAndTheUpperBound`). A `MinLength` alone raises no maximum, and a 0 is a number
  that a caller sets (`TestAZeroIsSet`). A length is of code points at the limit and one either
  side, for characters of one to four octets and each kind of ill-formed subpart, counted by a
  second reading written from Table 3-7 (`TestALengthIsOfCodePointsAtTheLimitAndOneEitherSide`).
- **Options that admit nothing make no format**, each message compared whole and each rule broken
  alone. The `*MediaTypeFormat` beside the error is nil, whatever options came before the refused
  one (`TestOptions`, `TestTheFormatBesideARefusalIsNil`). The format of no option reads as
  `StandardMediaType` does, and the zero `MediaTypeFormat` panics in every method, with a message
  that is compared (`TestZeroValues`). A format keeps none of the caller's pointers or lists, nor
  the octets of a name (`TestNothingOfTheCallerIsKept`,
  `TestAChangeUnderANameOfTheCallerChangesNothing`), and one made again from its accessors reads
  and writes as it does (`TestTheAccessorsAnswerWhatHolds`). What the options admit is in
  `TestWhatTheOptionsAdmit`.
- **A caller's refusal is handed what the README says, and its error is returned unwrapped**: a
  read's the very string it was given, the same memory, and the range, an index and the parts from
  the text's start, and a length's count and bound; a write's the text it would write, no text for
  a length (`TestACallersRefusalIsHandedWhatItSays`, `TestARefusalIsHandedTheVeryText`). The
  library's own errors hold the same (`TestTheLibrarysRefusals`). No quiet read, check or
  successful call calls one (`TestTheQuietReadsCallNoRefusal`), and one that answers nil panics
  (`TestARefusalThatAnswersNilPanics`). Each refusal has the three methods
  (`TestTheRefusalsMethods`).
- **The write rule**: what a format writes its read reads back as an equal media type, and what its
  read would refuse of the text the write would make the write refuses alike, by random options
  and texts; a length bound is the one exception (`TestTheWriteRule`). A refused write leaves the
  destination as it was to its capacity (`TestARefusedWriteWritesNothing`). The parts a value
  function is handed are those `AppendParts` writes, and parts that no read hands panic
  (`TestTheWriteByParts`). A write by parts of a range refuses as the read of the range does: the
  library's own error counts its index from the text's start, and a caller's refusal is handed the
  range's text and an index from its start (`TestAWriteByPartsRefusesAsTheReadOfItsRange`); a
  value function is called once and never for a refusal
  (`TestTheValueFunction`). A format is shared by goroutines (`TestAFormatIsSharedByGoroutines`).
  A text read in a spelling that breaks a length of the format's own is refused by the write, for
  that length, with the code points written as its count: the suite's thirteen spellings out of
  bounds (`TestASpellingOutOfBoundsIsRefusedByTheWrite`). A value refused for a constraint on it
  is refused alike by the write again, with no count, and a length refusal of a read or a write
  holds the text's code points, as does the write of an `Accept` whose canonical text is one past
  the upper bound, though its text was read within it (`TestAWriteUnderOptions`).
- **One read and one write of each shape for each type**, found by signature (`tie/tie_test.go`,
  `TestNoTwoReadsShareAShape`).
- **A name that repeats is found in one step a name**, by a table on the stack that is sized for the
  text, and not by comparing each name with every other. Its hash is `hash/maphash` with a seed made
  when the program starts, over the name folded to lower case in a buffer on the stack, so that
  nothing is allocated. maphash promises a uniform hash of a seed the process chooses, and no more.
  No text of colliding names is built: the cost where every name falls in one slot is measured by
  fixing the slot in a copy (README, Cost). The table of each size is filled as far as a text can
  fill it (`TestEveryTierOfTheTable`, `TestALongNameThatRepeatsInCapitals`; `BenchmarkParse`, the
  rows of names of one and two characters, by their rate; no test reads a clock).
- **`judge128`, `judge1024` and `judge8192` are `//go:noinline`**, and so are the three
  `judgeRange` of Accept, since inlined they give every read a frame of 18,744 octets
  (`TestTheTablesAreNotInlined`).
- **The canonical text is the library's own spelling**, and a text written reads again as an equal
  media type (`TestTheSuitePasses`, the family `choice-canonical-text`;
  `TestTheTextWrittenReadsAgain`, `TestTheOrderOfTheParameters`). Two media types are equal where
  their texts are, and the text is the key of a map (`TestEqualityAndTheKeyOfAMap`). `==` does not
  compile (`TestEqualsDoesNotCompile`).
- **`MarshalText` and `UnmarshalText` are the JSON of a `MediaType`**, as at 1.0.0: `MarshalText`
  the value's own text, the canonical text held to no length, and the zero value refused with
  1.0.0's error; `UnmarshalText` `StandardMediaType`'s read, to the default length, 1,024, judged
  before the octets are copied, so that a media type of a raised limit is written and refused when
  read, and its field is a string; the
  receiver left as it was by a refusal; nothing kept of the octets; and U+FFFD, which
  `encoding/json` makes of a lone surrogate or an octet that is no UTF-8, refused
  (`TestJSONOfAField`, `TestJSONOfAMapValue`, `TestJSONOfTheZeroValue`, `TestJSONNull`,
  `TestUnmarshalTextRefusalsLeaveTheReceiver`, `TestUnmarshalTextReadsToTheDefault`,
  `TestUnmarshalTextJudgesTheLengthBeforeItCopies`,
  `TestUnmarshalTextKeepsNothing`, `TestJSONOfWhatIsNoUnicode`, `TestUnmarshalTextOfANonString`).
  `encoding/json/v2`, from Go 1.27, answers otherwise in three places (`TestJSONV2`).
- **A value is immutable and holds none of the text it was read from**
  (`TestAMediaTypeNeverChanges`, `TestAMediaTypeHoldsNoPartOfTheText`). The zero value is no media
  type and answers each question with nothing (`TestZeroValues`).
- **A read allocates only what it answers.** `Valid` allocates nothing, and nothing for a text
  refused for any reason, any option or any length (`TestNoReadAllocatesWhereItNeedNot`,
  `TestValidOfARefusalAllocatesNothing`); a read makes the canonical text once, the parameters once
  and a string for each value that holds a quote or a backslash, and a refusal its error alone
  (`TestNoReadAllocatesWhereItNeedNot`, `TestTheBytesThatAReadMakes`). A read of octets with
  parameters copies them once more, and a value function of octets is handed one copy. A write
  into a buffer that holds it, a quiet read and a check allocate nothing, and a refusal through a
  caller's refusal that answers a held error allocates nothing
  (`TestNoReadAllocatesWhereItNeedNot`). A check of Accept and of the field grammar, and a quiet
  read of a refused field, allocate nothing; a field is judged whole before any range is made
  (`TestNoAcceptReadAllocatesWhereItNeedNot`). The length that the scan
  finds for the canonical text is the length that `build` writes, for random texts and for each
  quoted value that adds or drops a quote or a backslash
  (`TestTheScanFindsTheLengthOfTheCanonicalText`, `TestTheScanFindsTheLengthOfAQuotedValue`).
- **A message is compared whole**, and quotes none of the text (`TestMessages`,
  `TestConstraintMessages`, and of a reason and a constraint that are not known,
  `TestMessagesOfWhatIsNotKnown`). A length refusal's message states the limit, from
  the exported `Bound` (`TestALengthRefusalStatesTheLimit`). **No error holds the
  text or a media type** (`TestErrorsHoldNoText`, and down every path
  `TestNoPathOfARefusalShowsTheText`: no character of the text, no code point's name, no octet). A
  refusal is the `*MediaTypeSyntaxError` or the `*MediaTypeConstraintError` itself, never wrapped
  (`TestErrorsAreFoundByType`).
- **The reasons and the constraints are named as the suite names them**
  (`TestTheNamesAreTheSuites`).
- **A name is judged by characters as the contract counts them**: 126 letters and an `é` is refused
  for the `é`, in text and in octets, and each ill-formed subpart, an octet 80 to BF among them,
  counts one (`TestANameOf126LettersAndACharacterBeyondASCII`).
- **`Parameter` finds a name without ASCII case and by no other folding**, of a media type and of
  a media range, whose weight is none of its parameters (the Kelvin sign is no `k`), and
  **`Suffix` is the text after the last `+`**, empty where the subtype ends in one
  (`TestParameterByName`, `TestSuffix`).
- **A read of part of a larger text** answers as the part alone does, with its length; a read of a
  slice counts an index from the slice's start, and a read of a range from the text's
  (`TestARangeOfALargerText`, `TestTheSuitePasses`). An index is exact in bytes after a character
  beyond U+FFFF and after octets that are no UTF-8, of a media type, of Accept and of the field
  grammar, and a count of code points with them (`TestAnIndexIsExactAfterACharacterBeyondTheBMP`).
- **What a caller hands is not trusted, and nothing of the caller's is kept or changed**: the zero
  `MediaType`, `MediaRange` and `Accept`, texts and values that are no UTF-8 and a typed nil as a
  refusal are refused or written as the README says, and none panics but in a method of the typed
  nil, which is the caller's and is called as Go calls one (`TestWhatACallerHandsIsNotTrusted`); a
  read of octets keeps no reference into them, a write changes nothing of `dst` below its length,
  and a refused write answers `dst` itself (`TestNothingOfTheCallersIsKeptOrChanged`).
- **A range is checked against the text's length, in one place, `ranged`**, before any octet is
  read: a `[]byte` slice expression checks its end against the capacity, so a range past
  `len(text)` and within `cap(text)` would read octets the caller never passed. Every read of a
  range, of a `string` and of a `[]byte`, panics there with the library's message, and so does a
  range out of order or below 0 (`TestARangePastTheLengthPanics`, of a text whose spare capacity
  holds a media type).
- **What the README says of `mime.ParseMediaType` is run**, each claim by a test, and the counts
  over the suite are asserted (`TestWhatMimeTakesThatWeRefuse`, `TestWhatMimeRefusesThatWeTake`,
  `TestWhatMimeReadsOtherwise`, `TestHowMimeAnswersTheSuite`).
- **The public surface is what `docs/surface.md` lists, and each name is documented**
  (`TestThePublicSurface`), by kind as well (`TestTheKindOfEachName`). **There is one dependency,
  and it is of the family** (`TestNoDependency`).
- **The README's examples are the example tests** (`TestReadmeExamplesAreRun`).
- **No literal control character, and no prose line past 100 columns**
  (`TestNoLiteralControlCharacters`, `TestLinesAreWithin100Columns`).
- **No port is the reference**: the README's Origin names the hub's documents, its suite and the
  RFCs, and no document or code of the port names another port (`TestTheDocumentsNameNoOtherPort`).
