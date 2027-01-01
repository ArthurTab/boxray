package collector

import (
	"path"
	"strings"
)

// ddnsTools maps programs that do nothing else than keeping a domain on the address of
// the machine to what people call them, which is often the service.
var ddnsTools = map[string]string{
	"cloudflare-ddns": "cloudflare-ddns", "cloudflareddns": "cloudflare-ddns", "ddclient": "ddclient", "ddns": "ddns",
	"ddns-go": "ddns-go", "ddns-updater": "ddns-updater", "duckdns": "duckdns", "dyndns": "dyndns", "dynu": "dynu",
	"dynv6": "dynv6", "godns": "godns", "inadyn": "inadyn", "no-ip": "noip", "noip": "noip", "noip-duc": "noip", "noip2": "noip",
}

// ddnsURLs are parts of the addresses that update a domain. The first that matches wins.
var ddnsURLs = []struct{ part, service string }{
	{"duckdns.org/update", "duckdns"}, {"dynv6.com/", "dynv6"}, {"no-ip.com/nic/", "noip"}, {"noip.com/nic/", "noip"},
	{"dynu.com/nic/", "dynu"}, {"afraid.org/", "freedns"},
	{"/nic/update", "dyndns"}, // the protocol of DynDNS, which many others took
}

// DDNSName finds a tool for dynamic DNS in the name of a systemd unit, an image or a
// script, such as "ddclient.service", "duckdns.timer" or "cloudflare-ddns.sh".
func DDNSName(name string) string {
	name = strings.ToLower(name)
	if name == "duck.sh" { // as the instructions of DuckDNS call it
		return "duckdns"
	}
	if strings.Contains(name, "dhcp-ddns") { // Kea updates the DNS of the local network
		return ""
	}
	name = strings.TrimSuffix(name, path.Ext(name))
	if tool := ddnsTools[name]; tool != "" {
		return tool
	}
	for word := range strings.FieldsFuncSeq(name, func(r rune) bool { return strings.ContainsRune("-@._", r) }) {
		if tool := ddnsTools[word]; tool != "" {
			return tool
		}
	}
	return ""
}

// DDNSCommand finds a service for dynamic DNS in a command line that calls it, as with
// curl. It only returns names from its own list: the address holds a token.
func DDNSCommand(command string) string {
	command = strings.ToLower(command)
	for _, u := range ddnsURLs {
		if strings.Contains(command, u.part) {
			return u.service
		}
	}
	return ""
}
