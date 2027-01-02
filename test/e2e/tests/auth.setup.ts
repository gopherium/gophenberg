// SPDX-License-Identifier: Apache-2.0

import { expect, test as setup } from '@playwright/test'

import { accountButton } from '../adminFrame'
import { authFile, credentials, starterTheme } from '../env'

setup('logs in and stores the session', async ({ page }) => {
	await page.goto('/admin/')

	await page.getByLabel('Email').fill(credentials.email)
	await page.getByLabel('Password').fill(credentials.password)
	await page.getByRole('button', { name: 'Log in' }).click()

	await expect(page.getByRole('heading', { name: 'Posts', level: 1 })).toBeVisible()
	await expect(accountButton(page)).toBeVisible()

	await page.context().storageState({ path: authFile })
})

setup('serves the public site through the starter theme', async ({ request }) => {
	const login = await request.post('/api/auth/login', {
		data: { email: credentials.email, password: credentials.password },
	})
	expect(login.ok()).toBe(true)

	const activated = await request.post('/api/themes/active', {
		data: { name: starterTheme.name },
		timeout: 60_000,
	})

	expect(activated.ok()).toBe(true)
})
