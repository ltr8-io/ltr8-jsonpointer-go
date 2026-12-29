# ltr8-jsonpointer-go - RFC 6901 JSON Pointer

A Go package, `jsonpointer`, that reads and writes a JSON Pointer as RFC 6901 defines it, in its
text and in its URI fragment identifier, strictly, and holds a read to a length. It evaluates a
pointer against no document.

`scan.go` judges a text by the layers of the contract, over a `string` or a `[]byte` alike, and
`format.go` holds the options, the `Format`, its reads and writes, and the two refusal interfaces.
`write.go` makes a pointer of tokens and writes a fragment, `token.go` answers the questions of a
token, and `errors.go` holds the library's errors. It has one dependency,
ltr8-unicode-units, for the length in code points and the index of a fault of a pointer's UTF-8: the
value is the standard library's `jsontext.Pointer`, and a text is a `string`. The package never
hands a read to the host's: `jsontext.Pointer.IsValid` takes a text of any length, `AppendToken`
writes U+FFFD for a byte that is no UTF-8, and `net/url` takes what RFC 3986 refuses.

`README.md` is the account a consumer reads.

This repository is the Go port of the ltr8-jsonpointer project, one library in several languages,
managed from its hub, `../ltr8-jsonpointer`
([ltr8-io/ltr8-jsonpointer](https://github.com/ltr8-io/ltr8-jsonpointer)). The hub holds what
every port shares:

- the issues, for every port: this repository takes none and keeps no list of outstanding work;
- `conformance/` - the suite that says the ports agree;
- `docs/surface.md` - each question's name in each language;
- `docs/differences.md` - the differences that are deliberate;
- `docs/releasing.md` - the rules every release keeps.

Five rules are the project's:

- **No port is the reference.** Where two ports differ is settled by RFC 6901 and RFC 3986, and
  never by what another port answers. What the hub does not answer is asked there.
- **The value's type is the language's, where it has one**: `jsontext.Pointer` for the pointer,
  and `string` for a text and a token. The package defines no type for either. It reads the text
  itself and adds what the type lacks as functions over it.
- **A read refuses with a typed error** that carries a stable reason and an index, or the option
  broken. They are the contract between ports; the message is this port's own.
- **A change starts from an issue at the hub**, which a commit and a pull request name as
  `Refs ltr8-io/ltr8-jsonpointer#N` and never close: an issue that names ports is closed at the
  hub, when its fix is released in every port it names. No issue is opened here, and no pull
  request is taken from outside the project (`CONTRIBUTING.md`): a change is made in every port at
  once.
- **The `MAJOR.MINOR` is the project's**, the same in every port, and the patch is this port's own.
  No file of the build holds this module's version: a Go module's version is its tag, and the owner
  agrees one first.

## Build

**This list is the CI job, in order** (`.github/workflows/ci.yml`).

```bash
./scripts/fetch-references.sh      # the hub's suite and its tools, at the pinned commit
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
go test -race -run 'TestOneFormatInManyGoroutines' .  # one format shared by goroutines
GOARCH=386 go test ./...           # where an int has 32 bits; it runs on x86 alone
```

CI runs the job on Go 1.27.0, the oldest `go.mod` admits, named `Go 1.27.0`, and on the newest
1.27, named `Go 1.27`. `GOTOOLCHAIN=go1.27.0 go test ./...` runs another Go than the one
installed. `go test -run '^$' -bench .` times a read of each kind at the greatest lengths that the
options admit, and a refusal of each kind at the last character of such a text. A row of refusals
checks the reason and the index of what it times, before the clock, so that no row times another
refusal. The call alone is in the clock.

The suite is pinned by its commit in `scripts/fetch-references.sh`, which writes it to the
checkout's `PIN`, and moving it is a change like any other. **A suite that is not fetched fails the
tests**, and is never skipped. The reader's plants run the hub's own tool on `python3`, or on the
Python that `LTR8_HUB_TOOLS_PYTHON` names, of 3.13 or later; a tool that fails fails the test.
`LTR8_HUB_JSONPOINTER` names another checkout of the hub, so that this port is tested on a change
to the suite before the pin moves. A text that the fuzzing finds at fault is written to
`testdata/fuzz/`, and is committed with the fix.

## A change

All work goes through a pull request: a branch off `main`, a pull request against `main`, and
nothing committed to `main` directly. A commit to a branch waits for nothing. A pull request of
code is assessed by an agent that did not write it. The manager merges it.

Before a pull request, run these and report the results:

1. **The CI job, every step and in its order** (Build), on both versions of Go. Count the cases the
   suite's reader ran, and those it skipped.
2. **A rule that an invariant names is broken, and its test is seen to fail.** A fix's test fails
   without the fix. A break that no test catches is looked at twice: the compiler takes out a
   loop whose result is not used.
3. **Comments in every edited file say why, never what** (Conventions).
4. **`README.md`, `CHANGELOG.md` and the invariants below say what the library now does.** A
   figure of the README is measured again.
5. **A change to the surface is a change to the hub's `docs/surface.md` too**, and a difference
   from the other ports is an entry of its `docs/differences.md`.

A commit ends with `Refs ltr8-io/ltr8-jsonpointer#N`, where the hub has an issue, then the
co-author line. CI is matched to the head commit: `gh run list --commit "$(git rev-parse HEAD)"`.

## Releasing

A release waits for the owner's word. **A tag `vX.Y.Z` is the release**: there is no registry to
hold it for a review, and Go's module proxy keeps for good the first copy it is asked for. So no tag
is made here before that word. A Go port is tagged with a minor or major version only when every
port of the project is ready, and with a patch when it is ready itself.

1. On the owner's word for the version, a pull request gives the changelog's `## Unreleased` its
   version and day, and takes from the README that nothing is released. No file of the build holds
   the version: the tag is it.
2. It is merged, and CI is green for its merge commit on `main`, matched by SHA.
3. The tag `v<version>` goes on that commit, on the owner's word, and pushing it is the owner's own
   act. A tag is never moved or used again.
4. After it, the proxy is asked once, `GOPROXY=proxy.golang.org go list -m
   ltr8.io/jsonpointer@v<version>`.

The standards' `docs/port-setup.md`, Go, Release, lists the rest.

## Conventions

- Go 1.27.0 and one dependency, `ltr8.io/unicode-units` v1.0.1, for the tests too.
  No `unsafe` but in `guard_test.go` and the shared reader of `hubsuite/`, which knows a string by
  its memory, and no `reflect` outside the tests.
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
- A refusal of a read is a `ParserError`, which only the two error types implement, and a
  `*ConstraintError` holds its bound (`TestParserError`, `TestAConstraintErrorStatesItsLimit`).
- The least is public (`TestThePublicSurface`): a function can be added after 1.0.0 and not
  removed.

## Invariants

Each is easy to break silently; the test that holds it is named.

- **Every case of the hub's suite runs and passes**, but the 136 of a lone surrogate
  (`TestTheSuitePasses`). The port declares that it lacks `lone_surrogates`: its text and its
  token are bytes, and a lone surrogate has none. It declares `LONE_SURROGATE` too, as the hub's
  `docs/differences.md` has it of Go: the 30 cases of that writer's reason hold one, so they are
  among the 136, and the port has no such token to refuse: a token that is no UTF-8 is its own
  refusal, for `TokenReasonEncoding`
  (`TestTokensThatAreNoUTF8`). It has `octets`, since a string holds any octets, and runs those, and
  the 4 that state an option below 0. The suite is asked by the reader of case format version 3 in
  `hubsuite/`, of package `hubsuite_test`, of tests alone. Its `adapter_test.go` is the one file of
  it that names this library: it states the library as the reader asks it, and the figures of the
  run at the pin, each entry point's questions exactly. Every other file of `hubsuite/` is the same
  in every Go port of the family, and names no library (`TestTheSharedFilesNameNoLibrary`). Each
  case is asked of every read in each of its forms, a string, a range of one among octets of no
  UTF-8 and among characters the format reads, and octets whole, among others, with room past them
  and cut at their end, by each read, its quiet form, the fold and the check; of the format of its
  options, of `Standard` or `StandardFragment` where it has none, and of one made with the reader's
  caller refusals; of `AppendString`; and an accepted value of `Append` and `AppendTokens`, into a
  destination with room and into a full one. `IsArrayIndex`, `IsAfterLast` and `ArrayIndex` are
  asked of each token of `array-index`, and `Child` of each pointer accepted. `FromTokens` makes
  each value, and is asked through the Asker of each pointer accepted; `Fragment` is the
  value's own text, held to no length, and is set aside for `TestTheFragmentWritten`. The figures
  are those a count of the case files makes (`TestTheFiguresAreCountedFromTheCases`), and a run is
  held to them exactly (`TestTheFiguresOfTheAdapterAreHeld`). The suite is at its pin, and a
  checkout at another commit or of none is a fault, never a skip
  (`TestACheckoutAtAnotherCommitOrNoneIsAFault`, `TestAGitCheckoutIsHeldByItsCommitAndItsStatus`,
  `TestTheEnvironmentNamesACheckoutHeldToThePin`, `TestTheScriptFetchesThePin`,
  `TestNoTestIsSkipped`). The shared `TestMain` refuses a `-run` or a `-skip` that leaves out
  `TestTheSuitePasses`, and `-short`, so that one test is run beside it, as
  `go test -run 'TestTheSuitePasses|TestName' ./hubsuite/`
  (`TestASelectionThatLeavesOutTheSuiteIsRefused`).
- **The reader fails what is wrong.** Each plant of the hub's own tool, of an answer, of a layout
  and of a write, fails it by the hold its note names (`TestEachPlantOfTheHubFailsByItsHold`), and
  so does each table of the README it reads, planted (`TestEachTableOfTheReadmeIsHeldBothWays`).
  Each entry point planted wrong, or left out, fails its case, and so does the library's refusal in
  place of the reader's caller refusal (`TestEachEntryPlantedWrongFails`,
  `TestEachEntryLeftOutFails`, `TestALibraryRefusalInPlaceOfACallersFails`). The reader's own tests
  ask a made-up library of `hubsuite/madeup_test.go` through a made-up hub, and plant a fault of
  each hold in it (`TestTheMadeUpSuitePasses`, `TestEachFaultOfTheLibraryFailsByItsHold`,
  `TestEachFaultOfTheMadeUpSuiteIsFound`, `TestEachStatementOfTheMadeUpAdapterIsHeld`, and the
  rest of `hubsuite/own_test.go`).
- **A text is read strictly, by this package**, by RFC 6901 section 3 and RFC 3986 section 3.5,
  and never by the host's reads. It is held to a second reading apart from the library: its own
  decoder of UTF-8 from Table 3-7, regular expressions of the grammars, its own percent-decoding
  and its own tokens. Every pair of bytes, every leading octet with the octets at the ends of the
  ranges of those that may follow, every short text over alphabets that make each fault, random
  texts and options, the text that the library writes read back, and `FuzzRead` ask both
  (`TestEveryPairOfOctetsAgainstASecondReading`, `TestUTF8SequencesAgainstASecondReading`,
  `TestEveryShortTextAgainstASecondReading`, `TestRandomTextsAgainstASecondReading`,
  `TestRandomOptionsAgainstASecondReading`, `TestRandomTokensWrittenAndReadBack`). The second
  reading's decoder is the host's over every sequence of the table's kinds
  (`TestTheSecondReadingsDecoderIsTheHosts`).
- **The refusal is the first fault of the lowest layer**: a fragment's characters, then the
  encoding, then `START` and then `ESCAPE`. An index counts bytes, and in a fragment a fault of an
  octet is at the byte that writes it (`TestTheSuitePasses`, the families `first-fault` and
  `percent-utf8`; `TestEveryShortTextAgainstASecondReading`).
- **The length counts code points as the text is written, and is judged first**, by
  ltr8-unicode-units, which reads nothing of a text that its size settles: more than four times the
  maximum in bytes, or fewer than a minimum. The test maps memory that faults for every byte of
  such a text, so a scan by `Valid`, `TryParse` or a check of a write is a failed test and no crash,
  but the check of a fragment's write below a minimum, which reads the text since its encodings
  lengthen it (`TestNoTextThatTheOptionsRefuseIsRead`, `TestTheGuardedTextFaultsWhereItIsRead`,
  `TestTheLengthIsOfCodePointsAsWritten`). It is built for darwin and linux, and holds `unsafe`,
  which no other file may.
- **The defaults are 1,024 code points for a pointer and 8,192 for a fragment, and the upper
  bounds 8,192 and 65,536**, and one more is refused (`TestTheDefaultAndTheUpperBound`). A
  `MinLength` alone raises no maximum, and a 0 is a number that a caller sets (`TestAZeroIsSet`).
- **Options that admit nothing make no format**, each message compared whole, each rule broken
  alone, for a pointer and for a fragment (`TestOptions`). The `*Format` beside the error is nil,
  and the zero `Format` panics in every method, with a message that is compared, and a nil
  `*Format` with Go's runtime error (`TestOptions`, `TestZeroValues`,
  `TestEveryMethodOfTheZeroFormatPanics`). A format keeps none of the caller's pointers
  (`TestNothingOfTheCallerIsKept`), and one made again from its accessors reads and writes as it
  does (`TestTheAccessorsMakeTheFormatAgain`). A format is immutable: goroutines that share one get
  the answers it gives alone, under `go test -race` (`TestOneFormatInManyGoroutines`), and two of
  the same options are two formats (`TestTwoFormatsOfTheSameOptions`).
