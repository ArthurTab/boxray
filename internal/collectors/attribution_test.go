//go:build e2e

package collectors

import (
	"os"
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// TestAttribution is the check of roadmap step 3: with privileges, every
// listening port of a real machine belongs to a process, a unit or a container.
//
//	BOXRAY_HOST=user@pi go test -tags e2e -run Attribution -v ./internal/collectors
//
// Without BOXRAY_HOST it looks at this machine.
func TestAttribution(t *testing.T) {
	opts := host.Options{Sudo: true, Stderr: os.Stderr}
	var h host.Host
	if destination := os.Getenv("BOXRAY_HOST"); destination != "" {
		s, err := host.NewSSH(t.Context(), destination, opts)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		h = s
	} else {
		l, err := host.NewLocal(t.Context(), opts)
		if err != nil {
			t.Fatal(err)
		}
		h = l
	}
	runs, err := collector.RunAll(t.Context(), collector.Input{Host: h}, All(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	processes := map[int]fact.Process{}
	containers := map[string]string{}
	var listeners []fact.Listener
	for _, r := range runs {
		t.Logf("%s: %s, %d facts in %v %+v", r.Name, r.Status, len(r.Facts), r.Duration.Round(time.Millisecond), r.Diagnostics)
		for _, f := range r.Facts {
			switch f := f.(type) {
			case fact.Process:
				processes[f.PID] = f
			case fact.Container:
				containers[f.ID] = f.Name
			case fact.Listener:
				listeners = append(listeners, f)
			}
		}
	}
	if len(listeners) == 0 {
		t.Error("no listener found")
	}
	for _, l := range listeners {
		if v := l.Endpoint.Vantage; v != "" && containers[v] == "" {
			t.Errorf("%s %+v is inside an unknown container", l.Protocol, l.Endpoint)
		}
		p, ok := processes[l.PID]
		if !ok {
			t.Errorf("%s %+v has no known owner (PID %d)", l.Protocol, l.Endpoint, l.PID)
			continue
		}
		if p.ContainerID != "" && containers[p.ContainerID] == "" {
			t.Errorf("%s %+v belongs to an unknown container %s", l.Protocol, l.Endpoint, p.ContainerID)
		}
		t.Logf("%s %s:%d in %q: %s, unit %q, container %q", l.Protocol, l.Endpoint.Host, l.Endpoint.Port,
			containers[l.Endpoint.Vantage], p.Name, p.Unit, containers[p.ContainerID])
	}
}
