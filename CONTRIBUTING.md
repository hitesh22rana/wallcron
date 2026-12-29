# Contributing

## Development

Go 1.23 is the floor; CI tests the floor and the latest stable Go on
Linux and Windows. Other platforms, including darwin and wasm, are
best-effort only as to CI coverage and runtime timezone loading,
neither of which is guaranteed there.

```sh
make lint
go test ./...
go test -race .
go vet ./...
```

`make lint` installs the pinned golangci-lint v2 release into `.bin/`
and runs it with `.golangci.yaml`; the Makefile manages the tool
version. Lint runs on a supported (current) Go compiler, not the
1.23 floor, and needs a POSIX shell.

The core package holds 100% statement coverage. New behaviour needs a
test; semantics changes need a hand-authored fixture in
`testdata/semantics.json` (never regenerated) and a reviewed corpus
regeneration (`go run ./internal/corpusgen`) when generated values
change.

## Semantics changes

The README semantics contract is the specification: star bit, day rule,
gap and fold behaviour, horizon, equivalence, and timezone identity
versus rules. A change to any of these is a design change first and a
code change second. Canonical normalization changes are never silent:
renormalizing a schedule an earlier v1 release accepted ships as a
new canonical version (`wc2`) in a major module version, not a
changed `wc1`. A minor release may add `wc1` parts or tokens only
for schedules using new opt-in behaviour, a new policy value or an
extended grammar; every previously accepted schedule keeps its exact
string, and canonical strings stay opaque, never parsed or
shape-validated. The one exception is a bug fix (or a security fix
with the same scope) correcting an identity that contradicted the
documented normalization, which may ship in a patch release with a
changelog entry and does not mint `wc2`.

## Versioning

wallcron follows semantic versioning, and v1 is a stability
commitment (see "Versioning and stability" in the README). Classify
every change before implementing it:

- Patch: bug fixes that bring behaviour back in line with the
  documented contract (including rejecting input the grammar never
  accepted, correcting an occurrence or `wc1` identity,
  reclassifying a failure to its documented sentinel, and refusing
  a stored form the documented format never accepted), security
  fixes that must narrow accepted input with that same scope across
  accepted input, stored forms, identity and sentinel
  classification, documentation, and internal changes with no
  observable effect on documented behaviour. Every bug-fix or
  security change is called out in the changelog. A catalog-data
  correction is not a patch when it widens accepted input (minor,
  below) and never a patch when it would remove a name or change a
  resolution: the catalog only-add rule takes precedence, the
  existing resolution is preserved as a recorded deviation within
  v1, and the correction is held for a major version. Fixes land on
  the latest v1 minor line only; there are no backports to older
  minor lines. Makefile-pinned tool versions and the
  module-archive script's `golang.org/x/mod` use live outside
  `go.mod` and may change in any release.
- Minor: new exported API other than the exclusions below; appended
  `Options` fields that are opt-in with a behaviour-preserving zero
  value and keep `Options` comparable, and appended `Fields`
  snapshot fields, which may be non-zero for existing schedules,
  with existing fields keeping order, type and tags and no
  unexported fields added to either (struct evolution is
  source-compatible only, for keyed literals; appending a field
  necessarily changes that struct's underlying type and is the
  permitted minor evolution, exempt from the major underlying-type
  rule below; `reflect.DeepEqual`, reflection, `fmt` output, direct
  encoding of `Options` or `Fields`, and reliance on their exact
  structural identity, including assignment or conversion to or
  from an independently declared matching struct type, are not
  promised, and the stored
  `Expression`/`Timezone`/`Options` triple means Go values reparsed
  with `ParseWithOptions`, not a JSON encoding of `Options`);
  appended policy constants that only take effect when explicitly
  selected, with existing constants keeping their values and
  serialized names; new sentinel errors for new failure modes only;
  a grammar extension, meaning the expression grammar only and not
  a loosening of serialized-form strictness, that accepts a
  documented rejection, deliberate or otherwise, only behind a new
  opt-in while every context that rejects it today still rejects
  it, the serialized form distinguishes it with both a new field
  and the matching text suffix, each omitted at the default, so
  older readers reject it, the canonical identity distinguishes
  schedules using it apart from the documented equivalence
  collapses, and it round-trips through both serialized forms and
  `String` (the seconds field is the precedent); new `wc1` parts
  or tokens only for schedules using new opt-in behaviour, a new
  policy value or an extended grammar, with every previously
  accepted schedule keeping its exact string; opt-in behaviour
  with a new optional serialized
  field and matching text suffix, omitted at the default, whose
  absence means current behaviour, distinguished in canonical
  identity as above, and round-tripping through both serialization
  forms and `String`; timezone catalog updates that only add names
  and aliases, including a correction that only adds a missing name
  or alias and an omission of an un-addable new IANA name recorded
  in the deviation suffix and the changelog (a new alias for an
  existing canonical name needs the upgraded catalog only to parse
  the alias spelling; marshaling emits the existing canonical name,
  so older readers load the marshaled form, while a schedule whose
  canonical name is new to an older reader is rejected by it); and
  new fields in `data/timezones.json`, which consumer decoders must
  ignore when unknown. A minor release may add a method that makes an
  existing type satisfy some other optional interface, outside the
  encoding, formatting and logging families in the major list; relying
  on not satisfying such an interface is not promised.
