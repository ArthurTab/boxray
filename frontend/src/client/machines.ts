export interface SavedScan {
	id: string
	started_at: string
}

/** A machine that boxray knows, as internal/ui/machines.go describes it. */
export interface Machine {
	name: string
	/** Without it, and unless it is local, only files were imported: nobody said where it is. */
	host?: string
	local?: boolean
	sudo?: boolean
	/** False until a first scan succeeds. */
	saved: boolean
	/** The latest first. */
	scans: SavedScan[]
	running: boolean
	/** What the last scan said, if it failed. */
	failure?: string
}

export interface ScanOptions {
	host: string
	sudo: boolean
}

/** Undefined when the page is used alone, without boxray behind it. */
export async function fetchMachines(): Promise<Machine[] | undefined> {
	const response = await fetch('api/v1/machines')
	return response.ok && response.headers.get('Content-Type')?.includes('json') ? await response.json() : undefined
}

export async function fetchSavedScan(machine: string, scan: string): Promise<string> {
	return (await send('GET', `${machine}/scans/${scan}`)).text()
}

export const fetchFromMachines = (path: string) => send('GET', path)

/** Only starts it: the list of machines tells how it goes. */
export async function startScan(machine: string, options: ScanOptions) {
	await send('PUT', `${machine}/running`, JSON.stringify(options))
}

/** Stops the scan of a machine, or forgets that the last one failed. */
export async function stopScan(machine: string) {
	await send('DELETE', `${machine}/running`)
}

export async function removeMachine(machine: string) {
	await send('DELETE', machine)
}

/** Saves the text of a result under a machine, new or not. */
export async function importScan(machine: string, text: string): Promise<SavedScan> {
	return (await send('POST', `${machine}/scans`, text)).json()
}

/** Its code is a key of `machines.errors` in the translations. */
export class RefusedError extends Error {
	constructor(readonly code: string, message: string) {
		super(message)
	}
}

async function send(method: string, path: string, body?: string): Promise<Response> {
	const response = await fetch(`api/v1/machines/${path}`, {
		method,
		body,
		headers: body === undefined ? {} : {'Content-Type': 'application/json'},
	})
	if (!response.ok) {
		const {code = 'failed', message = `HTTP ${response.status}`} = await response.json().catch(() => ({}))
		throw new RefusedError(code, message)
	}
	return response
}
