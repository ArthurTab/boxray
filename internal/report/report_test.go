package report

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func validate(t *testing.T, data []byte) error {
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
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return resolved.Validate(doc)
}

// The README tells newcomers to open them.
func TestExamples(t *testing.T) {
	for _, name := range []string{"homelab", "vps"} {
		data, err := os.ReadFile("../../examples/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := validate(t, data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// full is the example of .agents/docs/json-output.md, deliberately unsorted.
func full() Report {
	return Report{
		BoxrayVersion: "0.1.0",
		Scan: Scan{
			StartedAt:  time.Date(2027, 1, 10, 19, 0, 0, 0, time.FixedZone("CET", 3600)),
			DurationMS: 2140, Transport: "ssh", Elevated: true,
		},
		Host: Host{Name: "pi", OS: "debian", Kernel: "6.12.0", Arch: "arm64"},
		Nodes: []Node{
			{ID: "unit:caddy.service", Kind: "unit", Name: "caddy.service", State: "running"},
			{ID: "project:myapp", Kind: "project", Name: "myapp"},
			{
				ID: "container:docker/myapp-web-1", Kind: "container", Name: "myapp-web-1",
				Parent: "project:myapp", State: "running",
				Listens:    []Listen{{Address: "0.0.0.0", Port: 3000, Protocol: "tcp", Reach: "any", Firewall: "bypassed"}},
				Attributes: map[string]string{"image": "ghcr.io/acme/web:1.4"},
			},
			{ID: "domain:app.example.com", Kind: "domain", Name: "app.example.com"},
		},
		Edges: []Edge{
			{
				ID:   "unit:caddy.service|routes_to|container:docker/myapp-web-1",
				From: "unit:caddy.service", To: "container:docker/myapp-web-1",
				Kind: "routes_to", Confidence: "declared", Domains: []string{"app.example.com"},
				Evidence: []Evidence{{Collector: "caddy", Detail: "localhost:3000"}},
			},
			{
				ID:   "domain:app.example.com|served_by|unit:caddy.service",
				From: "domain:app.example.com", To: "unit:caddy.service",
				Kind: "served_by", Confidence: "declared",
				Evidence: []Evidence{{Collector: "caddy", Detail: "route"}},
			},
		},
		Firewalls: []Firewall{
			{Tool: "ufw", Family: "ipv6", Active: true, Incoming: "deny"},
			{
				Tool: "ufw", Family: "ipv4", Active: true, Incoming: "deny", BypassedBy: []string{"docker"},
				Rules: []FirewallRule{{Action: "allow", Protocol: "tcp", Ports: "22", From: "10.0.0.0/8"}},
			},
		},
		Problems: []Problem{
			{
				Code: "no_backup_seen", Level: "info", Collector: "backup",
				Message: "This machine has databases, and boxray sees nothing that makes backups of them.", Fix: "Schedule one.",
			},
			{
				Code: "port_bypasses_firewall", Level: "warning", Collector: "ufw", Node: "container:docker/myapp-web-1",
				Message: "is open to everyone.", Fix: "Publish the port on 127.0.0.1.",
			},
		},
		Collectors: []Collector{
			{Name: "socket", Status: "partial", DurationMS: 80},
			{Name: "caddy", Status: "ok", DurationMS: 35},
			{Name: "nginx", Status: "absent", DurationMS: 1},
		},
		Diagnostics: []Diagnostic{{
			Level: "warning", Code: "permission_denied", Collector: "socket",
			Message: "3 listeners have no known process; run with --sudo for a complete result",
		}},
		Pruned: 41,
	}
}

func TestGolden(t *testing.T) {
	empty := Report{
		BoxrayVersion: "0.1.0",
		Scan:          Scan{StartedAt: time.Date(2027, 1, 10, 18, 0, 0, 0, time.UTC), Transport: "local"},
		Host:          Host{Name: "pi", OS: "debian", Kernel: "6.12.0", Arch: "arm64"},
	}
	for name, r := range map[string]Report{"empty": empty, "full": full()} {
		t.Run(name, func(t *testing.T) {
			var got bytes.Buffer
			if err := Write(&got, r); err != nil {
				t.Fatal(err)
			}
			if err := validate(t, got.Bytes()); err != nil {
				t.Errorf("does not match the schema: %v", err)
			}
			golden := "testdata/" + name + ".json"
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
				t.Errorf("differs from %s:\n%s", golden, got.Bytes())
			}
		})
	}
}

// Guards against a schema, or a validator, that accepts anything.
func TestSchemaRejects(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, full()); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string][2]string{
		"unknown field":  {`"pruned"`, `"extra": 1, "pruned"`},
		"missing field":  {`"boxray_version": "0.1.0",`, ``},
		"unknown kind":   {`"kind": "domain"`, `"kind": "planet"`},
		"unknown level":  {`"level": "info"`, `"level": "meh"`},
		"unknown status": {`"status": "absent"`, `"status": "bored"`},
		"wrong type":     {`"port": 3000`, `"port": "3000"`},
		"port too large": {`"port": 3000`, `"port": 70000`},
		"null list":      {`"pruned"`, `"nodes": null, "pruned"`},
	} {
		if !strings.Contains(buf.String(), edit[0]) {
			t.Fatalf("%s: nothing to replace", name)
		}
		if validate(t, []byte(strings.Replace(buf.String(), edit[0], edit[1], 1))) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
