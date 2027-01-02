// SPDX-License-Identifier: Apache-2.0

import type { Locator, Page } from '@playwright/test'

/**
 * Returns the menu of the admin.
 * @param page - The page showing the admin.
 * @param name - The name a screen reader gives the menu, the English one when absent.
 * @returns The menu.
 */
export function adminMenu(page: Page, name = 'Admin'): Locator {
	return page.getByRole('navigation', { name, exact: true })
}

/**
 * Returns the button of the admin bar that opens the Account menu, there only while somebody is signed in.
 * @param page - The page showing the admin.
 * @returns The button.
 */
export function accountButton(page: Page): Locator {
	return page.getByRole('button', { name: 'Account', exact: true })
}

/**
 * Signs out from the Account menu.
 * @param page - The page showing the admin.
 */
export async function logOut(page: Page): Promise<void> {
	await accountButton(page).click()
	await page.getByRole('menuitem', { name: 'Log out' }).click()
}
