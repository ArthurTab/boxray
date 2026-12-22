package host

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"text/template"
)

// The filter runs on the target, inside docker, so that other labels never leave it.
func TestKeptLabels(t *testing.T) {
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"json":  func(v any) string { b, _ := json.Marshal(v); return string(b) },
		"split": strings.Split,
		"lower": strings.ToLower,
	}).Parse(keptLabels)
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{
		"coolify.managed": "true", "coolify.resourceName": "shop", "traefik.enable": "true",
		"coolify.resourceName.x": "BOXRAY_TEST_SECRET", "coolify.other": "BOXRAY_TEST_SECRET", "coolify": "BOXRAY_TEST_SECRET",
		"traefik.http.middlewares.a.basicauth.users": "BOXRAY_TEST_SECRET",
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, map[string]any{"Config": map[string]any{"Labels": labels}}); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v in %s", err, &out)
	}
	want := []string{"_", "coolify.managed", "coolify.resourceName", "traefik.enable"}
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}
