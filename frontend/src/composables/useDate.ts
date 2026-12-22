import {useI18n} from 'vue-i18n'

/** Dates in the language of the page. */
export function useDate() {
	const {locale} = useI18n()

	function formatDate(text: string): string {
		const date = new Date(text)
		return Number.isNaN(date.getTime()) ? '' : new Intl.DateTimeFormat(locale.value, {dateStyle: 'medium', timeStyle: 'short'}).format(date)
	}

	return {formatDate}
}
