package collectors

import (
	"slices"
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/graph"
)

// unchecked are the collectors that describe no problem, and why.
var unchecked = map[string]string{
	"cron":  "only reads schedules: whether a job works is in its logs, which are not read",
	"ddns":  "goes by names: whether the address is up to date is in the DNS, which is not asked",
	"guest": "a guest that is stopped is normal, and nothing else about it is known",
	"newt":  "only knows that it runs: its routes are on another machine",
}

// Whoever adds a collector has to think about what can go wrong with it.
func TestEveryCollectorHasChecks(t *testing.T) {
	known := map[string]check.Check{}
	for _, c := range All() {
		name := c.Info().Name
		checker, ok := c.(collector.Checker)
		if reason := unchecked[name]; ok == (reason != "") {
			t.Errorf("%s: implement collector.Checker, or give a reason in unchecked", name)
		}
		if !ok {
			continue
		}
		for _, k := range checker.Checks() {
			if k.Code == "" || k.Level == "" || k.Message == "" || k.Fix == "" || (k.Node == nil) == (k.Machine == nil) {
				t.Errorf("%s: %q is not complete", name, k.Code)
			}
			if old, ok := known[k.Code]; ok && (old.Level != k.Level || old.Message != k.Message || old.Fix != k.Fix) {
				t.Errorf("%s: %q means something else in another collector", name, k.Code)
			}
			for _, need := range k.Needs {
				if !slices.ContainsFunc(All(), func(c collector.Collector) bool { return c.Info().Name == need }) {
					t.Errorf("%s: %q needs %q, which does not exist", name, k.Code, need)
				}
			}
			known[k.Code] = k
		}
	}
	for _, tt := range checkTests {
		for _, code := range tt.want {
			delete(known, code)
		}
	}
	for code := range known {
		t.Errorf("no test finds %q", code)
	}
}

func attributes(pairs ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return m
}

// on is a port that listens on all addresses.
func on(port uint16) []graph.Listen {
	return []graph.Listen{{Address: "*", Port: port, Protocol: "tcp", Reach: "any"}}
}

func behind(port uint16, firewall string) []graph.Listen {
	l := on(port)
	l[0].Firewall = firewall
	return l
}

// published is a port of a container that leads to another one inside.
func published(port, inside uint16) []graph.Listen {
	l := on(port)
	l[0].Inside = inside
	return l
}

func unsure(port uint16) []graph.Listen {
	l := on(port)
	l[0].Unsure = true
	return l
}

func locally(port uint16) []graph.Listen {
	return []graph.Listen{{Address: "127.0.0.1", Port: port, Protocol: "tcp", Reach: "loopback"}}
}

func route(from, to, collector string) []graph.Edge {
	return []graph.Edge{{From: from, To: to, Kind: "routes_to", Evidence: []graph.Evidence{{Collector: collector}}}}
}

