// Package collectortest runs collectors against recorded fixtures.
package collectortest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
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

// known is a base collector that returns the facts of known.json, for service
// collectors to find in Input.Known.
type known struct {
	t   *testing.T
	dir string
}

func (known) Info() collector.Info { return collector.Info{Name: "known", Phase: collector.Base} }

func (k known) Collect(context.Context, collector.Input) (collector.Result, error) {
	var res collector.Result
	data, err := os.ReadFile(filepath.Join(k.dir, "known.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil // a base collector
	}
	var entries []map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(data, &entries)
	}
	if err != nil {
		k.t.Errorf("load known.json: %v", err)
	}
	for _, entry := range entries {
		for name, raw := range entry {
			var f fact.Fact
			switch name {
			case "Process":
				f = decode[fact.Process](k.t, raw)
			case "Container":
				f = decode[fact.Container](k.t, raw)
			case "Listener":
				f = decode[fact.Listener](k.t, raw)
			case "HostAddress":
				f = decode[fact.HostAddress](k.t, raw)
			case "Unit":
				f = decode[fact.Unit](k.t, raw)
			default:
				k.t.Errorf("known.json: add %s to collectortest", name)
				continue
			}
			res.Facts = append(res.Facts, f)
		}
	}
	return res, nil
}

func decode[T fact.Fact](t *testing.T, raw json.RawMessage) T {
	var f T
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Errorf("load known.json: %v", err)
	}
	return f
}

// Run checks c against each directory of testdata, as described in
// .agents/docs/testing.md. It goes through the real runner, so that want.json
// also records the status.
func Run(t *testing.T, c collector.Collector) {
	t.Helper()
	dirs, err := filepath.Glob("testdata/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixture in testdata: %v", err)
	}
	for _, dir := range dirs {
		if filepath.Base(dir) == "fuzz" {
			continue // the corpus of go test -fuzz
		}
		t.Run(filepath.Base(dir), func(t *testing.T) {
			in := collector.Input{Host: hosttest.New(t, dir)}
			runs, err := collector.RunAll(t.Context(), in, []collector.Collector{known{t, dir}, c}, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			res := result{Status: runs[1].Status, Diagnostics: runs[1].Diagnostics}
			for _, f := range runs[1].Facts {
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
