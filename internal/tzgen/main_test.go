package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeRelease builds a minimal IANA release directory for the catalog
// profile: every profile file exists, with a few Zone and Link lines.
func writeRelease(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"version":      "2099a\n",
		"africa":       "Zone Africa/Abidjan 0 - GMT\nLink Africa/Abidjan Africa/Accra\n",
		"etcetera":     "Zone Etc/UTC 0 - UTC\nZone Etc/GMT 0 - GMT\n",
		"factory":      "Zone Factory 0 - -00\n",
		"backward":     "Link Etc/UTC UTC\nLink Africa/Accra Africa/Timbuktu\n",
		"antarctica":   "# none\n",
		"asia":         "Zone Asia/Kolkata 5:30 - IST\nLink Asia/Kolkata Asia/Calcutta\n",
		"australasia":  "# none\n",
		"europe":       "# none\n",
		"northamerica": "# none\n",
		"southamerica": "# none\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestGenerate(t *testing.T) {
	m, err := generate(writeRelease(t, nil))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if m.Version != "2099a" {
		t.Errorf("version = %q, want 2099a", m.Version)
	}
	wantCanonical := []string{"Africa/Abidjan", "Asia/Kolkata", "UTC"}
	if strings.Join(m.Canonical, ",") != strings.Join(wantCanonical, ",") {
		t.Errorf("canonical = %v, want %v", m.Canonical, wantCanonical)
	}
	aliases := make(map[string]string)
	for _, pair := range m.Aliases {
		aliases[pair[0]] = pair[1]
	}
	for alias, want := range map[string]string{
		"Africa/Accra":    "Africa/Abidjan",
		"Africa/Timbuktu": "Africa/Abidjan", // chain through Accra
		"Asia/Calcutta":   "Asia/Kolkata",
		"Etc/UTC":         "UTC",
		"Etc/GMT":         "UTC",
	} {
		if got := aliases[alias]; got != want {
			t.Errorf("alias %s = %q, want %q", alias, got, want)
		}
	}
	if _, ok := aliases["UTC"]; ok {
		t.Errorf("UTC link to itself should drop out of aliases")
	}
	if _, ok := aliases["Factory"]; ok {
		t.Errorf("Factory must not be in the catalog")
	}
	manifestJSON, err := renderManifest(&m)
	if err != nil {
		t.Fatalf("renderManifest: %v", err)
	}
	if !strings.Contains(string(manifestJSON), `"version": "2099a"`) {
		t.Errorf("manifest missing version:\n%s", manifestJSON)
	}
	tables := string(renderTables(&m))
	if !strings.Contains(tables, `const timezoneCatalogVersion = "2099a"`) {
		t.Errorf("tables missing version const:\n%s", tables)
	}
}

func TestGenerateRejects(t *testing.T) {
	for name, extra := range map[string]map[string]string{
		"empty version":   {"version": "\n"},
		"duplicate zone":  {"asia": "Zone Asia/Kolkata 5:30 - IST\nZone Asia/Kolkata 5:30 - IST\n"},
		"duplicate link":  {"backward": "Link Etc/UTC UTC\nLink Etc/GMT UTC\n"},
		"zone and link":   {"backward": "Link Asia/Kolkata Africa/Abidjan\n"},
		"alias cycle":     {"backward": "Link Africa/Timbuktu Africa/Accra\n"},
		"unknown target":  {"backward": "Link Mars/Olympus Africa/Accra\n"},
		"host target":     {"backward": "Link Factory Africa/Accra\n"},
		"missing factory": {"factory": "# none\n"},
		"missing etc utc": {"etcetera": "Zone Etc/GMT 0 - GMT\n"},
		"empty segment":   {"asia": "Zone Asia//Bad 0 - ABC\n"},
		"malformed zone":  {"asia": "Zone\n"},
		"malformed link":  {"backward": "Link Etc/UTC\n"},
		"lowercase clash": {"asia": "Zone Asia/Kolkata 5:30 - IST\nZone ASIA/KOLKATA 5:30 - IST\n"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := generate(writeRelease(t, extra)); err == nil {
				t.Errorf("generate succeeded, want error")
			}
		})
	}
	if _, err := generate(t.TempDir()); err == nil {
		t.Errorf("generate(empty dir) succeeded, want error")
	}
}

