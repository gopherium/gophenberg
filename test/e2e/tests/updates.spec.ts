// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'

import { adminMenu } from '../adminFrame'

test('an administrator reaches the Updates screen from the menu and sees the version that runs', async ({ page }) => {
	const answer = await page.request.get('/api/version')
	expect(answer.ok()).toBe(true)
	const { version } = (await answer.json()) as { version: string }

	await page.goto('/admin/')
	await adminMenu(page).getByRole('link', { name: /^Updates/ }).click()

	await expect(page).toHaveURL(/\/admin\/update-core$/)
	await expect(page.getByRole('heading', { level: 1, name: 'Gophenberg Updates' })).toBeVisible()
	await expect(page.getByText(`Current version: ${version}`)).toBeVisible()
	await expect(page.getByText('Gophenberg has not checked for updates yet.')).toBeVisible()
	await expect(page.getByText('This site does not check for updates on its own.')).toBeVisible()
})
