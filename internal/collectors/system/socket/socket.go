// Package socket lists listening sockets and open connections, on the machine
// and inside its containers.
package socket

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "socket", Summary: "Listening ports and open connections", Phase: collector.Base}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	diagnose := func(level collector.Level, code, message string) {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{Level: level, Code: code, Message: message})
	}

	out, err := in.Host.Run(ctx, host.Command{Args: []string{"ss", "-H", "-a", "-n", "-t", "-u", "-p"}, Privileged: true})
	if errors.Is(err, fs.ErrNotExist) {
		diagnose(collector.LevelWarning, "command_missing", "ss is not installed (package iproute2)")
	}
	if err != nil {
		return res, err
	}
	if out.ExitCode != 0 {
		return res, fmt.Errorf("ss: exit code %d", out.ExitCode)
	}
	facts, bad, _ := parse(out.Stdout)
	res.Facts = facts

	out, err = in.Host.Run(ctx, host.Command{Args: []string{"ip", "-o", "addr", "show"}})
	if err != nil || out.ExitCode != 0 {
		diagnose(collector.LevelWarning, "unsupported_output", "ip failed: the addresses of the machine are unknown")
	} else {
		res.Facts = append(res.Facts, parseAddresses(out.Stdout)...)
	}

	if in.Host.Info().Elevated {
		out, err = in.Host.Run(ctx, host.Command{Args: []string{"sh", "-c", host.NamespaceSocketsScript}, Privileged: true})
		switch {
		case errors.Is(err, fs.ErrNotExist):
			diagnose(collector.LevelWarning, "command_missing", "nsenter is not installed: sockets inside containers are unknown")
		case err != nil:
			return res, err
		default:
			facts, badInside, unknown := parse(out.Stdout)
			res.Facts = append(res.Facts, facts...)
			bad += badInside
			entered := strings.HasPrefix(string(out.Stdout), "@ ") || strings.Contains(string(out.Stdout), "\n@ ")
			if strings.Contains(string(out.Stdout), "\n!limit\n") {
				diagnose(collector.LevelWarning, "timeout", "too many network namespaces: the sockets of some containers are unknown")
			}
			// One failure is normal, when a process exits meanwhile.
			if out.ExitCode != 0 || !entered && len(out.Stdout) > 0 {
				diagnose(collector.LevelWarning, "permission_denied", "cannot enter the network namespaces of containers: their sockets are unknown")
			}
			if unknown > 0 {
				diagnose(collector.LevelWarning, "unresolved_value", fmt.Sprintf("the sockets of %d network namespaces were ignored: their container is unknown", unknown))
			}
		}
	} else {
		// Not a warning: there may be no container at all.
		diagnose(collector.LevelInfo, "permission_denied", "sockets inside containers, if any, are only visible with --sudo")
	}

	if in.Sample > 0 {
		s := newSample(res.Facts)
		if !s.watch(ctx, in) {
			diagnose(collector.LevelWarning, "unsupported_output", "the connections could not be watched until the end of the sample")
		}
		res.Facts = append(res.Facts, s.connections()...)
	}

	if bad > 0 {
		diagnose(collector.LevelWarning, "parse_error", fmt.Sprintf("ss: %d lines were not understood", bad))
	}
	if n, ports := ownerless(res.Facts); n > 0 && in.Host.Info().Elevated {
		diagnose(collector.LevelInfo, "unresolved_value", fmt.Sprintf("%d listeners belong to no process, such as those of the kernel: %s", n, ports))
	} else if n > 0 {
		diagnose(collector.LevelWarning, "permission_denied", fmt.Sprintf("%d listeners have no known process; run with --sudo for a complete result: %s", n, ports))
	}
	return res, nil
}

// pause is the time between two looks at the sockets, each of which reads much of
// /proc.
const pause = 2 * time.Second

// maxSample limits the connections that a sample adds.
const maxSample = 20_000

// sample gathers the connections that clients open after the first look.
type sample struct {
	listening map[fact.Listener]bool // without host and PID
	seen      map[fact.Connection]bool
	found     []fact.Connection
}

