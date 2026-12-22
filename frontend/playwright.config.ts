import {defineConfig} from '@playwright/test'

export default defineConfig({
	testDir: 'tests/e2e',
	forbidOnly: !!process.env.CI,
	use: {
		locale: 'en-GB',
		viewport: {width: 1440, height: 860},
	},
	projects: ['chromium', 'firefox', 'webkit'].map(browserName => ({name: browserName, use: {browserName: browserName as 'chromium'}})),
})
