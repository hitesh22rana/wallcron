package reporoot

import "testing"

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
