package collector

import (
	"strings"
	"testing"
)

func TestCgroupOwner(t *testing.T) {
	id, other := strings.Repeat("1a", 32), strings.Repeat("2b", 32)
	for cgroup, want := range map[string][2]string{
		"0::/init.scope":                                                                      {"init.scope", ""},
		"0::/system.slice/nginx.service":                                                      {"nginx.service", ""},
		`0::/system.slice/a\x2db.service`:                                                     {`a\x2db.service`, ""},
		"0::/system.slice/system-getty.slice/getty@tty1.service":                              {"getty@tty1.service", ""},
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/x.service":                {"", ""},
		"0::/user.slice/user-1000.slice/session-3.scope":                                      {"", ""},
		"0::/system.slice/docker-" + id + ".scope":                                            {"", id},
		"0::/system.slice/docker-" + id + ".scope/system.slice/nginx.service":                 {"", id},
		"0::/docker/" + id:                                                                    {"", id},
		"0::/docker/" + id + "/docker/" + other:                                               {"", id},
		"0::/machine.slice/libpod-" + id + ".scope/container":                                 {"", id},
		"0::/machine.slice/libpod-conmon-" + id + ".scope":                                    {"", ""},
		"0::/user.slice/user-1000.slice/user@1000.service/user.slice/libpod-" + id + ".scope": {"", ""},
		"0::/system.slice/containerd.service/kubepods-pod1.slice:cri-containerd:" + id:        {"", id},
		// cgroup v1, one entry per controller
		"12:pids:/docker/" + id + ",1:name=systemd:/docker/" + id:                      {"", id},
		"12:pids:/system.slice/cron.service,1:name=systemd:/system.slice/cron.service": {"cron.service", ""},
		"3:cpu,cpuacct:/,1:name=systemd:/system.slice/cron.service":                    {"cron.service", ""},
		"0::/": {"", ""},
		"-":    {"", ""},
		"":     {"", ""},
	} {
		if unit, container := CgroupOwner(cgroup); unit != want[0] || container != want[1] {
			t.Errorf("%s: got %q, %q", cgroup, unit, container)
		}
	}
}

func TestCgroupGuest(t *testing.T) {
	id := strings.Repeat("1a", 32)
	for cgroup, want := range map[string]string{
		"0::/lxc.payload.web/system.slice/nginx.service":                       "container/web",
		"0::/lxc/101/ns/system.slice/nginx.service":                            "container/101",
		"0::/lxc/101/ns/docker/" + id:                                          "container/101",
		`0::/machine.slice/machine-qemu\x2d3\x2dweb\x2d01.scope/libvirt/vcpu0`: "vm/web-01",
		"0::/qemu.slice/100.scope":                                             "vm/100",
		"12:pids:/lxc.payload.web,1:name=systemd:/lxc.payload.web/x.service":   "container/web",
		"0::/lxc.monitor.web":                                                  "",
		"0::/system.slice/nginx.service":                                       "",
		"0::/system.slice/docker-" + id + ".scope/lxc/101":                     "",
		"0::/user.slice/user-1000.slice/user@1000.service/lxc.payload.forged":  "",
	} {
		if got := CgroupGuest(cgroup); got != want {
			t.Errorf("%s: got %q, want %q", cgroup, got, want)
		}
	}
}

func TestCgroupSession(t *testing.T) {
	for cgroup, want := range map[string]bool{
		"0::/user.slice/user-1000.slice/session-3.scope":                               true,
		"1:name=systemd:/user.slice/user-0.slice/session-c1.scope,0::/":                true,
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/syncthing.service": false,
		"0::/user.slice/user-1000.slice/user@1000.service/user.slice/session-3.scope":  false,
		"0::/system.slice/ssh.service":                                                 false,
		"-":                                                                            false,
	} {
		if got := CgroupSession(cgroup); got != want {
			t.Errorf("%s: got %v", cgroup, got)
		}
	}
}
