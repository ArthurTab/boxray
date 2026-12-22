import {expect, it} from 'vitest'

import {getBrowserLocale, getSavedLocale, i18n, type Locale} from '.'
import en from './lang/en.json'
import fr from './lang/fr.json'

const getKeys = (messages: object, prefix = ''): string[] => Object.entries(messages).flatMap(([key, value]) =>
	typeof value === 'object' ? getKeys(value, `${prefix}${key}.`) : [prefix + key])

it('has every text in every language', () => {
	expect(getKeys(fr)).toEqual(getKeys(en))
})

// "@", "{" and "|" mean something in a text: a wrong one breaks the page that shows it.
it.each(['en', 'fr'] satisfies Locale[])('has only valid texts in %s', locale => {
	const values = {n: 1, tool: 'x', family: 'x', version: 'x', url: 'x', name: 'x', sources: 'x', action: 'x', by: 'x', from: 'x', ports: 'x', to: 'x', device: 'x', date: 'x', reason: 'x'}
	for (const key of getKeys(en)) {
		const text = i18n.global.t(key, values, {locale})
		expect(text, key).not.toBe('')
		expect(text, key).not.toBe(key)
		expect(text, key).not.toMatch(/[{}|]/)
	}
	expect(i18n.global.t('machines.hostExample', {}, {locale})).toMatch(/^\w+@\w+$/)
})

it('takes the first language that it knows', () => {
	expect(getBrowserLocale(['de-DE', 'fr-CA', 'en'])).toBe('fr')
	expect(getBrowserLocale(['de'])).toBe('en')
})

it('keeps the language that was chosen', () => {
	expect(getSavedLocale('a=b; boxray_locale=fr')).toBe('fr')
	expect(getSavedLocale('boxray_locale=xx')).toBeUndefined()
	expect(getSavedLocale('')).toBeUndefined()
})
