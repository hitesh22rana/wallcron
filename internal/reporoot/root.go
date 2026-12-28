// Package reporoot locates the wallcron checkout for the generators.
package reporoot

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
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
	// go.mod accepts only spaces, tabs and carriage returns within a line.
	const space = " \t\r"
	block := ""
	found := false
	for _, line := range strings.Split(contents, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.Trim(line, space)
		if line == "" {
			continue
		}

		directive := block
		if block == "" {
			i := strings.IndexAny(line, space+"(")
			if i < 0 {
				i = len(line)
			}
			directive = line[:i]
			line = strings.TrimLeft(line[i:], space)
			if directive == "" || strings.ContainsFunc(directive, unicode.IsSpace) {
				return false
			}
			if rest, ok := strings.CutPrefix(line, "("); ok {
				switch strings.TrimLeft(rest, space) {
				case "":
					block = directive
				case ")":
					// Empty blocks declare nothing.
				default:
					return false
				}
				continue
			}
		} else if line == ")" {
			block = ""
			continue
		}

		if directive == "module" {
			// A second declaration invalidates the first, even across blocks.
			if found || !isWallcronPath(line) {
				return false
			}
			found = true
		}
	}
	return found && block == ""
}

func isWallcronPath(path string) bool {
	if strings.HasPrefix(path, `"`) {
		unquoted, err := strconv.Unquote(path)
		if err != nil {
			return false
		}
		path = unquoted
	}
	return path == "github.com/hitesh22rana/wallcron"
}
