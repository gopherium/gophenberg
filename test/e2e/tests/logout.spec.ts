// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'

import { accountButton, logOut } from '../adminFrame'
import { credentials } from '../env'

test.use({ storageState: { cookies: [], origins: [] } })

test('logs out and cannot be restored by reloading', async ({ page }) => {
	await page.goto('/admin/')
	await page.getByLabel('Email').fill(credentials.email)
	await page.getByLabel('Password').fill(credentials.password)
	await page.getByRole('button', { name: 'Log in' }).click()
	await expect(accountButton(page)).toBeVisible()

	await logOut(page)

	await expect(page.getByLabel('Email')).toBeVisible()
	await expect(accountButton(page)).toBeHidden()

	await page.reload()

	await expect(page.getByLabel('Email')).toBeVisible()
})
