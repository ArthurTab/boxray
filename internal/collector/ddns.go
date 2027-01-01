package collector

import (
	"path"
	"slices"
	"strings"
)

// ddnsTools maps programs that do nothing else than keeping a domain on the address of
// the machine to what people call them, which is often the service.
var ddnsTools = map[string]string{
	"cloudflare-ddns": "cloudflare-ddns", "cloudflareddns": "cloudflare-ddns", "ddclient": "ddclient", "ddns": "ddns",
	"ddns-go": "ddns-go", "ddns-updater": "ddns-updater", "duckdns": "duckdns", "dyndns": "dyndns", "dynu": "dynu",
	"dynv6": "dynv6", "freedns": "freedns", "afraid": "freedns", "godns": "godns", "inadyn": "inadyn", "noip": "noip", "noip-duc": "noip", "noip2": "noip",
}

// notDDNS are words in the names of what only proves that a domain is theirs, to get a
// certificate, and of servers, such as the one of Kea for the local network.
var notDDNS = []string{"acme", "caddy", "certbot", "dhcp", "lego", "nginx", "server", "traefik"}

// ddnsURLs are parts of the addresses that update a domain. The first that matches wins.
var ddnsURLs = []struct{ part, service string }{
	{"duckdns.org/update", "duckdns"}, {"dynv6.com/", "dynv6"}, {"no-ip.com/nic/", "noip"}, {"noip.com/nic/", "noip"},
	{"dynu.com/nic/", "dynu"}, {"afraid.org/", "freedns"},
	{"update.dedyn.io", "desec"}, {"update6.dedyn.io", "desec"}, {"park-your-domain.com/update", "namecheap"},
	{"cloudns.net/api/dynamicurl", "cloudns"}, {"ydns.io/api/", "ydns"},
	{"/nic/update", "dyndns"}, // the protocol of DynDNS, which many others took
}

// DDNSName finds a tool for dynamic DNS in the name of a systemd unit, an image or a
// script, such as "ddclient.service", "duckdns.timer" or "cloudflare-ddns.sh".
func DDNSName(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), "no-ip", "noip")
	if name == "duck.sh" { // as the instructions of DuckDNS call it
		return "duckdns"
	}
	name = strings.TrimSuffix(name, path.Ext(name))
	if tool := ddnsTools[name]; tool != "" {
		return tool
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("-@._", r) })
	if slices.ContainsFunc(words, func(w string) bool { return slices.Contains(notDDNS, w) }) {
		return ""
	}
	for _, word := range words {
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
