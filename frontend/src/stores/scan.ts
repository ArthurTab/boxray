import {acceptHMRUpdate, defineStore} from 'pinia'
import {computed, ref, shallowRef} from 'vue'

import {fetchChanges, type Changes} from '@/client/changes'
import {fetchSavedScan} from '@/client/machines'
import {fetchScan, type Scan} from '@/client/scan'
import {buildDiagram} from '@/helpers/diagram/buildDiagram'
import {getMarks, mergeChanges} from '@/helpers/mergeChanges'
import {parseScan, ScanError} from '@/helpers/parseScan'
import {getProblems} from '@/helpers/problems'

const MAX_SIZE = 64 * 1024 * 1024 // as in internal/store/store.go

/** The result on screen, and what is derived from it. */
export const useScanStore = defineStore('scan', () => {
	const plainScan = shallowRef<Scan>()
	const error = shallowRef<ScanError>()
	const ready = ref(false)
	/** The last file that was opened, to come back to it or to save it. */
	const openedText = shallowRef<string>()
	let latest = 0

	/** What changed since an earlier scan, with the ID of that one. */
	const changes = shallowRef<Changes & {since: string}>()
	/** Are the changes on the diagram? */
	const comparing = ref(false)

	/** With what is gone, while the changes are shown. */
	const scan = computed(() => plainScan.value && comparing.value && changes.value ? mergeChanges(plainScan.value, changes.value) : plainScan.value)
	const diagram = computed(() => scan.value && buildDiagram(scan.value, comparing.value && changes.value ? getMarks(changes.value) : undefined))
	const problems = computed(() => scan.value ? getProblems(scan.value) : [])

	/** Shows a result. After an error, the one before stays. */
	function setScan(text: string): boolean {
		try {
			plainScan.value = parseScan(text)
			changes.value = undefined
			comparing.value = false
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

	/** Finds what changed since another scan. Without an answer, there is nothing to show. */
	async function compare(machine: string, id: string, since: string) {
		const request = latest
		const found = await fetchChanges(machine, id, since).catch(() => undefined)
		if (request === latest) {
			changes.value = found && {...found, since}
		}
	}

	function close() {
		latest++
		plainScan.value = undefined
		changes.value = undefined
		comparing.value = false
		error.value = undefined
	}

	async function load() {
		const text = await fetchScan()
		if (text !== undefined) {
			open(text)
		}
		ready.value = true
	}

	return {scan, changes, comparing, compare, error, ready, diagram, problems, openedText, openFile, showOpened, showSaved, close, load}
})

if (import.meta.hot) {
	import.meta.hot.accept(acceptHMRUpdate(useScanStore, import.meta.hot))
}
