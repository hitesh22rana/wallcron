// Package reporoot locates the wallcron checkout for the generators.
package reporoot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Find finds the module root by walking up from the working
// directory to the go.mod that declares the wallcron module.
func Find() (string, error) {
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
