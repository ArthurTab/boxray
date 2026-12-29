// Package cli parses the command line and wires the scan together.
package cli

import (
	"context"
	"fmt"
	"io"
	"runtime/debug"
	"strings"
	"text/tabwriter"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collectors"
)

const (
	exitOK         = 0
	exitNoResult   = 1
	exitUsage      = 2
	exitIncomplete = 3 // with --strict
)

const usage = `Usage:
  boxray scan [flags]    scan a machine and write the result as JSON
  boxray ui [file]       show the saved machines, or a result, in the browser
  boxray diff <machine>  tell what changed between its last two scans
  boxray diff <old.json> <new.json>
                         the same, for two results
  boxray machines        list the machines saved with "boxray scan --save"
  boxray machines remove <name>
                         forget a machine and delete its scans
  boxray collectors      list collectors, their phase and summary
  boxray version

Run "boxray scan -h" or "boxray ui -h" for the flags.
`

// Run executes boxray and returns its exit code. args excludes the program name.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return exitUsage
	}
	command, rest := args[0], args[1:]
	switch command {
	case "scan":
		return runScan(ctx, rest, stdout, stderr)
	case "ui":
		return runUI(ctx, rest, stderr)
	case "diff":
		return runDiff(rest, stdout, stderr)
	case "machines":
		return runMachines(rest, stdout, stderr)
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(stdout, usage)
		return exitOK
	case "collectors", "version":
		if len(rest) > 0 {
			logf(stderr, "%s takes no arguments", command)
			return exitUsage
		}
		if command == "version" {
			_, _ = fmt.Fprintln(stdout, version())
		} else {
			listCollectors(stdout, collectors.All())
		}
		return exitOK
	}
	logf(stderr, "unknown command %q", command)
	_, _ = fmt.Fprint(stderr, usage)
	return exitUsage
}

func listCollectors(w io.Writer, cs []collector.Collector) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tPHASE\tSUMMARY")
	for _, c := range cs {
		info := c.Info()
		phase := "base"
		if info.Phase == collector.Service {
			phase = "service"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", info.Name, phase, info.Summary)
	}
	_ = tw.Flush()
}

// version comes from the tag that Go records in the binary.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

func logf(stderr io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(stderr, "boxray: "+format+"\n", args...)
}
