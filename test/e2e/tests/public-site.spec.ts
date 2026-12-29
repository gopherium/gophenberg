// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

/** A one second WebM video, 64 pixels wide and 48 high, painted for this suite. */
const VIDEO_BASE64 =
	'GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAIiEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHGTbuM' +
	'U6uEElTDZ1OsggEMTbuMU6uEHFO7a1OsggIM7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA' +
	'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmoCrXsYMPQkBNgIRMYXZmV0GETGF2ZkSJiECPQAAAAAAAFlSua8Gu' +
	'AQAAAAAAADjXgQFzxYgAAAAAAAAAAZyBACK1nIN1bmSIgQCGhVZfVlA4g4EBI+ODhAvrwgDgibCBQLqBMJqBAhJUw2fQc3PNY8CLY8WIAAAAAAAA' +
	'AAFnyJhFo4dFTkNPREVSRIeLTGF2YyBsaWJ2cHhnyKFFo4hEVVJBVElPTkSHkzAwOjAwOjAxLjAwMDAwMDAwMAAfQ7Z1QKXngQCjwIEAAIBQAwCd' +
	'ASpAADAAAEcIhYWIhYSIAgICdaoD+AIHCOD99CbPLgD++2iX/z0zXmD/Jz/9uR/tyP9uR/+2wgCjloEAyADRAQABEBAAGAAYWC/0AAiMAACjloEB' +
	'kADRAQABEBAAGAAYWC/0AAiMAACjloECWADRAQABEBAAGAAYWC/0AAiMAACjloEDIADRAQABEBAAGAAYWC/0AAiMAAAcU7trkbuPs4EAt4r3gQHx' +
	'ggFh8IED'

/** The API paths of what a test stored, the newest first, each deleted once the test ends. */
const storedPaths: string[] = []

/** How many samples a second of the painted sound holds, one byte each. */
const SAMPLE_RATE = 8000

/**
 * Returns one second of silence as a WAV file.
 * @returns The bytes of the file.
 */
function silentWav(): Buffer {
	const header = Buffer.alloc(44)
	header.write('RIFF', 0)
	header.writeUInt32LE(36 + SAMPLE_RATE, 4)
	header.write('WAVEfmt ', 8)
	header.writeUInt32LE(16, 16)
	header.writeUInt16LE(1, 20)
	header.writeUInt16LE(1, 22)
	header.writeUInt32LE(SAMPLE_RATE, 24)
	header.writeUInt32LE(SAMPLE_RATE, 28)
	header.writeUInt16LE(1, 32)
	header.writeUInt16LE(8, 34)
	header.write('data', 36)
	header.writeUInt32LE(SAMPLE_RATE, 40)
	return Buffer.concat([header, Buffer.alloc(SAMPLE_RATE, 128)])
}

/**
 * Stores a file in the media library, keeping its path for the clean up.
 * @param page - The page whose session uploads the file.
 * @param file - The file, as Playwright sends one.
 * @returns The address the site serves the file at.
 */
async function storeFile(page: Page, file: { name: string, mimeType: string, buffer: Buffer }): Promise<string> {
	const answer = await page.request.post('/api/media', { multipart: { file } })
	expect(answer.status()).toBe(201)
	const item = (await answer.json()) as { id: number, file: string }
	storedPaths.unshift(`/api/media/${item.id}`)
	return `/media/${item.file}`
}

/**
 * Publishes a post, keeping its path for the clean up.
 * @param page - The page whose session writes the post.
 * @param title - The title of the post.
 * @param content - The serialized blocks of the post.
 * @returns The address of the post on the public site.
 */
async function publishPost(page: Page, title: string, content: string): Promise<string> {
	const createResponse = await page.request.post('/api/content', { data: { title, content } })
	expect(createResponse.status()).toBe(201)
	const { id, updated_at: updatedAt } = await createResponse.json()
	storedPaths.unshift(`/api/content/${id}?force=true`)
	const publishResponse = await page.request.patch(`/api/content/${id}`, {
		data: { status: 'published', updated_at: updatedAt },
	})
	expect(publishResponse.status()).toBe(200)
	return `/${(await publishResponse.json()).path}`
}

