package fact

// AssignContainers completes the ContainerID of processes where cgroups are not
// known, as with BusyBox: it is that of the nearest ancestor which is the main
// process of a container. mainPID maps the PID of those to container IDs.
func AssignContainers(processes map[int]Process, mainPID map[int]string) {
	for pid, p := range processes {
		if p.ContainerID != "" || p.Unit != "" {
			continue
		}
		ancestor := p
		for range len(processes) { // a bound, in case PIDs were reused into a loop
			if id := mainPID[ancestor.PID]; id != "" {
				p.ContainerID = id
				processes[pid] = p
				break
			}
			next, ok := processes[ancestor.PPID]
			if !ok {
				break
			}
			ancestor = next
		}
	}
}
