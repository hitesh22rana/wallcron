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
	inModuleBlock := false
	inOtherBlock := false
	blockPath := ""
	blockSeen := false
	for _, line := range strings.Split(contents, "\n") {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if inOtherBlock {
			if len(fields) == 1 && fields[0] == ")" {
				inOtherBlock = false
			}
			continue
		}
		if inModuleBlock {
			switch {
			case len(fields) == 0:
			case len(fields) == 1 && fields[0] == ")" && !blockSeen:
				// An empty module block is a no-op; keep scanning.
				inModuleBlock = false
			case len(fields) == 1 && fields[0] == ")":
				return isWallcronPath(blockPath)
			case len(fields) == 1 && !blockSeen:
				blockPath = fields[0]
				blockSeen = true
			default:
				return false
			}
			continue
		}
		if (len(fields) == 2 && fields[0] == "module" && fields[1] == "(") ||
			(len(fields) == 1 && fields[0] == "module(") {
			inModuleBlock = true
			blockPath = ""
			blockSeen = false
			continue
		}
		if len(fields) == 2 && fields[0] == "module" && fields[1] == "()" {
			// A single-line empty module block is also a no-op.
			continue
		}
		if (len(fields) == 2 && fields[1] == "(") ||
			(len(fields) == 1 && strings.HasSuffix(fields[0], "(")) {
			inOtherBlock = true
			continue
		}
		if len(fields) != 2 || fields[0] != "module" {
			continue
		}
		return isWallcronPath(fields[1])
	}
	return false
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
