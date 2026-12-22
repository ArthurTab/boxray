import {useI18n} from 'vue-i18n'

import {humanize} from '@/helpers/names'

/** Words for the values of a scan. One that is not known yet is shown as it is. */
export function useLabels() {
	const {t, te} = useI18n()

	const translate = (key: string, value: string, plural = 1) => te(key) || te(key, 'en') ? t(key, plural) : humanize(value)

	return {
		getKindLabel: (kind: string, plural = 1) => translate(`kinds.${kind}`, kind, plural),
		getLinkLabel: (kind: string, direction: 'in' | 'out') => translate(`links.${direction}.${kind}`, direction === 'in' ? `${kind} (from)` : kind),
		getConfidenceLabel: (confidence: string) => translate(`confidences.${confidence}`, confidence),
		getReachLabel: (reach: string) => translate(`reach.${reach}`, reach),
		getVerdictLabel: (verdict: string) => translate(`verdicts.${verdict}`, verdict),
		getActionLabel: (action: string) => translate(`firewall.actions.${action}`, action),
		getAttributeLabel: (name: string) => translate(`node.attributes.${name}`, name),
	}
}
