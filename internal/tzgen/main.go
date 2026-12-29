// Command tzgen generates the wallcron timezone catalog: the committed
// manifest data/timezones.json and the Go tables in timezone_tables.go.
//
// The catalog profile is a fixed set of IANA tzdata release files
// (africa, antarctica, asia, australasia, europe, northamerica,
// southamerica, etcetera, backward, factory) with backzone deliberately
// excluded, so merged names such as Africa/Accra are links to their
// canonical zone instead of separate zones carrying pre-1970 history.
// Canonical names are the profile Zone lines minus Factory, Etc/UTC and
// Etc/GMT, plus UTC. Aliases are the profile Link lines resolved through
// link chains to the stored canonical name, plus Etc/UTC and Etc/GMT
// mapping to UTC.
//
// The catalog bounds identifiers only: which names are accepted and
// which canonical identity each resolves to. It does not pin runtime
// transition rules.
//
// Usage:
//
//	go run ./internal/tzgen <extracted-iana-release-dir>
//	go run ./internal/tzgen -check <extracted-iana-release-dir>
//	go run ./internal/tzgen -tables-only [-check]
//
// Download a release from
// https://www.iana.org/time-zones/repository/releases/tzdata<version>.tar.gz
// and extract it. Do not generate from a host tzdata.zi: its build
// profile is distributor-chosen. Within v1 a catalog update ships in a
// minor release and may only add names and aliases, and that only-add
// rule takes precedence over correcting catalog data: an add-only
// correction is minor, not patch, and a correction that would remove
// a name or change a resolution is held for a major version. Review
// the manifest diff, and if the new release removes a name or would
// change which canonical name an existing accepted name resolves to,
// preserve the existing resolution through a recorded override in
// this generator, never by hand-editing generated outputs, or hold
// the change for a major version. No override mechanism exists yet:
// implement it in this generator in the first release that needs
// one. A new IANA name that cannot be added without breaking v1 is
// either omitted, with the omission recorded in the deviation suffix
// and the changelog, or held for a major version. When a later
// catalog update is taken for additions, from that or a subsequent
// release, record the deviation, omissions included, in the
// changelog and the manifest version field carries a deviation
// suffix on the source release (opaque, not a parseable IANA release
// name) while profile.source keeps naming the source release. An
// IANA release that adds no names or aliases, including a removal-only
// or re-canonicalization-only release, is skipped entirely: no catalog
// update, no release solely for it, and no override or deviation
// recorded yet, so the catalog version does not change. Consumer
// manifest decoders must ignore unknown fields, including inside
// profile; array order and the profile format are not promised beyond
// field meaning.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hitesh22rana/wallcron/internal/reporoot"
	"github.com/hitesh22rana/wallcron/internal/tzmanifest"
)

var profileFiles = []string{
	"africa", "antarctica", "asia", "australasia", "europe",
	"northamerica", "southamerica", "etcetera", "backward", "factory",
}

var hostZones = map[string]bool{
	"Factory": true, "Local": true, "localtime": true, "posixrules": true,
}

var utcZones = map[string]bool{"Etc/UTC": true, "Etc/GMT": true}

const maxTimezoneLength = tzmanifest.MaxTimezoneLength

type manifest = tzmanifest.Manifest

type profile = tzmanifest.Profile

func main() {
	check := flag.Bool("check", false, "verify committed outputs are current; write nothing")
	tablesOnly := flag.Bool("tables-only", false, "regenerate timezone_tables.go from data/timezones.json only")
	flag.Parse()
	if err := run(*check, *tablesOnly, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "tzgen:", err)
		os.Exit(1)
	}
}

