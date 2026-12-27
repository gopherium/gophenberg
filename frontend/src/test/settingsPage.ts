// SPDX-License-Identifier: Apache-2.0

import { onlineManager } from '@tanstack/react-query'
import { fireEvent, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { onTestFinished } from 'vitest'

import { findAdminMenu } from './adminFrame'

/** Takes the browser offline, back online at the latest when the test ends. */
export function goOffline() {
	onlineManager.setOnline(false)
	onTestFinished(() => onlineManager.setOnline(true))
}

/**
 * Returns the Save changes button of the page header.
 * @returns The button.
 */
export function saveChangesButton(): HTMLElement {
	return screen.getByRole('button', { name: 'Save changes' })
}

/** Presses Enter in the focused box and sends its form through the first submit button, as a browser does. */
export async function pressEnter() {
	const box = document.activeElement as HTMLInputElement
	await userEvent.keyboard('{Enter}')
	const firstSubmitButton = Array.from((box.form as HTMLFormElement).elements).find(
		(element) => element instanceof HTMLButtonElement && element.type === 'submit',
	)
	fireEvent.click(firstSubmitButton as HTMLButtonElement)
}

/** Follows the Media link of the sidebar, a move away from the page. */
export async function followMediaLink() {
	const sidebar = await findAdminMenu()
	await userEvent.click(within(sidebar).getByRole('link', { name: 'Media' }))
}
