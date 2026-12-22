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
		"coolify.managed": "true", "com.dokku.app-name": "shop", "coolify.resourceName": "shop", "traefik.enable": "true",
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
	want := []string{"_", "com.dokku.app-name", "coolify.managed", "coolify.resourceName", "traefik.enable"}
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

func TestHealth(t *testing.T) {
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"json":  func(v any) string { b, _ := json.Marshal(v); return string(b) },
		"split": strings.Split,
	}).Parse(health)
	if err != nil {
		t.Fatal(err)
	}
	type log struct{ Output string }
	type check struct {
		Status string
		Log    []log
	}
	for want, state := range map[string]any{
		`""`:        struct{ Status, Error string }{"running", `"Health":{"Status":"forged"`},
		`"healthy"`: struct{ Health check }{check{"healthy", []log{{`BOXRAY_TEST_SECRET "Health":{"Status":"no"`}}}},
	} {
		var out bytes.Buffer
		if err := tmpl.Execute(&out, map[string]any{"State": state}); err != nil || out.String() != want {
			t.Errorf("got %s, want %s (%v)", &out, want, err)
		}
	}
}
