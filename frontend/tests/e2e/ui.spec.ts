import {execFileSync, spawn, type ChildProcess} from 'node:child_process'
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join} from 'node:path'

import {expect, test as base} from '@playwright/test'

const FIXTURE = 'tests/fixtures/scan.json'

// Runs the real command, so that what it embeds and its security headers count.
const test = base.extend<{data: string, boxray: (...args: string[]) => Promise<string>}>({
	// Never the saved machines of whoever runs the tests.
	// eslint-disable-next-line no-empty-pattern -- Playwright wants one
	data: async ({}, use) => {
		const dir = mkdtempSync(join(tmpdir(), 'boxray-e2e-'))
		await use(dir)
		rmSync(dir, {recursive: true})
	},
	boxray: async ({data}, use) => {
		const running: ChildProcess[] = []
		await use(async (...args) => {
			const child = spawn('../boxray', ['ui', '--no-open', ...args], {env: {...process.env, XDG_DATA_HOME: data}})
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
	await expect(panel).toContainText('Schedule a backup to another machine')
	await panel.getByRole('button', {name: 'broken', exact: true}).click()
	await expect(panel).toContainText('Keeps stopping: it was waiting to be started again.')
	await expect(panel).toContainText('Read why it stops with journalctl')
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

test('saves a file under a machine, then finds it again', async ({page, boxray}) => {
	await page.goto(await boxray(FIXTURE))
	await page.getByRole('button', {name: 'Save'}).click()
	const panel = page.getByRole('dialog')
	await expect(panel.getByLabel('Name')).toHaveValue('testhost')
	await panel.getByLabel('Name').fill('pi')
	await panel.getByRole('button', {name: 'Save'}).click()
	await expect(page.getByRole('heading', {name: 'pi', exact: true})).toBeVisible()
	await expect(page.locator('[data-slot=card]')).toHaveCount(9)
	await page.reload()
	await expect(page.getByRole('heading', {name: 'pi', exact: true})).toBeVisible()

	await page.getByRole('button', {name: 'My machines'}).click()
	await expect(page.getByText('1 scan')).toBeVisible()
	await page.getByRole('button', {name: 'View'}).click()
	await expect(page.locator('[data-slot=card]')).toHaveCount(9)
	await page.goBack()

	// Its address is not known, so it is asked.
	await page.getByRole('button', {name: 'Scan', exact: true}).click()
	await expect(panel.getByLabel('Name')).toHaveValue('pi')
	await page.keyboard.press('Escape')

	page.once('dialog', dialog => dialog.accept())
	await page.getByRole('button', {name: 'Remove pi'}).click()
	await expect(page.getByRole('heading', {name: 'What runs on your server?'})).toBeVisible()
})

test('tells why a scan failed, and what to run instead', async ({page, boxray}) => {
	await page.goto(await boxray())
	await page.getByRole('button', {name: 'Add a machine'}).click()
	const panel = page.getByRole('dialog')
	await panel.getByLabel('Name').fill('pi')
	await panel.getByLabel('SSH address').fill('ssh://127.0.0.1:1') // nothing listens there
	await panel.getByLabel('Read as administrator').check()
	await panel.getByRole('button', {name: 'Scan'}).click()
	await expect(panel).toHaveCount(0)
	await expect(page.getByRole('alert')).toContainText('connect to "ssh://127.0.0.1:1"')
	await expect(page.getByRole('alert')).toContainText('boxray scan --save pi --host ssh://127.0.0.1:1 --ask-sudo-password')
	await page.getByRole('button', {name: 'Scan', exact: true}).click()
	await expect(panel.getByLabel('SSH address')).toHaveValue('ssh://127.0.0.1:1')
	await page.keyboard.press('Escape')
	await page.getByRole('button', {name: 'Remove pi'}).click()
	await expect(page.getByRole('alert')).toHaveCount(0)
})

test('scans a saved machine again', async ({page, boxray, data}) => {
	test.skip(process.platform !== 'linux', 'it scans this machine')
	execFileSync('../boxray', ['scan', '--save', 'here'], {env: {...process.env, XDG_DATA_HOME: data}})
	await page.goto(await boxray())
	await expect(page.getByText('1 scan')).toBeVisible()
	await page.getByRole('button', {name: 'Scan', exact: true}).click()
	await expect(page.getByText('2 scans')).toBeVisible({timeout: 60_000})
	await page.getByRole('button', {name: 'View'}).click()
	await page.getByLabel('Scans of this machine').selectOption({index: 1})
	await expect(page.getByLabel('Diagram of the machine')).toBeVisible()
})

test('shows what changed since the scan before', async ({page, boxray, data}) => {
	const now = JSON.parse(readFileSync(FIXTURE, 'utf8'))
	const before = structuredClone(now)
	before.scan.started_at = '2027-01-09T18:00:00Z'
	before.nodes = before.nodes.filter(({name}: {name: string}) => name !== 'myapp-web-1')
	before.nodes.push({id: 'container:old', kind: 'container', name: 'old-thing', state: 'running'})
	before.problems = []
	const machine = join(data, 'boxray', 'pi')
	mkdirSync(machine, {recursive: true})
	writeFileSync(join(machine, 'machine.json'), '{"host": "pi"}')
	writeFileSync(join(machine, '2027-01-09T18-00-00Z.json'), JSON.stringify(before))
	writeFileSync(join(machine, '2027-01-10T18-00-00Z.json'), JSON.stringify(now))

	await page.goto(await boxray())
	await page.getByRole('button', {name: 'View'}).click()
	await expect(page.locator('[data-slot=card]')).toHaveCount(9) // as usual, until it is asked
	await page.getByRole('button', {name: /\d+ changes/}).click()
	const panel = page.getByRole('dialog')
	await expect(panel).toContainText('New problems')
	await expect(panel).toContainText('old-thing')
	await expect(page.locator('[data-slot=card]')).toHaveCount(10)
	await panel.getByRole('button', {name: 'old-thing'}).click()
	await expect(panel).toContainText('Gone since the other scan')
	await page.keyboard.press('Escape')
	await expect(page.locator('[data-slot=card]', {hasText: 'old-thing'})).toContainText('gone')
	await expect(page.locator('[data-slot=card]', {hasText: 'web'}).first()).toContainText('new')

	await page.getByRole('button', {name: /\d+ changes/}).click()
	await panel.getByLabel('Show on the diagram').uncheck()
	await expect(page.locator('[data-slot=card]')).toHaveCount(9)
	await page.keyboard.press('Escape')
	await page.getByLabel('Scans of this machine').selectOption({index: 1})
	await expect(page.locator('[data-slot=card]', {hasText: 'old-thing'})).toBeVisible()
	await expect(page.getByRole('button', {name: /change/})).toHaveCount(0) // nothing before it
})

test('remembers the language, even on another port', async ({page, boxray}) => {
	await page.goto(await boxray(FIXTURE))
	await page.getByRole('combobox', {name: 'Language'}).selectOption('Français')
	await expect(page.getByRole('button', {name: '2 à regarder'})).toBeVisible()
	await expect(page.locator('html')).toHaveAttribute('lang', 'fr')
	await page.goto(await boxray())
	await expect(page.getByRole('button', {name: 'Ajouter une machine'})).toBeVisible()
	await page.getByRole('combobox', {name: 'Langue'}).selectOption('English')
	await expect(page.getByRole('button', {name: 'Add a machine'})).toBeVisible()
})

test.describe('in French', () => {
	test.use({locale: 'fr-FR'})
	test('speaks the language of the browser', async ({page, boxray}) => {
		await page.goto(await boxray(FIXTURE))
		await expect(page.locator('html')).toHaveAttribute('lang', 'fr')
		await page.getByRole('button', {name: '2 à regarder'}).click()
		const panel = page.getByRole('dialog')
		await expect(panel).toContainText('Ports ouverts qui n\'appartiennent à aucun programme')
		await page.keyboard.press('Escape')
		await page.getByRole('button', {name: /^api/}).click()
		await expect(panel).toContainText('en marche')
		await expect(panel).toContainText('Déduit d\'un réglage')
	})

	test('explains a scan that failed', async ({page, boxray}) => {
		await page.goto(await boxray())
		await page.getByRole('button', {name: 'Ajouter une machine'}).click()
		await page.getByLabel('Nom').fill('pi')
		await page.getByLabel('Adresse SSH').fill('ssh://127.0.0.1:1')
		await page.getByRole('button', {name: 'Scanner'}).click()
		await expect(page.getByRole('alert')).toContainText('aucun serveur SSH ne répond')
	})
})
