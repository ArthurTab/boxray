import {createI18n} from 'vue-i18n'

import {createTranslator} from '@/helpers/translateMessage'

import en from './lang/en.json'
import fr from './lang/fr.json'
import frMessages from './messages/fr.json'

const messages = {en, fr}

/** For the texts that boxray writes in results. English needs none: it is their language. */
const RESULT_MESSAGES: Partial<Record<keyof typeof messages, Record<string, string>>> = {fr: frMessages}

export type Locale = keyof typeof messages

/** Each in its own language, for those who cannot read the current one. */
export const LOCALE_NAMES: Record<Locale, string> = {en: 'English', fr: 'Français'}

const COOKIE = 'boxray_locale'

/** The first language of the reader that exists here. */
export function getBrowserLocale(languages: readonly string[] = navigator.languages): Locale {
	const codes = languages.map(language => language.split('-')[0]!)
	return codes.find((code): code is Locale => Object.hasOwn(messages, code)) ?? 'en'
}

/** What the reader chose before, if they did. */
export function getSavedLocale(cookies = document.cookie): Locale | undefined {
	const saved = cookies.split('; ').find(cookie => cookie.startsWith(`${COOKIE}=`))?.slice(COOKIE.length + 1)
	return saved && Object.hasOwn(messages, saved) ? saved as Locale : undefined
}

export const i18n = createI18n({
	legacy: false,
	locale: getSavedLocale() ?? getBrowserLocale(),
	fallbackLocale: 'en',
	messages,
})

export function setLocale(locale: Locale) {
	i18n.global.locale.value = locale
	document.documentElement.lang = locale
	// A cookie and not localStorage, which is lost each time boxray listens on another port.
	document.cookie = `${COOKIE}=${locale}; path=/; max-age=${365 * 24 * 3600}; samesite=strict`
}

const translators = Object.fromEntries(Object.entries(RESULT_MESSAGES).map(([locale, texts]) => [locale, createTranslator(texts)]))

/** Translates what boxray wrote in a result, if that language has it. */
export const translateMessage = (text: string, locale: string) => translators[locale]?.(text) ?? text
