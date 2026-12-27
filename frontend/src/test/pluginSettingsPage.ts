// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

import { NOTES_SETTINGS, NOTES_SETTINGS_URL } from './pluginSettingsFixtures'

/** The words of a request the server gave no reason for. */
export const GENERAL_FAILURE_WORDS = 'Something went wrong. Try again.'

/**
 * Serves the settings of the plugin called Notes and stores what each save sends once the gate opens.
 * @param pluginSettings - The plugin with its settings before any save.
 * @param answerGate - The promise each save waits on before it stores.
 * @returns What the saves have sent so far.
 */
export function storeNotesSaves(
	pluginSettings = NOTES_SETTINGS,
	answerGate: Promise<void> = Promise.resolve(),
): unknown[] {
	const saveBodies: unknown[] = []
	let storedSettings = pluginSettings.settings
	/**
	 * Returns the answer that holds the settings stored so far.
	 * @returns The answer.
	 */
	const storedSettingsAnswer = () => HttpResponse.json({ ...pluginSettings, settings: storedSettings })
	server.use(
		http.get(NOTES_SETTINGS_URL, storedSettingsAnswer),
		http.patch(NOTES_SETTINGS_URL, async ({ request }) => {
			const changes = (await request.json()) as Record<string, string>
			saveBodies.push(changes)
			await answerGate
			storedSettings = storedSettings.map((setting) =>
				setting.key in changes ? { ...setting, value: changes[setting.key].trim(), source: 'saved' } : setting,
			)
			return storedSettingsAnswer()
		}),
	)
	return saveBodies
}

/**
 * Rejects every save of the settings of the plugin called Notes once the gate opens.
 * @param code - The code each save answers with.
 * @param meta - The data each save answers with.
 * @param answerGate - The promise each save waits on before it answers.
 */
export function rejectNotesSaves(
	code: string,
	meta: Record<string, unknown>,
	answerGate: Promise<void> = Promise.resolve(),
) {
	server.use(
		http.patch(NOTES_SETTINGS_URL, async () => {
			await answerGate
			return HttpResponse.json({ error: 'The disk is full.', code, meta }, { status: 422 })
		}),
	)
}

/**
 * Returns the box of the title of the notes, once it shows.
 * @returns The box.
 */
export function findTitleBox(): Promise<HTMLElement> {
	return screen.findByRole('textbox', { name: /^Title/ })
}

/**
 * Types a title in the place of the one the box of the title of the notes holds.
 * @param title - The title to type.
 * @returns The box.
 */
export async function typeTitle(title: string): Promise<HTMLElement> {
	const titleBox = await findTitleBox()
	await userEvent.clear(titleBox)
	await userEvent.type(titleBox, title)
	return titleBox
}
