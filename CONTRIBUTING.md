# Contributing

## Development

Go 1.23 is the floor; CI tests the floor and the latest stable Go on
Linux, macOS and Windows.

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
they ship as a new canonical version (`wc2`), not a changed `wc1`.

## Timezone catalog updates

Download the IANA release, extract it, and run:

```sh
go run ./internal/tzgen <extracted-iana-release-dir>
```

Do not generate from a host `tzdata.zi`; its build profile is
distributor-chosen and would split merged names into separate zones.
Review the `data/timezones.json` diff, classify the update by impact
(added name, removed name, changed canonical identity), keep previously
canonical names as aliases where feasible, update the exact count pins
in the tests deliberately, and record canonicalization changes in the
changelog.

## Before tagging a release

Run `scripts/verify-module-archive.sh` to verify the module archive
contents (manifest, fixtures and corpus included) before tagging, then
verify pkg.go.dev and the proxy archive after tagging.
