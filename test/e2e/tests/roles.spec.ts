// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'

import { authorAuthFile, editorAuthFile, memberAuthFile, seededRoles } from '../env'

/** A content row as the admin API lists it. */
interface ListedPost {
	id: string
	title: string
	author_id: string
	updated_at: string
}

/** A refusal naming the capability the request lacks. */
interface CapabilityRefusal {
	code: string
	meta: { capability: string }
}

/**
 * Returns a published post another account wrote, as seen by the signed in request context.
 * @param request - The request context of the signed in account.
 * @returns The post of the other account.
 */
async function foreignPost(request: APIRequestContext): Promise<ListedPost> {
	const sessionResponse = await request.get('/api/auth/session')
	expect(sessionResponse.ok()).toBe(true)
	const { id: accountId } = (await sessionResponse.json()) as { id: string }
	const listResponse = await request.get('/api/content?type=post&status=published')
	expect(listResponse.ok()).toBe(true)
	const { items } = (await listResponse.json()) as { items: ListedPost[] }
	const post = items.find((item) => item.author_id !== accountId)
	expect(post, 'the seed holds no published post written by another account').toBeDefined()
	return post as ListedPost
}

test.describe('an author', () => {
	test.use({ storageState: authorAuthFile })

	test('sees only the screens its role reaches', async ({ page }) => {
		await page.goto('/admin/')
		const menu = page.getByRole('region', { name: 'Navigation' })

		await expect(menu.getByRole('link', { name: 'Media' })).toBeVisible()
		await expect(menu.getByRole('link', { name: 'Language' })).toBeVisible()
		await expect(menu.getByRole('link', { name: 'Users' })).toHaveCount(0)
		await expect(menu.getByRole('link', { name: 'Themes' })).toHaveCount(0)
		await expect(menu.getByRole('link', { name: 'Content Types' })).toHaveCount(0)
		await expect(menu.getByRole('link', { name: /^Updates/ })).toHaveCount(0)
	})

	test('is returned to the default list from a pasted admin link', async ({ page }) => {
		await page.goto('/admin/users')

		await expect(page.getByRole('heading', { name: 'Posts', level: 2 })).toBeVisible()
		await expect(page).toHaveURL(/\/admin\/content\/post$/)
		await expect(page.getByRole('heading', { name: 'Users' })).toHaveCount(0)
	})

	test('is refused the account list by the API', async ({ request }) => {
		const answer = await request.get('/api/users')

		expect(answer.status()).toBe(403)
		expect(((await answer.json()) as { code: string }).code).toBe('role_insufficient')
	})

	test('is refused a change to work another account wrote', async ({ request }) => {
		const foreign = await foreignPost(request)

		const answer = await request.patch(`/api/content/${foreign.id}`, {
			data: { updated_at: foreign.updated_at, title: `${foreign.title} edited` },
		})

		expect(answer.status()).toBe(403)
		expect(((await answer.json()) as { code: string }).code).toBe('not_the_author')
	})

	test('opens a post another account wrote as a reading view', async ({ page, request }) => {
		const foreign = await foreignPost(request)

		await page.goto(`/admin/content/post/${foreign.id}/edit`)

		await expect(
			page
				.locator('.godmin-page')
				.getByText('Another account wrote this, so you are reading it rather than editing it.'),
		).toBeVisible()
		await expect(page.getByRole('textbox', { name: 'Title' })).toHaveCount(0)
		await expect(
			page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Posts' }),
		).toHaveAttribute('href', '/admin/content/post')
	})
})

test.describe('an editor', () => {
	test.use({ storageState: editorAuthFile })

	test('sees the content screens and not the keys to the site', async ({ page }) => {
		await page.goto('/admin/')
		const menu = page.getByRole('region', { name: 'Navigation' })

		await expect(menu.getByRole('link', { name: 'Media' })).toBeVisible()
		await expect(menu.getByRole('link', { name: 'Users' })).toHaveCount(0)
		await expect(menu.getByRole('link', { name: 'Themes' })).toHaveCount(0)
		await expect(menu.getByRole('link', { name: /^Updates/ })).toHaveCount(0)
	})

	test('is refused the theme list by the API', async ({ request }) => {
		const answer = await request.get('/api/themes')

		expect(answer.status()).toBe(403)
		const refusal = (await answer.json()) as CapabilityRefusal
		expect(refusal.code).toBe('capability_missing')
		expect(refusal.meta.capability).toBe('manage_themes')
	})

	test('opens a post another account wrote as the editor', async ({ page, request }) => {
		const foreign = await foreignPost(request)

		await page.goto(`/admin/content/post/${foreign.id}/edit`)

		await expect(page.getByRole('textbox', { name: 'Title' })).toBeVisible()
	})
})

test.describe('a member', () => {
	test.use({ storageState: memberAuthFile })

	test('is turned away from an admin screen with a link to the site', async ({ page }) => {
		await page.goto('/admin/content/post')

		await expect(page.getByText('Sorry, you are not allowed to access this page.')).toBeVisible()
		await expect(page.getByRole('link', { name: 'Visit Site' })).toHaveAttribute('href', '/')
		await expect(page.getByRole('region', { name: 'Navigation' })).toHaveCount(0)
	})

	test('is refused the content list by the API for the admin capability', async ({ request }) => {
		const answer = await request.get('/api/content?type=post')

		expect(answer.status()).toBe(403)
		const refusal = (await answer.json()) as CapabilityRefusal
		expect(refusal.code).toBe('capability_missing')
		expect(refusal.meta.capability).toBe('access_admin')
	})
})

test.describe('a member signing in', () => {
	test.use({ storageState: { cookies: [], origins: [] } })

	test('logs out from the screen turning it away', async ({ page }) => {
		await page.goto('/admin/')
		await page.getByLabel('Email').fill(seededRoles.member.email)
		await page.getByLabel('Password').fill(seededRoles.member.password)
		await page.getByRole('button', { name: 'Log in' }).click()
		await expect(page.getByText('Sorry, you are not allowed to access this page.')).toBeVisible()

		await page.getByRole('button', { name: 'Log out' }).click()

		await expect(page.getByLabel('Email')).toBeVisible()
	})
})
