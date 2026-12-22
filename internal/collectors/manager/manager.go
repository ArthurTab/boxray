// Package manager names the programs that PM2 and Supervisor run.
package manager

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

// maxFiles limits what is read for one manager.
const maxFiles = 200

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "manager", Summary: "Programs that PM2 and Supervisor run", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	r := reader{ctx: ctx, in: in, processes: map[int]fact.Process{}}
	var managers []fact.Process
	for _, f := range in.Known {
		if p, ok := f.(fact.Process); ok {
			r.processes[p.PID] = p
			// In a container, the container is what people know.
			if collector.ManagerOf(p.Name) != "" && p.ContainerID == "" && p.Guest == "" {
				managers = append(managers, p)
			}
		}
	}
	if len(managers) == 0 {
		return r.res, collector.ErrAbsent
	}
	for _, m := range managers {
		var err error
		if collector.ManagerOf(m.Name) == "pm2" {
			err = r.pm2(m)
		} else {
			err = r.supervisor(m)
		}
		if ctx.Err() != nil {
			return r.res, ctx.Err()
		}
		switch {
		case errors.Is(err, fs.ErrPermission):
			r.diagnose(collector.LevelWarning, "permission_denied", "what "+collector.ManagerOf(m.Name)+" runs is not readable")
		case err != nil:
			r.diagnose(collector.LevelWarning, "unresolved_value", "what "+collector.ManagerOf(m.Name)+" runs could not be found")
		}
	}
	return r.res, nil
}

type reader struct {
	ctx       context.Context
	in        collector.Input
	processes map[int]fact.Process
	res       collector.Result
}

func (r *reader) diagnose(level collector.Level, code, message string) {
	r.res.Diagnostics = append(r.res.Diagnostics, collector.Diagnostic{Level: level, Code: code, Message: message})
}

func (r *reader) add(pid int, manager fact.Process, name string) {
	r.res.Facts = append(r.res.Facts, fact.App{PID: pid, User: manager.User, Name: name, By: collector.ManagerOf(manager.Name)})
}

var (
	pidFile = regexp.MustCompile(`^(.+)-\d+\.pid$`)
	plain   = regexp.MustCompile(`^[\p{L}\p{N}@][\p{L}\p{N} _.:@/+-]{0,99}$`)
)

// pm2 reads the PID of each application from a file whose name has that of the
// application. The command pm2 would start a daemon, and dump.pm2 has the whole
// environment of each application.
func (r *reader) pm2(daemon fact.Process) error {
	users, err := collector.Users(r.ctx, r.in.Host)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.Name != daemon.User && u.UID != daemon.User {
			continue
		}
		files, err := r.in.Host.Glob(r.ctx, path.Join(u.Home, ".pm2/pids/*.pid"))
		if err != nil {
			return err
		}
		for _, file := range files[:min(len(files), maxFiles)] {
			m := pidFile.FindStringSubmatch(path.Base(file))
			if m == nil || !plain.MatchString(m[1]) {
				continue
			}
			data, err := r.in.Host.ReadFile(r.ctx, file)
			if err != nil {
				continue // the application just stopped
			}
			// These files stay after a crash, and their owner can write anything.
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if p, ok := r.processes[pid]; err == nil && ok && p.PPID == daemon.PID {
				r.add(pid, daemon, m[1])
			}
		}
		return nil
	}
	return fs.ErrNotExist
}

// supervisor compares the programs of the configuration with the processes that it
// started. There is no file with their PIDs, and supervisorctl needs a password on
// some machines.
func (r *reader) supervisor(daemon fact.Process) error {
	programs, err := r.programs()
	if err != nil {
		return err
	}
	children, commands := map[string][]int{}, map[string]int{}
	for pid, p := range r.processes {
		if p.PPID == daemon.PID {
			children[p.Name] = append(children[p.Name], pid)
		}
	}
	for _, p := range programs {
		commands[p.command]++
	}
	unsure := 0
	for _, p := range programs {
		pids := children[p.command]
		switch {
		case len(pids) == 0: // stopped, or it became another program
		case commands[p.command] > 1 || len(pids) > 1:
			unsure++
		default:
			r.add(pids[0], daemon, p.name)
		}
	}
	if unsure > 0 {
		r.diagnose(collector.LevelInfo, "unresolved_value", fmt.Sprintf("%d programs of supervisor run the same command as others, so which is which is not known", unsure))
	}
	return nil
}

type program struct{ name, command string }

func (r *reader) programs() (all []program, err error) {
	failure := fs.ErrNotExist
	for _, main := range []string{"/etc/supervisor/supervisord.conf", "/etc/supervisord.conf"} {
		data, err := r.in.Host.ReadFile(r.ctx, main)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				failure = err
			}
			continue
		}
		all, includes := parse(string(data))
		left := maxFiles
		for _, pattern := range includes {
			if !path.IsAbs(pattern) {
				pattern = path.Join(path.Dir(main), pattern)
			}
			files, err := r.in.Host.Glob(r.ctx, pattern)
			if errors.Is(err, fs.ErrPermission) {
				return all, err
			}
			for _, f := range files {
				if left--; left < 0 {
					break
				}
				data, err := r.in.Host.ReadFile(r.ctx, f)
				if err != nil {
					return all, err
				}
				more, _ := parse(string(data)) // an included file includes nothing
				all = append(all, more...)
			}
		}
		return all, nil
	}
	return nil, failure
}

// parse returns the programs of a file, and the files that it includes. Of a command,
// only the name of the program is kept; variables are not looked at.
func parse(s string) (all []program, includes []string) {
	section := ""
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, "["); ok {
			section, _, _ = strings.Cut(name, "]")
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		words := strings.Fields(value)
		if len(words) == 0 {
			continue
		}
		switch strings.TrimSpace(key) {
		case "files":
			if section == "include" {
				includes = append(includes, words...)
			}
		case "command":
			name, ok := strings.CutPrefix(section, "program:")
			command := path.Base(strings.Trim(words[0], `"'`))
			if ok && plain.MatchString(name) && !strings.Contains(command, "%(") {
				// Linux cuts the names of processes.
				all = append(all, program{name, command[:min(len(command), 15)]})
			}
		}
	}
	return all, includes
}
