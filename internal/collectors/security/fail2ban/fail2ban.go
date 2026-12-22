// Package fail2ban lists what fail2ban watches.
package fail2ban

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "fail2ban", Summary: "Active jails of fail2ban", Phase: collector.Service}
}

// Collect does not ask for the status of each jail, which lists the addresses of
// people.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	warn := func(code, message string) (collector.Result, error) {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{Level: collector.LevelWarning, Code: code, Message: message})
		return res, nil
	}
	instances := collector.Instances(in, "fail2ban-server")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	// The client would talk to the one of the machine.
	inst := instances[0]
	for _, i := range instances {
		if i.Ref.Kind != fact.RefContainer {
			inst = i
			break
		}
	}
	if inst.Ref.Kind == fact.RefContainer {
		return warn("unresolved_value", "it runs in a container, where its jails cannot be read")
	}
	if !in.Host.Info().Elevated {
		return warn("permission_denied", "only root can ask fail2ban for its jails; run with --sudo")
	}
	out, err := in.Host.Run(ctx, host.Command{Args: []string{"fail2ban-client", "status"}, Privileged: true})
	if errors.Is(err, fs.ErrNotExist) {
		return warn("command_missing", "fail2ban-client is not installed")
	}
	if err != nil {
		return res, err
	}
	jails, ok := parse(string(out.Stdout))
	if out.ExitCode != 0 || !ok {
		return warn("unsupported_output", "fail2ban did not give its jails")
	}
	if len(jails) > 0 {
		res.Facts = append(res.Facts, fact.Detail{At: inst.Ref, Name: fact.Jails, Values: jails})
	}
	return res, nil
}

var jail = regexp.MustCompile(`^[\w.-]{1,64}$`)

// parse reads
//
//	Status
//	|- Number of jail:	2
//	`- Jail list:	nginx-http-auth, sshd
func parse(s string) (jails []string, ok bool) {
	_, list, ok := strings.Cut(s, "Jail list:")
	if !ok {
		return nil, false
	}
	list, _, _ = strings.Cut(list, "\n")
	for name := range strings.SplitSeq(list, ",") {
		if name = strings.TrimSpace(name); jail.MatchString(name) {
			jails = append(jails, name)
		}
	}
	return jails, true
}
