import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'astro/config'

export default defineConfig({
	// With a domain of its own, change site and set base to '/'.
	site: 'https://arthurtab.github.io',
	base: '/boxray',
	trailingSlash: 'always',
	i18n: { locales: ['en', 'fr'], defaultLocale: 'en' },
	vite: {
		plugins: [tailwindcss()],
		// The screenshot is the one of the README, outside this folder.
		server: { fs: { allow: ['..'] } },
	},
})