func run(check, tablesOnly bool, args []string) error {
	root, err := reporoot.Find()
	if err != nil {
		return err
	}
	manifestPath := filepath.Join(root, "data", "timezones.json")
	tablesPath := filepath.Join(root, "timezone_tables.go")

	var outputs map[string][]byte
	if tablesOnly {
		if len(args) != 0 {
			return fmt.Errorf("-tables-only takes no release directory")
		}
		contents, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		m, err := parseManifest(contents)
		if err != nil {
			return fmt.Errorf("parse %s: %w", manifestPath, err)
		}
		outputs = map[string][]byte{tablesPath: renderTables(&m)}
	} else {
		if len(args) != 1 {
			return fmt.Errorf("usage: tzgen [-check] <extracted-iana-release-dir>, or tzgen -tables-only [-check]")
		}
		m, err := generate(args[0])
		if err != nil {
			return err
		}
		manifestJSON, err := renderManifest(&m)
		if err != nil {
			return err
		}
		outputs = map[string][]byte{
			manifestPath: manifestJSON,
			tablesPath:   renderTables(&m),
		}
	}

	paths := slices.Sorted(maps.Keys(outputs))
	if check {
		var stale []string
		for _, path := range paths {
			contents, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(contents, outputs[path]) {
				stale = append(stale, path)
			}
		}
		if len(stale) > 0 {
			return fmt.Errorf("stale generated timezone catalog: %s", strings.Join(stale, ", "))
		}
		fmt.Println("timezone catalog is current")
		return nil
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // generated catalog directories are committed repo paths
			return err
		}
		if err := os.WriteFile(path, outputs[path], 0o644); err != nil { //nolint:gosec // generated catalog is a committed repo file
			return err
		}
		fmt.Println("wrote", path)
	}
	return nil
}

// parseManifest decodes the committed manifest through the shared
// strict decoder and catalog invariants, so tables-only regeneration
// cannot silently ignore a field or bless an invalid catalog.
func parseManifest(contents []byte) (manifest, error) {
	return tzmanifest.Parse(contents)
}

func generate(sourceDir string) (manifest, error) {
	versionBytes, err := os.ReadFile(filepath.Join(sourceDir, "version"))
	if err != nil {
		return manifest{}, fmt.Errorf("read version: %w (not an IANA tzdata release directory?)", err)
	}
	version := strings.TrimSpace(string(versionBytes))
	if version == "" {
		return manifest{}, fmt.Errorf("%s/version is empty; not an IANA tzdata release", sourceDir)
	}
	var zones []string
	links := make(map[string]string)
	for _, name := range profileFiles {
		path := filepath.Join(sourceDir, name)
		contents, readErr := os.ReadFile(path)
		if readErr != nil {
			return manifest{}, fmt.Errorf("read %s: %w (not an IANA tzdata release directory?)", path, readErr)
		}
		for _, line := range strings.Split(string(contents), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
				continue
			}
			switch fields[0] {
			case "Zone":
				if len(fields) < 2 {
					return manifest{}, fmt.Errorf("malformed Zone line in %s: %q", path, line)
				}
				zones = append(zones, fields[1])
			case "Link":
				if len(fields) < 3 {
					return manifest{}, fmt.Errorf("malformed Link line in %s: %q", path, line)
				}
				if _, duplicate := links[fields[2]]; duplicate {
					return manifest{}, fmt.Errorf("duplicate Link name %s", fields[2])
				}
				links[fields[2]] = fields[1]
			}
		}
	}
	canonical, aliases, err := resolve(zones, links)
	if err != nil {
		return manifest{}, err
	}
	m := manifest{
		Version: version,
		Profile: profile{
			Source:        fmt.Sprintf("IANA tzdata %s (tzdata%s.tar.gz)", version, version),
			Files:         profileFiles,
			ExcludedFiles: []string{"backzone"},
			Zic:           "zic -b fat, no -r truncation (main tree)",
			Notes: "Catalog profile: IANA release files including backward, excluding backzone. " +
				"Canonical names are Zone lines minus Factory, Etc/UTC and Etc/GMT, plus UTC. " +
				"Aliases are Link lines resolved to the stored canonical name, plus Etc/UTC and Etc/GMT mapping to UTC. " +
				"The catalog bounds identifiers only; it does not pin runtime transition rules.",
		},
		Canonical: canonical,
		Aliases:   aliases,
	}
	if err := tzmanifest.Validate(&m); err != nil {
		return manifest{}, err
	}
	return m, nil
}

