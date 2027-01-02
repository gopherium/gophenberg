// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'

import { accountButton } from '../adminFrame'
import { credentials } from '../env'

test.use({ storageState: { cookies: [], origins: [] } })

test('rejects a wrong password without starting a session', async ({ page }) => {
	await page.goto('/admin/')
	await page.getByLabel('Email').fill(credentials.email)
	await page.getByLabel('Password').fill('not the right password')

	await page.getByRole('button', { name: 'Log in' }).click()

	await expect(page.getByRole('alert')).toHaveText('Invalid email or password.')
	await expect(accountButton(page)).toBeHidden()

	await page.reload()

	await expect(page.getByLabel('Email')).toBeVisible()
})
