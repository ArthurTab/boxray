import {createI18n} from 'vue-i18n'

import {createTranslator} from '@/helpers/translateMessage'

import en from './lang/en.json'
import fr from './lang/fr.json'
import frMessages from './messages/fr.json'

const messages = {en, fr}

/** For the texts that boxray writes in results. English needs none: it is their language. */
const RESULT_MESSAGES: Partial<Record<keyof typeof messages, Record<string, string>>> = {fr: frMessages}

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

const translators = Object.fromEntries(Object.entries(RESULT_MESSAGES).map(([locale, texts]) => [locale, createTranslator(texts)]))

/** Translates what boxray wrote in a result, if that language has it. */
export const translateMessage = (text: string, locale: string) => translators[locale]?.(text) ?? text
