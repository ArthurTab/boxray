import {useI18n} from 'vue-i18n'

import {translateMessage} from '@/i18n'
import {humanize, TOOL_NAMES} from '@/helpers/names'

/** Words for the values of a scan. One that is not known yet is shown as it is. */
export function useLabels() {
	const {t, te, d, locale} = useI18n()

	const translate = (key: string, value: string, plural = 1) => te(key) || te(key, 'en') ? t(key, plural) : humanize(value)

	/** Lists are separated by commas, which are hard to read without spaces. */
	const getAttributeValue = (name: string, value: string) => {
		if (['certificate_issued', 'certificate_expires'].includes(name) && !Number.isNaN(Date.parse(value))) {
			return d(new Date(value), {dateStyle: 'long'})
		}
		if (name === 'reach') {
			return translate(`reach.${value}`, value)
		}
		if (name === 'type' && value in TOOL_NAMES) {
			return TOOL_NAMES[value]!
		}
		return value.split(',').map(part => {
			const key = `node.values.${name}.${part}`
			return te(key) || te(key, 'en') ? t(key) : part
		}).join(', ')
	}

	return {
		getKindLabel: (kind: string, plural = 1) => translate(`kinds.${kind}`, kind, plural),
		getLinkLabel: (kind: string, direction: 'in' | 'out') => translate(`links.${direction}.${kind}`, direction === 'in' ? `${kind} (from)` : kind),
		getConfidenceLabel: (confidence: string) => translate(`confidences.${confidence}`, confidence),
		getReachLabel: (reach: string) => translate(`reach.${reach}`, reach),
		getVerdictLabel: (verdict: string) => translate(`verdicts.${verdict}`, verdict),
		getActionLabel: (action: string) => translate(`firewall.actions.${action}`, action),
		getAttributeValue,
		getStateLabel: (kind: string, state: string) => {
			const key = `states.${state.replace(/\W/g, '_')}`
			// The word of systemd misleads there.
			return kind === 'unit' && state === 'exited' ? t('node.exitedUnit') : te(key) || te(key, 'en') ? t(key) : state
		},
		/** A text that boxray wrote in English in the result. */
		getMessage: (text: string) => translateMessage(text, locale.value),
		getAttributeLabel: (name: string) => translate(`node.attributes.${name}`, name),
	}
}
