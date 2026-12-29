package wallcron

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// TimezoneCatalogVersion returns the version of the built-in timezone
// catalog: the IANA release it was generated from, for example
// "2026f", plus a deviation suffix when the catalog deviates from
// that release to preserve names or resolutions it removed or
// changed, or to omit a new name that cannot be added within v1.
// Treat it as an opaque identifier, not a parseable IANA release
// name. It versions
// the catalog names and aliases (the identifiers this package accepts
// and the canonical identity each resolves to), not the runtime
// transition rules, which come from the runtime timezone database and
// are versioned separately by the system, ZONEINFO, the Go archive, or
// an embedded time/tzdata fallback. The catalog bounds identifiers, not
// runtime transition rules. Within v1 a catalog update only adds names
// and aliases, in a minor release: it never removes an accepted name or
// changes which canonical name it resolves to, so it never changes an
// existing schedule's identity for as long as the runtime can load
// the zone, and the version string changes whenever the name or
// alias content or the recorded deviations change, and only then,
// with the deviation suffix distinguishing a correction against
// the same IANA release, so different content or deviations never
// share a version string. That only-add rule takes precedence
// over correcting catalog data: an add-only correction is a minor
// update, not a patch, and a correction that would remove a name
// or change a resolution is held for a major version; a new IANA
// name that cannot be added within v1 is omitted with the omission
// recorded in the deviation suffix and the changelog, or held for
// a major version. An IANA release that adds no names or aliases,
// including a removal-only or re-canonicalization-only release, is
// skipped entirely, with no override or deviation recorded yet, so
// the version does not change; overrides or omissions are recorded
// when a later catalog update is taken for additions, and that
// minor release changes the version. A runtime rules update can
// change occurrences and timezone availability without changing any
// identifier or canonical string.
func TimezoneCatalogVersion() string {
	return timezoneCatalogVersion
}

// Timezones returns the canonical timezone names in the built-in
// catalog, sorted lexicographically, for example to populate a timezone
// picker. Only canonical names are listed: aliases such as
// Asia/Calcutta, US/Eastern and Etc/UTC are accepted by Parse and
// CanonicalTimezone but resolve to a listed name (Asia/Kolkata,
// America/New_York and UTC), so they are not listed separately, and
// host-dependent names such as Local and Factory are neither listed
// nor accepted. Every returned name resolves to itself through
// CanonicalTimezone.
//
// The result is a fresh copy on every call: the caller may sort,
// filter or modify it without affecting the catalog or later calls.
// Timezones consults the catalog only and never loads runtime
// timezone rules, so it returns the same names on a host without
// timezone data; a listed name can still fail in Parse with
// ErrTimezoneUnavailable there. The list is versioned by
// TimezoneCatalogVersion: within v1 a catalog update may add names
// in a minor release, but never removes one or turns a canonical
// name into an alias of another.
func Timezones() []string {
	return slices.Clone(timezoneCanonicalNames)
}

// CanonicalTimezone resolves a timezone name against the catalog only:
// any-case catalog names and aliases resolve to the canonical catalog
// name, an empty name resolves to UTC, and host-dependent names
// (Local, Factory, posix/... and right/... spellings) and names outside
// the catalog are rejected with ErrInvalidTimezone. It does not consult
// runtime zoneinfo, so it succeeds for a catalog name whose rules the
// runtime cannot load; operations that load runtime rules (Parse,
// NextAfter, PrevBefore, unmarshaling) can fail with
// ErrTimezoneUnavailable.
func CanonicalTimezone(timezone string) (string, error) {
	zone := strings.TrimSpace(timezone)
	if zone == "" {
		zone = DefaultTimezone
	}
	if len(zone) > MaxTimezoneLength {
		return "", fmt.Errorf("%w: timezone exceeds %d bytes after trimming", ErrInvalidTimezone, MaxTimezoneLength)
	}
	lower := strings.ToLower(zone)
	if hostTimezones[lower] {
		return "", fmt.Errorf("%w: timezone %q is not allowed; use an IANA timezone name such as UTC", ErrInvalidTimezone, timezone)
	}
	if !validTimezoneSpelling(zone) {
		return "", fmt.Errorf("%w: invalid timezone %q", ErrInvalidTimezone, timezone)
	}
	// The catalog is authoritative: a name it does not know is rejected
	// even if the runtime could load it (a zone added by a newer tzdata
	// than the catalog, or a backzone name on a host that ships one).
	// New zones arrive via catalog updates, so accepted identifiers and
	// canonical identities never depend on the host.
	canonical, ok := timezoneByLowercase[lower]
	if !ok {
		return "", fmt.Errorf("%w: timezone %q is not in the wallcron catalog (catalog %s)", ErrInvalidTimezone, timezone, timezoneCatalogVersion)
	}
	return canonical, nil
}

