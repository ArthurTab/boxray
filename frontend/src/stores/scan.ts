import {acceptHMRUpdate, defineStore} from 'pinia'
import {computed, ref, shallowRef} from 'vue'

import {fetchScan, type Scan} from '@/client/scan'
import {buildDiagram} from '@/helpers/diagram/buildDiagram'
import {parseScan, ScanError} from '@/helpers/parseScan'
import {getProblems} from '@/helpers/problems'

const MAX_SIZE = 64 * 1024 * 1024 // as in internal/cli/ui.go

/** The result on screen, and what is derived from it. */
export const useScanStore = defineStore('scan', () => {
	const scan = shallowRef<Scan>()
	const error = shallowRef<ScanError>()
	const ready = ref(false)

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
		return setScan(await file.text())
	}

	async function load() {
		const text = await fetchScan()
		if (text !== undefined) {
			setScan(text)
		}
		ready.value = true
	}

	return {scan, error, ready, diagram, problems, openFile, load}
})

if (import.meta.hot) {
	import.meta.hot.accept(acceptHMRUpdate(useScanStore, import.meta.hot))
}
