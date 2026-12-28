// Package tzmanifest defines the committed timezone catalog manifest
// and the invariants every reader must enforce before trusting it.
package tzmanifest

import (
	"fmt"
	"strings"

	"github.com/hitesh22rana/wallcron/internal/strictjson"
)

// MaxTimezoneLength mirrors wallcron.MaxTimezoneLength. It is repeated
// here so this internal package does not import the core package.
const MaxTimezoneLength = 64

// Manifest is data/timezones.json.
type Manifest struct {
	Version   string      `json:"version"`
	Profile   Profile     `json:"profile"`
	Canonical []string    `json:"canonical"`
	Aliases   [][2]string `json:"aliases"`
}

// Profile records how the catalog was generated from an IANA release.
type Profile struct {
	Source        string   `json:"source"`
	Files         []string `json:"files"`
	ExcludedFiles []string `json:"excludedFiles"`
	Zic           string   `json:"zic"`
	Notes         string   `json:"notes"`
}

// Parse decodes a manifest strictly and validates the catalog
// invariants: unknown, duplicate and case-variant fields and trailing
// data are errors, required values are present and meaningful,
// canonical names are distinct and sorted lexicographically (the
// order Timezones promises), alias names are sorted and do not
// collide with any other catalog name, and every alias target is a
// canonical name.
// Without the membership and distinctness checks, a malformed
// manifest could lose a supported timezone or make canonicalization
// non-idempotent while every count pin still passed.
func Parse(contents []byte) (Manifest, error) {
	var manifest Manifest
	if err := strictjson.Decode(contents, &manifest); err != nil {
		return Manifest{}, err
	}
	if err := Validate(&manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// Validate enforces the catalog invariants on a decoded or generated
// manifest.
func Validate(manifest *Manifest) error {
	if err := requireToken("version", manifest.Version); err != nil {
		return err
	}
	if len(manifest.Canonical) == 0 {
		return fmt.Errorf("manifest canonical zones are empty")
	}
	canonical := make(map[string]bool, len(manifest.Canonical))
	// Resolution is case-insensitive, so names differing only by case
	// would denote two identities through one lookup key.
	byLower := make(map[string]string, len(manifest.Canonical)+len(manifest.Aliases))
	for i, name := range manifest.Canonical {
		if err := requireName(fmt.Sprintf("canonical zone %d", i), name); err != nil {
			return err
		}
		if canonical[name] {
			return fmt.Errorf("manifest duplicate canonical timezone %q", name)
		}
		if i > 0 && name < manifest.Canonical[i-1] {
			return fmt.Errorf("manifest canonical timezones are not sorted: %q after %q", name, manifest.Canonical[i-1])
		}
		canonical[name] = true
		lower := strings.ToLower(name)
		if previous, ok := byLower[lower]; ok {
			return fmt.Errorf("manifest canonical timezone %q collides with %q ignoring case", name, previous)
		}
		byLower[lower] = name
	}
	if len(manifest.Aliases) == 0 {
		return fmt.Errorf("manifest aliases are empty")
	}
	for i, pair := range manifest.Aliases {
		name, target := pair[0], pair[1]
		if err := requireName(fmt.Sprintf("alias %d name", i), name); err != nil {
			return err
		}
		if err := requireName(fmt.Sprintf("alias %d (%q) target", i, name), target); err != nil {
			return err
		}
		if !canonical[target] {
			return fmt.Errorf("manifest alias %q has noncanonical target %q", name, target)
		}
		if i > 0 && name < manifest.Aliases[i-1][0] {
			return fmt.Errorf("manifest aliases are not sorted: %q after %q", name, manifest.Aliases[i-1][0])
		}
		lower := strings.ToLower(name)
		if previous, ok := byLower[lower]; ok {
			return fmt.Errorf("manifest alias %q collides with catalog name %q ignoring case", name, previous)
		}
		byLower[lower] = name
	}
	for _, field := range []struct{ name, value string }{
		{"source", manifest.Profile.Source},
		{"zic", manifest.Profile.Zic},
		{"notes", manifest.Profile.Notes},
	} {
		if strings.TrimSpace(field.value) == "" || strings.TrimSpace(field.value) != field.value {
			return fmt.Errorf("manifest profile %s is empty or padded with whitespace: %q", field.name, field.value)
		}
	}
	files, err := requireFileList("profile files", manifest.Profile.Files)
	if err != nil {
		return err
	}
	excluded, err := requireFileList("profile excluded files", manifest.Profile.ExcludedFiles)
	if err != nil {
		return err
	}
	for name := range files {
		if excluded[name] {
			return fmt.Errorf("manifest profile file %q is both included and excluded", name)
		}
	}
	return nil
}

func requireToken(field, value string) error {
	if value == "" || strings.TrimSpace(value) != value {
		return fmt.Errorf("manifest %s is empty or padded with whitespace: %q", field, value)
	}
	return nil
}

// requireName enforces the catalog name shape the runtime accepts:
// IANA names use only letters, digits, slash, underscore, plus and
// hyphen, with no empty or dot segments, no posix or right directory
// prefix, and no host-dependent name. Anything else would render a
// catalog entry no schedule can ever resolve.
func requireName(field, name string) error {
	if err := requireToken(field, name); err != nil {
		return err
	}
	if len(name) > MaxTimezoneLength {
		return fmt.Errorf("manifest %s exceeds the timezone length bound: %q", field, name)
	}
	for _, r := range name {
		if r != '/' && r != '_' && r != '+' && r != '-' &&
			(r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return fmt.Errorf("manifest %s is not an IANA timezone name: %q", field, name)
		}
	}
	segments := strings.Split(name, "/")
	if strings.EqualFold(segments[0], "posix") || strings.EqualFold(segments[0], "right") {
		return fmt.Errorf("manifest %s is not an IANA timezone name: %q", field, name)
	}
	for _, segment := range segments {
		if segment == "" {
			return fmt.Errorf("manifest %s is not an IANA timezone name: %q", field, name)
		}
	}
	switch strings.ToLower(name) {
	case "factory", "local", "localtime", "posixrules":
		return fmt.Errorf("manifest %s is a host-dependent timezone: %q", field, name)
	}
	return nil
}

func requireFileList(field string, names []string) (map[string]bool, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("manifest %s are empty", field)
	}
	seen := make(map[string]bool, len(names))
	for i, name := range names {
		if err := requireToken(fmt.Sprintf("%s %d", field, i), name); err != nil {
			return nil, err
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			return nil, fmt.Errorf("manifest %s has duplicate %q", field, name)
		}
		seen[lower] = true
	}
	return seen, nil
}
