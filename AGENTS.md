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
  joins canonical identity only when not exactly `{0}`, so five-field
  and second-zero `wc1` strings are unchanged; the second star bit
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
  default `wc1` strings are unchanged) and serialization (JSON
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
  instants. Canonical normalization changes ship as `wc2`, never as a
  silent `wc1` change, subject only to the bug-fix exception in
  Releases below.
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
  preserved and aliases canonicalize. The serialized form has no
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
  adds names and aliases, in a minor release: if an IANA release removes
  a name or would change a canonical resolution, preserve the existing
  resolution through a recorded override in the generator, never a
  hand-edit, or hold the change for a major version; when a later
  catalog update is taken for additions, from that or a subsequent
  release, record the deviation in the changelog and
  `TimezoneCatalogVersion` and the manifest `version` field name the
  source release plus a deviation suffix, opaque and not a parseable
  IANA release name, while `profile.source` keeps naming the source
  release. A release whose net effect after overrides adds no names or
  aliases needs no catalog update and no release, and the version
  changes only when catalog content changes. Exact count pins in tests
  change deliberately.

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
exported API removal, rename or signature change, no documented
semantics change (including concurrency, immutability, snapshot and
copy semantics, `String` round-tripping and `Timezones` order), no
rejecting input the contract accepts and no removing a deliberate
rejection, no serialized field removal or reinterpretation, no
change to what `Canonical` returns, no `DefaultTimezone` or `Max*`
value change, no timezone name removal or canonical-resolution
change (catalog updates only add names and aliases, in minor
releases, through a recorded generator override when IANA would
remove or re-canonicalize), no sentinel identity change, no module
dependency of any kind or `toolchain` directive above the floor, no
removing, moving or reinterpreting existing `data/timezones.json`
fields or moving the file, and no raising the Go 1.23 floor.
Anything on that list is a `/v2` module, never a v1 release. Minor
releases may add API other than methods that would change interface
satisfaction in encoding or formatting paths, opt-in `Options`
fields with behaviour-preserving zero values (`Options` stays
comparable), new `Fields` snapshot fields, no unexported fields in
either, appended policy constants that only take effect when
explicitly selected, keeping existing values and serialized names,
sentinel errors for new failure modes, grammar extensions where
rejection is not promised and that do not change canonical forms or
sentinel classification of input that stays rejected, opt-in
behaviour with new optional serialized fields whose absence means
current behaviour, and new `data/timezones.json` fields. Error and panic
message text is not API; sentinel identity is. The only exceptions are
bug fixes restoring documented behaviour and security fixes narrowing
accepted input, both patch releases on the latest minor line with a
changelog entry; fixes are not backported to older minor lines.

Before tagging: move the changelog `Unreleased` entries under the
version and date being tagged, rehearse the Chronoverse consumer
migration with a local `replace` (acceptance boundary via
`ValidateAt`, replay via plain `Parse`, dashboard catalog parity),
run the standalone timezone smoke test in CI, and verify module
archive contents with `scripts/verify-module-archive.sh <version>`
(manifest, fixtures and corpus included). After tagging, verify
pkg.go.dev and the proxy archive. Do not claim gocron
compatibility without a verified adapter against a pinned version;
the robfig/cron `Next` shape is the only compatibility claim,
pinned by a compile assertion.
