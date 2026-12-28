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
// profile is distributor-chosen. Catalog updates are classified by
// impact (added name, removed name, changed canonical identity), not
// automatically patch; review the manifest diff and report
// previous-versus-candidate canonicalization changes in release notes,
// keeping previously canonical names as aliases where feasible.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hitesh22rana/wallcron/internal/strictjson"
)

var profileFiles = []string{
	"africa", "antarctica", "asia", "australasia", "europe",
	"northamerica", "southamerica", "etcetera", "backward", "factory",
}

var hostZones = map[string]bool{
	"Factory": true, "Local": true, "localtime": true, "posixrules": true,
}

var utcZones = map[string]bool{"Etc/UTC": true, "Etc/GMT": true}

const maxTimezoneLength = 64 // wallcron.MaxTimezoneLength

type manifest struct {
	Version   string      `json:"version"`
	Profile   profile     `json:"profile"`
	Canonical []string    `json:"canonical"`
	Aliases   [][2]string `json:"aliases"`
}

type profile struct {
	Source        string   `json:"source"`
	Files         []string `json:"files"`
	ExcludedFiles []string `json:"excludedFiles"`
	Zic           string   `json:"zic"`
	Notes         string   `json:"notes"`
}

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
	root, err := repoRoot()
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

	paths := make([]string, 0, len(outputs))
	for path := range outputs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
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

// parseManifest decodes the committed manifest strictly: unknown,
// duplicate and case-variant fields and trailing data are errors, so
// tables-only regeneration cannot silently ignore a manifest field.
// Required strings must also be nonempty: JSON null, a missing field
// and an explicit empty string all decode to "", which would
// otherwise render or bless an invalid catalog instead of failing
// here. The root test harness mirrors this validation in
// decodeTimezoneManifest; keep the two in sync.
func parseManifest(contents []byte) (manifest, error) {
	var m manifest
	if err := strictjson.Decode(contents, &m); err != nil {
		return manifest{}, err
	}
	if err := validateManifest(&m); err != nil {
		return manifest{}, err
	}
	return m, nil
}

func validateManifest(m *manifest) error {
	if m.Version == "" {
		return fmt.Errorf("manifest version is empty")
	}
	if len(m.Canonical) == 0 {
		return fmt.Errorf("manifest canonical zones are empty")
	}
	for i, name := range m.Canonical {
		if name == "" {
			return fmt.Errorf("manifest canonical zone %d is empty", i)
		}
	}
	for i, pair := range m.Aliases {
		if pair[0] == "" {
			return fmt.Errorf("manifest alias %d has an empty name", i)
		}
		if pair[1] == "" {
			return fmt.Errorf("manifest alias %d (%q) has an empty target", i, pair[0])
		}
	}
	for _, field := range []struct{ name, value string }{
		{"source", m.Profile.Source},
		{"zic", m.Profile.Zic},
		{"notes", m.Profile.Notes},
	} {
		if field.value == "" {
			return fmt.Errorf("manifest profile %s is empty", field.name)
		}
	}
	for i, name := range m.Profile.Files {
		if name == "" {
			return fmt.Errorf("manifest profile file %d is empty", i)
		}
	}
	for i, name := range m.Profile.ExcludedFiles {
		if name == "" {
			return fmt.Errorf("manifest profile excluded file %d is empty", i)
		}
	}
	return nil
}

// repoRoot finds the module root by walking up from the working
// directory to the go.mod that declares the wallcron module.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		contents, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(contents), "module github.com/hitesh22rana/wallcron") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("wallcron module root not found from working directory")
		}
		dir = parent
	}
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
	return manifest{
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
	}, nil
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
	canonical = make([]string, 0, len(canonicalSet))
	for zone := range canonicalSet {
		canonical = append(canonical, zone)
	}
	sort.Strings(canonical)

	stored := func(name string) (string, error) {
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

	aliasMap := make(map[string]string, len(links)+len(utcZones))
	for alias := range links {
		target, err := stored(alias)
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
	for alias, target := range aliasMap {
		aliases = append(aliases, [2]string{alias, target})
	}
	sort.Slice(aliases, func(i, j int) bool { return aliases[i][0] < aliases[j][0] })

	// Case-insensitive resolution folds names through a lowercase map,
	// so two names differing only by case must denote the same zone.
	byLower := make(map[string]string, len(canonical)+len(aliases))
	record := func(name, target string) error {
		if len(name) > maxTimezoneLength {
			return fmt.Errorf("timezone name over the length bound: %s", name)
		}
		if hostZones[name] {
			return fmt.Errorf("host-dependent timezone in catalog: %s", name)
		}
		lower := strings.ToLower(name)
		if previous, ok := byLower[lower]; ok && previous != target {
			return fmt.Errorf("lowercase collision: %s denotes both %s and %s", lower, previous, target)
		}
		byLower[lower] = target
		return nil
	}
	for _, zone := range canonical {
		if err := record(zone, zone); err != nil {
			return nil, nil, err
		}
	}
	for _, pair := range aliases {
		if err := record(pair[0], pair[1]); err != nil {
			return nil, nil, err
		}
	}
	return canonical, aliases, nil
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
	b.WriteString("// timezoneCatalogVersion is the IANA release the catalog was generated from.\n")
	fmt.Fprintf(&b, "const timezoneCatalogVersion = %q\n\n", m.Version)
	b.WriteString("// timezoneCanonicalNames lists every canonical catalog name.\n")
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
