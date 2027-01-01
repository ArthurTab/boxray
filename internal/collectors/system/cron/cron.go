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
	// Debian ignores names with a dot, so that disabled files can stay.
	noDots := slices.Contains([]string{"debian", "ubuntu", "raspbian", "linuxmint"}, in.Host.Info().OS)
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
		jobs, n := parse(data, name, user, maxJobs-len(res.Facts))
		bad += n
		for _, j := range jobs {
			res.Facts = append(res.Facts, j)
		}
	}

	read("/etc/crontab", "")
	system, _ := list("/etc/cron.d")
	for _, name := range system {
		if !noDots || !strings.Contains(path.Base(name), ".") {
			read(name, "")
		}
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
	for _, dir := range []string{
		"/etc/cron.hourly", "/etc/cron.daily", "/etc/cron.weekly", "/etc/cron.monthly", "/etc/cron.yearly",
		"/etc/periodic/15min", "/etc/periodic/hourly", "/etc/periodic/daily", "/etc/periodic/weekly", "/etc/periodic/monthly", // Alpine
	} {
		schedule := "@" + dir[strings.LastIndexAny(dir, "./")+1:]
		if schedule == "@15min" {
			schedule = "*/15 * * * *"
		}
		names, _ := list(dir)
		for _, name := range names {
			base := path.Base(name)
			// The first only keeps the records of anacron.
			if base == "0anacron" || noDots && strings.Contains(base, ".") || len(res.Facts) >= maxJobs {
				continue
			}
			res.Facts = append(res.Facts, fact.Job{Name: base, Schedule: schedule, User: "root", Program: base, Source: dir, Backup: collector.BackupName(base), DDNS: collector.DDNSName(base)})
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
	if len(res.Facts) >= maxJobs {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error", Message: "there are too many jobs, some are missing",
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

// maxJobs protects the memory of the machine from the crontab of a local user.
const maxJobs = 10_000

// periodic matches the directories whose files Collect lists.
var periodic = regexp.MustCompile(`/etc/(cron\.(hourly|daily|weekly|monthly|yearly)|periodic/(15min|hourly|daily|weekly|monthly))(/|\W|$)`)

// leftover matches files that cron ignores: those of package managers and
// editors.
var leftover = regexp.MustCompile(`~$|\.(rpm|dpkg-)\w+$|\.(bak|swp|disabled)$`)

var (
	field      = regexp.MustCompile(`^[\w*/,~-]+$`)
	assignment = regexp.MustCompile(`^\w+\+?\s*=`)
	userName   = regexp.MustCompile(`^[\w.$-]+$`)
)

// parse reads a crontab. user is empty for a system one, where each line names
// its user. Nothing of a line that is not understood is kept. It stops after limit
// jobs.
func parse(data []byte, source, user string, limit int) (jobs []fact.Job, bad int) {
	seen := map[string]int{}
	for line := range strings.Lines(string(data)) {
		if len(jobs) >= limit {
			break
		}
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
		if name == "run-parts" && periodic.MatchString(rest) {
			continue // the files of its directory are listed instead
		}
		job := fact.Job{Name: name, Schedule: strings.Join(words, " "), User: owner, Program: name, Source: source, Backup: collector.BackupName(name), DDNS: collector.DDNSName(name)}
		if job.DDNS == "" {
			job.DDNS = collector.DDNSCommand(rest)
		}
		if job.DDNS == "" {
			job.DDNS = ddns(rest)
		}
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

	// address matches what is not a command but a URL, maybe without its scheme, as
	// when a line of a system crontab lacks its user.
	address = regexp.MustCompile(`://|^[^/.~$][^/]*\.[^/]*/`)

	// preparation is not the job: the next command is.
	preparation = []string{"cd", "test", "[", "[[", "export", "set", "umask", ".", "source", ":", "true", "sleep", "ulimit", "fi", "done", "}"}
	// transparent words are followed by a command.
	transparent = []string{"{", "if", "then", "else", "elif", "while", "do", "!", "exec", "command", "sudo", "nohup", "env", "time", "chronic", "setsid", "ionice", "nice"}
)

// program finds the name of the program that a shell command is about. It never
// returns an argument or part of an assignment, which often hold secrets.
func program(command string) string {
	first := ""
	for _, words := range split(command) {
		name := ""
		prepares := false
		for i := 0; i < len(words); i++ {
			w := words[i]
			if j := strings.IndexAny(w, "<>"); j >= 0 { // a redirection, maybe right after a word
				if j == len(w)-1 {
					i++ // the file is the next word
				}
				if w = strings.TrimRight(w[:j], "0123456789&"); w == "" {
					continue
				}
			}
			if strings.Contains(w, "=") { // an assignment, or an argument of env
				continue
			}
			if name != "" && strings.HasPrefix(w, "-") {
				// An option of that wrapper: its value could follow. "command -v"
				// only looks for a program.
				prepares = name == "command"
				break
			}
			if address.MatchString(w) { // its last part can be a token
				return "unknown"
			}
			name = path.Base(w)
			if !slices.Contains(transparent, name) {
				// "perl -e 'sleep rand 60'" delays the next command.
				prepares = i+1 < len(words) && (words[i+1] == "-e" || words[i+1] == "-c") && interpreter.MatchString(name)
				break
			}
		}
		if !safeName.MatchString(name) || strings.HasPrefix(name, "-") {
			continue
		}
		if !prepares && !slices.Contains(preparation, name) {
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

var interpreter = regexp.MustCompile(`^(perl|python|ruby)[\d.]*$`)

// ddns finds a tool for dynamic DNS in the path of a script that a shell command runs,
// such as "bash ~/duckdns/update.sh". Other arguments do not count: saving that
// directory is not an update.
func ddns(command string) string {
	for _, words := range split(command) {
		left := 1 // how many words can still be the script
		for _, w := range words {
			base := path.Base(w)
			if left == 0 {
				break
			}
			if strings.HasPrefix(w, "-") {
				if left == 1 && slices.Contains([]string{"-c", "-e", "-m"}, w) { // code, not a script
					break
				}
				continue
			}
			if strings.ContainsAny(w, "= \t<>") || slices.Contains(transparent, base) || runner.MatchString(base) {
				continue
			}
			if base == "flock" || base == "timeout" { // a file or a duration, then the command
				left = 2
				continue
			}
			left--
			if tool := collector.DDNSName(base); tool != "" {
				return tool
			}
			if dir := path.Dir(w); dir != "." {
				if tool := collector.DDNSName(path.Base(dir)); tool != "" {
					return tool
				}
			}
		}
	}
	return ""
}

var runner = regexp.MustCompile(`^(ba|da|z|k)?sh$|^(perl|python|ruby|php|node)[\d.]*$`)

// split cuts a command line into simple commands, and those into words. It
// returns nothing for a command with an unfinished quote, and stops at what it
// cannot follow: taking part of a value for a command would publish it.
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
		rest := command[i:]
		switch {
		case c == '\\' && quote != '\'' && i+1 < len(command):
			i++
			b.WriteByte(command[i])
			started = true
		case c == '$' && quote != '\'' && (strings.HasPrefix(rest, "${") || strings.HasPrefix(rest, "$((")):
			n := expansion(rest)
			if n == 0 {
				return append(commands, words)
			}
			b.WriteByte('$')
			started = true
			i += n - 1
		case quote == '"' && (c == '`' || strings.HasPrefix(rest, "$(")): // has quotes of its own
			return append(commands, words)
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			b.WriteByte(c)
		case c == '"' || c == '\'' || c == '`':
			quote, started = c, true
		case c == '%' || c == '#' && !started: // the input of the command, a comment
			endWord()
			return append(commands, words)
		case c == ' ' || c == '\t':
			endWord()
		case c == '&' && (i > 0 && strings.IndexByte("<>", command[i-1]) >= 0 || strings.HasPrefix(rest, "&>")): // 2>&1
			b.WriteByte(c)
			started = true
		case c == '(' && strings.HasSuffix(b.String(), "="): // a list of values
			return append(commands, words)
		case strings.IndexByte(";|&()", c) >= 0:
			// Also ends an assignment such as X=$(a b), whose content is a command.
			endWord()
			commands = append(commands, words)
			words = nil
			if c == ')' && len(rest) > 1 && strings.IndexByte(" \t;|&)", rest[1]) < 0 {
				return commands // the rest of a value
			}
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

// expansion returns the length of the "${...}" or "$((...))" that s starts with,
// or 0 if it is not simple.
func expansion(s string) int {
	depth := 0
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '{', '(':
			depth++
		case '}', ')':
			if depth--; depth == 0 {
				return i + 1
			}
		case '\\':
			if i++; i == len(s) || s[i] != '%' { // "$((RANDOM \% 60))"
				return 0
			}
		case '"', '\'', '`':
			return 0
		}
	}
	return 0
}