func newSample(first []fact.Fact) *sample {
	s := &sample{listening: map[fact.Listener]bool{}, seen: map[fact.Connection]bool{}}
	s.add(first)
	s.found = nil // already known
	return s
}

func (s *sample) add(facts []fact.Fact) {
	for _, f := range facts {
		switch f := f.(type) {
		case fact.Listener:
			s.listening[local(f.Endpoint, f.Protocol)] = true
		case fact.Connection:
			// Clients take another port each time.
			key := f
			key.Local.Port = 0
			if !s.seen[key] && !s.listening[local(f.Local, f.Protocol)] && len(s.found) < maxSample {
				s.seen[key] = true
				s.found = append(s.found, f)
			}
		}
	}
}

func local(e fact.Endpoint, protocol string) fact.Listener {
	return fact.Listener{Endpoint: fact.Endpoint{Port: e.Port, Vantage: e.Vantage}, Protocol: protocol}
}

// connections leaves out the server ends of ports opened meanwhile: without
// their listener, which is not reported, they would look like clients.
func (s *sample) connections() (facts []fact.Fact) {
	for _, c := range s.found {
		if !s.listening[local(c.Local, c.Protocol)] {
			facts = append(facts, c)
		}
	}
	return facts
}

// watch returns false if it had to stop early.
func (s *sample) watch(ctx context.Context, in collector.Input) bool {
	commands := []host.Command{{Args: []string{"ss", "-H", "-a", "-n", "-t", "-u", "-p"}, Privileged: true}}
	if in.Host.Info().Elevated {
		commands = append(commands, host.Command{Args: []string{"sh", "-c", host.NamespaceSocketsScript}, Privileged: true})
	}
	end := time.Now().Add(in.Sample)
	for left := in.Sample; left > 0; left = time.Until(end) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(min(left, pause)):
		}
		for i, c := range commands {
			out, err := in.Host.Run(ctx, c)
			if err != nil && i > 0 {
				continue // nsenter is missing, which was reported
			}
			if err != nil || i == 0 && out.ExitCode != 0 {
				return false
			}
			facts, _, _ := parse(out.Stdout)
			s.add(facts)
		}
	}
	return true
}

// ownerless counts the listeners without a process and names their ports: no node
// shows them. WireGuard is one, as it runs in the kernel.
func ownerless(facts []fact.Fact) (n int, ports string) {
	const most = 30
	var found []fact.Listener
	for _, f := range facts {
		if l, ok := f.(fact.Listener); ok && l.PID == 0 {
			n++
			found = append(found, fact.Listener{Endpoint: fact.Endpoint{Port: l.Endpoint.Port}, Protocol: l.Protocol})
		}
	}
	slices.SortFunc(found, func(a, b fact.Listener) int {
		return cmp.Or(cmp.Compare(a.Endpoint.Port, b.Endpoint.Port), cmp.Compare(a.Protocol, b.Protocol))
	})
	found = slices.Compact(found)
	var names []string
	for _, l := range found[:min(len(found), most)] {
		names = append(names, fmt.Sprintf("%d/%s", l.Endpoint.Port, l.Protocol))
	}
	if len(found) > most {
		names = append(names, "...")
	}
	return n, strings.Join(names, ", ")
}

