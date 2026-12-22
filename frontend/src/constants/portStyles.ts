import type {Access} from '@/helpers/ports'

/** Not only a colour: the difference must stay for those who do not see it. */
export const PORT_STYLES: Record<Access, string> = {
	local: '',
	limited: 'font-semibold text-foreground underline decoration-dotted underline-offset-2',
	open: 'font-semibold text-open',
}
