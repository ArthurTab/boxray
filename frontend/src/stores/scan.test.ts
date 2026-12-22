import {createPinia, setActivePinia} from 'pinia'
import {beforeEach, expect, it, vi} from 'vitest'

import {useScanStore} from './scan'

const SCAN = '{"schema_version": "1.0", "host": {"name": "pi"}, "nodes": []}'

beforeEach(() => setActivePinia(createPinia()))

it('loads the result that boxray ui serves', async () => {
	vi.stubGlobal('fetch', async () => new Response(SCAN, {headers: {'Content-Type': 'application/json'}}))
	const store = useScanStore()
	await store.load()
	expect(store.scan?.host.name).toBe('pi')
})

it.each([
	['there is none', async () => new Response(null, {status: 204})],
	['another server answers', async () => new Response('<html>')],
	['the page is a file', () => Promise.reject(new TypeError())],
])('waits for a file when %s', async (_, fetch) => {
	vi.stubGlobal('fetch', fetch)
	const store = useScanStore()
	await store.load()
	expect(store).toMatchObject({ready: true, scan: undefined, error: undefined})
})

it('shows the scan that was chosen last, and comes back to the file', async () => {
	const answers: ((response: Response) => void)[] = []
	vi.stubGlobal('fetch', () => new Promise(resolve => answers.push(resolve)))
	const store = useScanStore()
	await store.openFile(new File([SCAN], 'a.json'))
	const slow = store.showSaved('pi', '1')
	const fast = store.showSaved('pi', '2')
	answers[1]!(new Response(SCAN.replace('"pi"', '"second"')))
	expect(await fast).toBe(true)
	answers[0]!(new Response(SCAN.replace('"pi"', '"first"')))
	await slow
	expect(store.scan?.host.name).toBe('second')
	expect(store.showOpened()).toBe(true)
	expect(store.scan?.host.name).toBe('pi')
})

it('says that a saved scan is gone', async () => {
	vi.stubGlobal('fetch', async () => new Response('', {status: 404}))
	expect(await useScanStore().showSaved('pi', '1')).toBe(false)
})

it('keeps the result on screen when another file is wrong', async () => {
	const store = useScanStore()
	expect(await store.openFile(new File([SCAN], 'a.json'))).toBe(true)
	expect(await store.openFile(new File(['?'], 'b.json'))).toBe(false)
	expect(store.error?.code).toBe('notJson')
	expect(store.scan?.host.name).toBe('pi')
})