func resolve(zones []string, links map[string]string) (canonical []string, aliases [][2]string, err error) {
	zoneSet := make(map[string]bool, len(zones))
	for _, zone := range zones {
		if zoneSet[zone] {
			return nil, nil, fmt.Errorf("duplicate Zone name %s", zone)
		}
		zoneSet[zone] = true
	}
	for alias := range links {
		if zoneSet[alias] {
			return nil, nil, fmt.Errorf("name is both Zone and Link: %s", alias)
		}
	}
	if !zoneSet["Factory"] {
		return nil, nil, fmt.Errorf("expected Factory as a host-dependent Zone")
	}
	for zone := range utcZones {
		if !zoneSet[zone] {
			return nil, nil, fmt.Errorf("expected %s Zone line", zone)
		}
	}

	canonicalSet := map[string]bool{"UTC": true}
	for zone := range zoneSet {
		if !hostZones[zone] && !utcZones[zone] {
			canonicalSet[zone] = true
		}
	}
	canonical = slices.Sorted(maps.Keys(canonicalSet))

	aliasMap := make(map[string]string, len(links)+len(utcZones))
	for alias := range links {
		target, err := resolveAlias(alias, links, zoneSet)
		if err != nil {
			return nil, nil, err
		}
		if alias != target {
			aliasMap[alias] = target
		}
	}
	for zone := range utcZones {
		aliasMap[zone] = "UTC"
	}
	aliases = make([][2]string, 0, len(aliasMap))
	for _, alias := range slices.Sorted(maps.Keys(aliasMap)) {
		aliases = append(aliases, [2]string{alias, aliasMap[alias]})
	}

	if err := validateCatalogNames(canonical, aliases); err != nil {
		return nil, nil, err
	}
	return canonical, aliases, nil
}

func validateCatalogNames(canonical []string, aliases [][2]string) error {
	// Case-insensitive resolution folds names through a lowercase map,
	// so catalog names must be unique ignoring case.
	byLower := make(map[string]string, len(canonical)+len(aliases))
	record := func(name string) error {
		if len(name) > maxTimezoneLength {
			return fmt.Errorf("timezone name over the length bound: %s", name)
		}
		if hostZones[name] {
			return fmt.Errorf("host-dependent timezone in catalog: %s", name)
		}
		lower := strings.ToLower(name)
		if previous, ok := byLower[lower]; ok {
			return fmt.Errorf("lowercase collision: %s denotes both %s and %s", lower, previous, name)
		}
		byLower[lower] = name
		return nil
	}
	for _, zone := range canonical {
		if err := record(zone); err != nil {
			return err
		}
	}
	for _, pair := range aliases {
		if err := record(pair[0]); err != nil {
			return err
		}
	}
	return nil
}

func resolveAlias(name string, links map[string]string, zoneSet map[string]bool) (string, error) {
	seen := make(map[string]bool)
	for {
		target, isLink := links[name]
		if !isLink {
			break
		}
		if seen[name] {
			return "", fmt.Errorf("alias cycle through %s", name)
		}
		seen[name] = true
		name = target
	}
	if !zoneSet[name] {
		return "", fmt.Errorf("alias resolves to unknown zone %s", name)
	}
	if hostZones[name] {
		return "", fmt.Errorf("alias resolves to host-dependent zone %s", name)
	}
	if utcZones[name] {
		return "UTC", nil
	}
	return name, nil
}

func renderManifest(m *manifest) ([]byte, error) {
	contents, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(contents, '\n'), nil
}

func renderTables(m *manifest) []byte {
	var b strings.Builder
	b.WriteString("// Code generated by internal/tzgen from data/timezones.json. DO NOT EDIT.\n\n")
	b.WriteString("package wallcron\n\n")
	b.WriteString("// timezoneCatalogVersion is the catalog version: the IANA release it was\n")
	b.WriteString("// generated from, plus a deviation suffix when the catalog deviates from\n")
	b.WriteString("// that release to preserve names or resolutions it removed or changed, or\n")
	b.WriteString("// to omit a new name that cannot be added within v1. It is opaque, not a\n")
	b.WriteString("// parseable IANA release name.\n")
	fmt.Fprintf(&b, "const timezoneCatalogVersion = %q\n\n", m.Version)
	b.WriteString("// timezoneCanonicalNames lists every canonical catalog name, sorted lexicographically.\n")
	b.WriteString("var timezoneCanonicalNames = []string{\n")
	for _, name := range m.Canonical {
		fmt.Fprintf(&b, "\t%q,\n", name)
	}
	b.WriteString("}\n\n")
	b.WriteString("// timezoneAliases maps alias names to their canonical catalog name.\n")
	b.WriteString("var timezoneAliases = map[string]string{\n")
	width := 0
	for _, pair := range m.Aliases {
		if len(pair[0])+2 > width {
			width = len(pair[0]) + 2
		}
	}
	for _, pair := range m.Aliases {
		key := fmt.Sprintf("%q:", pair[0])
		fmt.Fprintf(&b, "\t%-*s %q,\n", width+1, key, pair[1])
	}
	b.WriteString("}\n")
	return []byte(b.String())
}
