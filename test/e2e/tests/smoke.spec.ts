// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'

import { accountButton, adminMenu, logOut } from '../adminFrame'
import { credentials } from '../env'

test('serves the admin shell to a stored session', async ({ page }) => {
	await page.goto('/admin/')

	await expect(adminMenu(page).getByText('Gophenberg', { exact: true })).toBeVisible()
	await expect(page.getByRole('heading', { name: 'Posts', level: 1 })).toBeVisible()
	await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1)
	await expect(page).toHaveURL(/\/admin\/content\/post$/)
	await expect(accountButton(page)).toBeVisible()
	await expect(page.getByRole('link', { name: 'Users' })).toBeVisible()
})

test.describe('an account signing in', () => {
	test.use({ storageState: { cookies: [], origins: [] } })

	test('names the tab after its screen, and after the admin alone once it logs out', async ({ page }) => {
		await page.goto('/admin/settings')
		await page.getByLabel('Email').fill(credentials.email)
		await page.getByLabel('Password').fill(credentials.password)
		await page.getByRole('button', { name: 'Log in' }).click()
		await expect(page).toHaveTitle('Settings ‹ Gophenberg')

		await logOut(page)

		await expect(page.getByLabel('Email')).toBeVisible()
		await expect(page).toHaveTitle('Gophenberg')
	})
})

test('reports the application version to a stored session', async ({ page }) => {
	const response = await page.request.get('/api/version')

	expect(response.status()).toBe(200)
	expect((await response.json()).version).toMatch(/^\d+\.\d+\.\d+$/)
})