func TestParseManifestStrictDecoding(t *testing.T) {
	valid := `{"version":"2099a","profile":{"source":"s","files":["africa"],"excludedFiles":["backzone"],"zic":"z","notes":"n"},` +
		`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"],"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]}`
	m, err := parseManifest([]byte(valid))
	if err != nil {
		t.Fatalf("parseManifest(valid): %v", err)
	}
	if m.Version != "2099a" || len(m.Canonical) != 3 || m.Profile.Source != "s" || m.Profile.Zic != "z" {
		t.Errorf("parseManifest(valid) = %+v, want version 2099a, three canonical zones, profile intact", m)
	}
	mutate := func(old, replacement string) string {
		return strings.Replace(valid, old, replacement, 1)
	}
	for name, contents := range map[string]string{
		"unknown field":       mutate(`"version":"2099a"`, `"version":"2099a","status":"deferred"`),
		"unknown profile":     mutate(`"source":"s"`, `"source":"s","status":"deferred"`),
		"duplicate field":     mutate(`"version":"2099a"`, `"version":"2099a","version":"2099a"`),
		"case-variant field":  mutate(`"version":"2099a"`, `"Version":"2099a"`),
		"case-variant nested": mutate(`"source":"s"`, `"Source":"s"`),
		"trailing brace":      valid + `}`,
		"trailing value":      valid + ` {"version":"2099a"}`,
		"alias pair short":    mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra"]`),
		"alias pair long":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Africa/Abidjan","extra"]`),
		"null alias pair":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `null`),
		"top-level null":      `null`,
		// Semantic cases mutate an otherwise valid manifest, so each
		// one isolates the guard it pins.
		"null version":            mutate(`"version":"2099a"`, `"version":null`),
		"empty version":           mutate(`"version":"2099a"`, `"version":""`),
		"missing version":         mutate(`"version":"2099a",`, ``),
		"null canonical":          mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"]`, `"canonical":null`),
		"empty canonical":         mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"]`, `"canonical":[]`),
		"missing canonical":       mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"],`, ``),
		"null canonical element":  mutate(`"canonical":["Africa/Abidjan"`, `"canonical":[null,"Africa/Abidjan"`),
		"empty canonical element": mutate(`"canonical":["Africa/Abidjan"`, `"canonical":["","Africa/Abidjan"`),
		"null alias name":         mutate(`["Africa/Accra","Africa/Abidjan"]`, `[null,"Africa/Abidjan"]`),
		"null alias target":       mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra",null]`),
		"null alias elements":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `[null,null]`),
		"empty alias name":        mutate(`["Africa/Accra","Africa/Abidjan"]`, `["","Africa/Abidjan"]`),
		"empty alias target":      mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra",""]`),
		"null profile":            mutate(`"profile":{"source":"s","files":["africa"],"excludedFiles":["backzone"],"zic":"z","notes":"n"}`, `"profile":null`),
		"null profile source":     mutate(`"source":"s"`, `"source":null`),
		"empty profile source":    mutate(`"source":"s"`, `"source":""`),
		"null profile zic":        mutate(`"zic":"z"`, `"zic":null`),
		"empty profile zic":       mutate(`"zic":"z"`, `"zic":""`),
		"null profile notes":      mutate(`"notes":"n"`, `"notes":null`),
		"empty profile notes":     mutate(`"notes":"n"`, `"notes":""`),
		"null profile file":       mutate(`"files":["africa"]`, `"files":[null]`),
		"empty profile file":      mutate(`"files":["africa"]`, `"files":[""]`),
		"null excluded file":      mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[null]`),
		"empty excluded file":     mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[""]`),
		"duplicate canonical":     mutate(`"Africa/Abidjan","Asia/Kolkata"`, `"Africa/Abidjan","Africa/Abidjan","Asia/Kolkata"`),
		"unknown alias target":    mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Africa/Missing"]`),
		"alias to alias target":   mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Asia/Calcutta"]`),
		"whitespace alias target": mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","   "]`),
		"empty aliases":           mutate(`"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `"aliases":[]`),
		"null aliases":            mutate(`"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `"aliases":null`),
		"empty files":             mutate(`"files":["africa"]`, `"files":[]`),
		"null files":              mutate(`"files":["africa"]`, `"files":null`),
		"empty excluded files":    mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[]`),
		"null excluded files":     mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":null`),
	} {
		if _, err := parseManifest([]byte(contents)); err == nil {
			t.Errorf("parseManifest with %s succeeded, want error", name)
		}
	}
}
