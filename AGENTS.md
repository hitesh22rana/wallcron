# wallcron

A five-field cron parser and occurrence engine for Go, with an opt-in
leading seconds field: deterministic
`Parse`, anchored occurrence validation, a versioned canonical identity
(`wc1:`), field introspection (`Fields`), and a catalog-authoritative
timezone namespace. Parser and
occurrence engine only: no runner, no storage engine, no job execution.
Module `github.com/hitesh22rana/wallcron`, Go 1.23 floor, standard
library only in the core package.

## Semantics are the product

The README semantics contract is the specification. Before changing
behaviour, check the affected contract clauses and update them together
with code, fixtures and corpus:

- Star bit is first-character of the field. `*/5,0` and `0,*/5` differ.
  List reordering is not semantics-preserving in general. Descriptors
  are lowercase only (`@DAILY` is rejected); month and weekday names
  are three-letter abbreviations in any case.
- Day rule: either day field starred means AND (stepped sets still
  restrict); both restricted means OR.
- Default gap/fold policy: gap wall times do not occur; star second,
  minute or hour means both fold instants, all fixed means first only
  (a five-field second is fixed at zero).
- Seconds field is opt-in only: `Options.Seconds` through
  `ParseWithOptions` accepts six fields (second first) or a descriptor
  at second zero; `Parse` and `ParseWithOptions` without `Seconds`
  reject six fields, and `Seconds` rejects five. The seconds set
  joins canonical identity only when not exactly `{0}`, so a schedule
  without a non-zero seconds set carries no seconds token in `wc1`;
  the second star bit
  acts through the effective fold token. Seconds round-trips through
  serialization (`"seconds":true` / ` seconds=true`, explicit false
  loads as five-field); an unmarked six-field expression is rejected
  on load. Dense every-second search starts near the anchor per
  source interval, including across folds and gaps: a source whose
  interval holds no combination (a gap-shift source over an hour
  the schedule never fires in) is dead and must not pull the scan
  bound back. Do not regress it to a whole-date or gap-window scan.
- `Fields()` is a snapshot: sorted canonical value sets (day-of-week
  7 as 0, descriptors expanded), `Seconds` nil without the opt-in,
  semantic star bits only (second/minute/hour/day fields; no month
  star), fresh copies per call.
  `ParseWithOptions` overrides per schedule: `FoldFirst`, `FoldSecond`
  or `FoldBoth`, and `GapShiftForward`/`GapShiftBackward` move a gap
  wall time by the length of the gap. Policies join canonical identity
  outside UTC (effective fold behavior, gap token only for shift, so
  a default schedule carries no policy token in `wc1`) and
  serialization (JSON
  fold/gap fields, text suffixes, only when non-default). UTC is the
  one policy equality exception (`0 * * * *` equals `0 0-23 * * *` in
  UTC, distinct in Asia/Kolkata and America/New_York; every policy
  normalizes away in UTC).
- Calendar-impossible predicates collapse to one empty form per
  canonical timezone regardless of second, minute, hour, fold and gap
  policy.
  All-gap satisfiable predicates are retained and stay distinct.
- Horizon is 146097 days (400 Gregorian years) of wall dates.
  `ErrNoOccurrence` means none found within the horizon under runtime
  rules, not permanent impossibility.
- Equivalence is normalized scheduling-rule equality, not same
  instants. Renormalizing a schedule an earlier v1 release accepted
  ships as `wc2`, never as a silent `wc1` change, subject only to
  the bug-fix and security exceptions in Releases below. A minor
  release may add `wc1` parts or tokens only for schedules using new
  opt-in behaviour, a new policy value or an extended grammar;
  every previously accepted schedule keeps its exact string.
  Canonical strings are opaque: never parse or shape-validate them.
- The timezone catalog bounds identifiers, not runtime transition
  rules. Unknown names are `ErrInvalidTimezone` even if loadable;
  known but unloadable is `ErrTimezoneUnavailable`. `Parse` is
  clock-independent but runtime timezone availability dependent.
  `CanonicalTimezone` and package-level `Canonical` consult the
  catalog only; identity never loads runtime rules.
