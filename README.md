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
seconds field
or suffix is a breaking change for older readers, which reject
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
zero pointer key returns `ErrInvalidSchedule`. A `Schedule` value
does not implement `fmt.Stringer` (the `String` receiver is a
pointer, so nil stays total), so `fmt` on a bare value prints struct
internals; log the pointer or the `String` result. Storing
`Expression()`, `Timezone()` and `Options()` and re-`ParseWithOptions`
on load remains equivalent. The canonical form is an identity key, not a
storage format, and canonical strings are not parseable. Package-level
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
(`Local`, `Factory`, `posix/...`, `right/...`).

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
- Default schedules keep the exact `wc1` strings they had before fold
  and gap policies existed: the gap token appears only for a shift
  policy, the fold token records the effective behavior, and the
  seconds set renders only when it is not exactly `{0}`.

Stability: the `wc1` encoding and normalization are stable; a future
normalization change is `wc2`, never a silent `wc1` change. Catalog
identity changes (a canonical name becoming an alias, or the reverse)
can still change a `wc1` string and are called out in release notes.

### Timezone identity versus rules

Three separately versioned inputs, kept separate:

1. Catalog names and aliases, versioned by `TimezoneCatalogVersion()`
   (IANA release the catalog was generated from, currently `2026f`).
   The catalog is authoritative: a name outside it is
   `ErrInvalidTimezone` even if the runtime could load it, and a
   catalog name the runtime cannot load is `ErrTimezoneUnavailable`.
   New zones arrive via catalog updates, classified by impact (added
   name, removed name, changed canonical identity), not automatically
   patch. `CanonicalTimezone`, `Timezones` and package-level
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
needs for parity.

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
