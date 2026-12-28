#!/bin/sh
# Verify the module archive contents before tagging a release.
#
# Builds the module zip the way the Go module proxy would (with
# golang.org/x/mod/zip, the same library the proxy uses) from the
# tracked files, for a candidate version, and asserts the manifest,
# fixtures and corpus are included. No tag is created or required.
# Run this before tagging; after tagging, verify the proxy archive
# and pkg.go.dev as well.
#
# Usage: scripts/verify-module-archive.sh [version]   (default v0.1.0)
set -eu

version="${1:-v0.1.0}"
root="$(git rev-parse --show-toplevel)"
cd "$root"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Tracked files only: untracked build artifacts must not leak into the
# archive, and symlinks (CLAUDE.md) are omitted by the module zip
# format, which this check makes visible rather than surprising.
git ls-files > "$tmp/files.txt"

cat > "$tmp/go.mod" <<'GOMOD'
module archivecheck

go 1.23

require golang.org/x/mod v0.27.0
GOMOD

cat > "$tmp/main.go" <<'GOSRC'
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/module"
	modzip "golang.org/x/mod/zip"
)

type trackedFile struct{ path, full string }

func (f trackedFile) Path() string                 { return f.path }
func (f trackedFile) Lstat() (os.FileInfo, error)  { return os.Lstat(f.full) }
func (f trackedFile) Open() (io.ReadCloser, error) { return os.Open(f.full) }

func main() {
	root, version, listPath := os.Args[1], os.Args[2], os.Args[3]
	contents, err := os.ReadFile(listPath)
	if err != nil {
		fatal(err)
	}
	var files []modzip.File
	for _, line := range strings.Split(strings.TrimSpace(string(contents)), "\n") {
		if line == "" {
			continue
		}
		files = append(files, trackedFile{line, filepath.Join(root, filepath.FromSlash(line))})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path() < files[j].Path() })

	const modulePath = "github.com/hitesh22rana/wallcron"
	var buf bytes.Buffer
	if err := modzip.Create(&buf, module.Version{Path: modulePath, Version: version}, files); err != nil {
		fatal(fmt.Errorf("create module zip: %w", err))
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		fatal(err)
	}
	prefix := modulePath + "@" + version + "/"
	present := make(map[string]bool)
	for _, f := range zr.File {
		name := strings.TrimPrefix(f.Name, prefix)
		present[name] = true
		fmt.Println(name)
	}
	required := []string{
		"go.mod", "README.md", "LICENSE", "CHANGELOG.md",
		"wallcron.go", "parse.go", "occurrence.go", "canonical.go",
		"timezone.go", "timezone_tables.go", "errors.go",
		"data/timezones.json",
		"testdata/semantics.json", "testdata/corpus.json",
	}
	var missing []string
	for _, name := range required {
		if !present[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		fatal(fmt.Errorf("module archive missing required files: %s", strings.Join(missing, ", ")))
	}
	for name := range present {
		if strings.HasSuffix(name, ".out") || strings.HasPrefix(name, ".git/") || strings.HasPrefix(name, ".bin/") {
			fatal(fmt.Errorf("module archive contains forbidden file: %s", name))
		}
	}
	fmt.Printf("module archive OK: %d files, %d bytes, version %s (pre-tag simulation, no tag created)\n",
		len(zr.File), buf.Len(), version)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "verify-module-archive:", err)
	os.Exit(1)
}
GOSRC

cd "$tmp"
go mod tidy -e >/dev/null 2>&1 || true
go run . "$root" "$version" "$tmp/files.txt"