- `Timezones()` lists canonical catalog names only, sorted
  lexicographically, as a fresh copy per call. Aliases are accepted
  inputs but never listed; listing never loads runtime rules, so a
  listed name can still be `ErrTimezoneUnavailable` in `Parse`.
- `Prev` mirrors `Next` strictly before its anchor, examining one
  later wall date first (fixed schedules too: first-fold occurrences
  can belong to it).
- `Matches` aligns by local wall time, not UTC: local second must be
  in the seconds field (zero five-field) and nanosecond zero
  (gap-shifted occurrences are the exception),
  repeated wall times match the instants the fold policy selects, a
  gap-shifted occurrence matches at its shifted instant (candidate
  wall times derived from the instant and the neighboring segment
  offsets, in a UTC container so the caller's location never leaks in;
  its local second need not be zero when the gap length is not a whole
  number of minutes), and the zero instant never matches. Only the
  instant matters, never the location attached to it.
- `NextN` and `Between` are repeated `Next`: the horizon applies per
  step, not to the whole result. `Between` is a lazy `iter.Seq` over
  `(start, end]`, empty when `end <= start`, re-rangeable, and
  breaking stops the search. `NextN` returns fewer than `n` at the
  horizon, an empty non-nil slice for `n <= 0`, and never allocates
  in proportion to `n` up front. Both panic on a nil or zero
  receiver at call time, even for arguments that would be empty.
- `Parse` never reads the clock and never checks occurrence.
  Validation is explicit and anchored (`ValidateAt`, `NextAfter`).
- A nil or zero `Schedule` is invalid and `IsZero` reports it.
  `ValidateAt` returns `ErrInvalidSchedule` for a nil or zero
  receiver and the marshal methods for a zero `Schedule` (direct
  marshal calls on a nil `*Schedule` panic on the value-receiver
  dereference; through `encoding/json` a nil pointer is `null`),
  instead of panicking, and `String` (`wallcron: invalid schedule`,
  not parseable) and `Equal` (invalid equals invalid, never valid)
  are total. The remaining methods panic on it: they have no error
  channel and a lying zero return would silently disable a job. Do
  not soften those to zero returns, and do not add panics to the
  error-returning or total methods. `UnmarshalJSON` and
  `UnmarshalText` populate a zero receiver (a nil receiver is
  `ErrInvalidSchedule`). Storage is expression plus
  timezone plus non-default policies: JSON
  `{"expression":...,"timezone":...}` with optional fold/gap fields, or
  text `<expression> @ <timezone>` with optional policy suffixes,
  strict structure, loading through `ParseWithOptions` so spelling is
  preserved and aliases canonicalize. The stored
  `Expression`/`Timezone`/`Options` triple means Go values reparsed
  with `ParseWithOptions`, not a JSON or other direct encoding of
  `Options` or `Fields`, which is not a storage format. The serialized form has no
  version marker by decision: a policy field is rejected by older
  readers, which reject unknown fields rather than loading a policy
  schedule as a default one. Canonical strings are identity
  keys, not a storage format, and are not parseable.

## Fixtures and generated data

- `testdata/semantics.json` is hand-authored and never regenerated.
  It includes the `Prev` midnight-fold fixture
  (America/Goose_Bay 1988-10-30): reverse search must account for
  later local dates whose first-fold instants precede the anchor.
- `testdata/corpus.json` is generated by `internal/corpusgen` with
  metadata. Regenerate deliberately and review the diff; a tzdata or
  catalog update changing results must be visible. Generated values
  never overwrite hand-authored ones.
