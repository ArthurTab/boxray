import {useRouter} from 'vue-router'

import {openedScan} from '@/constants/openedScan'
import {useScanStore} from '@/stores/scan'

/** Lets the reader choose a result, or takes one that was dropped. */
export function useFilePicker() {
	const scanStore = useScanStore()
	const router = useRouter()

	async function openFile(file?: File | null) {
		if (file && await scanStore.openFile(file)) {
			await router.push(openedScan)
		}
	}

	function pickFile() {
		const input = document.createElement('input')
		input.type = 'file'
		input.accept = '.json,application/json'
		input.addEventListener('change', () => openFile(input.files?.[0]))
		input.click()
	}

	return {openFile, pickFile}
}
