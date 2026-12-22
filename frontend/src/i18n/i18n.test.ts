import {expect, it} from 'vitest'

import {getBrowserLocale} from '.'
import en from './lang/en.json'
import fr from './lang/fr.json'

const getKeys = (messages: object, prefix = ''): string[] => Object.entries(messages).flatMap(([key, value]) =>
	typeof value === 'object' ? getKeys(value, `${prefix}${key}.`) : [prefix + key])

it('has every text in every language', () => {
	expect(getKeys(fr)).toEqual(getKeys(en))
})

it('takes the first language that it knows', () => {
	expect(getBrowserLocale(['de-DE', 'fr-CA', 'en'])).toBe('fr')
	expect(getBrowserLocale(['de'])).toBe('en')
})
