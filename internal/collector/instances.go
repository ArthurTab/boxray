package collector

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// Instance is one running copy of a program.
type Instance struct {
	Ref     fact.Ref // container if containerised, else unit, else process
	PID     int
	Vantage string  // pass it to every fact.Endpoint read from this instance
	FS      host.FS // the machine's files, or the container's
}

// ManagerOf returns "pm2" or "supervisor" for the name of the process of one, or "".
func ManagerOf(program string) string {
	switch {
	case program == "supervisord":
		return "supervisor"
	case strings.HasPrefix(program, "PM2 v"): // "PM2 v6.0.8: God"
		return "pm2"
	}
	return ""
}

// Instances returns one entry per container, unit or standalone process whose
// program name is in names, by increasing PID. Worker processes are folded into
// their parent.
func Instances(in Input, names ...string) []Instance {
	processes := map[int]fact.Process{}
	var list []fact.Container
	containers := map[string]fact.Container{}
	for _, f := range in.Known {
		switch f := f.(type) {
		case fact.Process:
			processes[f.PID] = f
		case fact.Container:
			containers[f.ID] = f
			list = append(list, f)
		}
	}

	fact.AssignContainers(processes, fact.MainPIDs(processes, list))

	var found []fact.Process
	for _, p := range processes {
		parent, ok := processes[p.PPID]
		worker := ok && parent.Name == p.Name
		// The files of a virtual machine or system container are not those of this one.
		if slices.Contains(names, p.Name) && !worker && p.Guest == "" {
			found = append(found, p)
		}
	}
	slices.SortFunc(found, func(a, b fact.Process) int { return cmp.Compare(a.PID, b.PID) })

	var instances []Instance
	for _, p := range found {
		i := Instance{PID: p.PID, FS: in.Host}
		switch {
		case p.ContainerID != "":
			// A container that no collector described has no runtime: reading its
			// files fails, which is better than reading those of the machine.
			c := containers[p.ContainerID]
			i.Ref = fact.Ref{Kind: fact.RefContainer, ID: p.ContainerID}
			if c.User != "" {
				c.Runtime = "" // the daemon of root does not know it
			}
			i.FS = in.Host.ContainerFS(c.Runtime, p.ContainerID)
			if !c.HostNet {
				i.Vantage = p.ContainerID
			}
		case p.Unit != "" && !managed(p, processes):
			i.Ref = fact.Ref{Kind: fact.RefUnit, ID: p.Unit}
		default:
			i.Ref = fact.ProcessRef(p.PID)
		}
		if !slices.ContainsFunc(instances, func(other Instance) bool { return other.Ref == i.Ref }) {
			instances = append(instances, i)
		}
	}
	return instances
}

// managed tells whether a process manager runs p. The unit is then that of the
// manager, and of everything else that it runs.
func managed(p fact.Process, processes map[int]fact.Process) bool {
	for range len(processes) {
		parent, ok := processes[p.PPID]
		if !ok {
			return false
		}
		if ManagerOf(parent.Name) != "" {
			return true
		}
		p = parent
	}
	return false
}
