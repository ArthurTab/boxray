import {expect, it} from 'vitest'

import {getFailure} from './getFailure'

it.each([
	['ssh: connect to host 127.0.0.1 port 1: Connection refused\r\nboxray: connect to "x": exit status 255', 'refused'],
	['user@pi: Permission denied (publickey,password).', 'denied'],
	['@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @\nHost key verification failed.', 'hostChanged'],
	['Host key verification failed.', 'hostUnknown'],
	['boxray: sudo needs a password; use --ask-sudo-password to type it', 'sudoPassword'],
	['boxray: "pi" is another machine, user@pi: choose another name', 'otherMachine'],
	['something else', undefined],
])('explains %j', (output, failure) => {
	expect(getFailure(output)).toBe(failure)
})