// parse reads the output of ss, or of host.NamespaceSocketsScript, where a line
// starting with "@" announces the container of the lines that follow. When it
// names none, they are skipped: without a Vantage they would look like sockets of
// the machine. unknown counts these sections.
//
// ponytail: containers that share a namespace all get the ID of one of them as
// Vantage. The PID still tells them apart.
func parse(data []byte) (facts []fact.Fact, bad, unknown int) {
	vantage, skip := "", false
	for line := range strings.Lines(string(data)) {
		// ss prints the names of processes raw, newlines included, so a name can
		// start a line. With 15 bytes it cannot hold the ID that every real
		// header has.
		if cgroup, ok := strings.CutPrefix(line, "@ "); ok && hasID.MatchString(cgroup) {
			_, vantage = collector.CgroupOwner(strings.TrimSpace(cgroup))
			skip = vantage == ""
			if skip {
				unknown++
			}
			continue
		}
		// Netid State Recv-Q Send-Q Local:Port Peer:Port [users:(...)]
		// Some versions leave no space before the last column.
		line, users, _ := strings.Cut(line, "users:(")
		fields := strings.Fields(line)
		if len(fields) == 0 || skip || strings.HasPrefix(fields[0], "!") {
			continue
		}
		if len(fields) < 6 || strings.Contains(line, `"`) {
			bad++
			continue
		}
		protocol, state := fields[0], fields[1]
		local, ok := endpoint(fields[4], vantage)
		if !ok {
			bad++
			continue
		}
		pid := owner(users)
		switch state {
		case "LISTEN", "UNCONN": // a UDP socket never listens, it is unconnected
			facts = append(facts, fact.Listener{Endpoint: local, Protocol: protocol, PID: pid, Interface: boundTo(fields[4])})
		// The others are closing. Linux remembers a connection for a minute after its
		// end, without its process: short ones are rarely seen otherwise.
		case "ESTAB", "CLOSE-WAIT", "LAST-ACK", "FIN-WAIT-1", "FIN-WAIT-2", "CLOSING", "TIME-WAIT":
			remote, ok := endpoint(fields[5], vantage)
			if !ok {
				bad++
				continue
			}
			facts = append(facts, fact.Connection{Local: local, Remote: remote, Protocol: protocol, PID: pid})
		}
		// SYN-SENT and SYN-RECV may never become connections.
	}
	return facts, bad, unknown
}

// parseAddresses reads lines such as "2: eth0    inet 192.0.2.4/24 brd ...".
func parseAddresses(data []byte) (facts []fact.Fact) {
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[2] != "inet" && fields[2] != "inet6" {
			continue
		}
		ip, _, _ := strings.Cut(fields[3], "/")
		address := fact.HostAddress{IP: ip, Interface: fields[1]}
		if n, err := netip.ParsePrefix(fields[3]); err == nil && !n.IsSingleIP() {
			address.Network = n.Masked().String()
		}
		facts = append(facts, address)
	}
	return facts
}

// endpoint parses "0.0.0.0:80", "[::1]:80", "*:80" and "127.0.0.53%lo:53".
func endpoint(s, vantage string) (fact.Endpoint, bool) {
	i := strings.LastIndexByte(s, ':')
	if i <= 0 {
		return fact.Endpoint{}, false
	}
	port, err := strconv.ParseUint(s[i+1:], 10, 16)
	if err != nil {
		return fact.Endpoint{}, false
	}
	address, _, _ := strings.Cut(s[:i], "%") // the interface it is bound to
	return fact.Endpoint{Host: strings.Trim(address, "[]"), Port: uint16(port), Vantage: vantage}, true
}

// boundTo returns the interface of "0.0.0.0%virbr0:67". That of a link-local
// address, as in "[fe80::1]%eth0:546", is only a part of it.
func boundTo(s string) string {
	address, after, found := strings.Cut(s, "%")
	if !found || strings.HasPrefix(strings.ToLower(strings.Trim(address, "[]")), "fe80:") {
		return ""
	}
	return strings.TrimSuffix(after[:strings.LastIndexByte(after, ':')], "]")
}

var (
	hasID = regexp.MustCompile(`[0-9a-f]{64}`)
	// A name may imitate an entry, such as `",pid=1,fd=3)`. Taking the longest
	// one of at most 15 bytes always ends at the real PID.
	user = regexp.MustCompile(`\("(?s:.{0,15})",pid=(\d+),fd=\d+\)`)
)

// owner picks one of the processes that share a socket: the oldest, usually the
// parent of the workers. systemd also holds the sockets it opened for a service,
// so it is only the answer when it is alone.
//
// ponytail: the lowest PID is not the oldest once PIDs have wrapped around. The
// parent would be exact, but only the process collector knows it.
func owner(users string) int {
	best := 0
	for _, m := range user.FindAllStringSubmatch(users, -1) {
		pid, err := strconv.Atoi(m[1])
		if err == nil && (best == 0 || best == 1 || pid != 1 && pid < best) {
			best = pid
		}
	}
	return best
}
