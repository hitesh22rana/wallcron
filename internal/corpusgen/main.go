// Command corpusgen regenerates testdata/corpus.json, the generated
// agreement corpus: fixed expression/timezone/anchor inputs with the
// canonical form and next occurrence computed by this library.
//
// The corpus carries metadata (schema version, canonical version,
// catalog version, generator and the offset-rule dataset note) and is
// reviewed on every regeneration: a diff means behavior, catalog or
// runtime rules changed, and must be explained, never auto-accepted.
// Hand-authored expectations live in testdata/semantics.json and are
// never overwritten by generated values.
//
// Usage: go run ./internal/corpusgen [-check]
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hitesh22rana/wallcron"
)

type corpusFile struct {
	SchemaVersion    int          `json:"schemaVersion"`
	CanonicalVersion string       `json:"canonicalVersion"`
	CatalogVersion   string       `json:"catalogVersion"`
	GeneratedBy      string       `json:"generatedBy"`
	OffsetRuleData   string       `json:"offsetRuleDataset"`
	Cases            []corpusCase `json:"cases"`
}

type corpusCase struct {
	Expression string `json:"expression"`
	Timezone   string `json:"timezone"`
	After      string `json:"after"`
	Canonical  string `json:"canonical,omitempty"`
	Next       string `json:"next,omitempty"`
	Error      string `json:"error,omitempty"`
}

// inputs are the fixed corpus inputs. Anchors are mostly in 2026 so
// runtime rule datasets agree across systems; a few historical and
// far-future anchors pin sub-minute offsets and the horizon.
var inputs = []struct{ expression, timezone, after string }{
	{"* * * * *", "UTC", "2026-01-01T00:00:00Z"},
	{"0 * * * *", "UTC", "2026-01-01T00:00:00Z"},
	{"0 0-23 * * *", "Asia/Kolkata", "2026-01-01T00:00:00Z"},
	{"30 9 * * MON-FRI", "Asia/Kolkata", "2026-01-02T00:00:00Z"},
	{"@daily", "America/New_York", "2026-01-01T12:00:00Z"},
	{"@hourly", "America/New_York", "2026-11-01T04:00:00Z"},
	{"30 1 * * *", "America/New_York", "2026-11-01T04:00:00Z"},
	{"*/5 1 * * *", "America/New_York", "2026-11-01T05:55:00Z"},
	{"0,*/5 1 * * *", "America/New_York", "2026-11-01T06:00:00Z"},
	{"*/5,0 1 * * *", "America/New_York", "2026-11-01T06:00:00Z"},
	{"30 2 * * *", "America/New_York", "2026-03-08T00:00:00Z"},
	{"0 0 */2 * MON", "UTC", "2026-01-01T00:00:00Z"},
	{"0 0 1-31/2 * MON", "UTC", "2026-01-01T00:00:00Z"},
	{"0 0 13 * FRI", "Europe/London", "2026-01-01T00:00:00Z"},
	{"0 0 29 2 *", "UTC", "2027-03-01T00:00:00Z"},
	{"0 0 29 2 */7", "UTC", "2088-02-29T00:00:00Z"},
	{"0 0 30 2 *", "UTC", "2026-01-01T00:00:00Z"},
	{"* * 31 4 *", "Asia/Kolkata", "2026-01-01T00:00:00Z"},
	{"* 2 1-7 10 */7", "Australia/Sydney", "2026-01-01T00:00:00Z"},
	{"0 3 1-7 10 */7", "Australia/Sydney", "2026-01-01T00:00:00Z"},
	{"30 2 1-7 4 */7", "Australia/Sydney", "2026-01-01T00:00:00Z"},
	{"45 1 * * *", "Australia/Lord_Howe", "2026-04-04T00:00:00Z"},
	{"15 2 * * *", "Australia/Lord_Howe", "2026-10-03T00:00:00Z"},
	{"15 3 * * *", "Pacific/Chatham", "2026-04-04T00:00:00Z"},
	{"0 0 * * *", "Pacific/Apia", "2011-12-29T12:00:00Z"},
	{"0 0 * * *", "Europe/Paris", "1890-01-01T00:00:00Z"},
	{"0 0 * * *", "Europe/Berlin", "2026-06-15T12:00:00Z"},
	{"30 0 * * *", "Asia/Beirut", "2026-03-28T00:00:00Z"},
	{"30 23 * * *", "America/Santiago", "2026-04-04T00:00:00Z"},
	{"0 2 * * *", "Antarctica/Troll", "2026-03-28T00:00:00Z"},
	{"30 2 * * *", "Africa/Casablanca", "2026-02-14T00:00:00Z"},
	{"* * * * *", "America/Goose_Bay", "1988-10-30T02:00:00Z"},
	{"0 0 * * 7", "UTC", "2026-01-01T00:00:00Z"},
	{"0 0 * * 5-7/2", "UTC", "2026-01-02T00:00:00Z"},
	{"2/15 * * * *", "UTC", "2026-01-01T00:02:00Z"},
	{"0 9-17/2 * * MON-FRI", "America/Chicago", "2026-01-02T23:00:00Z"},
	{"@weekly", "Pacific/Auckland", "2026-01-01T00:00:00Z"},
	{"@monthly", "Asia/Tokyo", "2026-01-15T00:00:00Z"},
	{"@yearly", "UTC", "2026-06-15T00:00:00Z"},
	{"0 0 1 1 *", "Pacific/Kiritimati", "2026-12-31T00:00:00Z"},
	{"0 0 * * *", "Etc/GMT+5", "2026-01-01T00:00:00Z"},
	{"0 0 * * *", "Africa/Accra", "2026-01-01T00:00:00Z"},
	{"15 3 * * *", "Asia/Kathmandu", "2026-01-01T00:00:00Z"},
	{"0 0 * * *", "America/St_Johns", "2026-01-01T00:00:00Z"},
	{"not a cron expression", "UTC", "2026-01-01T00:00:00Z"},
	{"0 9 * * *", "Mars/Olympus", "2026-01-01T00:00:00Z"},
	{"0 9 * * *", "Local", "2026-01-01T00:00:00Z"},
}

