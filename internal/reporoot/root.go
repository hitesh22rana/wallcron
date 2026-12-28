// Package reporoot locates the wallcron checkout for the generators.
package reporoot

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Find locates the module root by walking up from the working
// directory to the go.mod that declares the wallcron module.
func Find() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		contents, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && isWallcronModule(string(contents)) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("wallcron module root not found from working directory")
		}
		dir = parent
	}
}

func isWallcronModule(contents string) bool {
	for _, line := range strings.Split(contents, "\n") {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[0] != "module" {
			continue
		}
		path := fields[1]
		if strings.HasPrefix(path, `"`) {
			unquoted, err := strconv.Unquote(path)
			if err != nil {
				return false
			}
			path = unquoted
		}
		return path == "github.com/hitesh22rana/wallcron"
	}
	return false
}
