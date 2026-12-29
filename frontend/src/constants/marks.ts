import type {Mark} from '@/helpers/mergeChanges'

/** Not only a colour: the difference must stay for those who do not see it. */
export const MARK_SIGNS: Record<Mark, string> = {added: '+', removed: '−', changed: '~'}

export const MARK_STYLES: Record<Mark, string> = {
	added: 'text-added',
	removed: 'text-destructive',
	changed: 'text-open',
}
