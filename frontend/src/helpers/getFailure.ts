/** What stops a scan, by what boxray or ssh say. Each is a key of `machines.reasons`. */
const FAILURES = {
	hostChanged: /REMOTE HOST IDENTIFICATION HAS CHANGED/,
	hostUnknown: /Host key verification failed/,
	sudoPassword: /sudo needs a password/,
	sudoMissing: /sudo is not installed on the target/,
	denied: /Permission denied \(/,
	noSuchHost: /Could not resolve hostname/,
	refused: /Connection refused/,
	unreachable: /timed out|No route to host|Network is unreachable|Host is down/,
	notLinux: /only Linux machines can be scanned/,
	sshMissing: /the ssh program is not installed/,
	otherMachine: /is another machine|was saved as another machine/,
	otherUser: /belongs to another user/,
}

export type Failure = keyof typeof FAILURES

/** Undefined when it is not a usual one: the output then speaks for itself. */
export function getFailure(output: string): Failure | undefined {
	return (Object.keys(FAILURES) as Failure[]).find(key => FAILURES[key].test(output))
}
