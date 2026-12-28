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
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module (\n\tgithub.com/hitesh22rana/wallcron\n)\n"), 0o600); err != nil {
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
		{"module (\n\t" + path + "\n)\n\ngo 1.23\n", true},
		{"module( // root\r\n\t\"" + path + "\" // root\r\n) // done\r\n", true},
		{"module (\n\texample.com/other\n)", false},
		{"module (\n\t" + path + "-other\n)", false},
		{"module (\n)", false},
		{"module (\n\t" + path + "\n", false},
		{"module (\n\t" + path + " extra\n)", false},
		{"module (\n\t" + path + "\n\t" + path + "\n)", false},
		{"module (\n\n\t// root\n\t" + path + "\n)", true},
		{"module (\n\t" + path + "\n) extra", false},
		{"module (\n)\nmodule " + path, true},
		{"module (\n)\nmodule example.com/other", false},
		{"module (\n)\nmodule (\n\t" + path + "\n)", true},
		{"require (\n\tmodule v1.0.0\n)\nmodule " + path, true},
		{"require (\n\tmodule " + path + "\n)\nmodule example.com/other", false},
		{"exclude(\n\tmodule v1.0.0\n)\nmodule (\n\t" + path + "\n)", true},
		{"module ()\nmodule " + path, true},
		{"module()\nmodule " + path, true},
		{"module ( )\nmodule " + path, true},
		{"module ()\nmodule example.com/other", false},
		{"module( )\nmodule " + path, true},
		{"require ()\nmodule " + path, true},
		{"go 1.23", false},
	} {
		if got := isWallcronModule(tc.contents); got != tc.want {
			t.Errorf("isWallcronModule(%q) = %v, want %v", tc.contents, got, tc.want)
		}
	}
}
