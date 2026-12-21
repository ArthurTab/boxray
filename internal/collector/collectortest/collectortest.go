// Package collectortest runs collectors against recorded fixtures.
package collectortest

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host/hosttest"
)

// Secret marks what must never appear in a result.
const Secret = "BOXRAY_TEST_SECRET"

var update = flag.Bool("update", false, "rewrite want.json in the fixtures")

type result struct {
	Status      collector.Status       `json:"status"`
	Facts       []map[string]fact.Fact `json:"facts"` // type name to value
	Diagnostics []collector.Diagnostic `json:"diagnostics"`
}

// Run checks c against each directory of testdata, as described in
// .agents/docs/testing.md. It goes through the real runner, so that want.json
// also records the status.
func Run(t *testing.T, c collector.Collector) {
	t.Helper()
	dirs, err := filepath.Glob("testdata/*/commands.json")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixture in testdata: %v", err)
	}
	for _, commands := range dirs {
		dir := filepath.Dir(commands)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			in := collector.Input{Host: hosttest.New(t, dir)}
			runs, err := collector.RunAll(t.Context(), in, []collector.Collector{c}, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			res := result{Status: runs[0].Status, Diagnostics: runs[0].Diagnostics}
			for _, f := range runs[0].Facts {
				res.Facts = append(res.Facts, map[string]fact.Fact{reflect.TypeOf(f).Name(): f})
			}
			var got bytes.Buffer
			enc := json.NewEncoder(&got)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(res); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got.String(), Secret) {
				t.Errorf("a secret reached the result:\n%s", &got)
			}
			golden := filepath.Join(dir, "want.json")
			if *update {
				if err := os.WriteFile(golden, got.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("differs from %s:\n%s", golden, &got)
			}
		})
	}
}
