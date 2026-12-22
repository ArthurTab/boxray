import {expect, it} from 'vitest'

import {getMachineName, getScanCommand, NAME_PATTERN} from './machines'

it.each([
	['raspberrypi', 'raspberrypi'],
	['My Server.local', 'my-server.local'],
	['--x', 'x'],
	['é', ''],
	[undefined, ''],
])('makes a name from %s', (hostname, want) => {
	expect(getMachineName(hostname)).toBe(want)
	expect(want === '' || new RegExp(`^(?:${NAME_PATTERN})$`, 'v').test(want)).toBe(true)
})

it('gives a command that is safe to paste', () => {
	expect(getScanCommand({name: 'pi', host: 'user@pi', sudo: true})).toBe('boxray scan --save pi --host user@pi --ask-sudo-password')
	expect(getScanCommand({name: 'pi'})).toBe('boxray scan --save pi')
	expect(getScanCommand({name: 'pi', host: 'a;$(b)\'c'})).toBe('boxray scan --save pi --host \'a;$(b)\'\\\'\'c\'')
})
