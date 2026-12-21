package collector

import (
	"cmp"
	"slices"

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

// Instances returns one entry per container, unit or standalone process whose
// program name is in names, by increasing PID. Worker processes are folded into
// their parent.
func Instances(in Input, names ...string) []Instance {
	processes := map[int]fact.Process{}
	containers := map[string]fact.Container{}
	mainPID := map[int]string{}
	for _, f := range in.Known {
		switch f := f.(type) {
		case fact.Process:
			processes[f.PID] = f
		case fact.Container:
			containers[f.ID] = f
			if f.PID != 0 {
				mainPID[f.PID] = f.ID
			}
		}
	}

	var found []fact.Process
	for _, p := range processes {
		if p.ContainerID == "" {
			p.ContainerID = mainPID[p.PID] // where ps cannot show cgroups
		}
		parent, ok := processes[p.PPID]
		worker := ok && parent.Name == p.Name
		if slices.Contains(names, p.Name) && !worker {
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
			i.FS = in.Host.ContainerFS(c.Runtime, p.ContainerID)
			if !c.HostNet {
				i.Vantage = p.ContainerID
			}
		case p.Unit != "":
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
