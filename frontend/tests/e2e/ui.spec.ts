import {spawn, type ChildProcess} from 'node:child_process'

import {expect, test as base} from '@playwright/test'

const FIXTURE = 'tests/fixtures/scan.json'

// Runs the real command, so that what it embeds and its security headers count.
const test = base.extend<{boxray: (...args: string[]) => Promise<string>}>({
	// eslint-disable-next-line no-empty-pattern -- Playwright wants one
	boxray: async ({}, use) => {
		const running: ChildProcess[] = []
		await use(async (...args) => {
			const child = spawn('../boxray', ['ui', '--no-open', ...args])
			running.push(child)
			for await (const text of child.stderr) {
				const url = String(text).match(/http:\S+/)
				if (url) {
					return url[0]
				}
			}
			throw new Error('boxray did not start: build it first')
		})
		running.forEach(child => child.kill())
	},
	page: async ({page}, use) => {
		const errors: string[] = []
		page.on('pageerror', error => errors.push(error.message))
		page.on('console', message => message.type() === 'error' && errors.push(message.text()))
		await use(page)
		expect(errors).toEqual([]) // among others, what the content policy blocks
	},
})

test('shows the diagram, and text of the scan stays text', async ({page, boxray}) => {
	await page.goto(await boxray(FIXTURE))
	await expect(page.getByRole('heading', {name: 'testhost'})).toBeVisible()
	await expect(page.getByRole('heading', {name: 'myapp'})).toBeVisible()
	await expect(page.locator('[data-slot=card]')).toHaveCount(9)
	await expect(page.getByText('<img src=x onerror=alert(1)>')).toBeVisible()
	await expect(page.locator('img')).toHaveCount(0)
})

test('points out the way of a site', async ({page, boxray}) => {
	await page.goto(await boxray(FIXTURE))
	await page.getByRole('button', {name: 'app.example.com'}).hover()
	await expect(page.locator('[data-slot=card][data-lit] [data-slot=diagram-card-title]')).toHaveText(['caddy', 'web', 'api', 'db'])
})

test('opens panels that "back" and a reload respect', async ({page, boxray}) => {
	await page.goto(await boxray(FIXTURE))
	await page.getByRole('button', {name: /^api/}).click()
	const panel = page.getByRole('dialog')
	await expect(panel).toContainText('Deduced from a setting: DATABASE_URL (docker)')
	await panel.getByRole('button', {name: 'myapp-db-1'}).first().click()
	await expect(panel).toHaveAccessibleName('myapp-db-1')
	await page.reload()
	await expect(panel).toHaveAccessibleName('myapp-db-1')
	await page.goBack()
	await expect(panel).toHaveAccessibleName('myapp-api-1')
	await page.keyboard.press('Escape')
	await expect(panel).toHaveCount(0)

	await page.getByRole('button', {name: '2 to look at'}).click()
	await expect(panel).toContainText('broken keeps stopping')
	await expect(panel).toContainText('Robot')
})

test('moves with the mouse without opening anything', async ({page, boxray}) => {
	await page.goto(await boxray(FIXTURE))
	const card = page.getByRole('button', {name: /^api/})
	const before = (await card.boundingBox())!
	await card.hover()
	await page.mouse.down()
	await page.mouse.move(before.x + 200, before.y + 100, {steps: 3})
	await page.mouse.up()
	expect((await card.boundingBox())!.x).toBeGreaterThan(before.x + 50)
	await expect(page.getByRole('dialog')).toHaveCount(0)
	await page.getByRole('button', {name: 'Fit'}).click()
	expect((await card.boundingBox())!.x).toBeCloseTo(before.x)
})

test('asks for a file, and refuses a wrong one', async ({page, boxray}) => {
	await page.goto(await boxray())
	const choose = async (file: string | {name: string, mimeType: string, buffer: Buffer}) => {
		const chooser = page.waitForEvent('filechooser')
		await page.getByRole('button', {name: 'Choose a file'}).click()
		await (await chooser).setFiles(file)
	}
	await choose({name: 'x.json', mimeType: 'application/json', buffer: Buffer.from('{"schema_version": "2.0", "nodes": []}')})
	await expect(page.getByRole('alert')).toContainText('format 2.0')
	await choose(FIXTURE)
	await expect(page.getByRole('heading', {name: 'testhost'})).toBeVisible()
})

test.describe('in French', () => {
	test.use({locale: 'fr-FR'})
	test('speaks the language of the browser', async ({page, boxray}) => {
		await page.goto(await boxray(FIXTURE))
		await expect(page.getByRole('button', {name: '2 à regarder'})).toBeVisible()
	})
})
