import { getAbsoluteLocaleUrl, getRelativeLocaleUrl } from 'astro:i18n'
import { en, type Messages } from './en'
import { fr } from './fr'

// To add a language: a file next to these, a line here, and one in astro.config.mjs.
export const messages = { en, fr } satisfies Record<string, Messages>

export type Locale = keyof typeof messages
export const locales = Object.keys(messages) as Locale[]
export const defaultLocale: Locale = 'en'

export const path = (locale: Locale) => getRelativeLocaleUrl(locale)
export const url = (locale: Locale) => getAbsoluteLocaleUrl(locale)
