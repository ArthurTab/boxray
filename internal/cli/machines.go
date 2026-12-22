package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"text/tabwriter"
	"time"

	"github.com/ArthurTab/boxray/internal/store"
)

func runMachines(args []string, stdout, stderr io.Writer) int {
	s, err := store.Open()
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	switch {
	case len(args) == 0:
		err = listMachines(s, stdout, stderr)
	case len(args) == 1 && (args[0] == "-h" || args[0] == "--help"):
		_, _ = fmt.Fprint(stdout, usage)
	case len(args) == 2 && args[0] == "remove":
		if err = s.Remove(args[1]); errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("no machine is saved as %q", args[1])
		}
	default:
		logf(stderr, "usage: boxray machines [remove <name>]")
		return exitUsage
	}
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	return exitOK
}

func listMachines(s *store.Store, stdout, stderr io.Writer) error {
	machines, err := s.Machines()
	if err != nil {
		return err
	}
	if len(machines) == 0 {
		logf(stderr, "no machine is saved; add one with: boxray scan --save <name> --host <destination>")
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tADDRESS\tSCANS\tLAST SCAN")
	for _, m := range machines {
		scans, err := s.Scans(m.Name)
		if err != nil {
			return err
		}
		address, last := m.Address(), "-"
		if address == "" {
			address = "-" // only imported
		}
		if len(scans) > 0 {
			last = scans[0].Local().Format(time.DateTime)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", m.Name, address, len(scans), last)
	}
	return tw.Flush()
}