// loadLocation loads runtime timezone rules. It is a variable so tests
// can simulate a runtime database that cannot load a catalog zone.
var loadLocation = time.LoadLocation

// resolveTimezone canonicalizes a timezone name against the catalog and
// loads its runtime rules. A catalog name that fails to load is
// ErrTimezoneUnavailable, distinct from an unknown name: the identifier
// is valid, the runtime data is missing.
func resolveTimezone(timezone string) (string, *time.Location, error) {
	canonical, err := CanonicalTimezone(timezone)
	if err != nil {
		return "", nil, err
	}
	location, err := loadLocation(canonical)
	if err != nil {
		return "", nil, fmt.Errorf("%w: timezone %q: %v", ErrTimezoneUnavailable, canonical, err) //nolint:errorlint // exactly one sentinel is the contract
	}
	return canonical, location, nil
}

// hostTimezones depend on the host or carry no schedule meaning and are
// rejected in any letter case.
var hostTimezones = map[string]bool{
	"factory":    true,
	"local":      true,
	"localtime":  true,
	"posixrules": true,
}

// validTimezoneSpelling rejects path spellings such as "./UTC",
// "Etc//UTC" and "America/./New_York": time.LoadLocation resolves them
// through the zoneinfo directory, but they are not IANA names (which
// contain no dots or empty segments) and would be stored
// non-canonically, breaking equality with the plain spelling. The
// zoneinfo "posix/" and "right/" directory prefixes are likewise not
// IANA names: "posix/" duplicates the plain tree under a non-canonical
// spelling, and "right/" is the leap-second variant, whose instants
// differ from the plain zone.
func validTimezoneSpelling(zone string) bool {
	segments := strings.Split(zone, "/")
	if strings.EqualFold(segments[0], "posix") || strings.EqualFold(segments[0], "right") {
		return false
	}
	for _, segment := range segments {
		if segment == "" || strings.Contains(segment, ".") {
			return false
		}
	}
	return true
}

// timezoneByLowercase folds every catalog name, canonical names and
// aliases alike, through its lowercase form to the canonical name that
// gets stored, so letter case never splits a schedule: "utc",
// "america/new_york", "etc/utc" and "us/eastern" resolve to UTC,
// America/New_York, UTC and America/New_York. The tables are generated
// from data/timezones.json, whose catalog profile excludes backzone, so
// merged names are links to their canonical zone.
var timezoneByLowercase = mustBuildTimezoneIndex(timezoneCanonicalNames, timezoneAliases)

// mustBuildTimezoneIndex builds the lowercase timezone index. Two names
// folding to the same lowercase form must denote the same canonical
// zone; a collision denoting two zones would make case-insensitive
// resolution ambiguous, so it is a generated-data error and panics at
// startup rather than silently picking one (the catalog generator
// rejects such collisions too).
func mustBuildTimezoneIndex(canonicalNames []string, aliases map[string]string) map[string]string {
	index := make(map[string]string, len(canonicalNames)+len(aliases))
	record := func(name, canonical string) {
		lower := strings.ToLower(name)
		if previous, ok := index[lower]; ok && previous != canonical {
			panic(fmt.Sprintf("wallcron: timezone name %q denotes both %q and %q", lower, previous, canonical))
		}
		index[lower] = canonical
	}
	for _, name := range canonicalNames {
		record(name, name)
	}
	for alias, canonical := range aliases {
		record(alias, canonical)
	}
	return index
}