test.afterEach(async ({ page }) => {
	for (const storedPath of storedPaths.splice(0)) {
		await page.request.delete(storedPath)
	}
})

test('lists the newest demo posts on the public index', async ({ page }) => {
	await page.goto('/')

	await expect(page.getByRole('link', { name: 'Pictures from Elsewhere' })).toBeVisible()
	await expect(page.getByRole('link', { name: 'Writing with Blocks' })).toBeVisible()
	await expect(page.getByRole('link', { name: 'Welcome to Gophenberg' })).not.toBeVisible()
})

test('walks from the index to a post through the link the theme built', async ({ page }) => {
	await page.goto('/')

	await page.getByRole('link', { name: 'Writing with Blocks' }).click()

	await expect(page).toHaveURL('/writing-with-blocks')
	await expect(page.getByRole('heading', { name: 'Writing with Blocks', level: 1 })).toBeVisible()
})

test('serves the public index from the theme rather than the built-in renderer', async ({ page }) => {
	await page.goto('/')

	await expect(page.getByRole('banner').getByRole('link', { name: 'Gophenberg Starter' })).toBeVisible()
})

test('renders a post through the theme quote override', async ({ page }) => {
	await page.goto('/welcome-to-gophenberg')

	await expect(page.getByRole('heading', { name: 'Welcome to Gophenberg', level: 1 })).toBeVisible()
	const quote = page.locator('figure.starter-quote')
	await expect(quote).toBeVisible()
	await expect(quote.locator('figcaption')).toHaveText('Maria Perez')
})

test('names what served a themed page', async ({ page }) => {
	await page.goto('/welcome-to-gophenberg')

	await expect(page.locator('meta[name="generator"]')).toHaveAttribute('content', /^Gophenberg \d+\.\d+$/)
})

test('carries the identification headers on a themed response', async ({ page }) => {
	const response = await page.request.get('/welcome-to-gophenberg')

	expect(response.status()).toBe(200)
	expect(response.headers()['x-generator']).toMatch(/^Gophenberg \d+\.\d+$/)
	expect(response.headers()['link']).toContain('gophenberg.org/api')
})

test('links the block stylesheet the stored markup was written against', async ({ page }) => {
	await page.goto('/welcome-to-gophenberg')

	const href = await page.locator('link[rel="stylesheet"][href*="blocks.css"]').getAttribute('href')
	expect(href).toBe('/gophenberg/blocks.css')

	const stylesheet = await page.request.get(href as string)
	expect(stylesheet.status()).toBe(200)
})

test('serves a page the theme owns rather than one the kit injected', async ({ page }) => {
	await page.goto('/about')

	await expect(page.getByRole('heading', { name: 'About this theme' })).toBeVisible()
})

test('keeps the readiness probe off the public site', async ({ page }) => {
	const response = await page.request.get('/_gophenberg/health')

	expect(response.status()).toBe(404)
})

test('shows a post published in the admin without rebuilding the theme', async ({ page }) => {
	const title = 'Published While the Theme Was Running'

	const created = await page.request.post('/api/content', { data: { title } })
	expect(created.status()).toBe(201)
	const { id, updated_at: updatedAt } = await created.json()

	const published = await page.request.patch(`/api/content/${id}`, {
		data: { status: 'published', updated_at: updatedAt },
	})
	expect(published.status()).toBe(200)

	try {
		await page.goto('/')
		await expect(page.getByRole('link', { name: title })).toBeVisible()
	} finally {
		await page.request.delete(`/api/content/${id}?force=true`)
	}
})