- **What a caller hands a write is not trusted**: a `jsontext.Pointer` of any octets, the zero one
  and each kind of ill-formed UTF-8 among them, a token or a text that is no UTF-8, and no tokens,
  are written by the write rule or refused as the read of their text refuses, and nothing is
  written in a token's place (`TestWhatACallerHandsAWriteIsNotTrusted`). A typed nil refusal is the
  caller's (`TestATypedNilRefusalIsTheCallers`). A read of octets keeps nothing of the array, and a
  write changes nothing of `dst` below its length or of the tokens
  (`TestNothingOfTheCallersIsKeptOrChanged`).
- **A check does no refusal's work**: `Valid` and the `Writable` checks answer exactly where the
  read or the write succeeds, over generated texts, values and tokens, and allocate nothing
  (`TestAChecksAnswerIsTheReadsAndTheWrites`). An index and a count are exact past a character
  beyond U+FFFF and an ill-formed part (`TestAnIndexAndACountAreExact`).
- **A caller's refusal is handed what the README says, and its error is returned unwrapped**: a
  read's the very string it was given, the same memory, and the range, an index from the text's
  start, and a length's count and bound; a write's the text it would write, no text for a length,
  and nothing of a token but its position (`TestACallersRefusalIsHandedWhatItSays`,
  `TestARefusalIsHandedTheVeryText`). No quiet read, check or successful call calls one
  (`TestTheQuietReadsCallNoRefusal`), and one that answers nil panics
  (`TestARefusalThatAnswersNilPanics`).
