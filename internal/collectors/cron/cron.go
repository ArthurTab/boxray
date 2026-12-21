// Package cron lists the jobs of cron: system and user crontabs, and the
// directories such as /etc/cron.daily.
package cron

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "cron", Summary: "Jobs of cron, without their arguments", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	// Debian installs /etc/cron.daily without cron: files alone prove nothing.
	instances := collector.Instances(in, "cron", "crond")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	inside := 0
	for _, inst := range instances {
		if inst.Ref.Kind == fact.RefContainer {
			inside++
		}
	}
	if inside > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelInfo, Code: "unresolved_value",
			Message: fmt.Sprintf("cron runs in %d containers, whose jobs are not read", inside),
		})
	}
	if inside == len(instances) {
		return res, nil
	}

	denied, bad := 0, 0
	// list returns the files of a directory, and whether it exists.
	list := func(dir string) ([]string, bool) {
		names, err := in.Host.Glob(ctx, dir+"/*")
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false
		}
		if err != nil {
			denied++
		}
		return slices.DeleteFunc(names, func(name string) bool { return leftover.MatchString(name) }), true
	}
	read := func(name, user string) {
		data, err := in.Host.ReadFile(ctx, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return
		case err != nil:
			denied++
			return
		}
		jobs, n := parse(data, name, user)
		bad += n
		for _, j := range jobs {
			res.Facts = append(res.Facts, j)
		}
	}

	read("/etc/crontab", "")
	system, _ := list("/etc/cron.d")
	for _, name := range system {
		read(name, "")
	}
	// BusyBox, Debian, SUSE, RHEL. The first is often a link to the second.
	for _, dir := range []string{"/etc/crontabs", "/var/spool/cron/crontabs", "/var/spool/cron/tabs", "/var/spool/cron"} {
		users, ok := list(dir)
		for _, name := range users {
			read(name, path.Base(name))
		}
		if ok {
			break
		}
	}
	for _, period := range []string{"hourly", "daily", "weekly", "monthly", "yearly"} {
		dir := "/etc/cron." + period
		names, _ := list(dir)
		for _, name := range names {
			base := path.Base(name)
			if base == "0anacron" { // only keeps the records of anacron
				continue
			}
			res.Facts = append(res.Facts, fact.Job{Name: base, Schedule: "@" + period, User: "root", Program: base, Source: dir})
		}
	}

	if err := ctx.Err(); err != nil {
		return res, err
	}
	if denied > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "permission_denied",
			Message: fmt.Sprintf("%d files or directories of cron are not readable", denied),
		})
	}
	if bad > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: fmt.Sprintf("%d lines of crontabs were not understood", bad),
		})
	}
	return res, nil
}

// leftover matches files that cron ignores: those of package managers and
// editors.
var leftover = regexp.MustCompile(`~$|\.(rpm|dpkg-)\w+$|\.(bak|swp|disabled)$`)

var (
	field      = regexp.MustCompile(`^[\w*/,~-]+$`)
	assignment = regexp.MustCompile(`^\w+\+?\s*=`)
	userName   = regexp.MustCompile(`^[\w.$-]+$`)
)

// parse reads a crontab. user is empty for a system one, where each line names
// its user. Nothing of a line that is not understood is kept.
func parse(data []byte, source, user string) (jobs []fact.Job, bad int) {
	seen := map[string]int{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || assignment.MatchString(line) {
			continue
		}
		n := 5
		if line[0] == '@' {
			n = 1
		}
		if user == "" {
			n++
		}
		words := make([]string, 0, n)
		rest := strings.TrimPrefix(line, "-") // SUSE: do not log
		for range n {
			var word string
			if i := strings.IndexAny(rest, " \t"); i > 0 {
				word, rest = rest[:i], strings.TrimLeft(rest[i:], " \t")
				words = append(words, word)
			}
		}
		if len(words) < n || rest == "" {
			bad++
			continue
		}
		owner := user
		if user == "" {
			owner, words = words[n-1], words[:n-1]
		}
		valid := userName.MatchString(owner)
		for i, w := range words {
			valid = valid && field.MatchString(strings.TrimPrefix(w, "@")) && (w[0] != '@' || i == 0 && len(words) == 1)
		}
		if !valid {
			bad++
			continue
		}
		name := program(rest)
		if name == "run-parts" {
			continue // the files of its directory are listed instead
		}
		job := fact.Job{Name: name, Schedule: strings.Join(words, " "), User: owner, Program: name, Source: source}
		// Names identify jobs: the second one of a file gets a number.
		if seen[name]++; seen[name] > 1 {
			job.Name += "#" + strconv.Itoa(seen[name])
		}
		jobs = append(jobs, job)
	}
	return jobs, bad
}

var (
	safeName = regexp.MustCompile(`^[\w.+-]{1,64}$`)

	// preparation is not the job: the next command is.
	preparation = []string{"cd", "test", "[", "[[", "export", "set", "umask", ".", "source", ":", "true", "sleep", "ulimit", "fi", "done"}
	// transparent words are followed by a command.
	transparent = []string{"if", "then", "else", "elif", "while", "do", "!", "exec", "command", "sudo", "nohup", "env", "time", "chronic", "setsid", "ionice", "nice"}
)

// program finds the name of the program that a shell command is about. It never
// returns an argument or part of an assignment, which often hold secrets.
func program(command string) string {
	first := ""
	for _, words := range split(command) {
		name := ""
		for _, w := range words {
			if assignment.MatchString(w) {
				continue
			}
			if name != "" && strings.HasPrefix(w, "-") {
				break // an option of that wrapper: its value could follow
			}
			name = path.Base(w)
			if !slices.Contains(transparent, name) {
				break
			}
		}
		if !safeName.MatchString(name) || strings.HasPrefix(name, "-") {
			continue
		}
		if !slices.Contains(preparation, name) {
			return name
		}
		if first == "" {
			first = name
		}
	}
	if first == "" {
		return "unknown"
	}
	return first
}

// split cuts a command line into simple commands, and those into words. It
// returns nothing for a command with an unfinished quote.
func split(command string) (commands [][]string) {
	var words []string
	var b strings.Builder
	quote, started := byte(0), false
	endWord := func() {
		if started {
			words = append(words, b.String())
		}
		b.Reset()
		started = false
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'' && i+1 < len(command):
			i++
			b.WriteByte(command[i])
			started = true
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			b.WriteByte(c)
		case c == '"' || c == '\'' || c == '`':
			quote, started = c, true
		case c == '%': // what follows is the input of the command
			endWord()
			return append(commands, words)
		case c == ' ' || c == '\t':
			endWord()
		case strings.IndexByte(";|&(){}", c) >= 0:
			// Also ends an assignment such as X=$(a b), whose content is a command.
			endWord()
			commands = append(commands, words)
			words = nil
		default:
			b.WriteByte(c)
			started = true
		}
	}
	if quote != 0 {
		return nil
	}
	endWord()
	return append(commands, words)
}
