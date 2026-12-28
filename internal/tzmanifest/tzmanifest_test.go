package tzmanifest

import (
	"strings"
	"testing"
)

const validManifest = `{"version":"2099a","profile":{"source":"s","files":["africa"],"excludedFiles":["backzone"],"zic":"z","notes":"n"},` +
	`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"],"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]}`

func TestParseValid(t *testing.T) {
	manifest, err := Parse([]byte(validManifest))
	if err != nil {
		t.Fatalf("Parse(valid): %v", err)
	}
	if manifest.Version != "2099a" || len(manifest.Canonical) != 3 || len(manifest.Aliases) != 2 {
		t.Errorf("Parse(valid) = %+v", manifest)
	}
}

// Invalid canonical entries are inserted at their sorted position
// and preserve every alias target, so each case isolates one guard
// instead of also tripping the sortedness check.
func TestParseRejects(t *testing.T) {
	mutate := func(old, replacement string) string {
		if !strings.Contains(validManifest, old) {
			t.Fatalf("valid manifest does not contain %q", old)
		}
		return strings.Replace(validManifest, old, replacement, 1)
	}
	for name, contents := range map[string]string{
		"unknown field":        mutate(`"version":"2099a"`, `"version":"2099a","status":"deferred"`),
		"unknown profile":      mutate(`"source":"s"`, `"source":"s","status":"deferred"`),
		"duplicate field":      mutate(`"version":"2099a"`, `"version":"2099a","version":"2099a"`),
		"case-variant field":   mutate(`"version":"2099a"`, `"Version":"2099a"`),
		"case-variant nested":  mutate(`"source":"s"`, `"Source":"s"`),
		"trailing brace":       validManifest + `}`,
		"trailing bracket":     validManifest + `]`,
		"trailing value":       validManifest + ` {"version":"2099a"}`,
		"alias pair short":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra"]`),
		"alias pair long":      mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Africa/Abidjan","extra"]`),
		"null alias pair":      mutate(`["Africa/Accra","Africa/Abidjan"]`, `null`),
		"top-level null":       `null`,
		"null version":         mutate(`"version":"2099a"`, `"version":null`),
		"empty version":        mutate(`"version":"2099a"`, `"version":""`),
		"whitespace version":   mutate(`"version":"2099a"`, `"version":"   "`),
		"padded version":       mutate(`"version":"2099a"`, `"version":" 2099a"`),
		"missing version":      mutate(`"version":"2099a",`, ``),
		"null canonical":       mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"]`, `"canonical":null`),
		"empty canonical":      mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"]`, `"canonical":[]`),
		"missing canonical":    mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"],`, ``),
		"null canonical name":  mutate(`"canonical":["Africa/Abidjan"`, `"canonical":[null,"Africa/Abidjan"`),
		"empty canonical name": mutate(`"canonical":["Africa/Abidjan"`, `"canonical":["","Africa/Abidjan"`),
		"padded canonical":     mutate(`"canonical":["Africa/Abidjan"`, `"canonical":[" Asia/Kolkata","Africa/Abidjan"`),
		"duplicate canonical":  mutate(`"Africa/Abidjan","Asia/Kolkata"`, `"Africa/Abidjan","Africa/Abidjan","Asia/Kolkata"`),
		"canonical case clash": mutate(`"UTC"]`, `"UTC","africa/abidjan"]`),
		"long canonical": mutate(`"UTC"]`,
			`"Europe/`+strings.Repeat("A", MaxTimezoneLength+1-len("Europe/"))+`","UTC"]`),
		"null aliases":    mutate(`"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `"aliases":null`),
		"empty aliases":   mutate(`"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `"aliases":[]`),
		"missing aliases": mutate(`,"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, ``),
		"null alias name": mutate(`["Africa/Accra","Africa/Abidjan"]`, `[null,"Africa/Abidjan"]`),
		"empty alias name": mutate(`["Africa/Accra","Africa/Abidjan"]`,
			`["","Africa/Abidjan"]`),
		"null alias target":  mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra",null]`),
		"empty alias target": mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra",""]`),
		"unknown target":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Africa/Missing"]`),
		"alias target":       mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Asia/Calcutta"]`),
		"whitespace target":  mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","   "]`),
		"duplicate alias": mutate(`["Asia/Calcutta","Asia/Kolkata"]`,
			`["Africa/Accra","Asia/Kolkata"]`),
		"alias case clash": mutate(`["Asia/Calcutta","Asia/Kolkata"]`,
			`["africa/accra","Asia/Kolkata"]`),
		"alias is canonical": mutate(`["Asia/Calcutta","Asia/Kolkata"]`,
			`["UTC","Asia/Kolkata"]`),
		"self alias": mutate(`["Asia/Calcutta","Asia/Kolkata"]`,
			`["Asia/Kolkata","Asia/Kolkata"]`),
		"long alias": mutate(`["Africa/Accra","Africa/Abidjan"]`,
			`["`+strings.Repeat("A", MaxTimezoneLength+1)+`","Africa/Abidjan"]`),
		"null profile": mutate(`"profile":{"source":"s","files":["africa"],"excludedFiles":["backzone"],"zic":"z","notes":"n"}`,
			`"profile":null`),
		"whitespace source":     mutate(`"source":"s"`, `"source":"   "`),
		"empty zic":             mutate(`"zic":"z"`, `"zic":""`),
		"whitespace notes":      mutate(`"notes":"n"`, `"notes":"  "`),
		"null files":            mutate(`"files":["africa"]`, `"files":null`),
		"empty files":           mutate(`"files":["africa"]`, `"files":[]`),
		"missing files":         mutate(`"files":["africa"],`, ``),
		"null file":             mutate(`"files":["africa"]`, `"files":[null]`),
		"duplicate file":        mutate(`"files":["africa"]`, `"files":["africa","AFRICA"]`),
		"null excluded files":   mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":null`),
		"empty excluded files":  mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[]`),
		"missing excluded":      mutate(`"excludedFiles":["backzone"],`, ``),
		"empty excluded file":   mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[""]`),
		"file also excluded":    mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":["africa"]`),
		"space canonical":       mutate(`"UTC"]`, `"UT C","UTC"]`),
		"control canonical":     mutate(`"UTC"]`, `"UT\u0001C","UTC"]`),
		"unicode canonical":     mutate(`"UTC"]`, `"UTC","\u00dcTC"]`),
		"dot canonical":         mutate(`"UTC"]`, `"UT.C","UTC"]`),
		"leading slash":         mutate(`"canonical":["Africa/Abidjan"`, `"canonical":["/UTC","Africa/Abidjan"`),
		"empty segment":         mutate(`"UTC"]`, `"Etc//UTC","UTC"]`),
		"trailing slash":        mutate(`"UTC"]`, `"UTC","UTC/"]`),
		"host canonical":        mutate(`"UTC"]`, `"Factory","UTC"]`),
		"space alias":           mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["Asia/ Calcutta","Asia/Kolkata"]`),
		"host alias":            mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["Local","Asia/Kolkata"]`),
		"posix alias":           mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["posix/Asia/Kolkata","Asia/Kolkata"]`),
		"right alias":           mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["right/Asia/Kolkata","Asia/Kolkata"]`),
		"case-variant target":   mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","africa/abidjan"]`),
		"padded profile notes":  mutate(`"notes":"n"`, `"notes":" n"`),
		"uppercase host":        mutate(`"UTC"]`, `"FACTORY","UTC"]`),
		"uppercase posix":       mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["POSIX/UTC","Asia/Kolkata"]`),
		"bare posix":            mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["posix","Asia/Kolkata"]`),
		"bare right":            mutate(`["Asia/Calcutta","Asia/Kolkata"]`, `["right","Asia/Kolkata"]`),
		"padded profile source": mutate(`"source":"s"`, `"source":" s"`),
		"padded profile zic":    mutate(`"zic":"z"`, `"zic":"z "`),
		"duplicate excluded":    mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":["backzone","BACKZONE"]`),
		"unsorted canonical":    mutate(`"Africa/Abidjan","Asia/Kolkata"`, `"Asia/Kolkata","Africa/Abidjan"`),
		"unsorted aliases":      mutate(`[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `[["Asia/Calcutta","Asia/Kolkata"],["Africa/Accra","Africa/Abidjan"]]`),
		// Later inversions: the first pair is ordered, so a validator
		// checking only that pair would accept these.
		"unsorted canonical later": mutate(`"Asia/Kolkata","UTC"]`, `"UTC","Asia/Kolkata"]`),
		"unsorted aliases later": mutate(`[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`,
			`[["Africa/Accra","Africa/Abidjan"],["US/Eastern","UTC"],["Asia/Calcutta","Asia/Kolkata"]]`),
	} {
		if _, err := Parse([]byte(contents)); err == nil {
			t.Errorf("Parse with %s succeeded, want error", name)
		}
	}
}

func TestParseAcceptsMaxLengthName(t *testing.T) {
	name := "Asia/" + strings.Repeat("A", MaxTimezoneLength-len("Asia/"))
	contents := strings.Replace(validManifest, `"Asia/Kolkata"`, `"`+name+`"`, 1)
	contents = strings.Replace(contents, `["Asia/Calcutta","Asia/Kolkata"]`,
		`["Asia/Calcutta","`+name+`"]`, 1)
	if _, err := Parse([]byte(contents)); err != nil {
		t.Fatalf("Parse with %d-byte canonical name: %v", MaxTimezoneLength, err)
	}
}
