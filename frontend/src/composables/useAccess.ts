import {useI18n} from 'vue-i18n'

import type {Scan, ScanNode} from '@/client/scan'
import {isLimited} from '@/helpers/ports'
import {getSources} from '@/helpers/sources'

/** Says who can reach something that is not open to everyone, and why. */
export function useAccess() {
	const {t, te, locale} = useI18n()

	const getText = (scan: Scan, limitedTo: readonly string[], reasons: string[]) => {
		const sources = getSources(scan, limitedTo).map(({kind, ...source}) => t(`access.sources.${kind}`, source))
		const list = new Intl.ListFormat(locale.value, {type: 'disjunction'}).format(sources)
		const why = reasons.map(reason => `access.reasons.${reason}`).filter(key => te(key) || te(key, 'en')).map(key => t(key))
		return [t('access.only', {sources: list}), ...why].join(' ')
	}

	return {
		getPortAccess: (scan: Scan, {limited_to: limitedTo, reach}: ScanNode['listens'][number]) =>
			limitedTo?.length ? getText(scan, limitedTo, [reach === 'vpn' ? 'address' : 'firewall']) : undefined,
		getSiteAccess: (scan: Scan, node: ScanNode) => node.kind === 'domain' && isLimited(node)
			? getText(scan, node.attributes.limited_to!.split(','), node.attributes.limited_by?.split(',') ?? [])
			: undefined,
	}
}
