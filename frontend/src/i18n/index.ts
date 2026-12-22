import {createI18n} from 'vue-i18n'

import en from './lang/en.json'
import fr from './lang/fr.json'

const messages = {en, fr}

export type Locale = keyof typeof messages

/** The first language of the reader that exists here. */
export function getBrowserLocale(languages: readonly string[] = navigator.languages): Locale {
	const codes = languages.map(language => language.split('-')[0]!)
	return codes.find((code): code is Locale => Object.hasOwn(messages, code)) ?? 'en'
}

export const i18n = createI18n({
	legacy: false,
	locale: getBrowserLocale(),
	fallbackLocale: 'en',
	messages,
})
