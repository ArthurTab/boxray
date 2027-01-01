package collector

import "testing"

func TestDDNSName(t *testing.T) {
	for name, want := range map[string]string{
		"duck.sh": "duckdns", "duckdns.timer": "duckdns", "ddclient.service": "ddclient", "noip2.service": "noip",
		"cloudflare-ddns": "cloudflare-ddns", "cloudflare-ddns.sh": "cloudflare-ddns", "update_ddns.sh": "ddns", "docker-noip": "noip",
		"duck-db.service": "", "duck.service": "", "kea-dhcp-ddns-server.service": "", "update.sh": "", "": "",
	} {
		if got := DDNSName(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestDDNSCommand(t *testing.T) {
	for command, want := range map[string]string{
		`curl -s "https://www.duckdns.org/update?domains=a&token=secret"`: "duckdns",
		"curl https://user:secret@dynupdate.no-ip.com/nic/update":         "noip",
		"curl https://user:secret@www.ovh.com/nic/update?system=dyndns":   "dyndns",
		"curl https://blog.duckdns.org/hook":                              "",
	} {
		if got := DDNSCommand(command); got != want {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}
}
