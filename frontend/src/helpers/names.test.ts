import {expect, it} from 'vitest'

import type {ScanNode} from '@/client/scan'

import {getProjectTitle, getTitle} from './names'

const make = (name: string, attributes = {}) => ({kind: 'container', name, attributes}) as unknown as ScanNode

it('replaces the IDs of Coolify by what people named', () => {
	const project = make('kcw0gk8', {managed_project: 'acme', resource: 'shop'})
	expect(getProjectTitle(project)).toBe('acme / shop')
	expect(getProjectTitle(make('myapp'))).toBe('myapp')
	expect(getTitle(make('kcw0gk8-101500', {resource: 'shop'}), project)).toBe('shop')
	expect(getTitle(make('web-kcw0gk8', {resource: 'shop'}), project)).toBe('web')
	expect(getTitle(make('myapp-web-1'), make('myapp'))).toBe('web')
})
