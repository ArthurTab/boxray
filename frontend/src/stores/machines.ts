import {acceptHMRUpdate, defineStore} from 'pinia'
import {ref, shallowRef} from 'vue'

import * as client from '@/client/machines'

const POLL = 1000

/** The machines that boxray keeps, and the scans that run. */
export const useMachinesStore = defineStore('machines', () => {
	const machines = shallowRef<client.Machine[]>([])
	/** False when there is no boxray behind the page: it can then only open files. */
	const available = ref(false)
	/** A key of `machines.errors`, and the words of boxray for what has no better text. */
	const error = shallowRef<{code: string, reason?: string}>()
	let timer: ReturnType<typeof setTimeout> | undefined

	/** Reads the list, again and again while a scan runs. */
	async function load() {
		clearTimeout(timer)
		try {
			const list = await client.fetchMachines()
			available.value = list !== undefined
			machines.value = list ?? []
		} catch {
			if (available.value) {
				error.value = {code: 'no_answer'}
			}
			return
		}
		clearTimeout(timer) // of another load that ended meanwhile
		if (machines.value.some(({running}) => running)) {
			timer = setTimeout(load, POLL)
		}
	}

	/** Runs something that changes the list. False if it failed. */
	async function change(action: () => Promise<unknown>): Promise<boolean> {
		error.value = undefined
		try {
			await action()
		} catch (e) {
			// fetch throws something else when nobody answers.
			error.value = e instanceof client.RefusedError ? {code: e.code, reason: e.message} : {code: 'no_answer'}
			return false
		}
		await load()
		return true
	}

	const start = (name: string, options: client.ScanOptions) => change(() => client.startScan(name, options))
	const stop = (name: string) => change(() => client.stopScan(name))
	const remove = (name: string) => change(() => client.removeMachine(name))

	async function importScan(name: string, text: string): Promise<client.SavedScan | undefined> {
		let saved: client.SavedScan | undefined
		await change(async () => {
			saved = await client.importScan(name, text)
		})
		return saved
	}

	return {machines, available, error, load, start, stop, remove, importScan}
})

if (import.meta.hot) {
	import.meta.hot.accept(acceptHMRUpdate(useMachinesStore, import.meta.hot))
}
