package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host/hosttest"
	"github.com/ArthurTab/boxray/internal/report"
)

type fake struct {
	collect func(context.Context) (collector.Result, error)
}

func (fake) Info() collector.Info {
	return collector.Info{Name: "fake", Summary: "A fake", Phase: collector.Service}
}

func (f fake) Collect(ctx context.Context, _ collector.Input) (collector.Result, error) {
	return f.collect(ctx)
}

// checkReport fails unless data is one document that matches the schema.
func checkReport(t *testing.T, data []byte) report.Report {
	t.Helper()
	raw, err := os.ReadFile("../../schema/boxray.v1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	var r report.Report
	if err := errors.Join(json.Unmarshal(data, &doc), json.Unmarshal(data, &r)); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, data)
	}
	if err := resolved.Validate(doc); err != nil {
		t.Errorf("does not match the schema: %v", err)
	}
	return r
}

func TestExitCodes(t *testing.T) {
	for _, tt := range []struct {
		args string
		want int
	}{
		{"", exitUsage},
		{"nope", exitUsage},
		{"help", exitOK},
		{"version", exitOK},
		{"version extra", exitUsage},
		{"collectors", exitOK},
		{"scan -h", exitOK},
		{"scan --nope", exitUsage},
		{"scan --sample -1s", exitUsage},
		{"scan --skip nope", exitUsage},
		{"scan --only docker", exitUsage}, // a base collector
		{"scan extra", exitUsage},
		{"scan --save ../x", exitUsage},
		{"scan --save pi -o x.json", exitUsage},
		{"machines nope", exitUsage},
		{"machines remove", exitUsage},
		{"scan --timeout -1s", exitUsage},
		{"scan --host=", exitUsage},
		{"scan --host -oProxyCommand=x", exitUsage},
		{"scan --host ssh://127.0.0.1:1", exitNoResult}, // nothing listens there
	} {
		if got := Run(t.Context(), strings.Fields(tt.args), io.Discard, io.Discard); got != tt.want {
			t.Errorf("%q: got %d, want %d", tt.args, got, tt.want)
		}
	}
}

func TestListCollectors(t *testing.T) {
	var out strings.Builder
	listCollectors(&out, []collector.Collector{fake{}})
	if want := "NAME  PHASE    SUMMARY\nfake  service  A fake\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

// The real command: a scan on Linux, a pointer to --host elsewhere.
func TestLocalScan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"scan", "-o", path}, &stdout, &stderr)
	if stdout.Len() != 0 {
		t.Errorf("stdout: %s", &stdout)
	}
	data, err := os.ReadFile(path)
	if runtime.GOOS != "linux" {
		if code != exitNoResult || !strings.Contains(stderr.String(), "--host") || err == nil {
			t.Errorf("code %d, file error %v, stderr: %s", code, err, &stderr)
		}
		return
	}
	if code != exitOK || err != nil {
		t.Fatalf("code %d, file error %v, stderr: %s", code, err, &stderr)
	}
	// What runs here is unknown: nothing in a container, a lot on a CI runner.
	if r := checkReport(t, data); len(r.Collectors) == 0 || r.Host.Name == "" || r.Host.Kernel == "" {
		t.Errorf("unexpected report: %+v", r)
	}
}

func TestScan(t *testing.T) {
	const old = "previous result"
	partial := func(context.Context) (collector.Result, error) {
		return collector.Result{Diagnostics: []collector.Diagnostic{
			{Level: collector.LevelWarning, Code: "parse_error", Message: "x:1"},
		}}, nil
	}
	hang := func(ctx context.Context) (collector.Result, error) {
		<-ctx.Done()
		return collector.Result{}, ctx.Err()
	}
	for _, tt := range []struct {
		name    string
		opts    options
		collect func(context.Context) (collector.Result, error)
		timeout time.Duration
		want    int
	}{
		{"partial", options{}, partial, time.Minute, exitOK},
		{"strict", options{strict: true}, partial, time.Minute, exitIncomplete},
		{"timeout", options{}, hang, 20 * time.Millisecond, exitNoResult},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.opts.output = filepath.Join(dir, "out.json")
			if err := os.WriteFile(tt.opts.output, []byte(old), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			h := hosttest.New(t, t.TempDir())
			ctx, cancel := context.WithTimeout(t.Context(), tt.timeout)
			defer cancel()
			if got := scan(ctx, tt.opts, h, []collector.Collector{fake{tt.collect}}, &stdout, &stderr); got != tt.want {
				t.Errorf("exit code %d, want %d: %s", got, tt.want, &stderr)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("temporary file left behind: %v", entries)
			}
			data, err := os.ReadFile(tt.opts.output)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == exitNoResult {
				if string(data) != old {
					t.Error("a failed scan changed the previous result")
				}
				return
			}
			if r := checkReport(t, data); len(r.Diagnostics) != 1 || r.Diagnostics[0].Collector != "fake" || r.Collectors[0].Status != "partial" {
				t.Errorf("unexpected report: %+v", r)
			}
			if st, _ := os.Stat(tt.opts.output); st.Mode().Perm() != 0o600 {
				t.Errorf("mode %v", st.Mode())
			}
			if !strings.Contains(stderr.String(), "0 nodes, 0 edges, 0 problems, 1 warnings, written to "+tt.opts.output) {
				t.Errorf("summary: %s", &stderr)
			}
		})
	}
}

