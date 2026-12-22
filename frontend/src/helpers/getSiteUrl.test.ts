import {expect, it} from 'vitest'

import type {ScanNode} from '@/client/scan'

import {getSiteUrl} from './getSiteUrl'

it.each([
	['app.example.com', 'https://app.example.com/'],
	['*.example.com', undefined],
	['javascript:alert(1)', undefined],
	['example.com/path@evil.example', undefined],
])('%s', (name, url) => {
	expect(getSiteUrl({kind: 'domain', name} as ScanNode)).toBe(url)
})