- `data/timezones.json` and `timezone_tables.go` are generated by
  `internal/tzgen` from an IANA release directory (fixed profile,
  `backzone` excluded). Never generate from a host `tzdata.zi`, and
  never hand-edit generated outputs. Within v1 a catalog update only
  adds names and aliases, in a minor release, and that only-add rule
  takes precedence over correcting catalog data: an add-only
  correction is minor, not patch, and a correction that would remove
  a name or change a resolution is held for a major version. If an
  IANA release removes a name or would change a canonical
  resolution, preserve the existing resolution through a recorded
  override in the generator, never a hand-edit, or hold the change
  for a major version; no override mechanism exists yet, so
  implement it in the first release that needs one and never imply
  it already exists. A new IANA name that cannot be added without
  breaking v1 is either omitted, with the omission recorded in the
  deviation suffix and the changelog, or held for a major version.
  When a later catalog update is taken for additions, from that or a
  subsequent release, record the deviation, omissions included, in
  the changelog and `TimezoneCatalogVersion` and the manifest
  `version` field name the source release plus a deviation suffix,
  opaque and not a parseable IANA release name, while
  `profile.source` keeps naming the source release. Stored schedules
  keep identifier and identity across an update only while the
  runtime can load the zone. Consumer manifest decoders must ignore
  unknown fields, including inside `profile`; array order and the
  `profile` format are not promised beyond field meaning. An IANA
  release that adds no names or aliases, including a removal-only
  or re-canonicalization-only release, is skipped entirely: no
  catalog update, no release solely for it, and no override or
  deviation recorded yet, so the version does not change. When a
  later catalog update is taken for additions, the generator then
  records whatever overrides or omissions preserving existing
  names and resolutions against that source requires, and that
  minor release changes the version. The version changes whenever
  the name or alias content or the recorded deviations change, and
  only then, with the deviation suffix distinguishing
  a correction against the same IANA release, so different content
  or deviations never share a version string. Exact count pins in
  tests change deliberately.

## Quality gates

- Core package: 100% statement coverage, measured, not assumed.
- `go vet ./...`, `gofmt`, race tests, fuzz target, benchmarks for
  worst cases (all-gap, impossible, leap-across-century, folds,
  historical offsets) with allocations reported.
- CI: Go floor (1.23) and latest stable, Linux/Windows, race,
  vet, golangci-lint, govulncheck, coverage gate, module archive
  verification. Security tooling runs on a supported compiler.
- Lint and security tools are managed by the Makefile: `make lint`
  installs the pinned golangci-lint v2 release into `.bin/` and runs
  it with `.golangci.yaml`; `make govulncheck` installs the pinned
  govulncheck release. Keep both pins on their latest releases.
- No em dashes anywhere: code, comments, docs, commit messages.
- Avoid Go features above the 1.23 floor in the core package (no
  `b.Loop`). `iter.Seq` is the deliberate 1.23 feature in use, for
  `Between`.

## Releases

