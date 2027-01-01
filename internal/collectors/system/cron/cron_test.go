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
		"sudo -u secret cmd": "sudo",
		"sudo /bin/cmd":      "cmd",
		"cmd%secret":         "cmd",
		"https://www.duckdns.org/update/app/secret": "unknown",
		"www.duckdns.org/update/app/secret":         "unknown",
		"./bin.d/run":                               "run",
		"~/my.app/run":                              "run",
		`"/opt/my app/run" x`:                       "run",
		"$SECRET x":                                 "unknown",
		"echo 'secret":                              "unknown",
		"cd /":                                      "cd",
		// Parts of values are not commands.
		"PW=x{secret mysqldump db":                      "mysqldump",
		"PW=p{secret}x cmd":                             "cmd",
		"PW=${PW:-abc/secret} backup":                   "backup",
		"PW=${PW:-a secret b} backup":                   "backup",
		`PW="${PW:-"a secret b"}" backup`:               "unknown",
		"env API-KEY=ab/secret cmd":                     "cmd",
		`K="$(curl -H "X-Key: secret " https://x)" cmd`: "unknown",
		"export TOKEN=ab}secret && run":                 "run",
		"A=(secret b) cmd":                              "unknown",
		"X=$(true)secret cmd":                           "true",
		": # a; secret":                                 "unknown",
		"cd /x 2>&1 && backup":                          "backup",
		"> /tmp/secret backup>/dev/null":                "backup",
		"cd ${DIR} && php artisan x":                    "php",
		"sleep $((60 + $RANDOM % 230)); /app/renew.sh":  "renew.sh",
		`sleep $((RANDOM \% 60)) && /opt/x`:             "x",
		"sleep $((RANDOM / 60)) && /opt/x":              "x",
		"command -v sa1 > /dev/null && sa1 1 1":         "sa1",
		"test -x /x && perl -e 'sleep 1' && certbot -q": "certbot",
		"perl -e 'x'":                                   "perl",
		"":                                              "unknown",
	} {
		if got := program(command); got != want {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}
}

func TestDDNS(t *testing.T) {
	for command, want := range map[string]string{
		"/bin/bash /home/pi/duckdns/duck.sh >/dev/null 2>&1":     "duckdns",
		"python3 -u /opt/cloudflare-ddns/main.py --token secret": "cloudflare-ddns",
		"flock -n /tmp/l ~/duckdns/duck.sh":                      "duckdns",
		"timeout 30 bash ~/duckdns/update.sh":                    "duckdns",
		"sleep 5; ~/duckdns/update.sh":                           "duckdns",
		"tar czf x.tgz ~/duckdns":                                "",
		"sudo tar czf x.tgz ~/duckdns/duck.sh":                   "",
		"tail ~/duckdns/duck.log":                                "",
		"bash /opt/backup.sh ~/duckdns/duck.sh":                  "",
		"bash -c 'tar cz ~/duckdns/x'":                           "",
	} {
		if got := ddns(command); got != want {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("A=b\n*/5 1-2 * * mon root X='a b' cd / && x \"y\" | z % in\n@daily root a"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		parse(data, "/etc/crontab", "", 100)
		parse(data, "/var/spool/cron/alice", "alice", 100)
	})
}
