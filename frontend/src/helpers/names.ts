import type {ScanNode} from '@/client/scan'

/** How people write the names of tools that change more than their first letter. */
export const TOOL_NAMES: Record<string, string> = {wireguard: 'WireGuard', openvpn: 'OpenVPN'}

/** What makes a VPN. */
export function getToolName({attributes}: ScanNode): string {
	const type = attributes.type ?? 'VPN'
	return TOOL_NAMES[type] ?? humanize(type)
}

/** The name without the ending that nearly all services share. */
export function getShortName(node: ScanNode): string {
	if (node.kind === 'vpn') {
		return `${getToolName(node)} (${node.name})`
	}
	return node.kind === 'unit' ? node.name.replace(/\.service$/, '') : node.name
}

/** The name inside the frame of its project, which already says "myapp": "myapp-web-1" is "web". */
export function getTitle(node: ScanNode, project?: ScanNode): string {
	if (node.kind === 'vpn') {
		return getToolName(node)
	}
	const name = getShortName(node)
	// Coolify names projects and containers after an ID: "web-kcw0gk8", or
	// "kcw0gk8-101500" when the resource is a single container.
	const {resource} = node.attributes
	if (resource) {
		const service = project && name.endsWith(`-${project.name}`) ? name.slice(0, -project.name.length - 1) : ''
		return service || resource
	}
	if (!project || !name.startsWith(`${project.name}-`)) {
		return name
	}
	return name.slice(project.name.length + 1).replace(/-1$/, '') || name
}

/** The name of a frame. */
export function getProjectTitle({name, attributes}: ScanNode): string {
	const {managed_project: project, resource} = attributes
	return [project, resource].filter(Boolean).join(' / ') || name
}

/** Makes "some_key" readable when there is no translation for it. */
export function humanize(key: string): string {
	const text = key.replaceAll('_', ' ')
	return text.charAt(0).toUpperCase() + text.slice(1)
}
