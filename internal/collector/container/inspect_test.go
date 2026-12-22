package container

import (
	"testing"
)

func TestCleanRule(t *testing.T) {
	for rule, want := range map[string]string{
		"Host(`a`,`b`) && !(Header(`X`, `se)cret`) || Path(`/x`))": "Host(`a`,`b`) && !(Header() || Path(`/x`))",
		"Host(`a`) secret":   "",
		"Host(`a` && secret": "",
		"HostRegexp(\"a\")":  "HostRegexp()",
	} {
		if got := cleanRule(rule); got != want {
			t.Errorf("%s: got %q", rule, got)
		}
	}
}

func FuzzParseContainers(f *testing.F) {
	f.Add([]byte("{\"id\":\"a\",\"ports\":{\"80/tcp\":[{\"HostPort\":\"1\"}]},\"labels\":{\"_\":\"\"}}\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = parseContainers(data, "docker") })
}
