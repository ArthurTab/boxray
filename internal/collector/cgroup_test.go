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
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/x.service":                {"user@1000.service", ""},
		"0::/user.slice/user-1000.slice/session-3.scope":                                      {"session-3.scope", ""},
		"0::/system.slice/docker-" + id + ".scope":                                            {"", id},
		"0::/system.slice/docker-" + id + ".scope/system.slice/nginx.service":                 {"", id},
		"0::/docker/" + id:                                                                    {"", id},
		"0::/docker/" + id + "/docker/" + other:                                               {"", id},
		"0::/machine.slice/libpod-" + id + ".scope/container":                                 {"", id},
		"0::/machine.slice/libpod-conmon-" + id + ".scope":                                    {"libpod-conmon-" + id + ".scope", ""},
		"0::/user.slice/user-1000.slice/user@1000.service/user.slice/libpod-" + id + ".scope": {"", id},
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
