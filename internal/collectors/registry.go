// Package collectors lists the collectors compiled into boxray.
package collectors

import (
	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collectors/container/coolify"
	"github.com/ArthurTab/boxray/internal/collectors/container/docker"
	"github.com/ArthurTab/boxray/internal/collectors/container/platform"
	"github.com/ArthurTab/boxray/internal/collectors/container/podman"
	"github.com/ArthurTab/boxray/internal/collectors/data/backup"
	"github.com/ArthurTab/boxray/internal/collectors/data/datastore"
	"github.com/ArthurTab/boxray/internal/collectors/data/share"
	"github.com/ArthurTab/boxray/internal/collectors/firewall/firewalld"
	"github.com/ArthurTab/boxray/internal/collectors/firewall/iptables"
	"github.com/ArthurTab/boxray/internal/collectors/firewall/nftables"
	"github.com/ArthurTab/boxray/internal/collectors/firewall/ufw"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/apache"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/caddy"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/envoy"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/haproxy"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/nginx"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/phpfpm"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/squid"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/traefik"
	"github.com/ArthurTab/boxray/internal/collectors/proxy/varnish"
	"github.com/ArthurTab/boxray/internal/collectors/security/certificate"
	"github.com/ArthurTab/boxray/internal/collectors/security/crowdsec"
	"github.com/ArthurTab/boxray/internal/collectors/security/fail2ban"
	"github.com/ArthurTab/boxray/internal/collectors/security/sshd"
	"github.com/ArthurTab/boxray/internal/collectors/system/cron"
	"github.com/ArthurTab/boxray/internal/collectors/system/ddns"
	"github.com/ArthurTab/boxray/internal/collectors/system/guest"
	"github.com/ArthurTab/boxray/internal/collectors/system/manager"
	"github.com/ArthurTab/boxray/internal/collectors/system/process"
	"github.com/ArthurTab/boxray/internal/collectors/system/socket"
	"github.com/ArthurTab/boxray/internal/collectors/system/systemd"
	"github.com/ArthurTab/boxray/internal/collectors/tunnel/cloudflared"
	"github.com/ArthurTab/boxray/internal/collectors/tunnel/frpc"
	"github.com/ArthurTab/boxray/internal/collectors/tunnel/newt"
	"github.com/ArthurTab/boxray/internal/collectors/tunnel/ngrok"
	"github.com/ArthurTab/boxray/internal/collectors/vpn/openvpn"
	"github.com/ArthurTab/boxray/internal/collectors/vpn/tailscale"
	"github.com/ArthurTab/boxray/internal/collectors/vpn/wireguard"
)

// All returns every collector. Order has no effect on the result.
func All() []collector.Collector {
	return []collector.Collector{
		// system
		process.New(),
		socket.New(),
		systemd.New(),
		cron.New(),
		ddns.New(),
		manager.New(),
		guest.New(),

		// container
		docker.New(),
		podman.New(),
		coolify.New(),
		platform.New(),

		// proxy
		apache.New(),
		caddy.New(),
		envoy.New(),
		haproxy.New(),
		nginx.New(),
		phpfpm.New(),
		squid.New(),
		traefik.New(),
		varnish.New(),

		// tunnel
		cloudflared.New(),
		frpc.New(),
		newt.New(),
		ngrok.New(),

		// vpn
		openvpn.New(),
		tailscale.New(),
		wireguard.New(),

		// firewall
		firewalld.New(),
		iptables.New(),
		nftables.New(),
		ufw.New(),

		// security
		certificate.New(),
		crowdsec.New(),
		fail2ban.New(),
		sshd.New(),

		// data
		datastore.New(),
		backup.New(),
		share.New(),
	}
}