test('loads the video and the audio of a post for a visitor', async ({ page }) => {
	const videoAddress = await storeFile(page, {
		name: 'harbor-film.webm',
		mimeType: 'video/webm',
		buffer: Buffer.from(VIDEO_BASE64, 'base64'),
	})
	const audioAddress = await storeFile(page, {
		name: 'harbor-waves.wav',
		mimeType: 'audio/wav',
		buffer: silentWav(),
	})
	const content = [
		'<!-- wp:video -->',
		`<figure class="wp-block-video"><video controls src="${videoAddress}"></video></figure>`,
		'<!-- /wp:video -->',
		'<!-- wp:audio -->',
		`<figure class="wp-block-audio"><audio controls src="${audioAddress}"></audio></figure>`,
		'<!-- /wp:audio -->',
	].join('\n')

	await page.goto(await publishPost(page, 'The Harbor on Film', content))

	const videoPlayer = page.locator('.wp-block-video video')
	const audioPlayer = page.locator('.wp-block-audio audio')
	await expect(videoPlayer).toBeVisible()
	await expect(audioPlayer).toBeVisible()
	await expect.poll(() => videoPlayer.evaluate((player: HTMLVideoElement) => player.videoWidth)).toBe(64)
	await expect.poll(() => audioPlayer.evaluate((player: HTMLAudioElement) => player.duration)).toBe(1)
})

test('keeps the settings of the blocks of a post for a visitor', async ({ page }) => {
	const audioAddress = await storeFile(page, {
		name: 'harbor-bells.wav',
		mimeType: 'audio/wav',
		buffer: silentWav(),
	})
	const content = [
		'<!-- wp:group {"tagName":"section","style":{"color":{"background":"#cfe8ff"}}} -->',
		'<section class="wp-block-group has-background" style="background-color:#cfe8ff"><!-- wp:paragraph -->',
		'<p>Read the <a href="https://example.com" rel="nofollow">tide table</a>.</p>',
		'<!-- /wp:paragraph --></section>',
		'<!-- /wp:group -->',
		'<!-- wp:file -->',
		`<div class="wp-block-file"><a href="${audioAddress}" class="wp-block-file__button" download>Download</a></div>`,
		'<!-- /wp:file -->',
	].join('\n')

	await page.goto(await publishPost(page, 'The Bells of the Harbor', content))

	await expect(page.locator('section.wp-block-group')).toHaveCSS('background-color', 'rgb(207, 232, 255)')
	await expect(page.getByRole('link', { name: 'tide table' })).toHaveAttribute('rel', 'nofollow')
	const downloadPromise = page.waitForEvent('download')
	await page.getByRole('link', { name: 'Download' }).click()
	expect((await downloadPromise).suggestedFilename()).toBe(audioAddress.split('/').at(-1))
})

test('walks to the older page through the link the theme built', async ({ page }) => {
	await page.goto('/')

	await page.getByRole('link', { name: 'Older' }).click()

	await expect(page).toHaveURL('/page/2')
	await expect(page.getByRole('link', { name: 'Welcome to Gophenberg' })).toBeVisible()

	await page.getByRole('link', { name: 'Newer' }).click()

	await expect(page).toHaveURL('/')
})

test('lists the seeded pages under their own address', async ({ page }) => {
	await page.goto('/pages')

	await expect(page.getByRole('link', { name: 'About' })).toBeVisible()

	await page.getByRole('link', { name: 'About' }).click()

	await expect(page).toHaveURL('/pages/about')
	await expect(page.getByRole('heading', { name: 'About', level: 1 })).toBeVisible()
})

test('serves a nested page at the chain of its parents', async ({ page }) => {
	await page.goto('/pages/about/team')

	await expect(page.getByRole('heading', { name: 'Team', level: 1 })).toBeVisible()
})

test('walks from a post to its category through the link the theme built', async ({ page }) => {
	await page.goto('/welcome-to-gophenberg')

	await page.getByRole('link', { name: 'News' }).click()

	await expect(page).toHaveURL('/categories/news')
	await expect(page.getByRole('heading', { name: 'News', level: 1 })).toBeVisible()
	await expect(page.getByRole('link', { name: 'Welcome to Gophenberg' })).toBeVisible()

	await page.getByRole('link', { name: 'Welcome to Gophenberg' }).click()

	await expect(page).toHaveURL('/welcome-to-gophenberg')
})

test('serves a term page carrying the category body above what points at it', async ({ page }) => {
	await page.goto('/categories/news')

	await expect(page.getByText('Everything filed under News shows up below.')).toBeVisible()
	await expect(page.getByRole('link', { name: 'Welcome to Gophenberg' })).toBeVisible()
})

test('lists the seeded categories under their own address', async ({ page }) => {
	await page.goto('/categories')

	await expect(page.getByRole('link', { name: 'News' })).toBeVisible()
})
