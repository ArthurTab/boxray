package cron

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func TestProgram(t *testing.T) {
	for command, want := range map[string]string{
		"/usr/bin/backup --password secret":   "backup",
		"A=secret B='x secret y' /opt/run.sh": "run.sh",
		`P="a secret b"`:                      "unknown",
		`export P="a; secret b"; run`:         "run",
		"cd /srv && ./sync.sh":                "sync.sh",
		"test -x /usr/sbin/anacron || { cd / && run-parts --report /etc/cron.d; }": "run-parts",
		"if [ -x /etc/x ] && ! [ -d /y ]; then exec /usr/sbin/invoke-rc.d a; fi":   "invoke-rc.d",
		"sudo -u secret cmd":  "sudo",
		"sudo /bin/cmd":       "cmd",
		"cmd%secret":          "cmd",
		`"/opt/my app/run" x`: "run",
		"$SECRET x":           "unknown",
		"echo 'secret":        "unknown",
		"cd /":                "cd",
		"":                    "unknown",
	} {
		if got := program(command); got != want {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("A=b\n*/5 1-2 * * mon root X='a b' cd / && x \"y\" | z % in\n@daily root a"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		parse(data, "/etc/crontab", "")
		parse(data, "/var/spool/cron/alice", "alice")
	})
}
