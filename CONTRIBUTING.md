# Contributing

## Development

Go 1.23 is the floor; CI tests the floor and the latest stable Go on
Linux and Windows.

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
they ship as a new canonical version (`wc2`) in a major module
version, not a changed `wc1`. The one exception is a bug fix
correcting an identity that contradicted the documented
normalization, which may ship in a patch release with a changelog
entry and does not mint `wc2`.

## Versioning

wallcron follows semantic versioning, and v1 is a stability
commitment (see "Versioning and stability" in the README). Classify
every change before implementing it:

- Patch: bug fixes that bring behaviour back in line with the
  documented contract (including rejecting input the grammar never
  accepted, correcting an occurrence or `wc1` identity, and
  reclassifying a failure to its documented sentinel), security
  fixes that must narrow accepted input, documentation, and internal
  changes with no observable effect on documented behaviour. Fixes
  land on the latest v1 minor line only; there are no backports to
  older minor lines.
- Minor: new exported API other than methods that would change
  interface satisfaction in encoding or formatting paths; new
  `Options` fields that are opt-in with a behaviour-preserving zero
  value and keep `Options` comparable, and new `Fields` snapshot
  fields, with no unexported fields added to either; appended policy
  constants that only take effect when explicitly selected, with
  existing constants keeping their values and serialized names; new
  sentinel errors for new failure modes only; grammar extensions
  that accept previously rejected input only where the contract
  does not promise rejection, without changing accepted input,
  canonical forms or sentinel classification of input that stays
  rejected; opt-in behaviour with new optional serialized fields whose
  absence means current behaviour; timezone catalog updates that only
  add names and aliases; and new fields in `data/timezones.json`.
- Major (a `/v2` module, never a v1 release): removing or renaming
  exported API, changing a signature, changing documented semantics
  (including concurrency, immutability, snapshot and copy semantics,
  `String` round-tripping and `Timezones` order), rejecting input
  the contract accepts outside the bug-fix and security exceptions
  above, removing a deliberate rejection, removing or reinterpreting
  a serialized field, changing what `Canonical` returns outside the
  bug-fix exception, changing `DefaultTimezone` or a `Max*` limit
  value, removing a timezone name or changing which canonical name
  it resolves to, changing which sentinel an existing failure wraps
  outside the bug-fix exception, adding a method that would change
  interface satisfaction in encoding or formatting paths, adding any
  module dependency (runtime, test or tool) or a `toolchain`
  directive above the floor, removing, moving or changing the
  meaning of existing fields in `data/timezones.json` or moving the
  file, or raising the Go 1.23 floor.

Error and panic message text is not API; sentinel identity is.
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
aliases: if the new IANA release removes a name or would change which
canonical name an existing accepted name resolves to, preserve the
existing resolution through a recorded override in `internal/tzgen` (for
example keeping the previous canonical name and treating the new
spelling as its alias), never by hand-editing generated outputs, or hold
the change for a major version. When a catalog update is taken for
additions, from that or a subsequent release, record the deviation in
the changelog and `TimezoneCatalogVersion` names the source IANA release
plus a deviation suffix for those recorded overrides; it is opaque, not
a parseable IANA release name, and it changes only when catalog content
changes. An IANA release that adds no names or aliases, or whose net
effect after overrides adds none (a removal-only release preserved by
override), needs no catalog update and no release. The manifest
`version` field is that same opaque catalog version, deviation suffix
included; `profile.source` names the source IANA release. A catalog
update that adds names or aliases ships in a minor release, never a
patch, because it changes which inputs are accepted. Preserving a name
does not preserve loadability: if runtime tzdata drops it, `Parse` fails
with `ErrTimezoneUnavailable`, which is a runtime-rules consequence, not
a catalog change.

## Before tagging a release

Move the changelog `Unreleased` entries under the version being
tagged, with the release date, and classify the release by the
versioning rules above. Run `scripts/verify-module-archive.sh
<version>` to verify the module archive contents (manifest,
fixtures and corpus included) before tagging, then verify
pkg.go.dev and the proxy archive after tagging.
