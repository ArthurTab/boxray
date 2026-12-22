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

it('keeps the result on screen when another file is wrong', async () => {
	const store = useScanStore()
	expect(await store.openFile(new File([SCAN], 'a.json'))).toBe(true)
	expect(await store.openFile(new File(['?'], 'b.json'))).toBe(false)
	expect(store.error?.code).toBe('notJson')
	expect(store.scan?.host.name).toBe('pi')
})