func main() {
	check := flag.Bool("check", false, "verify testdata/corpus.json is current; write nothing")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, "corpusgen:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	contents, err := generate()
	if err != nil {
		return err
	}
	path := filepath.Join(root, "testdata", "corpus.json")
	if check {
		existing, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(existing, contents) {
			return fmt.Errorf("testdata/corpus.json is stale; regenerate with go run ./internal/corpusgen and review the diff")
		}
		fmt.Println("corpus is current")
		return nil
	}
	if err := os.WriteFile(path, contents, 0o644); err != nil { //nolint:gosec // generated corpus is a committed repo file
		return err
	}
	fmt.Println("wrote", path)
	return nil
}

func generate() ([]byte, error) {
	file := corpusFile{
		SchemaVersion:    1,
		CanonicalVersion: "wc1",
		CatalogVersion:   wallcron.TimezoneCatalogVersion(),
		// No toolchain version here: -check compares bytes in CI, and
		// a stable patch bump must not make the corpus look stale.
		// Runtime rule differences still show up in the next values.
		GeneratedBy: "internal/corpusgen",
		OffsetRuleData: "runtime timezone database at generation time; " +
			"canonical values depend only on the catalog, next values also on runtime rules. " +
			"Review diffs on regeneration; a tzdata update changing results must be visible.",
	}
	for _, input := range inputs {
		after, err := time.Parse(time.RFC3339, input.after)
		if err != nil {
			return nil, err
		}
		c := corpusCase{Expression: input.expression, Timezone: input.timezone, After: input.after}
		schedule, err := wallcron.Parse(input.expression, input.timezone)
		if err != nil {
			c.Error = sentinelName(err)
			file.Cases = append(file.Cases, c)
			continue
		}
		c.Canonical = schedule.Canonical()
		next := schedule.Next(after)
		if next.IsZero() {
			c.Error = "ErrNoOccurrence"
		} else {
			c.Next = next.Format(time.RFC3339)
		}
		file.Cases = append(file.Cases, c)
	}
	contents, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(contents, '\n'), nil
}

func sentinelName(err error) string {
	switch {
	case errors.Is(err, wallcron.ErrInvalidExpression):
		return "ErrInvalidExpression"
	case errors.Is(err, wallcron.ErrInvalidTimezone):
		return "ErrInvalidTimezone"
	case errors.Is(err, wallcron.ErrTimezoneUnavailable):
		return "ErrTimezoneUnavailable"
	case errors.Is(err, wallcron.ErrNoOccurrence):
		return "ErrNoOccurrence"
	default:
		return "unknown"
	}
}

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
