import {fileURLToPath, URL} from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import {viteSingleFile} from 'vite-plugin-singlefile'
import {defineConfig} from 'vitest/config'

// The address that `boxray ui --no-open result.json` prints, to develop with a real answer.
const boxray = process.env.BOXRAY_URL

export default defineConfig({
	// One file with everything inside: embed.go embeds it, and it also works when
	// opened from a disk or put on any web server.
	plugins: [tailwindcss(), vue(), viteSingleFile()],
	define: {
		__VUE_OPTIONS_API__: false,
		__VUE_I18N_FULL_INSTALL__: true,
		__VUE_I18N_LEGACY_API__: false,
	},
	resolve: {
		alias: {'@': fileURLToPath(new URL('./src', import.meta.url))},
	},
	server: boxray ? {
		proxy: {
			'/api': {target: new URL(boxray).origin, changeOrigin: true, rewrite: path => new URL(boxray).pathname + path.slice(1)},
		},
	} : {},
	test: {
		environment: 'happy-dom',
		include: ['src/**/*.test.ts'],
	},
})
