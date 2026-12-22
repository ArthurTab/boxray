import {createPinia, setActivePinia} from 'pinia'
import {afterEach, beforeEach, expect, it, vi} from 'vitest'

import {useMachinesStore} from './machines'

beforeEach(() => {
	setActivePinia(createPinia())
	vi.useFakeTimers()
})
afterEach(() => vi.useRealTimers())

const answer = (running: boolean) => Response.json([{name: 'pi', host: 'user@pi', saved: true, scans: [], running}])

it('follows a scan until it ends', async () => {
	const fetch = vi.fn().mockResolvedValueOnce(answer(true)).mockResolvedValueOnce(answer(false))
	vi.stubGlobal('fetch', fetch)
	const store = useMachinesStore()
	await store.load()
	expect(store.machines[0]?.running).toBe(true)
	await vi.advanceTimersByTimeAsync(10_000)
	expect(store.machines[0]?.running).toBe(false)
	expect(fetch).toHaveBeenCalledTimes(2)
})

it.each([
	['another server answers', async () => new Response('<html>')],
	['the page is a file', () => Promise.reject(new TypeError())],
])('does without boxray when %s', async (_, fetch) => {
	vi.stubGlobal('fetch', fetch)
	const store = useMachinesStore()
	await store.load()
	expect(store).toMatchObject({available: false, machines: [], error: undefined})
})

it('tells why something was refused', async () => {
	vi.stubGlobal('fetch', async () => Response.json({code: 'scan_running', message: 'a scan is running'}, {status: 409}))
	const store = useMachinesStore()
	expect(await store.remove('pi')).toBe(false)
	expect(store.error).toEqual({code: 'scan_running', reason: 'a scan is running'})
})
