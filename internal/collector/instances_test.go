package collector

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
	"github.com/ArthurTab/boxray/internal/host/hosttest"
)

func TestInstances(t *testing.T) {
	h := hosttest.New(t, t.TempDir())
	known := []fact.Fact{
		fact.Process{PID: 11, PPID: 10, Name: "nginx", Unit: "nginx.service"}, // a worker
		fact.Process{PID: 10, PPID: 1, Name: "nginx", Unit: "nginx.service"},
		fact.Process{PID: 12, PPID: 1, Name: "nginx", Unit: "nginx.service"}, // a second master
		fact.Process{PID: 20, PPID: 19, Name: "nginx", ContainerID: "bridge"},
		fact.Process{PID: 30, PPID: 19, Name: "nginx", ContainerID: "hostnet"},
		fact.Process{PID: 40, PPID: 19, Name: "nginx"}, // no cgroup, but a main PID
		fact.Process{PID: 50, PPID: 19, Name: "nginx", ContainerID: "unknown"},
		fact.Process{PID: 60, PPID: 2, Name: "nginx"},
		fact.Process{PID: 70, PPID: 1, Name: "other"},
		fact.Process{PID: 80, PPID: 19, Name: "docker-init"}, // the main process
		fact.Process{PID: 81, PPID: 80, Name: "nginx"},
		fact.Container{ID: "init", Runtime: "docker", PID: 80},
		fact.Container{ID: "bridge", Runtime: "docker", PID: 20},
		fact.Container{ID: "hostnet", Runtime: "docker", PID: 30, HostNet: true},
		fact.Container{ID: "busybox", Runtime: "docker", PID: 40},
	}
	want := []string{
		`{unit nginx.service} 10 ""`, `{container bridge} 20 "bridge"`, `{container hostnet} 30 ""`,
		`{container busybox} 40 "busybox"`, `{container unknown} 50 "unknown"`, `{process 60} 60 ""`, `{container init} 81 "init"`,
	}
	got := Instances(Input{Host: h, Known: known}, "nginx", "openresty")
	if len(got) != len(want) {
		t.Fatalf("got %d instances: %+v", len(got), got)
	}
	for i, inst := range got {
		if s := fmt.Sprintf("%v %d %q", inst.Ref, inst.PID, inst.Vantage); s != want[i] {
			t.Errorf("got %s, want %s", s, want[i])
		}
		if machine := inst.FS == host.FS(h); machine != (inst.Ref.Kind != fact.RefContainer) {
			t.Errorf("%v: wrong file system", inst.Ref)
		}
	}
	if _, err := got[4].FS.ReadFile(t.Context(), "/x"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("container without a known runtime: %v", err)
	}
}
