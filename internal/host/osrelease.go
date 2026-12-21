package host

import "strings"

// parseOSRelease returns the ID field of an os-release file. The specification
// says to assume "linux" when it is missing.
func parseOSRelease(data []byte) string {
	id := ""
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ID="); ok {
			id = strings.Trim(v, `"'`) // the last assignment wins, as in a shell
		}
	}
	if id == "" {
		return "linux"
	}
	return id
}