- **The write rule**: what a format writes its read reads back as the same pointer, what its read
  would refuse of the text the write would make the write refuses alike, and a refused write
  leaves the destination as it was to its capacity (`TestTheWriteRule`). A length bound is the one
  exception (`TestTheLengthIsTheWriteRulesOneException`).
- **One read and one write of each shape for each type**, found by signature
  (`tie/tie_test.go`).
- **A token that is no UTF-8 is refused where a pointer is made**, for `ENCODING` with the place
  of the first such token and no index of a text, and nothing is written in its place
  (`TestTokensThatAreNoUTF8`, `TestEveryTokenOfTwoOctets`).
- **`Child` and `Fragment` judge their pointer by its form before the token**, with the refusal
  that `Parse` gives its text, and hold no length (`TestAValueThatIsNoPointer`, `TestChild`). What
  the host answers of a value that is no pointer is as the README says
  (`TestAValueThatIsNoPointer`).
- **The pointer of no token is the empty string**, and its parent, its last token and its
  fragment are empty (`TestThePointerOfNoToken`). Two pointers that are equal are one map key, and
  a change to the tokens given or taken changes no pointer (`TestEqualityAndWhatIsKept`).
- **The fragment written is the spelling of fewest encodings**, upper-case digits, and each byte
  of ASCII is a row (`TestTheFragmentWritten`).