- Major (a `/v2` module, never a v1 release): removing or renaming
  exported API; removing, renaming or retyping an exported struct
  field, or adding an exported field to `Schedule`; changing a
  signature, a type's underlying type other than by appending a
  field to `Options` or `Fields` as permitted above or by changing
  the unexported representation of the opaque `Schedule` while
  preserving documented semantics, a constant between typed and
  untyped, or a method receiver between value and pointer; adding
  a new mutable exported variable other than a sentinel error; adding a
  method to an existing type, where not already present, in the
  encoding, formatting or logging families (`String`, `Format`,
  `GoString`, `Error`, any `Marshal*` or `Unmarshal*`, `GobEncode`,
  `GobDecode`, `AppendText`, `AppendBinary`, `LogValue` for
  `log/slog.LogValuer`, `Value` or `Scan` for
  `database/sql/driver.Valuer` and `sql.Scanner`, or `IsZero` for
  `omitzero`); changing documented semantics (including concurrency,
  immutability, snapshot and copy semantics, `String`
  round-tripping and its exact invalid-schedule diagnostic, and
  `Timezones` order); accepting a documented
  rejection by default or in a context that promises to reject it;
  loosening serialized-form strictness (unknown or duplicate fields,
  trailing data, malformed suffixes); rejecting input the contract
  accepts outside the bug-fix and security exceptions above;
  removing or reinterpreting a serialized field; changing what
  `Canonical` returns for a schedule that uses no new behaviour
  outside those exceptions; changing `DefaultTimezone` or a `Max*`
  limit value; removing a timezone name or changing which canonical
  name it resolves to, including as a catalog-data correction;
  reclassifying an existing failure mode to a different sentinel
  outside those exceptions (a newly recognized timezone name,
  policy value or serialized policy name stops failing as
  unrecognized and is accepted or fails for its own underlying
  reason, for example `ErrTimezoneUnavailable` where the runtime
  cannot load a newly added zone; that recognition change is minor,
  not a reclassification); adding any `require` or `tool` directive to
  `go.mod` (runtime, test or tool dependency for consumers); raising the
  Go floor in any form, including a patch-level `go` directive such as
  `go 1.23.1` or a `toolchain` directive above 1.23.0; or removing,
  moving or changing the meaning of existing fields in
  `data/timezones.json` or moving the file. Manifest array order and the
  `profile` format are not promised beyond field meaning, so changing
  only those is not major.

Error and panic message text is not API; sentinel identity is.
The exact invalid-schedule `String` diagnostic
(`wallcron: invalid schedule`) is promised within v1 and is not an
error message, even though the two currently read the same.
Runtime timezone rules are not pinned, so a host tzdata change
moving occurrences or changing timezone availability is not a
library change. When in doubt, treat the change as breaking and
raise it in the pull request description rather than shipping it
in a minor release.

## Timezone catalog updates

Download the IANA release, extract it, and run:

```sh
go run ./internal/tzgen <extracted-iana-release-dir>
```

Do not generate from a host `tzdata.zi`; its build profile is
distributor-chosen and would split merged names into separate zones.
Review the `data/timezones.json` diff and update the exact count pins in
the tests deliberately. Within v1 the update may only add names and
aliases, and that only-add rule takes precedence over correcting
catalog data: a correction that only adds a missing name or alias is
a minor catalog update, not a patch, and a correction that would
remove a name or change a resolution is held for a major version. If
the new IANA release removes a name or would change which canonical
name an existing accepted name resolves to, preserve the existing
resolution through a recorded override in `internal/tzgen` (for
example keeping the previous canonical name and treating the new
spelling as its alias), never by hand-editing generated outputs, or
hold the change for a major version. No override mechanism exists
yet: implement it in the generator in the first release that needs
one, and do not write docs or release notes that imply it already
exists. If a new IANA name cannot be added without breaking v1,
either omit it and record the omission in the deviation suffix and
the changelog, or hold it for a major version. When a catalog update
is taken for additions, from that or a subsequent release, record
the deviation, including any such omission, in the changelog and
`TimezoneCatalogVersion` names the source IANA release plus a
deviation suffix for those recorded overrides and omissions; it is
opaque, not a parseable IANA release name, and it changes whenever
the name or alias content or the recorded deviations change, and
only then, with the deviation suffix distinguishing a correction
against the same IANA release, so different content or deviations
never share a version string. Stored schedules keep their
identifier and identity across an update only for as long as the
runtime can load the zone. Consumer decoders for a copied manifest must ignore
unknown fields, including inside `profile`; array order and the
`profile` format are not promised beyond the meaning of the
existing fields. An IANA release that adds no names or aliases,
including a removal-only or re-canonicalization-only release, is
skipped entirely: no catalog update, no release solely for it, and
no override or deviation recorded yet, so the catalog version does
not change. When a later catalog update is taken for additions,
from that or a subsequent IANA release, the generator then records
whatever overrides or omissions preserving existing names and
resolutions against that source requires, and that minor release
changes the catalog version because its content or recorded
deviations changed. The manifest
`version` field is that same opaque catalog version, deviation suffix
included; `profile.source` names the source IANA release. A catalog
update that adds names or aliases ships in a minor release, never a
patch, because it changes which inputs are accepted. Preserving a name
does not preserve loadability: if runtime tzdata drops it, `Parse` fails
with `ErrTimezoneUnavailable`, which is a runtime-rules consequence, not
a catalog change.

## Before tagging a release

Move the changelog `Unreleased` entries under the version being
tagged and classify the release by the versioning rules above.
Verify the changelog date at tagging time: it must be the actual
tag date, so update it if tagging slips past the date written in
the release pull request. Do not separate merging the release
change from tagging it: the README install line advertises
`go get github.com/hitesh22rana/wallcron@v1`, which only resolves
once the v1 tag exists, so merge and tag as one release step and
never leave main advertising an untagged version. Run
`scripts/verify-module-archive.sh <version>` to verify the module
archive contents (manifest, fixtures and corpus included) before
tagging, then verify pkg.go.dev, the proxy archive and that
`go get github.com/hitesh22rana/wallcron@v1` resolves after
tagging.
