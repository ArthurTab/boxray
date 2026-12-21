// Package caddy reads the routes of the Caddy web server.
package caddy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

const adminPort = 2019

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "caddy", Summary: "Domains and upstreams of the Caddy web server", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	instances := collector.Instances(in, "caddy")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	for _, inst := range instances {
		where := inst.Ref.ID
		if inst.Ref.Kind != fact.RefUnit {
			where = "a " + string(inst.Ref.Kind) // IDs would differ at each scan
		}
		diagnose := func(level collector.Level, code, format string, args ...any) {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level: level, Code: code, Message: "caddy in " + where + ": " + fmt.Sprintf(format, args...),
			})
		}

		data, err := read(ctx, in, inst, instances)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if errors.Is(err, fs.ErrPermission) {
			diagnose(collector.LevelWarning, "permission_denied", "its configuration is not readable")
			continue
		}
		if err != nil {
			diagnose(collector.LevelWarning, "unresolved_value", "neither its admin API nor its saved configuration is available")
			continue
		}

		c, err := parse(data)
		if err != nil {
			// Not the error itself, which could quote the configuration.
			diagnose(collector.LevelWarning, "parse_error", "its configuration was not fully understood")
		}
		for _, r := range c.routes {
			r.By = inst.Ref
			for i := range r.Upstreams {
				r.Upstreams[i].Vantage = inst.Vantage
			}
			res.Facts = append(res.Facts, r)
		}
		if c.unresolved > 0 {
			diagnose(collector.LevelWarning, "unresolved_value", "%d hosts or upstreams depend on values known only at run time", c.unresolved)
		}
		if c.sockets > 0 {
			diagnose(collector.LevelInfo, "unresolved_value", "%d upstreams are Unix sockets, which are not followed", c.sockets)
		}
	}
	return res, nil
}

// read returns the running configuration, as JSON, from the admin API or from
// the copy that Caddy saves each time it changes.
//
// `caddy adapt` is not used: it would run a program of the target on its
// configuration, with the environment of boxray instead of that of Caddy.
func read(ctx context.Context, in collector.Input, inst collector.Instance, all []collector.Instance) ([]byte, error) {
	if ownsAdminAPI(in.Known, inst, all) {
		if data, err := readAPI(ctx, in.Host); err == nil {
			return data, nil
		}
	}
	paths := []string{"/config/caddy/autosave.json", "/root/.config/caddy/autosave.json"}
	if inst.Ref.Kind != fact.RefContainer {
		home, err := home(ctx, in, inst, all)
		if err != nil {
			return nil, err
		}
		paths = []string{path.Join(home, ".config/caddy/autosave.json")}
	}
	var failure error
	for _, p := range paths {
		data, err := inst.FS.ReadFile(ctx, p)
		if err == nil {
			return data, nil
		}
		if failure == nil || errors.Is(err, fs.ErrPermission) {
			failure = err
		}
	}
	return nil, failure
}

// ownsAdminAPI avoids giving the routes of one Caddy to another: only one can
// have the port on the machine. The API inside a container is out of reach.
func ownsAdminAPI(known []fact.Fact, inst collector.Instance, all []collector.Instance) bool {
	if inst.Vantage != "" {
		return false
	}
	for _, f := range known {
		l, ok := f.(fact.Listener)
		if ok && l.Endpoint.Port == adminPort && l.Endpoint.Vantage == "" && l.Protocol == "tcp" && l.PID != 0 {
			return l.PID == inst.PID
		}
	}
	// The owner is hidden: only trust it when there is no choice.
	onMachine := 0
	for _, i := range all {
		if i.Vantage == "" {
			onMachine++
		}
	}
	return onMachine == 1
}

func readAPI(ctx context.Context, h host.Host) ([]byte, error) {
	dial := func(ctx context.Context, _, address string) (net.Conn, error) { return h.Dial(ctx, address) }
	client := http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{DialContext: dial, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	// GET only: this API can also reconfigure the server.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost:"+strconv.Itoa(adminPort)+"/config/", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, host.MaxRead+1))
	if err == nil && len(data) > host.MaxRead {
		err = host.ErrTooLarge
	}
	return data, err
}

// home finds the home directory of the user that runs a Caddy of the machine,
// under which it saves its configuration.
//
// ponytail: a custom XDG_CONFIG_HOME is missed. Only the environment of the
// process has it, among secrets.
func home(ctx context.Context, in collector.Input, inst collector.Instance, all []collector.Instance) (string, error) {
	users := map[int]string{}
	for _, f := range in.Known {
		if p, ok := f.(fact.Process); ok {
			users[p.PID] = p.User
		}
	}
	name := users[inst.PID]
	for _, other := range all {
		if other.PID != inst.PID && other.Ref.Kind != fact.RefContainer && users[other.PID] == name {
			return "", errors.New("several instances share one saved configuration")
		}
	}
	data, err := in.Host.ReadFile(ctx, "/etc/passwd")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(data)) {
		// name:password:uid:gid:comment:home:shell
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) == 7 && (f[0] == name || f[2] == name) && path.IsAbs(f[5]) {
			return f[5], nil
		}
	}
	return "", errors.New("unknown user")
}