v1 is a stability commitment under semantic versioning; the README
"Versioning and stability" section is the contract and CONTRIBUTING
classifies patch, minor and major changes. Within the v1 line: no
exported API removal or rename, no removing, renaming or retyping an
exported struct field, no exported field added to `Schedule`, no
signature, underlying-type (other than appending a field to
`Options` or `Fields` as permitted below, or changing the
unexported representation of the opaque `Schedule` while preserving
documented semantics), constant-typedness or method-receiver
(value versus pointer) change, no new mutable exported variable
other than a sentinel error, no method added to an existing type,
where not already present, in the encoding, formatting or logging
families (`String`, `Format`, `GoString`, `Error`, any `Marshal*`
or `Unmarshal*`, `GobEncode`, `GobDecode`, `AppendText`,
`AppendBinary`, `LogValue` for `log/slog.LogValuer`, `Value` or
`Scan` for `database/sql/driver.Valuer` and `sql.Scanner`, `IsZero`
for `omitzero`), no documented semantics change (including
concurrency, immutability, snapshot and copy semantics, `String`
round-tripping and its exact invalid-schedule diagnostic, and
`Timezones` order), no accepting a documented
rejection by default or in a context that promises to reject it, no
loosening serialized-form strictness, no rejecting input the
contract accepts, no serialized field removal or reinterpretation,
no change to what `Canonical` returns for a schedule that uses no
new behaviour, no `DefaultTimezone` or `Max*` value change, no
timezone name removal or canonical-resolution change (catalog
updates only add names and aliases, in minor releases, through a
recorded generator override when IANA would remove or
re-canonicalize, and the only-add rule takes precedence over
catalog-data corrections), no reclassification of an existing
failure mode to a different sentinel (a newly recognized timezone
name, policy value or serialized policy name stops failing as
unrecognized and is accepted or fails for its own underlying
reason, such as `ErrTimezoneUnavailable` for a newly added zone the
runtime cannot load; that recognition change is minor), no
`require` or `tool` directive in `go.mod`, no removing, moving or
reinterpreting existing `data/timezones.json` fields or moving the
file, and no raising the Go 1.23 floor in any form, including a
patch-level `go` directive such as `go 1.23.1` or a `toolchain`
directive above 1.23.0. Anything on that list is a `/v2` module,
never a v1 release. Minor releases may add API other than the
exclusions above, appended opt-in `Options` fields with
behaviour-preserving zero values (`Options` stays comparable),
appended `Fields` snapshot fields that may be non-zero for existing
schedules, existing struct fields keeping order, type and tags, no
unexported fields in either, appended policy constants that only
take effect when explicitly selected, keeping existing values and
serialized names, sentinel errors for new failure modes, a grammar
extension (expression grammar only, never serialized-strictness
loosening) accepting a documented rejection only behind a new
opt-in while every context that rejects it today still rejects it,
the serialized form distinguishes it with both a new field and the
matching text suffix, each omitted at the default, so older
readers reject it, canonical identity distinguishes schedules
using it apart from the documented equivalence collapses, and it
round-trips through both serialized forms and `String`, new `wc1`
parts or tokens only for schedules using new behaviour, opt-in
behaviour with a new optional serialized field and matching text
suffix omitted at the default, distinguished in canonical identity
and round-tripping through both serialized forms and `String`,
catalog additions including add-only corrections and recorded
omissions of un-addable new IANA names (a new alias for an existing
canonical name needs the upgraded catalog only to parse the alias
spelling; marshaling emits the existing canonical name, so older
readers load the marshaled form, while a schedule whose canonical
name is new to an older reader is rejected by it), and new
`data/timezones.json` fields that consumer decoders must ignore
when unknown. Struct evolution is source-compatible only, for keyed
literals: appending a field necessarily changes that struct's
underlying type and is exempt from the underlying-type rule above;
`reflect.DeepEqual`, reflection, `fmt` output, direct encoding of
`Options` or `Fields`, and reliance on their exact structural
identity, including assignment or conversion to or from an
independently declared matching struct type, are not promised, and
neither is relying on a type not satisfying some other optional
interface outside the families above. The dependency promise covers
`go.mod` only; Makefile-pinned tools and the archive script's
`golang.org/x/mod` use are outside it and may change in any release.
Darwin and wasm are best-effort only as to CI coverage and runtime
timezone loading, neither of which is guaranteed there. Error and
panic message text is not API; sentinel identity is, and the exact
invalid-schedule `String` diagnostic (`wallcron: invalid schedule`)
is promised within v1, not as an error message. The only
exceptions are bug fixes restoring documented behaviour and security
fixes narrowing accepted input, with the same scope across accepted
input, stored forms, identity and sentinel classification, both
patch releases on the latest minor line with a changelog entry;
fixes are not backported to older minor lines, and neither
exception overrides the catalog only-add rule for a data correction.

Before tagging: move the changelog `Unreleased` entries under the
version being tagged and verify the changelog date is the actual
tag date, updating it if tagging slips; do not separate merging the
release change from tagging it, since the README advertises
`go get github.com/hitesh22rana/wallcron@v1`, which only resolves
once the tag exists. Rehearse the Chronoverse consumer
migration with a local `replace` (acceptance boundary via
`ValidateAt`, replay via plain `Parse`, dashboard catalog parity),
run the standalone timezone smoke test in CI, and verify module
archive contents with `scripts/verify-module-archive.sh <version>`
(manifest, fixtures and corpus included). After tagging, verify
pkg.go.dev, the proxy archive and that
`go get github.com/hitesh22rana/wallcron@v1` resolves. Do not claim gocron
compatibility without a verified adapter against a pinned version;
the robfig/cron `Next` shape is the only compatibility claim,
pinned by a compile assertion.
