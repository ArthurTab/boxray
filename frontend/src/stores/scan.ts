import {acceptHMRUpdate, defineStore} from 'pinia'
import {computed, ref, shallowRef} from 'vue'

import {fetchSavedScan} from '@/client/machines'
import {fetchScan, type Scan} from '@/client/scan'
import {buildDiagram} from '@/helpers/diagram/buildDiagram'
import {parseScan, ScanError} from '@/helpers/parseScan'
import {getProblems} from '@/helpers/problems'

const MAX_SIZE = 64 * 1024 * 1024 // as in internal/store/store.go

/** The result on screen, and what is derived from it. */
export const useScanStore = defineStore('scan', () => {
	const scan = shallowRef<Scan>()
	const error = shallowRef<ScanError>()
	const ready = ref(false)
	/** The last file that was opened, to come back to it or to save it. */
	const openedText = shallowRef<string>()
	let latest = 0

	const diagram = computed(() => scan.value && buildDiagram(scan.value))
	const problems = computed(() => scan.value ? getProblems(scan.value) : [])

	/** Shows a result. After an error, the one before stays. */
	function setScan(text: string): boolean {
		try {
			scan.value = parseScan(text)
			error.value = undefined
			return true
		} catch (e) {
			if (!(e instanceof ScanError)) {
				throw e
			}
			error.value = e
			return false
		}
	}

	async function openFile(file: File): Promise<boolean> {
		if (file.size > MAX_SIZE) {
			error.value = new ScanError('tooLarge')
			return false
		}
		return open(await file.text())
	}

	function open(text: string): boolean {
		latest++
		const valid = setScan(text)
		if (valid) {
			openedText.value = text
		}
		return valid
	}

	/** Shows the file that was opened. False if there is none. */
	function showOpened(): boolean {
		return openedText.value !== undefined && open(openedText.value)
	}

	/** Shows a scan that boxray keeps. False if it cannot be read. */
	async function showSaved(machine: string, id: string): Promise<boolean> {
		const request = ++latest
		try {
			const text = await fetchSavedScan(machine, id)
			return request !== latest || setScan(text) // else another one was chosen meanwhile
		} catch {
			return request !== latest
		}
	}

	function close() {
		latest++
		scan.value = undefined
		error.value = undefined
	}

	async function load() {
		const text = await fetchScan()
		if (text !== undefined) {
			open(text)
		}
		ready.value = true
	}

	return {scan, error, ready, diagram, problems, openedText, openFile, showOpened, showSaved, close, load}
})

if (import.meta.hot) {
	import.meta.hot.accept(acceptHMRUpdate(useScanStore, import.meta.hot))
}