func TestSkipAndOnly(t *testing.T) {
	for name, o := range map[string]options{
		"skip": {skip: []string{"fake"}},
		"only": {only: []string{"other"}},
		"both": {only: []string{"fake"}, skip: []string{"fake"}},
	} {
		var stdout bytes.Buffer
		c := fake{func(context.Context) (collector.Result, error) {
			t.Errorf("%s: a skipped collector ran", name)
			return collector.Result{}, nil
		}}
		if code := scan(t.Context(), o, hosttest.New(t, t.TempDir()), []collector.Collector{c}, &stdout, io.Discard); code != exitOK {
			t.Errorf("%s: exit code %d", name, code)
		}
		if r := checkReport(t, stdout.Bytes()); len(r.Collectors) != 1 || r.Collectors[0].Status != "skipped" {
			t.Errorf("%s: unexpected report: %+v", name, r.Collectors)
		}
	}
}

func TestSudoHint(t *testing.T) {
	for _, elevated := range []bool{false, true} {
		h := hosttest.New(t, t.TempDir())
		h.HostInfo.Elevated = elevated
		c := fake{func(context.Context) (collector.Result, error) { return collector.Result{}, fs.ErrPermission }}
		var stderr bytes.Buffer
		scan(t.Context(), options{}, h, []collector.Collector{c}, io.Discard, &stderr)
		if strings.Contains(stderr.String(), "--sudo") == elevated {
			t.Errorf("elevated %v: %s", elevated, &stderr)
		}
	}
}

func TestScanToStdout(t *testing.T) {
	for _, output := range []string{"", "-"} {
		var stdout bytes.Buffer
		if code := scan(t.Context(), options{output: output}, hosttest.New(t, t.TempDir()), nil, &stdout, io.Discard); code != exitOK {
			t.Errorf("%q: exit code %d", output, code)
		}
		checkReport(t, stdout.Bytes())
	}
}

func TestBadOutputStopsBeforeScanning(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/dev/null", link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, link, "/dev/null", filepath.Join(dir, "missing", "out.json")} {
		c := fake{func(context.Context) (collector.Result, error) {
			t.Errorf("%s: scanned anyway", path)
			return collector.Result{}, nil
		}}
		if code := scan(t.Context(), options{output: path}, hosttest.New(t, t.TempDir()), []collector.Collector{c}, io.Discard, io.Discard); code != exitNoResult {
			t.Errorf("%s: exit code %d", path, code)
		}
	}
}

type checked struct{ fake }

func (checked) Checks() []check.Check {
	return []check.Check{
		{Code: "stopped", Level: check.Critical, Message: "is stopped.", Fix: "Start it.", Node: func(_ *check.Machine, n check.Node) bool { return n.State == "failed" }},
		{Code: "crash", Level: check.Info, Message: "x", Fix: "x", Machine: func(*check.Machine) bool { panic("secret") }},
	}
}

func TestChecks(t *testing.T) {
	c := checked{fake{func(context.Context) (collector.Result, error) {
		return collector.Result{Facts: []fact.Fact{
			fact.Unit{Name: "stock.service", State: "failed"},
			fact.Unit{Name: "other.service", State: "running"},
		}}, nil
	}}}
	var stdout, stderr bytes.Buffer
	scan(t.Context(), options{}, hosttest.New(t, t.TempDir()), []collector.Collector{c}, &stdout, &stderr)
	r := checkReport(t, stdout.Bytes())
	if len(r.Problems) != 1 || r.Problems[0].Node != "unit:stock.service" || r.Problems[0].Collector != "fake" {
		t.Errorf("problems: %+v", r.Problems)
	}
	if len(r.Nodes) != 1 || r.Nodes[0].ID != "unit:stock.service" {
		t.Errorf("what has a problem must stay, and nothing else: %+v", r.Nodes)
	}
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "check_failed" || strings.Contains(stdout.String(), "secret") {
		t.Errorf("diagnostics: %+v", r.Diagnostics)
	}
}
