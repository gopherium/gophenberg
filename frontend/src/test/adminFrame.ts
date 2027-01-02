// SPDX-License-Identifier: Apache-2.0

import { screen } from '@testing-library/react'

/** What a screen reader calls the menu of the admin in English. */
const MENU_NAME = 'Admin'

/**
 * Returns the menu of the admin, once it shows.
 * @param name - The name the menu carries.
 * @returns The menu element.
 */
export function findAdminMenu(name = MENU_NAME): Promise<HTMLElement> {
	return screen.findByRole('navigation', { name })
}

/**
 * Returns the menu of the admin on screen.
 * @param name - The name the menu carries.
 * @returns The menu element, or null while the page shows none.
 */
export function queryAdminMenu(name = MENU_NAME): HTMLElement | null {
	return screen.queryByRole('navigation', { name })
}

/**
 * Returns the canvas of the admin, the part of the frame a screen is drawn in.
 * @returns The canvas element.
 */
export function adminCanvas(): HTMLElement {
	return document.querySelector('.godmin-layout__canvas') as HTMLElement
}

/**
 * Returns the box a screen lists its records in, once it shows.
 * @param name - The name the box carries.
 * @returns The box element.
 */
export function findScreenList(name: string): Promise<HTMLElement> {
	return screen.findByRole('region', { name })
}

/**
 * Returns the box a screen lists its records in.
 * @param name - The name the box carries.
 * @returns The box element.
 */
export function screenList(name: string): HTMLElement {
	return screen.getByRole('region', { name })
}

/**
 * Returns the words of every heading on screen but those of the menu.
 * @returns The words, in page order.
 */
export function screenHeadingTexts(): string[] {
	const menu = queryAdminMenu()
	return screen
		.queryAllByRole('heading')
		.filter((heading) => menu === null || !menu.contains(heading))
		.map((heading) => heading.textContent)
}
