package check

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/graph"
)

func TestAbsenceNeedsACompleteLook(t *testing.T) {
	checks := []Check{{Code: "x", Absence: true, Needs: []string{"other"}, Machine: func(*Machine) bool { return true }}}
	for _, tt := range []struct {
		elevated, complete, other bool
		want                      int
	}{{true, true, true, 1}, {true, false, true, 0}, {true, true, false, 0}, {false, true, true, 0}} {
		found, ok := Run(&Machine{Elevated: tt.elevated, Complete: map[string]bool{"c": tt.complete, "other": tt.other}}, "c", checks)
		if len(found) != tt.want || !ok {
			t.Errorf("%+v: %+v, %v", tt, found, ok)
		}
	}
}

func TestSort(t *testing.T) {
	got := Sort([]Problem{
		{Code: "b", Level: Info, Collector: "x"},
		{Code: "a", Level: Warning, Node: "n", Collector: "y"},
		{Code: "a", Level: Warning, Node: "n", Collector: "x"},
		{Code: "z", Level: Critical, Collector: "x"},
	})
	if len(got) != 3 || got[0].Code != "z" || got[1].Collector != "x" || got[2].Code != "b" {
		t.Errorf("%+v", got)
	}
}

func TestIsOpen(t *testing.T) {
	for _, tt := range []struct {
		l    Listen
		want bool
	}{
		{Listen{Reach: "any"}, true},
		{Listen{Reach: "public", Firewall: "allowed"}, true},
		{Listen{Reach: "any", Firewall: "bypassed"}, true},
		{Listen{Reach: "any", Firewall: "blocked"}, false},
		{Listen{Reach: "any", Firewall: "limited"}, false},
		{Listen{Reach: "any", LimitedTo: []string{"wg0"}}, false},
		{Listen{Reach: "loopback"}, false},
		{Listen{Reach: "private"}, false},
		{Listen{}, false}, // not known
	} {
		if IsOpen(tt.l) != tt.want {
			t.Errorf("%+v: not %v", tt.l, tt.want)
		}
	}
}

func TestIsImage(t *testing.T) {
	for image, want := range map[string]bool{
		"docker.io/portainer/portainer-ce:lts@sha256:0": true,
		"host:5000/portainer/portainer-ce":              true,
		"portainer/portainer-ce":                        true,
		"evilportainer/portainer-ce":                    false,
		"":                                              false,
	} {
		if got := IsImage(graph.Node{Attributes: map[string]string{"image": image}}, "portainer/portainer-ce"); got != want {
			t.Errorf("%q: got %v", image, got)
		}
	}
}
