// SPDX-License-Identifier: Apache-2.0

import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

/** What a screen reader calls the More options button in English. */
const MORE_OPTIONS_NAME = 'More options'

/**
 * Returns the More options button of the page header, once it shows.
 * @param name - The name the button carries.
 * @returns The button.
 */
export function findMoreOptionsButton(name = MORE_OPTIONS_NAME): Promise<HTMLElement> {
	return screen.findByRole('button', { name })
}

/**
 * Returns the More options button of the page header.
 * @returns The button, or null while the header holds none.
 */
export function queryMoreOptionsButton(): HTMLElement | null {
	return screen.queryByRole('button', { name: MORE_OPTIONS_NAME })
}

/**
 * Opens the More options menu of the page header.
 * @param buttonName - The name its button carries, the English one when absent.
 * @returns The menu.
 */
export async function openMoreOptions(buttonName?: string): Promise<HTMLElement> {
	await userEvent.click(await findMoreOptionsButton(buttonName))
	return screen.findByRole('menu')
}

/**
 * Presses an item of the More options menu of the page header.
 * @param itemName - The words of the item.
 * @param buttonName - The name the menu's button carries, the English one when absent.
 */
export async function pressMoreOptionsItem(itemName: string, buttonName?: string) {
	const menu = await openMoreOptions(buttonName)
	await userEvent.click(within(menu).getByRole('menuitem', { name: itemName }))
}
