// Package collectors lists the collectors compiled into boxray.
package collectors

import (
	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collectors/apache"
	"github.com/ArthurTab/boxray/internal/collectors/backup"
	"github.com/ArthurTab/boxray/internal/collectors/caddy"
	"github.com/ArthurTab/boxray/internal/collectors/certificate"
	"github.com/ArthurTab/boxray/internal/collectors/cloudflared"
	"github.com/ArthurTab/boxray/internal/collectors/coolify"
	"github.com/ArthurTab/boxray/internal/collectors/cron"
	"github.com/ArthurTab/boxray/internal/collectors/crowdsec"
	"github.com/ArthurTab/boxray/internal/collectors/datastore"
	"github.com/ArthurTab/boxray/internal/collectors/docker"
	"github.com/ArthurTab/boxray/internal/collectors/envoy"
	"github.com/ArthurTab/boxray/internal/collectors/fail2ban"
	"github.com/ArthurTab/boxray/internal/collectors/firewalld"
	"github.com/ArthurTab/boxray/internal/collectors/frpc"
	"github.com/ArthurTab/boxray/internal/collectors/guest"
	"github.com/ArthurTab/boxray/internal/collectors/haproxy"
	"github.com/ArthurTab/boxray/internal/collectors/iptables"
	"github.com/ArthurTab/boxray/internal/collectors/manager"
	"github.com/ArthurTab/boxray/internal/collectors/newt"
	"github.com/ArthurTab/boxray/internal/collectors/nftables"
	"github.com/ArthurTab/boxray/internal/collectors/nginx"
	"github.com/ArthurTab/boxray/internal/collectors/ngrok"
	"github.com/ArthurTab/boxray/internal/collectors/openvpn"
	"github.com/ArthurTab/boxray/internal/collectors/phpfpm"
	"github.com/ArthurTab/boxray/internal/collectors/platform"
	"github.com/ArthurTab/boxray/internal/collectors/podman"
	"github.com/ArthurTab/boxray/internal/collectors/process"
	"github.com/ArthurTab/boxray/internal/collectors/share"
	"github.com/ArthurTab/boxray/internal/collectors/socket"
	"github.com/ArthurTab/boxray/internal/collectors/squid"
	"github.com/ArthurTab/boxray/internal/collectors/sshd"
	"github.com/ArthurTab/boxray/internal/collectors/systemd"
	"github.com/ArthurTab/boxray/internal/collectors/tailscale"
	"github.com/ArthurTab/boxray/internal/collectors/traefik"
	"github.com/ArthurTab/boxray/internal/collectors/ufw"
	"github.com/ArthurTab/boxray/internal/collectors/varnish"
	"github.com/ArthurTab/boxray/internal/collectors/wireguard"
)

// All returns every collector. Order has no effect on the result.
func All() []collector.Collector {
	return []collector.Collector{
		process.New(),
		socket.New(),
		systemd.New(),
		docker.New(),
		podman.New(),
		caddy.New(),
		nginx.New(),
		traefik.New(),
		apache.New(),
		haproxy.New(),
		cron.New(),
		datastore.New(),
		cloudflared.New(),
		tailscale.New(),
		coolify.New(),
		ufw.New(),
		platform.New(),
		phpfpm.New(),
		envoy.New(),
		varnish.New(),
		squid.New(),
		ngrok.New(),
		frpc.New(),
		newt.New(),
		backup.New(),
		manager.New(),
		fail2ban.New(),
		crowdsec.New(),
		wireguard.New(),
		openvpn.New(),
		sshd.New(),
		share.New(),
		certificate.New(),
		guest.New(),
		nftables.New(),
		iptables.New(),
		firewalld.New(),
	}
}
