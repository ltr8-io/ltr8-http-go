package httpfield_test

import (
	"regexp"
	"strings"
	"testing"
)

// listedLimits are the refusals that the hub's README lists under "The limits". This library has
// none, so a limit that the hub adds later fails the suite here and does not pass unheld.
func listedLimits(readme string) []string {
	_, section, ok := strings.Cut(readme, "\n## The limits\n")
	if !ok {
		return []string{"(no section The limits)"}
	}
	if i := strings.Index(section, "\n## "); i >= 0 {
		section = section[:i]
	}
	var limits []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| `max_length`") {
			break
		}
		if m := regexp.MustCompile("^\\| `([A-Za-z_]+)` \\|").FindStringSubmatch(line); m != nil {
			limits = append(limits, m[1])
		}
	}
	return limits
}

func assertNoLimits(t *testing.T, readme string) {
	t.Helper()
	if limits := listedLimits(readme); len(limits) != 0 {
		t.Errorf("the hub lists the limits %v, and the port has no limit kind mapped for them", limits)
	}
}
