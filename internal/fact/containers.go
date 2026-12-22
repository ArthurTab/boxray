package fact

// MainPIDs maps the PIDs of the main processes of containers to container IDs. Of a
// container that a user runs without root, whose files that user writes, the PID is
// only believed if the parent process belongs to the same user.
func MainPIDs(processes map[int]Process, containers []Container) map[int]string {
	mainPID := map[int]string{}
	for _, c := range containers {
		if c.PID == 0 {
			continue
		}
		if c.User != "" {
			parent, ok := processes[processes[c.PID].PPID]
			if _, taken := mainPID[c.PID]; taken || !ok || parent.User != c.User {
				continue
			}
		}
		mainPID[c.PID] = c.ID
	}
	return mainPID
}

// AssignContainers completes the ContainerID of processes where cgroups are not
// known, as with BusyBox: it is that of the nearest ancestor which is the main
// process of a container. mainPID maps the PID of those to container IDs.
func AssignContainers(processes map[int]Process, mainPID map[int]string) {
	for pid, p := range processes {
		if p.ContainerID != "" || p.Unit != "" || p.Guest != "" {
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
