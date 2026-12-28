// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'

const created: string[] = []

const PHONE = { width: 390, height: 844 }

const UNSCALED = 'matrix(1, 0, 0, 1, 0, 0)'

const READ_WORDS = 'Words the reading view draws in the column of the editor.'

const READ_CONTENT = `<!-- wp:paragraph -->\n<p>${READ_WORDS}</p>\n<!-- /wp:paragraph -->`

const LONGEST_TIMER = 2 ** 31 - 1

/**
 * Creates an item of a type and moves it to the trash.
 * @param request - The signed in API client.
 * @param type - The content type of the item.
 * @param title - The title of the item.
 * @param content - The serialized blocks of the item.
 * @returns The id of the item.
 */
async function trashed(request: APIRequestContext, type: string, title: string, content = ''): Promise<string> {
	const answer = await request.post('/api/content', { data: { type, title, content } })
	expect(answer.status()).toBe(201)
	const { id } = (await answer.json()) as { id: string }
	created.push(id)
	expect((await request.delete(`/api/content/${id}`)).ok()).toBe(true)
	return id
}

/**
 * Leaves a request unanswered, as a server that never replies does.
 */
function stall() {}

test.afterEach(async ({ page }) => {
	for (const id of created.splice(0)) {
		await page.request.delete(`/api/content/${id}?force=true`)
	}
})

test('empties only the trash of the type on screen', async ({ page }) => {
	const postId = await trashed(page.request, 'post', 'A post the empty trash spec trashed')
	const pageId = await trashed(page.request, 'page', 'A page the empty trash spec trashed')
	await page.goto('/admin/content/page')
	await page.getByRole('navigation', { name: 'Filter by status' }).getByRole('link', { name: 'Trash', exact: true }).click()
	await page.getByRole('button', { name: 'More options' }).click()
	await page.getByRole('menuitem', { name: 'Empty Trash' }).click()
	const confirm = page.getByRole('alertdialog', { name: 'Empty the trash?' })
	await expect(confirm.getByRole('button', { name: 'Cancel', exact: true })).toBeFocused()
	await expect(confirm.getByRole('heading')).toHaveCount(1)
	await expect.poll(async () => Math.round((await confirm.boundingBox())?.width ?? 0)).toBe(560)

	await confirm.getByRole('button', { name: 'Empty trash' }).click()

	await expect(page.getByRole('alertdialog')).toHaveCount(0)
	await expect(page.locator('#root').getByText(/permanently deleted\.$/)).toBeVisible()
	expect((await page.request.get(`/api/content/${pageId}`)).status()).toBe(404)
	const answer = await page.request.get(`/api/content/${postId}`)
	expect(answer.status()).toBe(200)
	expect(((await answer.json()) as { status: string }).status).toBe('trash')
})

test('reads a trashed post at full size in the column and the font of the editor', async ({ page }) => {
	const id = await trashed(page.request, 'post', 'A post the reading view spec trashed', READ_CONTENT)
	await page.goto(`/admin/content/post/${id}/edit`)

	const preview = page.locator('.block-editor-block-preview__content iframe')
	const words = page.frameLocator('.block-editor-block-preview__content iframe').getByText(READ_WORDS)

	await expect(words).toBeVisible()
	await expect(preview).toHaveCSS('width', '700px')
	await expect(words).toHaveCSS('font-size', '16px')
	await expect(words).toHaveCSS('font-family', /^system-ui/)
})

test('reads a trashed post unscaled on a phone without clipping or a sideways scroll', async ({ page }) => {
	await page.setViewportSize(PHONE)
	const id = await trashed(page.request, 'post', 'A post the phone reading view spec trashed', READ_CONTENT)
	await page.goto(`/admin/content/post/${id}/edit`)

	const preview = page.locator('.block-editor-block-preview__content')
	const words = page.frameLocator('.block-editor-block-preview__content iframe').getByText(READ_WORDS)

	await expect(words).toBeVisible()
	await expect(preview).toHaveCSS('transform', UNSCALED)
	expect(Math.ceil((await preview.boundingBox())?.width ?? PHONE.width + 1)).toBeLessThanOrEqual(PHONE.width)
	expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)

	const inside = await words.evaluate((element) => {
		const text = element.ownerDocument.createRange()
		text.selectNodeContents(element)
		const { body } = element.ownerDocument
		return {
			textRight: Math.ceil(text.getBoundingClientRect().right),
			width: body.clientWidth,
			overflow: body.scrollWidth - body.clientWidth,
		}
	})
	expect(inside.textRight).toBeLessThanOrEqual(inside.width)
	expect(inside.overflow).toBe(0)
})

test('stops a permanent delete at the time limit the page carries, ahead of a longer one in the settings', async ({ page }) => {
	const title = 'A post the dialog time limit spec trashed'
	await trashed(page.request, 'post', title)
	await page.clock.install()
	await page.route('**/api/settings', async (route) => {
		const response = await route.fetch()
		const settings = (await response.json()) as Record<string, unknown>
		await route.fulfill({ response, json: { ...settings, dialog_write_timeout_milliseconds: LONGEST_TIMER } })
	})
	await page.route((url) => url.pathname.startsWith('/api/content/') && url.searchParams.get('force') === 'true', stall)
	await page.goto(`/admin/content/post?status=trash&search=${encodeURIComponent(title)}`)
	const row = page.getByRole('row').filter({ has: page.getByRole('link', { name: title, exact: true }) })
	await row.getByRole('button', { name: 'Actions' }).click()
	await page.getByRole('menuitem', { name: 'Permanently delete', exact: true }).click()
	const confirm = page.getByRole('alertdialog')
	await confirm.getByRole('button', { name: 'Delete permanently', exact: true }).click()

	await page.clock.fastForward('01:00')

	await expect(confirm).toHaveCount(0)
	await expect(page.locator('#root').getByText('The item could not be permanently deleted.')).toBeVisible()
})