- **An array index is `0` or digits not led by `0`, of any length**, and has a value to 2^53 - 1
  (`TestTokens`, against `math/big`).
- **A read allocates only what it answers.** `Valid`, the reads of a pointer, and the read of a
  fragment with no `%` allocate nothing; a fragment with one makes its pointer once; a refusal
  allocates its error alone, over a text of any length and a fault at its last character
  (`TestNoReadAllocatesWhereItNeedNot`, `TestARefusalOverALongTextAllocatesItsErrorAlone`). `Valid`
  allocates nothing for a text refused for any reason (`TestValidOfARefusalAllocatesNothing`), and
  the bytes a read makes are held, as well as the calls (`TestTheBytesThatAReadMakes`). A write
  into a buffer that holds it, a quiet read and a check allocate nothing, and a refusal through a
  caller's refusal that answers a held error allocates nothing
  (`TestNoReadAllocatesWhereItNeedNot`).
  `judge` answers a constraint, a reason and an index, and only a refusal makes the error. A
  refusal of a length counts the text whole, since the error and a caller's refusal hold the count
  (`TestALengthRefusalHoldsTheCount`), and only a caller's refusal spells a text.
- **`FromTokens`, `Child` and `Fragment` have no limit, and a format's write has the format's**
  (`TestTheValueFunctionsHaveNoLimitAndTheWritesHaveTheFormats`).
- **A message is compared whole**, and quotes none of the text, not a run of three of the `~`,
  `/` and `%` that its own words hold (`TestMessages`, `TestErrorsHoldNoText`,
  `TestNoErrorHoldsARunOfThePunctuation`). **No error holds the text**
  (`TestNoErrorHoldsTheText`). A refusal is the `*SyntaxError`, the `*ConstraintError` or the
  `*TokenError` itself, never wrapped (`TestErrorsAreFoundByType`).
- **The reasons and the constraints are named as the suite names them**
  (`TestTheNamesAreTheSuites`).
- **The public surface is what `docs/surface.md` lists, and each name is documented**
  (`TestThePublicSurface`), by kind as well: the types are their own, an error is a pointer's, the
  fields are exact, none embedded, and the pointer is the standard library's
  (`TestTheKindOfEachName`). **There is one dependency, ltr8-unicode-units** (`TestOneDependency`).
- **The README's examples are the example tests** (`TestReadmeExamplesAreRun`).
- **No literal control character, and no prose line past 100 columns**
  (`TestNoLiteralControlCharacters`, `TestLinesAreWithin100Columns`).