var scannedAt = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// All checks run on each of these, so an empty want also means that no other
// collector sees a problem there.
var checkTests = []struct {
	name  string
	nodes []graph.Node
	edges []graph.Edge
	walls []graph.Firewall
	want  []string
}{
	{name: "an ordinary machine", nodes: []graph.Node{
		{ID: "unit:ssh.service", Kind: "unit", Name: "ssh.service", State: "running", Listens: on(22), Programs: []string{"sshd"}, Attributes: attributes("root_login", "key_only", "password_login", "no")},
		{ID: "unit:caddy.service", Kind: "unit", Name: "caddy.service", State: "running", Listens: append(on(443), locally(2019)...), Programs: []string{"caddy"}},
		{ID: "container:docker/web", Kind: "container", State: "running", Listens: locally(3000), Attributes: attributes("image", "web", "health", "healthy")},
		{ID: "unit:old.service", Kind: "unit", Name: "old.service", State: "dead"},
	}, edges: route("unit:caddy.service", "container:docker/web", "caddy")},

	// system
	{name: "a failed unit", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", State: "failed"}}, want: []string{"unit_failed"}},
	{name: "a restarting unit", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", State: "auto-restart"}}, want: []string{"unit_restarting"}},
	{name: "telnet", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", Listens: on(23)}}, want: []string{"clear_text_login"}},
	{name: "telnet behind a firewall", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", Listens: behind(23, "blocked")}}},
	{name: "started by hand", nodes: []graph.Node{
		{ID: "process:python3@8000", Kind: "process", Listens: locally(8000), Session: true},
		{ID: "process:syncthing@8384", Kind: "process", Listens: locally(8384)}, // a service of a user
		{ID: "process:node@40123", Kind: "process", Listens: locally(40123), Session: true},
		{ID: "process:sshd@6010", Kind: "process", Listens: locally(6010), Session: true, Programs: []string{"sshd"}},
	}, want: []string{"outside_service"}},
	{name: "pm2 as root", nodes: []graph.Node{
		{ID: "process:pm2/root/api", Kind: "process", Attributes: attributes("managed_by", "pm2")},
		{ID: "process:pm2/alice/api", Kind: "process", Attributes: attributes("managed_by", "pm2")},
	}, want: []string{"app_as_root"}},

	// container
	{name: "containers in trouble", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", State: "restarting"},
		{ID: "container:docker/b", Kind: "container", State: "dead"},
		{ID: "container:docker/c", Kind: "container", State: "running", Attributes: attributes("health", "unhealthy", "restarts", "4")},
		{ID: "container:docker/d", Kind: "container", State: "exited", Attributes: attributes("health", "unhealthy", "restarts", "9")},
		{ID: "container:podman/alice/e", Kind: "container", State: "running", Attributes: attributes("restarts", "5")},
	}, want: []string{"container_dead", "container_restarting", "container_restarts", "container_unhealthy"}},
	{name: "the socket of Docker", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: on(9443), Attributes: attributes("volumes", "/data,/var/run/docker.sock")},
		{ID: "container:docker/b", Kind: "container", Attributes: attributes("volumes", "/var/run/docker.sock")},
	}, want: []string{"container_controls_machine"}},
	{name: "the API of Docker", nodes: []graph.Node{
		{ID: "unit:docker.service", Kind: "unit", Listens: on(2375), Programs: []string{"dockerd"}},
		{ID: "unit:other.service", Kind: "unit", Listens: on(2375), Programs: []string{"other"}},
	}, want: []string{"docker_api_open"}},
	{name: "platforms", nodes: []graph.Node{
		{ID: "container:docker/coolify", Kind: "container", Listens: on(8000), Attributes: attributes("image", "ghcr.io/coollabsio/coolify:4.0")},
		{ID: "container:docker/dokploy", Kind: "container", Listens: on(3000), Attributes: attributes("image", "dokploy/dokploy:latest")},
		{ID: "container:docker/portainer", Kind: "container", Listens: on(9443), Attributes: attributes("image", "portainer/portainer-ce")},
	}, want: []string{"platform_admin_open", "platform_admin_open"}},

	// proxy
	{name: "beside a proxy", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: on(3000)},
		{ID: "container:docker/b", Kind: "container", Listens: on(3001)}, // not behind it
		{ID: "container:docker/c", Kind: "container", Listens: on(443)},  // a proxy itself
	}, edges: slices.Concat(route("unit:nginx", "container:docker/a", "nginx"), route("unit:nginx", "container:docker/c", "nginx")), want: []string{"port_beside_proxy"}},
	{name: "admin ports of proxies", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: on(2019), Programs: []string{"frankenphp"}},
		{ID: "container:docker/b", Kind: "container", Listens: on(9901), Programs: []string{"envoy"}},
		{ID: "container:docker/c", Kind: "container", Listens: on(8404), Programs: []string{"haproxy"}},
		{ID: "container:docker/d", Kind: "container", Listens: on(3128), Programs: []string{"squid"}},
		{ID: "container:docker/e", Kind: "container", Listens: on(8080), Programs: []string{"traefik"}},
		{ID: "container:docker/f", Kind: "container", Listens: on(6082), Programs: []string{"varnishd"}},
		{ID: "container:docker/g", Kind: "container", Listens: on(9000), Programs: []string{"php-fpm8.3"}},
	}, want: []string{"caddy_admin_open", "envoy_admin_open", "haproxy_stats_open", "open_relay", "php_fpm_open", "traefik_dashboard_open", "varnish_admin_open"}},
	{name: "the same ports of other programs", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: slices.Concat(on(2019), on(9901), on(8404), on(3128), on(8080), on(6082), on(9000)), Programs: []string{"web"}},
	}},

	{name: "published on the port of another", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: published(9000, 80), Programs: []string{"nginx", "php-fpm"}},
		{ID: "container:docker/b", Kind: "container", Listens: published(2020, 2019), Programs: []string{"caddy"}},
	}, want: []string{"caddy_admin_open"}},

	// tunnel and vpn
	{name: "tunnels", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: on(3000)},
		{ID: "container:docker/b", Kind: "container", Attributes: attributes("datastore", "postgres", "backup", "x")},
		{ID: "container:docker/c", Kind: "container", Attributes: attributes("datastore", "minio")},
		{ID: "container:docker/d", Kind: "container", Attributes: attributes("datastore", "postgres,prometheus,redis")},
	}, edges: slices.Concat(route("t", "container:docker/a", "cloudflared"), route("t", "container:docker/b", "frpc"), route("t", "container:docker/c", "ngrok"), route("t", "container:docker/d", "ngrok")),
		want: []string{"database_in_tunnel", "port_beside_tunnel"}},
	{name: "a database in a tailnet", nodes: []graph.Node{
		{ID: "container:docker/b", Kind: "container", Attributes: attributes("datastore", "postgres")},
	}, edges: route("t", "container:docker/b", "tailscale")},
	{name: "a VPN for nobody", nodes: []graph.Node{
		{ID: "vpn:wg0", Kind: "vpn", Attributes: attributes("type", "wireguard", "peers", "0")},
		{ID: "vpn:wg1", Kind: "vpn", Attributes: attributes("type", "wireguard", "peers", "2")},
		{ID: "vpn:wg2", Kind: "vpn", Attributes: attributes("type", "wireguard")}, // not counted
	}, want: []string{"vpn_without_peers"}},
	{name: "a VPN behind a firewall", nodes: []graph.Node{
		{ID: "unit:openvpn", Kind: "unit", Listens: behind(1194, "blocked"), Programs: []string{"openvpn"}},
	}, want: []string{"vpn_port_blocked"}},

	// firewall
	{name: "off", walls: []graph.Firewall{{Tool: "ufw", Family: "ipv4"}, {Tool: "ufw", Family: "ipv6"}}, want: []string{"firewall_off"}},
	{name: "replaced by another", walls: []graph.Firewall{{Tool: "ufw", Family: "ipv4"}, {Tool: "nftables", Family: "ipv4", Active: true, Incoming: "deny"}}},
	{name: "blocks nothing", walls: []graph.Firewall{{Tool: "nftables", Family: "ipv4", Active: true, Incoming: "allow"}}, want: []string{"firewall_lets_all_in"}},
	{name: "not known, or refuses at the end", walls: []graph.Firewall{
		{Tool: "nftables", Family: "ipv4", Active: true, Incoming: "allow", Incomplete: true},
		{Tool: "iptables", Family: "ipv4", Active: true, Incoming: "allow", Rules: []graph.FirewallRule{{Action: "reject"}}},
	}},
	{name: "Docker goes around it", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: behind(3000, "bypassed")},
		{ID: "container:docker/b", Kind: "container", Listens: behind(443, "bypassed")},
		{ID: "container:docker/c", Kind: "container", Listens: behind(6005, "bypassed")}, // a rule expects it
	}, walls: []graph.Firewall{{
		Tool: "ufw", Family: "ipv4", Active: true, Incoming: "deny", BypassedBy: []string{"docker"},
		Rules: []graph.FirewallRule{{Action: "allow", Protocol: "tcp", Ports: "22,6000:6007"}},
	}}, want: []string{"port_bypasses_firewall"}},
	{name: "Docker opens what is only for some", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: behind(8080, "bypassed")}, // for the network at home
		{ID: "container:docker/b", Kind: "container", Listens: behind(443, "bypassed")},  // for the VPN
		{ID: "container:docker/c", Kind: "container", Listens: behind(9000, "bypassed")}, // for nobody
		{ID: "container:docker/d", Kind: "container", Listens: behind(3000, "bypassed")}, // for all, except one
		{ID: "vpn:wg0", Kind: "vpn", Name: "wg0"},
	}, walls: []graph.Firewall{{
		Tool: "ufw", Family: "ipv4", Active: true, Incoming: "allow", BypassedBy: []string{"docker"},
		Rules: []graph.FirewallRule{
			{Action: "allow", Ports: "8080", From: "192.168.1.0/24"}, {Action: "deny", Ports: "8080"},
			{Action: "allow", Ports: "443", Interface: "wg0"}, {Action: "deny", Ports: "443"},
			{Action: "deny", Ports: "9000"},
			{Action: "deny", From: "192.0.2.1"},
		},
	}}, want: []string{"port_bypasses_firewall", "port_bypasses_firewall", "port_bypasses_firewall"}},

	// security
	{name: "certificates", nodes: []graph.Node{
		{ID: "domain:a", Attributes: attributes("certificate_expires", "2026-02-28T00:00:00Z")},
		{ID: "domain:b", Attributes: attributes("certificate_expires", "2026-03-10T00:00:00Z")},
		{ID: "domain:c", Attributes: attributes("certificate_expires", "2026-04-10T00:00:00Z")},
		{ID: "domain:d", Attributes: attributes("certificate_expires", "x")},
		// 6 days, then 90
		{ID: "domain:e", Attributes: attributes("certificate_issued", "2026-02-26T00:00:00Z", "certificate_expires", "2026-03-04T00:00:00Z")},
		{ID: "domain:f", Attributes: attributes("certificate_issued", "2026-02-23T12:00:00Z", "certificate_expires", "2026-03-01T12:00:00Z")},
		{ID: "domain:g", Attributes: attributes("certificate_issued", "2025-12-10T00:00:00Z", "certificate_expires", "2026-03-10T00:00:00Z")},
	}, want: []string{"certificate_expired", "certificate_expires_soon", "certificate_expires_soon", "certificate_expires_soon"}},
	{name: "certificates of a former proxy", nodes: []graph.Node{
		{ID: "domain:a", Attributes: attributes("certificate_expires", "2026-02-01T00:00:00Z"), CertifiedUntil: scannedAt.AddDate(0, 2, 0)},
		{ID: "domain:b", Attributes: attributes("certificate_expires", "2026-02-01T00:00:00Z", "certificate_by", "certbot")},
		{ID: "container:docker/traefik", Kind: "container", Programs: []string{"traefik"}},
	}, edges: []graph.Edge{{From: "domain:b", To: "container:docker/traefik", Kind: "served_by"}}},
	{name: "guards that do nothing", nodes: []graph.Node{
		{ID: "unit:crowdsec.service", Kind: "unit", Name: "crowdsec.service", Programs: []string{"crowdsec"}},
		{ID: "unit:fail2ban.service", Kind: "unit", Name: "fail2ban.service", Programs: []string{"fail2ban-server"}},
	}, want: []string{"crowdsec_blind", "crowdsec_without_bouncer", "fail2ban_without_jail"}},
	{name: "guards that work", nodes: []graph.Node{
		{ID: "unit:crowdsec.service", Kind: "unit", Name: "crowdsec.service", Programs: []string{"crowdsec"}, Attributes: attributes("collections", "linux")},
		{ID: "unit:b", Kind: "unit", Name: "crowdsec-firewall-bouncer.service"},
		{ID: "unit:fail2ban.service", Kind: "unit", Programs: []string{"fail2ban-server"}, Attributes: attributes("jails", "sshd")},
		{ID: "unit:ssh.service", Kind: "unit", Listens: on(22), Attributes: attributes("password_login", "yes", "root_login", "no")},
	}},
	{name: "passwords over SSH", nodes: []graph.Node{
		{ID: "unit:ssh.service", Kind: "unit", Listens: on(22), Attributes: attributes("password_login", "yes", "root_login", "no")},
	}, want: []string{"ssh_password_guessing"}},
	{name: "passwords of root, for some", nodes: []graph.Node{
		{ID: "unit:ssh.service", Kind: "unit", Listens: behind(22, "limited"), Attributes: attributes("password_login", "yes", "root_login", "yes")},
	}},
	{name: "passwords of root", nodes: []graph.Node{
		{ID: "unit:ssh.service", Kind: "unit", Listens: on(22), Attributes: attributes("password_login", "yes", "root_login", "yes")},
	}, want: []string{"root_password_login"}},

	// data
	{name: "databases", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", State: "running", Listens: behind(5432, "bypassed"), Attributes: attributes("datastore", "postgres")},
		{ID: "container:docker/b", Kind: "container", State: "running", Listens: behind(5432, "limited"), Attributes: attributes("datastore", "postgres")},
		{ID: "unit:dpkg-db-backup.timer", Kind: "unit", Name: "dpkg-db-backup.timer"},
	}, want: []string{"database_open", "no_backup_seen"}},
	{name: "databases with a backup", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", State: "running", Attributes: attributes("datastore", "postgres")},
		{ID: "job:/etc/crontab#dump.sh", Kind: "job", Name: "dump.sh"},
	}},
	{name: "databases without a backup", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", State: "running", Attributes: attributes("datastore", "postgres")},
		{ID: "unit:systemd-coredump.socket", Kind: "unit", Name: "systemd-coredump.socket", State: "listening"},
		{ID: "unit:kdump.service", Kind: "unit", Name: "kdump.service", State: "exited"},
		{ID: "unit:backup.service", Kind: "unit", Name: "backup.service", State: "dead"}, // nothing starts it
	}, want: []string{"no_backup_seen"}},
	{name: "databases with a timer", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", State: "running", Attributes: attributes("datastore", "postgres")},
		{ID: "unit:pg_dump.timer", Kind: "unit", Name: "pg_dump.timer", State: "waiting"},
	}},
	{name: "databases on other ports", nodes: []graph.Node{
		{ID: "container:docker/a", Kind: "container", Listens: published(15432, 5432), Attributes: attributes("datastore", "postgres")},
		{ID: "container:docker/gitlab", Kind: "container", Listens: append(published(80, 80), published(5432, 443)...), Attributes: attributes("datastore", "postgres,prometheus,redis")},
		{ID: "unit:mosquitto.service", Kind: "unit", Listens: on(1883), Attributes: attributes("datastore", "mosquitto")},
	}, want: []string{"database_open"}},
	{name: "a firewall that is not understood", nodes: []graph.Node{
		{ID: "unit:mariadb.service", Kind: "unit", Listens: unsure(3306), Attributes: attributes("datastore", "mariadb")},
	}},
	{name: "only a cache", nodes: []graph.Node{{ID: "container:docker/a", Kind: "container", State: "running", Attributes: attributes("datastore", "redis")}}},
	{name: "file shares", nodes: []graph.Node{
		{ID: "unit:smbd.service", Kind: "unit", Listens: on(445), Attributes: attributes("shares", "photos")},
	}, want: []string{"file_share_open"}},
}

func TestChecks(t *testing.T) {
	complete := map[string]bool{}
	for _, c := range All() {
		complete[c.Info().Name] = true
	}
	for _, tt := range checkTests {
		t.Run(tt.name, func(t *testing.T) {
			m := check.NewMachine(graph.Graph{Nodes: tt.nodes, Edges: tt.edges, Firewalls: tt.walls}, scannedAt, true, complete)
			var found []check.Problem
			for _, c := range All() {
				if c, ok := c.(collector.Checker); ok {
					problems, ok := check.Run(m, c.Info().Name, c.Checks())
					if !ok {
						t.Errorf("a check of %s crashed", c.Info().Name)
					}
					found = append(found, problems...)
				}
			}
			var got []string
			for _, p := range check.Sort(found) {
				got = append(got, p.Code)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
