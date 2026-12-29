import type {Machine, SavedScan} from '@/client/machines'

/** What boxray accepts as a name, for the `pattern` of a field. */
export const NAME_PATTERN = '[a-z0-9][a-z0-9._\\-]*'
export const NAME_LENGTH = 63

/** Makes the name of a machine from the one that it gives itself. */
export function getMachineName(hostname = ''): string {
	return hostname.toLowerCase().replace(/[^a-z0-9._-]+/g, '-').replace(/^[^a-z0-9]+/, '').slice(0, NAME_LENGTH)
}

/** The command that does the same scan in a terminal, where ssh and sudo can ask questions. */
export function getScanCommand({name, host, sudo}: Pick<Machine, 'name' | 'host' | 'sudo'>): string {
	return [
		`boxray scan --save ${name}`,
		host && `--host ${quote(host)}`,
		sudo && '--ask-sudo-password',
	].filter(Boolean).join(' ')
}

function quote(text: string): string {
	return /^[\w@.:/-]+$/.test(text) ? text : `'${text.replaceAll('\'', '\'\\\'\'')}'`
}

/** Those that a scan can be compared with, the latest first. */
export function getEarlierScans(machine: Machine | undefined, scan: string): SavedScan[] {
	const scans = machine?.scans ?? []
	const index = scans.findIndex(({id}) => id === scan)
	return index < 0 ? [] : scans.slice(index + 1)
}
