package reporoot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindSkipsLookalikeModule(t *testing.T) {
	original, wdErr := os.Getwd()
	if wdErr != nil {
		t.Fatal(wdErr)
	}
	child := filepath.Join(t.TempDir(), "nested")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(child); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Error(err)
		}
	})

	// TMPDIR may itself be inside a wallcron checkout.
	before, beforeErr := Find()
	if err := os.WriteFile("go.mod", []byte("module github.com/hitesh22rana/wallcron-other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(); got != before || (err == nil) != (beforeErr == nil) {
		t.Errorf("lookalike module changed Find() from (%q, %v) to (%q, %v)", before, beforeErr, got, err)
	}

	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/hitesh22rana/wallcron\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(); err != nil || got != root {
		t.Errorf("Find() = (%q, %v), want parent %q", got, err, root)
	}
}

func TestIsWallcronModule(t *testing.T) {
	const path = "github.com/hitesh22rana/wallcron"
	for _, tc := range []struct {
		contents string
		want     bool
	}{
		{"module " + path + "\n\ngo 1.23\n", true},
		{"// project\r\nmodule\t\"" + path + "\" // root\r\n", true},
		{"module " + path + "-other", false},
		{"module " + path + "/v2", false},
		{"// module " + path + "\nmodule example.com/other", false},
		{"module example.com/other // module " + path, false},
		{"module " + path + " extra", false},
		{"module \"" + path, false},
		{"go 1.23", false},
	} {
		if got := isWallcronModule(tc.contents); got != tc.want {
			t.Errorf("isWallcronModule(%q) = %v, want %v", tc.contents, got, tc.want)
		}
	}
}
