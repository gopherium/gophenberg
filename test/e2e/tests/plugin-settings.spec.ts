// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'

/** The size of a phone screen, in pixels. */
const PHONE = { width: 390, height: 844 }

/** The random text that ends each title this run saves. */
const TITLE_SUFFIX = Math.random().toString(36).slice(2, 8)

/** The address the server answers the settings of the feed at. */
const FEED_SETTINGS_URL = '/api/plugin-admin/feed/settings'

/** The address the site serves the feed at. */
const FEED_URL = '/api/plugins/feed/rss.xml'

/** The title the feed had before the current test, put back when that test ends. */
const titlesToRestore: string[] = []

/**
 * Returns the Settings button on the row of the feed.
 * @param page - The page holding the list of plugins.
 * @returns The button locator.
 */
function feedSettingsButton(page: Page): Locator {
	const feedRow = page.getByRole('row').filter({ has: page.locator('.dataviews-title-field', { hasText: 'Feed' }) })
	return feedRow.getByRole('button', { name: 'Settings', exact: true })
}

/**
 * Returns the title of the settings page of the feed.
 * @param page - The settings page of the feed.
 * @returns The heading locator.
 */
function feedHeading(page: Page): Locator {
	return page.getByRole('main').getByRole('heading', { level: 2, name: 'Feed', exact: true })
}

/**
 * Returns the box of the feed title.
 * @param page - The settings page of the feed.
 * @returns The box locator.
 */
function feedTitleBox(page: Page): Locator {
	return page.getByRole('main').getByRole('textbox', { name: 'Feed title' })
}

/**
 * Returns the Save changes button in the header of the page.
 * @param page - The settings page of the feed.
 * @returns The button locator.
 */
function saveChangesButton(page: Page): Locator {
	return page.getByRole('main').getByRole('button', { name: 'Save changes', exact: true })
}

/**
 * Returns the toast that says the settings are saved.
 * @param page - The settings page of the feed.
 * @returns The toast locator.
 */
function settingsSavedToast(page: Page): Locator {
	return page.locator('.godmin-toast', { hasText: 'Settings saved.' })
}

test.beforeEach(async ({ request }) => {
	const response = await request.get(FEED_SETTINGS_URL)
	expect(response.ok()).toBe(true)
	const { settings } = (await response.json()) as { settings: { key: string; value: string }[] }
	titlesToRestore.push(...settings.filter(({ key }) => key === 'title').map(({ value }) => value))
})

test.afterEach(async ({ request }) => {
	for (const title of titlesToRestore.splice(0)) {
		const response = await request.patch(FEED_SETTINGS_URL, { data: { title } })
		expect(response.ok()).toBe(true)
	}
})

test('saves a feed title on the page the feed row opens and shows it after a reload and in the feed', async ({
	page,
}) => {
	const newTitle = `Field Notes ${TITLE_SUFFIX}`
	await page.goto('/admin/plugins')

	await feedSettingsButton(page).click()

	await expect(page).toHaveURL(/\/admin\/plugins\/feed\/settings$/)
	await expect(feedHeading(page)).toBeVisible()
	await feedTitleBox(page).fill(newTitle)
	await saveChangesButton(page).click()
	await expect(settingsSavedToast(page)).toBeVisible()
	await page.reload()

	await expect(feedHeading(page)).toBeVisible()
	await expect(feedTitleBox(page)).toHaveValue(newTitle)
	const feedResponse = await page.request.get(FEED_URL)
	expect(feedResponse.status()).toBe(200)
	expect(await feedResponse.text()).toContain(`<title>${newTitle}</title>`)
})

test.describe('on a phone', () => {
	test.use({ viewport: PHONE, isMobile: true, hasTouch: true })

	test('fits both boxes and Save changes of the feed settings on the screen and saves a feed title', async ({
		page,
	}) => {
		const newTitle = `Pocket Notes ${TITLE_SUFFIX}`
		await page.goto('/admin/plugins')

		await feedSettingsButton(page).tap()

		await expect(page).toHaveURL(/\/admin\/plugins\/feed\/settings$/)
		await expect(feedHeading(page)).toBeVisible()
		const postCountBox = page.getByRole('main').getByRole('spinbutton', { name: 'Posts in the feed' })
		for (const control of [feedTitleBox(page), postCountBox, saveChangesButton(page)]) {
			await expect(control).toBeInViewport({ ratio: 1 })
		}
		expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
		await feedTitleBox(page).fill(newTitle)
		await saveChangesButton(page).tap()

		await expect(settingsSavedToast(page)).toBeVisible()
		await page.reload()
		await expect(feedTitleBox(page)).toHaveValue(newTitle)
	})
})
