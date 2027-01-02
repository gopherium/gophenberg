// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

const RUN = Math.random().toString(36).slice(2, 8)

const AUTOSAVE_INTERVAL = 60000

let createdPostId: string | undefined

/**
 * Opens a new post and holds the answers of its autosaves back until the returned function runs.
 * @param page - The page to drive.
 * @param saveStatuses - Takes the status code of every save the server answers.
 * @returns The function that lets the answers through.
 */
async function openPostWithSlowAutosaves(page: Page, saveStatuses: number[]): Promise<() => void> {
	let openAnswerGate: () => void = () => undefined
	const answerGate = new Promise<void>((resolve) => {
		openAnswerGate = resolve
	})
	page.on('response', (response) => {
		if (response.request().method() === 'PATCH') {
			saveStatuses.push(response.status())
		}
	})
	await page.route('**/api/content/*/autosave', async (route) => {
		if (route.request().method() !== 'POST') {
			await route.fallback()
			return
		}
		const response = await route.fetch()
		await answerGate
		await route.fulfill({ response })
	})
	await page.clock.install()
	await page.goto('/admin/content/post')
	await page.getByRole('main').getByRole('button', { name: 'Add Post', exact: true }).click()
	await expect(page.getByRole('textbox', { name: 'Title' })).toBeVisible()
	createdPostId = page.url().match(/content\/[a-z-]+\/([0-9a-f-]+)\/edit/)?.[1]
	return openAnswerGate
}

/**
 * Types a title and waits until the server has stored it with an autosave.
 * @param page - The page to drive.
 * @param title - The title to type.
 */
async function autosaveTitle(page: Page, title: string) {
	await page.getByRole('textbox', { name: 'Title' }).fill(title)
	await page.clock.fastForward(AUTOSAVE_INTERVAL)
	await expect
		.poll(async () => {
			const response = await page.request.get(`/api/content/${createdPostId}`)
			return ((await response.json()) as { title: string }).title
		})
		.toBe(title)
}

test.afterEach(async ({ page }) => {
	if (createdPostId !== undefined) {
		await page.request.delete(`/api/content/${createdPostId}?force=true`)
		createdPostId = undefined
	}
})

test('stores the words of a save that meets the autosave of the same editor', async ({ page }) => {
	const saveStatuses: number[] = []
	const title = `A title saved during an autosave ${RUN}`
	const openAnswerGate = await openPostWithSlowAutosaves(page, saveStatuses)
	await autosaveTitle(page, 'The first words')
	await page.getByRole('textbox', { name: 'Title' }).fill(title)
	await page.getByRole('button', { name: 'Save draft' }).click()
	await expect.poll(() => saveStatuses).toEqual([409])

	openAnswerGate()

	await expect(page.locator('#root').getByText('Draft saved.')).toBeVisible()
	expect(saveStatuses).toEqual([409, 200])
	await page.reload()
	await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(title)
})

test('says the post changed elsewhere when somebody saved it after the autosave', async ({ page }) => {
	const saveStatuses: number[] = []
	const openAnswerGate = await openPostWithSlowAutosaves(page, saveStatuses)
	await autosaveTitle(page, 'The first words')
	const storedPost = (await (await page.request.get(`/api/content/${createdPostId}`)).json()) as { updated_at: string }
	const rivalSave = await page.request.patch(`/api/content/${createdPostId}`, {
		data: { title: 'The words of somebody else', updated_at: storedPost.updated_at },
	})
	expect(rivalSave.status()).toBe(200)
	await page.getByRole('textbox', { name: 'Title' }).fill('The second words')
	await page.getByRole('button', { name: 'Save draft' }).click()
	await expect.poll(() => saveStatuses).toEqual([409])

	openAnswerGate()

	await expect(page.locator('#root').getByText('This post changed elsewhere. Reload before saving again.')).toBeVisible()
	expect(saveStatuses).toEqual([409])
	const response = await page.request.get(`/api/content/${createdPostId}`)
	expect(((await response.json()) as { title: string }).title).toBe('The words of somebody else')
})
