![wallcron: five-field cron for Go](.github/assets/wallcron-banner.webp)

# wallcron

A five-field cron parser and occurrence engine for Go, with an opt-in
leading seconds field, evaluated against
wall-clock time in an explicit IANA timezone. Parser and occurrence
engine only: no runner, no job execution, no storage engine.

```go
schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
if err != nil {
    // errors.Is(err, wallcron.ErrInvalidExpression) or ErrInvalidTimezone
}
next := schedule.Next(time.Now()) // first occurrence strictly after, in UTC
```

Module: `github.com/hitesh22rana/wallcron`. Go 1.23 or later. Standard
library only.

```sh
go get github.com/hitesh22rana/wallcron@v1
```

Version 1 is the stable API: see [Versioning and
stability](#versioning-and-stability) for what is guaranteed within
the v1 line and what requires a new major version.

## Why

Most cron libraries answer "when does this fire" for a daemon. wallcron
answers it for a stored schedule: parsing is deterministic and
clock-independent, identity is a versioned canonical form you can hash
for idempotency and change detection, timezone identifiers come from a
fixed catalog instead of whatever the host happens to ship, and the
daylight-saving semantics are a written contract with fixtures, not an
accident of the implementation.

## API

```go
const DefaultTimezone = "UTC"
const MaxExpressionLength = 256
const MaxTimezoneLength = 64
const MaxStep = 10000

var ErrInvalidExpression   // grammar, values, steps, length limit
var ErrInvalidTimezone     // name outside the catalog, host names
var ErrTimezoneUnavailable // catalog name, runtime data cannot load it
var ErrNoOccurrence        // none within the search horizon
var ErrInvalidSchedule     // malformed serialized structure, nil/zero Schedule
var ErrInvalidOptions      // out-of-range fold/gap policy value

type FoldPolicy int // FoldDefault, FoldFirst, FoldSecond, FoldBoth
type GapPolicy int  // GapSkip, GapShiftForward, GapShiftBackward
type Options struct { Fold FoldPolicy; Gap GapPolicy; Seconds bool }
type Fields struct {
    Seconds, Minutes, Hours, DaysOfMonth, Months, DaysOfWeek []int
    SecondStar, MinuteStar, HourStar, DayOfMonthStar, DayOfWeekStar bool
}

func Parse(expression, timezone string) (*Schedule, error)
func ParseWithOptions(expression, timezone string, options Options) (*Schedule, error)
func (s *Schedule) IsZero() bool
func (s *Schedule) ValidateAt(after time.Time) error
func (s *Schedule) Next(after time.Time) time.Time
func (s *Schedule) Prev(before time.Time) time.Time
func (s *Schedule) NextN(after time.Time, n int) []time.Time
func (s *Schedule) Between(start, end time.Time) iter.Seq[time.Time]
func (s *Schedule) Matches(instant time.Time) bool
func NextAfter(expression, timezone string, after time.Time) (time.Time, error)
func PrevBefore(expression, timezone string, before time.Time) (time.Time, error)
func NextAfterWithOptions(expression, timezone string, options Options, after time.Time) (time.Time, error)
func PrevBeforeWithOptions(expression, timezone string, options Options, before time.Time) (time.Time, error)
func (s *Schedule) Options() Options
func (s *Schedule) Fields() Fields
func (s *Schedule) Expression() string
func (s *Schedule) Timezone() string
func (s *Schedule) Location() *time.Location
func (s *Schedule) String() string
func (s *Schedule) Canonical() string
func Canonical(expression, timezone string) (string, error)
func CanonicalWithOptions(expression, timezone string, options Options) (string, error)
func (s *Schedule) Equal(other *Schedule) bool
func CanonicalTimezone(timezone string) (string, error)
func Timezones() []string
func TimezoneCatalogVersion() string
func (s Schedule) MarshalJSON() ([]byte, error)
func (s *Schedule) UnmarshalJSON(data []byte) error
func (s Schedule) MarshalText() ([]byte, error)
func (s *Schedule) UnmarshalText(text []byte) error
```

Every error returned by this package wraps exactly one sentinel,
with a specific message.
`Schedule` is opaque, immutable after construction and safe for
concurrent use (do not unmarshal into one concurrently with using
it); the zero value and a nil `*Schedule` are invalid, and `IsZero`
reports them, so an optional or possibly-missing schedule (a missing
JSON field, a failed pointer load, a pointer map lookup that found
nothing) can be checked at the boundary. `ValidateAt` reports a nil or zero
receiver as `ErrInvalidSchedule` instead of panicking, and
`MarshalJSON` and `MarshalText` report a zero `Schedule` the same
way (a nil `*Schedule` marshals as JSON `null` through
`encoding/json`; calling the marshal methods directly on a nil
`*Schedule` panics on the value-receiver dereference). `String`
and `Equal` are total: `String` renders an invalid schedule as
`wallcron: invalid schedule`, which does not parse back, and two
invalid schedules are `Equal` while an invalid and a valid one are
not. The remaining methods (`Next`, `Prev`, `NextN`, `Between`,
`Matches`, `Expression`, `Timezone`, `Location`, `Canonical`,
`Options`, `Fields`) panic on a nil or zero receiver, because they
have no error channel and a lying zero return would silently disable
a job; `UnmarshalJSON` and `UnmarshalText` populate a zero receiver.
`Next` has the same shape as robfig/cron's `Schedule` interface
(`Next(time.Time) time.Time`). No gocron compatibility is claimed.

`Parse` never reads the clock and never checks that an occurrence
exists, so stored, historical and impossible schedules all parse.
Occurrence validation is explicit and anchored: `ValidateAt(after)` at
your input-validation boundary, or `NextAfter` when you want the
instant and the error together. `Next` returns the zero time when
there is no occurrence within the horizon. `Prev` mirrors `Next` in
reverse: the last occurrence strictly before its anchor, with
`PrevBefore` as the parse-and-error form. `Matches` reports whether
an instant is an occurrence, aligned by local wall time: its local
second must be in the seconds field (zero for a five-field schedule)
and its nanosecond must be zero (gap-shifted occurrences below are
the exception), so historical offsets with seconds still match, and
the reserved zero instant never matches. Only the instant matters,
never the location attached to it. The fold rule
is the same as `Next`: by default both instants of a repeated wall time
for star second, minute or hour fields, only the first when all three
are fixed, or
whatever fold policy the schedule was parsed with. A gap-shifted
occurrence matches at its shifted instant, whose local wall time need
not itself satisfy the fields and whose local second need not be zero
when the gap length is not a whole number of minutes (historical
transitions); the scheduled wall time is what must align.

`Fields()` returns a snapshot of the parsed field value sets (sorted,
canonical: day-of-week 7 is Sunday 0, names and steps expanded,
descriptors expanded) and the star bits that carry semantics:
`SecondStar`, `MinuteStar` and `HourStar` for the fold rule,
`DayOfMonthStar` and `DayOfWeekStar` for the day rule. `Seconds` is
nil for a five-field schedule and the expanded set for a seconds
schedule. The month star bit carries no semantics beyond its value
set and is not exposed. Returned slices are copies. `Fields` is for
editors, validators and migration tooling, not a storage form.

`NextN(after, n)` returns the first `n` occurrences strictly after
`after`, ascending in UTC, and `Between(start, end)` returns a lazy
`iter.Seq[time.Time]` over the occurrences in `(start, end]`: strictly
after `start`, at or before `end`, empty when `end` is not after
`start`. Both are repeated `Next`, so the gap, fold, horizon and
reserved zero instant rules are exactly `Next`'s, and the horizon
applies per step rather than to the whole result: 401 yearly
occurrences span more than one horizon, while a step that finds no
occurrence within the horizon ends the result there, even if `end`
lies further out. `NextN` with `n <= 0` returns an empty slice, fewer
than `n` when the occurrences run out, and never allocates in
proportion to `n` up front; the result does eventually allocate in
proportion to the occurrences returned, so bound `n` yourself on a
schedule that keeps occurring. Each step of either method costs a
`Next` search, so dense iteration costs that per occurrence.
`Between` searches nothing until it is ranged over, computes each
occurrence on demand, and stops searching when the range breaks, so
a wide window costs only what is consumed plus at most one lookahead
search past the end (none when the exact end is yielded). It can be
ranged over again, each range starting fresh. A nil or zero
receiver panics at call time for both.

A `Schedule` marshals as its expression, timezone, any non-default
fold or gap policies and the seconds opt-in, never as the canonical
form: JSON
`{"expression":"30 9 * * MON-FRI","timezone":"Asia/Kolkata"}` or text
`30 9 * * MON-FRI @ Asia/Kolkata` (the `String` form) for a default
schedule, plus `"fold"`/`"gap"`/`"seconds"` JSON fields or
` fold=...`/` gap=...`/` seconds=true`
text suffixes when they are not the defaults, for example
`30 2 * * * @ America/New_York fold=second gap=shift-forward` or
`15 30 9 * * * @ UTC seconds=true`. Policy
names are `default`, `first`, `second`, `both` and `skip`,
`shift-forward`, `shift-backward`; `seconds` is a JSON boolean. The
marshal methods have value receivers, so a schedule stored by value
in a struct or map marshals the same as a pointer, a nil `*Schedule`
is JSON `null`, and a zero `Schedule` returns `ErrInvalidSchedule`,
so persisting a struct with a missing schedule is an error, not a
crash. Loading is strict about structure (the expression and timezone
JSON fields plus optional fold, gap and seconds fields, each once,
spelled exactly, string values and a boolean seconds value, nothing
trailing; the exact ` @ ` text separator and optional policy and seconds
suffixes, each at most once) and reports structural problems,
including unknown policy names, as `ErrInvalidSchedule`, then goes
through `ParseWithOptions`: expression spelling and descriptors are
preserved, timezone aliases and letter case canonicalize, impossible
schedules round-trip, and a timezone the runtime cannot load fails
with `ErrTimezoneUnavailable`. A failed load leaves the receiver
unchanged. Those guarantees apply to the `Schedule` unmarshal
methods themselves: `encoding/json` may reject malformed JSON with
its own syntax error before invoking them, and may allocate a
pointer destination before a failed load, leaving it non-nil and
pointing at a zero `Schedule`.
Field whitespace normalizes through `Parse`, so padded values
load, but an empty or whitespace-only field is structural and
never falls back to UTC. The form carries no version marker: a
default schedule is an expression plus a timezone, and a policy or
seconds field or suffix is rejected by older readers, which reject
unknown fields rather than guessing, so a policy or seconds schedule
never silently loads as a default one. A six-field expression without
the seconds marker is likewise rejected on load. In JSON, `null` into a `Schedule` value field
is an `ErrInvalidSchedule` error and a missing field leaves the
field as it was (the zero value in a fresh struct), while `null`
into a `*Schedule` field sets it nil, so use a pointer field for an
optional schedule. Do not embed `Schedule` anonymously in a struct
meant to marshal other fields: the promoted marshal methods take
over the whole object, an anonymous nil `*Schedule` panics instead
of marshaling as `null`, and unmarshaling rejects sibling fields as
unknown. A nil `*Schedule` used as a JSON map key marshals as an
empty-string key through `encoding/json` and does not load back; a
zero pointer key fails to marshal. A `Schedule` value
does not implement `fmt.Stringer` (the `String` receiver is a
pointer, so nil stays total), so `fmt` on a bare value prints struct
internals; log the pointer or the `String` result. Storing
`Expression()`, `Timezone()` and `Options()` as Go values and
reparsing them with `ParseWithOptions` on load remains equivalent;
that triple is not a JSON (or other direct) encoding of the `Options`
struct, which is not a storage format and may gain fields in a minor
release. The canonical form is an opaque identity key, not a storage
format: canonical strings are not parseable, and their internal shape
must not be parsed or shape-validated. Package-level
`Canonical` computes identity from the expression and the catalog only,
without loading runtime timezone rules, so it succeeds even where
`Parse` would fail with `ErrTimezoneUnavailable`.

## Grammar

A named five-field dialect: minute, hour, day-of-month, month,
day-of-week, or one descriptor (`@yearly`, `@annually`, `@monthly`,
`@weekly`, `@daily`, `@midnight`, `@hourly`; descriptors are
lowercase only, so `@DAILY` is rejected). Lists, ranges, steps
(including `2/3`, meaning every 3 starting at 2), three-letter month and weekday names in any case (`JAN`, `mon`; full
names such as `JANUARY` and `MONDAY` are rejected), and day-of-week
`7` for Sunday (ranges treat it
positionally: `5-7` is Friday through Sunday). The timezone is a
separate argument; an empty timezone means UTC.

A leading seconds field is opt-in through `ParseWithOptions` with
`Options.Seconds`: `15 30 9 * * *` fires at 09:30:15. `Parse` itself
stays five-field, and `ParseWithOptions` without `Seconds` rejects six
fields, so a six-field expression is never silently accepted where a
five-field one was meant; with `Seconds`, five fields are rejected
instead. A descriptor with `Seconds` fires at second zero of the
descriptor's minute. The seconds field takes the same lists, ranges
and steps as the minute field, its star bit joins the fold rule, and
occurrences, `Matches`, iteration and the horizon work at second
precision. Dense every-second iteration starts each search near its
anchor instead of rescanning the date, including across a fold and
a gap, even when the schedule never fires in the skipped hour.

Rejected deliberately: `@every`, `TZ=`/`CRON_TZ=`
prefixes, `?`/`L`/`W`/`#`, signed numbers, empty list items, reversed
ranges, steps above `MaxStep`, and host-dependent timezone names
(`Local`, `Factory`, `posix/...`, `right/...`). Every rejection
documented here or in the package godoc is promised in the context
stated, not only this list; see
[Versioning and stability](#versioning-and-stability) for the one
opt-in route by which a minor release may accept such a form.

Limits are normalized-input byte lengths, measured after whitespace
normalization (expression) and trimming (timezone). They do not bound
raw input work: a service accepting untrusted input should bound raw
size at its transport layer. `MaxStep` is a dialect restriction, not a
scheduling limit.

`Expression()` returns the whitespace-normalized expression with token
spelling, case and descriptors preserved (`@daily` stays `@daily`,
`mon` stays `mon`). Semantic normalization lives only in `Canonical()`.

## Semantics contract

### Star bit and the day rule

A field carries the star bit iff its first character is `*`. So `*/2`,
`*/1`, `*,5` and `*/2,3` carry it; `1-31`, `0-59`, `5,*` and `3,*/2`
do not, regardless of the values selected. List reordering preserves
equivalence only when it preserves each field's star bit: `*/5,0 1 * * *`
and `0,*/5 1 * * *` select the same minutes but are different
schedules under the default fold policy (the first fires at both
instants of a repeated wall time, the second only at the first; an
explicit fold policy overrides that difference). Tools that sort cron
lists can change semantics.

Day matching follows Vixie cron. If either day field carries the star
bit, both must match, and a stepped set still restricts: `0 0 */2 * MON`
is odd-date Mondays. Only when both day fields are restricted does
either matching suffice: `0 0 1-31/2 * MON` is odd dates or Mondays.

### Gaps and folds

By default, wall times in a daylight-saving gap do not occur: no
shifting to the transition instant, no catch-up firing. (Whether a
missed run is delivered late is a runner policy, not an occurrence
property.) `ParseWithOptions` selects a different gap policy instead:
`GapShiftForward` moves a nonexistent wall time forward by the length
of the gap (02:30 in a one-hour gap occurs at 03:30 local time after
the transition, preserving how far into the gap it fell; a wall time
on a fully skipped day occurs at the same local time the next day),
and `GapShiftBackward` moves it backward by the length of the gap
(02:30 occurs at 01:30 local time before the transition). A shifted
occurrence that lands on another scheduled wall time is one
occurrence, not two. The zero `Options` is `GapSkip` plus the default
fold rule, exactly `Parse`.

For an ambiguous wall time during fall-back, the default fold policy
is the star-bit rule: if the second, minute or hour field carries the
star bit, both instants occur; if all three are fixed, only the first.
A five-field schedule's second is fixed at zero, so there the rule is
the minute and hour fields alone.
`FoldFirst`, `FoldSecond` and `FoldBoth` override it for every wall
time (a wall time that occurs once is unaffected by `FoldSecond`).
This is the rule itself, not a cadence guarantee:
wildcard schedules do not promise constant elapsed intervals across
arbitrary transitions. On 2026-11-01 in America/New_York (fall back
02:00 EDT to 01:00 EST, so 01:30 occurs at 05:30Z and 06:30Z):

| Expression | Occurrences around the fold |
| --- | --- |
| `30 1 * * *` | 05:30Z only (fixed minute and hour) |
| `0 * * * *` | 05:00Z, 06:00Z, 07:00Z (star hour: both 01:00 instants) |
| `*/5 1 * * *` | every 5 minutes through both passes of hour 1 |
| `0-59 1 * * *` | first pass of hour 1 only (fixed fields) |
| `*/1 1 * * *` | every minute through both passes of hour 1 |
| `0 0-23 * * *` | 05:00Z, then 07:00Z (fixed hour: 01:00 once) |
| `30 1 * * *` with `FoldSecond` | 06:30Z only |
| `30 1 * * *` with `FoldBoth` | 05:30Z and 06:30Z |

The search walks wall dates, so midnight transitions, sub-hour shifts
(Lord Howe, Chatham), multi-hour shifts (Troll), full-day skips
(Pacific/Apia, 2011) and folds that cross midnight (America/Goose_Bay)
are handled in wall-clock terms, with candidate instants compared as
instants. Historical offsets with seconds work too: midnight in
Europe/Paris in 1890 is 23:50:39Z.

### Boundaries and horizon

`Next` is strictly after its anchor and `Prev` strictly before its
anchor; results are in UTC; compare with `time.Time.Equal`. `NextN`
inherits the forward bound at every step, and `Between` is
`(start, end]`, so an occurrence exactly at `end` is included and one
exactly at `start` is not. The forward search examines wall dates
from the anchor's local date (one earlier for both-folds schedules and
for every schedule with non-default policies, whose later-fold or
gap-shifted occurrences can belong to the previous wall date) through
the same local calendar date 146097 days (400 Gregorian years) later,
inclusive; the reverse search mirrors it (one later date first, whose
first-fold or gap-shifted-backward occurrence can belong to the next
wall date), through the same date 146097 days earlier, inclusive. The
horizon bounds the scheduled wall date; a shifted occurrence instant
can land outside that date range by the length of the gap.
`ErrNoOccurrence` means "none found within the horizon under the
timezone rules available at runtime", not permanent impossibility for
timezone-dependent schedules: February 30 is calendar-impossible, while
an all-gap schedule such as `* 2 1-7 10 */7` in Australia/Sydney is
rule-dependent. Same sentinel, different cause. The zero instant
(0001-01-01T00:00:00Z) is reserved as the absence sentinel and is
outside the supported occurrence domain: it is never returned, the
searches skip it and continue to the next or previous occurrence, and
occurrences before it are supported.

### Equivalence and the canonical form

`Canonical()` returns an opaque, versioned identity key with a `wc1:`
prefix. For valid schedules, `Equal` is canonical-string equality;
invalid (nil or zero) schedules are `Equal` to each other and have no
canonical string, so check `IsZero` before deduping by `Canonical`.
This is normalized scheduling-rule equality, not "fires at the same
instants": equal schedules occur identically under the same runtime
timezone rules, but the converse is false.

- The timezone compares by canonical catalog name, not offset rules:
  Europe/Paris and Europe/Berlin compare distinct.
- The fold mode and gap policy are recorded outside UTC whether or
  not the zone ever folds or gaps a selected wall time. One pinned
  exception: in UTC, which neither folds nor gaps, `0 * * * *` and
  `0 0-23 * * *` compare equal and every policy normalizes away; in
  Asia/Kolkata and America/New_York they compare distinct.
- A policy that fires identically to the default (an explicit
  `FoldFirst` on fixed fields, `FoldBoth` on star fields) shares the
  default identity. `Options()` still reports the policy as supplied.
- The seconds value set joins the identity when it is not exactly
  `{0}`: `15 30 9 * * *` with `Seconds` compares distinct from
  `30 9 * * *`, while `0 30 9 * * *` with `Seconds` shares the
  five-field identity, since the occurrences agree. A star second
  field separates schedules through the fold mode exactly like a star
  minute or hour: only when it changes the effective fold behavior,
  so not in UTC, not under an explicit fold policy, and not when the
  minute or hour field already carries the star bit.
- Calendar-impossible schedules collapse: a day predicate matching no
  date reduces to a single empty form per canonical timezone,
  regardless of second, minute, hour, fold mode and gap policy, so
  February 30 and April 31 compare equal in the same timezone.
- An all-gap schedule keeps its satisfiable predicate and compares
  distinct from a calendar-impossible one, and a gap-shifted schedule
  compares distinct from the same expression with `GapSkip`.
- A schedule that uses no opt-in beyond the defaults carries no
  opt-in token in its `wc1` string: the gap token appears only for a
  shift policy, the fold token records the effective behavior, and
  the seconds set renders only when it is not exactly `{0}`.

Stability: within v1, every schedule an earlier v1 release accepted
keeps its exact `wc1` string in later v1 releases, subject only to
the bug-fix and security exceptions in
[Versioning and stability](#versioning-and-stability). A minor
release that adds opt-in behaviour, a policy value or a grammar
extension may add `wc1` parts or tokens, but only in the identity of
schedules that use the new behaviour; that is still `wc1`, not a
normalization change. Changing the identity of a schedule that does
not use new behaviour, or renormalizing existing schedules, is
`wc2` in a new major module version, never a silent `wc1` change.
Canonical strings are opaque: compare or hash them whole, and do not
parse, split or shape-validate them, since a minor release may add
parts for new opt-in schedules. Within v1 a timezone catalog update
also keeps every existing accepted name resolving to the same
canonical name, so a catalog update cannot change an existing
schedule's `wc1` string.

### Timezone identity versus rules

Three separately versioned inputs, kept separate:

1. Catalog names and aliases, versioned by `TimezoneCatalogVersion()`:
   the IANA release the catalog was generated from (currently
   `2026f`), plus a deviation suffix when the catalog deviates from
   that release to preserve names or resolutions it removed or
   changed, or to omit a new name that cannot be added within v1
   (below). Treat it as an opaque identifier, not a parseable IANA
   release name. The version changes whenever the name or alias
   content or the recorded deviations change, and only then, with
   the deviation suffix distinguishing a correction against the
   same IANA release, so different content or deviations never
   share a version string.
   The catalog is authoritative: a name outside it is
   `ErrInvalidTimezone` even if the runtime could load it, and a
   catalog name the runtime cannot load is `ErrTimezoneUnavailable`.
   New zones arrive via catalog updates in minor releases. Within v1
   an update only adds names and aliases: it never removes an accepted
   name or changes which canonical name an existing name resolves to,
   so stored schedules keep their timezone identifier and `wc1`
   identity across catalog updates, for as long as the runtime can
   still load that zone. That only-add rule takes precedence over
   correcting catalog data: a correction that would remove a name or
   change a resolution is preserved as a recorded deviation within
   v1 and held for a major version, not shipped as a patch, while a
   correction that only adds a missing name or alias is a minor
   catalog update, not a patch, because it widens accepted input. A
   new IANA name that cannot be added without breaking v1 (for
   example because adding it would change an existing resolution) is
   either omitted, with the omission recorded in the deviation suffix
   and the changelog, or held for a major version. The recorded
   override mechanism behind a deviation is implemented in the
   generator in the first release that needs one; it does not exist
   yet, and no current release relies on it. An IANA release that
   adds no names or aliases, including a removal-only or
   re-canonicalization-only release, is skipped entirely: no
   catalog update, no release solely for it, and no override or
   deviation recorded yet, so `TimezoneCatalogVersion()` does not
   change. When a later catalog update is taken for additions, the
   overrides or omissions preserving existing names and resolutions
   against that source are recorded then, and that minor release
   changes the catalog version.
   `CanonicalTimezone`, `Timezones` and package-level
   `Canonical` resolve against the catalog only and never consult
   runtime zoneinfo.
2. Runtime offset rules: system zoneinfo, `ZONEINFO`, the Go archive,
   or an embedded `time/tzdata` fallback. The catalog bounds
   identifiers, not runtime transition rules. This library does not
   import `time/tzdata`; binaries that need availability on minimal
   systems should. Importing it aids availability; it does not pin
   rules.
3. Browser/ICU rules, if you preview schedules in a browser: advisory
   only, since ICU data moves independently. The server result is
   authoritative.

So `Parse` is clock-independent but runtime timezone availability
dependent: the same input can parse on one host and fail with
`ErrTimezoneUnavailable` on a host without timezone data.

The catalog itself is committed module data at `data/timezones.json`
(343 canonical names, 254 aliases), generated by `internal/tzgen` from
a fixed IANA release profile that excludes `backzone`, so merged names
are aliases of their canonical zone: Africa/Accra and
Atlantic/Reykjavik resolve to Africa/Abidjan, Europe/Oslo to
Europe/Berlin, CET to Europe/Brussels and EST to America/Panama. The
canonical zone's runtime rules are the ones that apply, so CET is not
a fixed +01:00 offset here; use Etc/GMT-1 for that.

`Timezones()` lists the canonical names, sorted lexicographically,
as a fresh copy the caller may modify, for example to populate a
timezone picker. Aliases are accepted inputs but are not listed,
because each resolves to a listed name, and host-dependent names are
neither listed nor accepted. Listing consults the catalog only, so it
works on a host without timezone data, where `Parse` of a listed name
can still fail with `ErrTimezoneUnavailable`. Consumers that
need the same catalog elsewhere (for example a dashboard) should copy
it from the pinned module version and drift-check the copy;
`Timezones()` alone does not carry the alias mapping such a copy
needs for parity. A decoder for the copy must ignore unknown fields,
at the top level and inside `profile`, since a minor release may add
fields; a strict decoder that rejects unknown fields is outside the
promise. Beyond the meaning of the existing fields, the manifest
format is not promised: array order, the `profile` object's shape
and its descriptive strings may change in a minor release, so treat
`canonical` and `aliases` as a set and a mapping and sort them
yourself if order matters (`Timezones()` sorted order is promised
separately).

## Versioning and stability

wallcron follows semantic versioning, and v1.0.0 is a stability
commitment. Within the v1 line (`github.com/hitesh22rana/wallcron`, no
path suffix), a newer minor or patch release keeps every guarantee below
for a program that uses the documented API as documented. The exclusions
are the ones Go itself makes for its compatibility promise, plus the
ones named here: dot-imports, embedding `Schedule`, `Options`, `Fields`
or the policy types in a struct of your own, exhaustive switches over
policy values or sentinel errors, reassigning the sentinel error
variables, positional (unkeyed) `Options` or `Fields` literals, and
relying on `reflect.DeepEqual`, reflection, `fmt` output, a direct
encoding (JSON or otherwise) of an `Options` or `Fields` value, or
the exact structural identity of `Options` or `Fields` (including
assigning or converting either to or from an independently declared
struct type with matching fields) are outside the promise, since an
addition in a minor release can collide with or change each of
those. So is relying on a type not satisfying
some other optional interface, beyond the encoding, formatting and
logging families named below: a minor release may add a method that
makes an existing type satisfy such an interface.

- The exported API stays source compatible, and source compatibility
  is all that is promised for struct evolution: no exported name is
  removed or renamed, and no signature changes. Minor releases may
  add exported API, including appended fields on `Options` and
  `Fields`, new policy constants and new sentinel errors, so construct
  `Options` and expected `Fields` values with field names (keyed
  literals), not positionally. New struct fields are only ever
  appended: existing fields keep their order, type and tags, and no
  unexported fields are added to `Options` or `Fields`. Appending a
  field necessarily changes that struct's underlying type, and with
  it the underlying type of `Schedule`, which holds an `Options`;
  those specific changes, and any other change to the unexported
  representation of the opaque `Schedule` that preserves documented
  semantics, are the permitted evolution above, not the
  major-version underlying-type change below, which covers every other
  underlying-type change. A new `Options` field is opt-in and its zero
  value preserves current behaviour, and `Options` stays comparable so
  it remains usable as a map key; a new `Fields` field may be non-zero
  for schedules that already exist, so a snapshot comparison can
  legitimately change in a minor release. Existing policy
  constants keep their numeric
  values and serialized names, with new constants only appended and
  only taking effect when explicitly selected, and new sentinel
  errors appear only for new failure modes. A minor release does not
  add exported fields to `Schedule`, which stays opaque, and does not
  add new mutable exported variables other than sentinel errors.
  No method is added to an existing type in the encoding, formatting
  or logging families where it is not already present: `String`,
  `Format`, `GoString` or `Error`; any `Marshal*` or `Unmarshal*`
  method; `GobEncode`, `GobDecode`, `AppendText` or `AppendBinary`;
  `LogValue` (`log/slog.LogValuer`); `Value` or `Scan`
  (`database/sql/driver.Valuer` and `sql.Scanner`); or `IsZero`,
  which encoding packages consult for `omitzero`. Adding one of
  those, like changing an existing method's receiver between value
  and pointer, is a major version, because it silently changes how
  existing values encode, format or log. `DefaultTimezone` and the
  `Max*` limit constants do not change value within v1.
- The semantics contract above is part of the API, including the
  grammar, star bit and day rule, gap and fold behaviour, horizon,
  equivalence, invalid-receiver behaviour, the documented limits,
  concurrency safety and immutability of a parsed `Schedule`,
  clock-independent `Parse`, `Expression()` spelling preservation,
  `Fields()` snapshot semantics (sorted sets, `Seconds` nil versus
  expanded, fresh copies), valid-schedule `String()` round-tripping,
  the exact invalid-schedule `String()` diagnostic
  (`wallcron: invalid schedule`, total and not parseable back), and
  `Timezones()` sorted order with a fresh copy per call. Every
  rejection documented in this README or the package godoc is
  promised in the context stated. A grammar extension means the
  expression grammar only: it is not a loosening of serialized-form
  strictness, so accepting unknown or duplicate serialized fields,
  trailing data or malformed suffixes that are rejected today is a
  major version, not a grammar extension. A minor release may accept
  a previously rejected expression form, including a deliberate
  rejection such as `@every`, `TZ=` prefixes or `?`, only behind a
  new opt-in, and only when all of the following hold: every context
  that rejects it today, including `Parse` and `ParseWithOptions`
  without the opt-in, still rejects it; the serialized form
  distinguishes it with both a new field and the matching text
  suffix, each omitted at the default, so older readers reject it
  loudly instead of loading it as a default schedule; the canonical
  identity distinguishes a schedule using it from the same schedule
  without it, apart from the documented equivalence collapses
  above; and it round-trips through both serialized forms and
  `String`, so no form silently drops it. The seconds field is
  the precedent: six fields are accepted only with `Options.Seconds`
  and rejected everywhere else. Accepting such a form by default, or
  in any context that promises to reject it, is a major version, as
  is a new timezone name that is not a catalog addition under the
  catalog rules below. An extension by itself never changes the
  canonical form or sentinel classification of input that stays
  rejected in a context without its opt-in, and never
  changes the identity of a schedule that does not use it. Within v1
  the documented meaning of an accepted schedule changes only
  through the bug-fix and security exceptions below, apart from
  runtime timezone rules.
- Stored forms keep loading: every serialized form conforming to the
  documented format, including hand-written forms with explicit
  default policy fields, and the documented
  `Expression()`/`Timezone()`/`Options()` triple as Go values
  reparsed with `ParseWithOptions` (not a direct encoding of the
  `Options` struct), loads in a later v1 release with the same
  meaning, where the runtime can load the timezone, subject to the
  bug-fix and security exceptions below. A minor release may add an
  optional serialized field, and the matching text suffix, for new
  opt-in behaviour only when the field and suffix are omitted at the
  default, so a default schedule keeps marshaling in a form older
  readers accept; the absence of the field means current behaviour;
  the canonical identity distinguishes a schedule using the opt-in,
  apart from the documented equivalence collapses above; and the
  opt-in round-trips through both serialization forms and `String`,
  so no form silently drops it. A schedule using only grammar, timezone names and
  policy values an earlier v1 release accepted keeps marshaling in a
  form that release accepts; a schedule using a new field, a new
  policy value, extended grammar or a timezone whose canonical name
  is new to that release needs readers upgraded before writers start
  emitting it, and older readers reject it loudly rather than
  guessing. A new alias for a canonical name an earlier release
  already accepted is different: parsing the original alias spelling
  needs the upgraded catalog, but marshaling emits the existing
  canonical name, so the marshaled form loads in the older reader
  with the same identity and meaning, where the runtime can load the
  zone. Exact marshal bytes (field order, omitted defaults) are not
  API; loadability and meaning are.
- Identity is stable: `Canonical` keeps returning the exact same
  `wc1` string for every schedule an earlier v1 release accepted,
  throughout v1, subject only to the bug-fix and security exceptions
  below. A minor release may add `wc1` parts or tokens only for
  schedules using new opt-in behaviour, a new policy value or an
  extended grammar; that stays `wc1` and does not mint `wc2`.
  Renormalizing existing schedules is `wc2` and a new major module
  version, never a silent `wc1` change. Canonical strings are
  opaque: do not parse or shape-validate them. Timezone catalog
  updates only add names and aliases, never removing an accepted
  name or changing which canonical name it resolves to, and that
  only-add rule takes precedence over correcting catalog data, as
  described under timezone identity above, including recording an
  omitted un-addable new IANA name in the deviation suffix and the
  changelog or holding it for a major version. `Timezones()` may
  grow in a minor release when the catalog gains canonical names,
  and `TimezoneCatalogVersion()` changes only in a minor release,
  and it changes whenever the name or alias content or the recorded
  deviations change (and only then), with the deviation suffix
  distinguishing a correction against the same IANA release. The
  catalog manifest at `data/timezones.json` keeps its path and
  the meaning of its existing fields within v1 (new fields may be
  added in a minor release, and a consumer decoder must ignore
  unknown fields), so
  the copy-and-drift-check workflow above survives upgrades; array
  order and the `profile` format are not promised beyond that
  meaning.
- Errors keep their identity: a failure whose underlying
  classification is unchanged keeps wrapping the same sentinel,
  subject only to the bug-fix and security exceptions below, and
  every error wraps exactly one. Reclassifying an existing failure
  mode to a different sentinel is a major version outside those
  exceptions. The one scoped exception is a newly recognized
  identifier or value: a timezone name a minor catalog update adds
  stops being `ErrInvalidTimezone` and is instead accepted where
  the runtime can load it or `ErrTimezoneUnavailable` where it
  cannot, and a policy value or serialized policy name a minor
  release adds likewise stops failing as unrecognized and is
  accepted or fails for its own underlying reason. That is the
  input becoming recognized, not an existing failure mode being
  reclassified. Match errors with `errors.Is`; error message text
  may be improved in any release and is not API, and neither is
  panic message text. The exact invalid-schedule `String()`
  diagnostic above is the one promised diagnostic string, and it is
  not an error message even though the two currently read the same.
- The Go 1.23 floor holds for the whole v1 line and is not raised
  at all within v1, not even to a patch release: the `go` directive
  stays `go 1.23` (never `go 1.23.1` or higher) and no `toolchain`
  directive above 1.23.0 is added. `go.mod` stays dependency-free:
  no `require` or `tool` directives, so consumers gain no runtime,
  test or tool dependencies from this module. That promise covers
  `go.mod` only; the Makefile-pinned lint and vulnerability tools
  and the module-archive check script's `golang.org/x/mod` use live
  outside `go.mod`, are not consumer dependencies, and may change in
  any release. Raising the minimum Go version in any of these ways
  requires a new major version.

What this does not promise:

- Runtime timezone rules are not pinned. Occurrence instants, past
  and future, `Prev` and `Matches` results, `Location()` rules and
  timezone availability all follow the runtime timezone database, so
  a tzdata update on the host, a newer embedded `time/tzdata`, or a
  Go toolchain upgrade can move occurrences, correct historical
  ones, or make a catalog name loadable or unloadable
  (`ErrTimezoneUnavailable` appearing or disappearing) for a zone
  whose rules changed. That is the zone changing, not the library,
  and `TimezoneCatalogVersion` versions identifiers, not rules.
- Bug fixes may change output that contradicted this contract. A fix
  that brings behaviour back in line with the documented semantics
  ships in a patch release even if some caller observed the wrong
  result, including rejecting input the grammar never accepted,
  correcting an occurrence or a `wc1` identity the contract defines
  differently (without minting `wc2`), reclassifying a failure to
  the sentinel the contract assigns it, and refusing a stored form
  the documented format never accepted. A security fix that must
  narrow accepted input to close a panic or resource-exhaustion hole
  ships the same way, with the same scope across accepted input,
  stored forms, identity and sentinel classification. The changelog
  calls out every such change under either exception. Neither
  exception overrides the catalog only-add rule for a catalog-data
  correction, as described above. A change to what the contract
  itself promises is never a bug fix: that is a major version.
- Undocumented behaviour is not API: internal packages, struct
  internals seen through reflection or `fmt` on a bare value, the
  internal shape of a canonical string beyond whole-string equality, a
  direct encoding of `Options` or `Fields`, manifest array order and
  `profile` format beyond field meaning, and exact timings. Documented
  laziness and search bounds are contract; wall-clock performance
  is not.
- Fixes land on the latest v1 minor line only: upgrade within v1 to
  receive bug and security fixes, and new opt-in behaviour is not
  backported to older minor lines, so a schedule using a feature
  added in a later minor release needs that release to load; the
  strict loaders make that failure loud instead of silent. Catalog
  updates follow IANA releases in minor versions, with no cadence
  promise for how soon a new zone appears. Linux and Windows are
  the CI-covered platforms. Other platforms, including darwin and
  wasm, are best-effort in a narrow sense only: they are not
  CI-covered and their runtime timezone loading differs, so neither
  coverage nor timezone availability there is guaranteed; that is
  not a promise that they work, and where a schedule does load the
  documented semantics are the contract.

Anything outside these guarantees and the bug-fix and security
exceptions above, removing, renaming or retyping an exported struct
field, adding an exported field to `Schedule`, changing a type's
underlying type other than by appending a field to `Options` or `Fields`
as permitted above or by changing the unexported representation of the
opaque `Schedule` while preserving documented semantics, changing a
constant between typed and untyped, changing a method receiver between
value and pointer, adding a method in the encoding, formatting or
logging families named above, adding a new mutable exported variable
other than a sentinel error, changing documented semantics, accepting a
documented rejection by default, loosening serialized-form strictness,
reinterpreting a serialized field, changing the canonical identity of a
schedule that uses no new behaviour, removing a timezone name or
changing its resolution, or raising the Go floor in any form, requires a
v2 module (`github.com/hitesh22rana/wallcron/v2`) so v1 consumers are
never broken by an upgrade they did not choose.

## Testing and fixtures

- `testdata/semantics.json`: hand-authored fixtures, never
  regenerated. Includes the `Prev` midnight-fold fixture
  (America/Goose_Bay, 1988-10-30), verified by an independent
  instant-scan oracle.
- `testdata/corpus.json`: generated agreement corpus with metadata
  (schema, canonical and catalog versions, generator, offset-rule
  dataset note), regenerated by `internal/corpusgen` and reviewed on
  every diff. Generated values never overwrite hand-authored ones.
- An independent brute-force oracle sweeps transition weekends across
  sub-hour, multi-hour, midnight and full-day shift zones.
- Fuzz properties: parse never panics, round-trip identity through
  `Expression`/`Timezone`/`Options` and through JSON and text
  serialization (including policy and seconds fields and suffixes),
  `Next` strictly after, `Prev` strictly before and matching,
  `NextN` and `Between` agreeing with `Next` and `Matches`,
  reflexive and symmetric equivalence agreeing with canonical-string
  equality, and arbitrary bytes fed to the unmarshal methods never
  panicking, wrapping exactly one sentinel on failure, and leaving
  the receiver unchanged.

## License

MIT. See [LICENSE](LICENSE).
