// Package sshd tells how people can log in with OpenSSH.
package sshd

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "sshd", Summary: "Whether SSH accepts passwords, and root", Phase: collector.Service}
}

const configPath = "/etc/ssh/sshd_config"

// Collect reads files: `sshd -T` needs the private keys of the machine.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	instances := collector.Instances(in, "sshd")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	for _, inst := range instances {
		c := config{values: map[string]string{}}
		data, err := inst.FS.ReadFile(ctx, configPath)
		if err == nil {
			err = c.read(ctx, inst, string(data), 0)
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		diagnose := func(level collector.Level, code, message string) {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{Level: level, Code: code, Message: message})
		}
		if errors.Is(err, fs.ErrPermission) {
			diagnose(collector.LevelWarning, "permission_denied", "the configuration of an SSH server is not readable")
			continue
		}
		if err != nil {
			diagnose(collector.LevelWarning, "unresolved_value", "the configuration of an SSH server could not be found")
			continue
		}
		root, password := c.logins()
		res.Facts = append(res.Facts,
			fact.Detail{At: inst.Ref, Name: fact.RootLogin, Values: []string{root}},
			fact.Detail{At: inst.Ref, Name: fact.PasswordLogin, Values: []string{password}},
		)
		if c.conditional {
			diagnose(collector.LevelInfo, "unresolved_value", "an SSH server has other rules for some users or addresses, which are not read")
		}
	}
	return res, nil
}

type config struct {
	values      map[string]string // lowercase; the first one wins
	files       int
	conditional bool // there are Match blocks
}

const (
	maxDepth = 16 // as in OpenSSH
	maxFiles = 100
)

func (c *config) read(ctx context.Context, inst collector.Instance, data string, depth int) error {
	matching := false
	for line := range strings.Lines(data) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		end := strings.IndexAny(line, " \t=")
		if end < 0 {
			continue
		}
		key, value := strings.ToLower(line[:end]), strings.Trim(line[end:], " \t=")
		if key == "match" {
			matching = !strings.EqualFold(value, "all")
			c.conditional = c.conditional || matching
			continue
		}
		if matching {
			continue
		}
		if key != "include" {
			value, _, _ = strings.Cut(value, " #")
			if _, seen := c.values[key]; !seen {
				c.values[key] = strings.ToLower(strings.Trim(value, `" `))
			}
			continue
		}
		for pattern := range strings.FieldsSeq(value) {
			if pattern = strings.Trim(pattern, `"`); !path.IsAbs(pattern) {
				pattern = "/etc/ssh/" + pattern
			}
			names, err := inst.FS.Glob(ctx, pattern)
			if errors.Is(err, fs.ErrPermission) {
				return err
			}
			for _, name := range names {
				if c.files++; c.files > maxFiles || depth >= maxDepth {
					return errors.New("too many files")
				}
				more, err := inst.FS.ReadFile(ctx, name)
				if err == nil {
					err = c.read(ctx, inst, string(more), depth+1)
				}
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// logins applies the defaults of OpenSSH.
func (c *config) logins() (root, password string) {
	is := func(key, otherwise string) string {
		if v := c.values[key]; v != "" {
			return v
		}
		return otherwise
	}
	// PAM asks for the password too, under another name.
	keyboard := is("kbdinteractiveauthentication", is("challengeresponseauthentication", "yes")) != "no" && is("usepam", "no") == "yes"
	password = "no"
	if (is("passwordauthentication", "yes") != "no" || keyboard) && passwordIsEnough(c.values["authenticationmethods"]) {
		password = "yes"
	}
	switch is("permitrootlogin", "prohibit-password") {
	case "no":
		return "no", password
	case "yes":
		if password == "yes" {
			return "yes", password
		}
	}
	return "key_only", password
}

// passwordIsEnough reads lists such as "publickey,password publickey", of which one
// must be complete.
func passwordIsEnough(methods string) bool {
	if methods == "" || methods == "any" {
		return true
	}
	return slices.ContainsFunc(strings.Fields(methods), func(list string) bool {
		return !slices.ContainsFunc(strings.Split(list, ","), func(m string) bool {
			m, _, _ = strings.Cut(m, ":")
			return m != "password" && m != "keyboard-interactive"
		})
	})
}
