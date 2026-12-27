// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import type { Setting } from '@gopherium/godmin/settings-form'
import { onlineManager } from '@tanstack/react-query'
import type { QueryClient } from '@tanstack/react-query'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Fragment } from 'react'
import { beforeAll, beforeEach, expect, test, vi } from 'vitest'

import type { PluginSettings } from '../pluginsettingsscreen/api'
import { adminCanvas } from './adminFrame'
import { findSaveFailedNotice } from './announcements'
import { gate } from './gate'
import {
	NOTES_SETTINGS,
	NOTES_SETTINGS_URL,
	OPEN_SETTING,
	PER_PAGE_SETTING,
	TAGS_SETTING,
	TITLE_SETTING,
	notesWithSettings,
	serveNotesSettings,
} from './pluginSettingsFixtures'
import { GENERAL_FAILURE_WORDS, rejectNotesSaves, storeNotesSaves, typeTitle } from './pluginSettingsPage'
import { adminUser, renderAt, renderWithRouterAt } from './render'
import { followMediaLink, goOffline, pressEnter, saveChangesButton } from './settingsPage'
import { findToast } from './typeFixtures'

/** The address of the settings page of the plugin called Notes. */
const PATH = '/plugins/notes/settings'

/** The title of the notice of a failed save. */
const NOTICE_TITLE = 'Your changes couldn’t be saved.'

/** The title setting once a save stored Site Notes for it. */
const NEW_TITLE_SETTING: Setting = { ...TITLE_SETTING, value: 'Site Notes' }

/** The title setting once another administrator stored Other Notes for it. */
const OTHER_TITLE_SETTING: Setting = { ...TITLE_SETTING, value: 'Other Notes' }

/** The title setting once the server's environment sets it. */
const LOCKED_TITLE_SETTING: Setting = { ...TITLE_SETTING, value: 'Server Notes', source: 'environment' }

/** The flag setting once the server's environment turns it off. */
const LOCKED_OPEN_SETTING: Setting = { ...OPEN_SETTING, value: 'false', source: 'environment' }

/** The count setting once a save stored 20 for it. */
const NEW_PER_PAGE_SETTING: Setting = { ...PER_PAGE_SETTING, value: '20', source: 'saved' }

/** The plugin called Notes once a save stored the title Site Notes. */
const NOTES_WITH_NEW_TITLE = notesWithSettings(NEW_TITLE_SETTING, PER_PAGE_SETTING)

/** The plugin called Notes once a save stored 20 notes per page. */
const NOTES_WITH_NEW_PER_PAGE = notesWithSettings(TITLE_SETTING, NEW_PER_PAGE_SETTING)

/**
 * Loses the answer to every save of the settings of the plugin called Notes once the gate opens.
 * @param answerGate - The promise each save waits on before its connection drops.
 */
function loseSaveAnswers(answerGate: Promise<void> = Promise.resolve()) {
	server.use(
		http.patch(NOTES_SETTINGS_URL, async () => {
			await answerGate
			return HttpResponse.error()
		}),
	)
}

/**
 * Serves the settings of the plugin called Notes to each read once the gate it returns opens.
 * @param pluginSettings - The settings each read answers.
 * @returns The gate each read waits on.
 */
function delayReads(pluginSettings: PluginSettings) {
	const readGate = gate()
	server.use(
		http.get(NOTES_SETTINGS_URL, async () => {
			await readGate.held
			return HttpResponse.json(pluginSettings)
		}),
	)
	return readGate
}

/**
 * Returns the box of how many notes a page holds.
 * @returns The box.
 */
function getPerPageBox(): HTMLElement {
	return screen.getByRole('spinbutton', { name: /^Notes per page/ })
}

/** Types 20 in the place of the number of notes per page. */
async function typeNewPerPage() {
	await userEvent.clear(getPerPageBox())
	await userEvent.type(getPerPageBox(), '20')
}

/** Types a digit in the box of the number of notes per page and deletes it again. */
async function typePerPageBack() {
	await userEvent.type(getPerPageBox(), '1{Backspace}')
}

/** Presses Save changes. */
async function pressSaveChanges() {
	await userEvent.click(saveChangesButton())
}

/**
 * Returns the notice at the top of the page that says why a save failed, once it shows.
 * @param words - Why the save failed.
 * @returns The notice.
 */
function findFailureNotice(words: string) {
	return findSaveFailedNotice(adminCanvas(), words)
}

/** Presses Try again in the notice of a save whose answer was lost. */
async function pressTryAgain() {
	const notice = await findFailureNotice(GENERAL_FAILURE_WORDS)
	await userEvent.click(within(notice).getByRole('button', { name: 'Try again' }))
}

/**
 * Saves the title Site Notes and loses the answer and the read that follows it.
 * @param client - The query client of the page.
 * @returns The box of the title.
 */
async function loseTitleSaveAndNextRead(client: QueryClient): Promise<HTMLElement> {
	loseSaveAnswers()
	const titleBox = await typeTitle('Site Notes')
	server.use(http.get(NOTES_SETTINGS_URL, () => HttpResponse.error()))
	await pressSaveChanges()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	await waitFor(() => expect(client.isFetching()).toBe(0))
	return titleBox
}

/** Checks that no toast says that a save worked. */
function expectNoSavedToast() {
	expect(screen.queryByText('Settings saved.', { selector: '.godmin-toast' })).not.toBeInTheDocument()
}

/** Waits until Save changes is off. */
async function waitUntilNothingToSave() {
	await waitFor(() => expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true'))
}

/** Waits until Save changes is on. */
async function waitUntilSaveIsOn() {
	await waitFor(() => expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true'))
}

/** Tells the page that the reader came back to its tab. */
function comeBackToTab() {
	act(() => {
		window.dispatchEvent(new Event('visibilitychange'))
	})
}

beforeAll(async () => {
	await import('../pluginsettingsscreen/PluginSettingsScreen')
}, 120000)

beforeEach(() => serveNotesSettings())

test('says that a save failed while the browser is offline and reads the settings again once online', async () => {
	loseSaveAnswers()
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	goOffline()
	await pressSaveChanges()
	expect(await findFailureNotice(GENERAL_FAILURE_WORDS)).toBeInTheDocument()
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
	serveNotesSettings(NOTES_WITH_NEW_PER_PAGE)
	act(() => onlineManager.setOnline(true))

	await waitFor(() => expect(getPerPageBox()).toHaveValue(20))
	expect(titleBox).toHaveValue('Site Notes')
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test('turns a setting off that a failed save found locked, then saves the other changes without it', async () => {
	const saveBodies: unknown[] = []
	server.use(
		http.patch(NOTES_SETTINGS_URL, async ({ request }) => {
			const changes = (await request.json()) as Record<string, string>
			saveBodies.push(changes)
			if ('title' in changes) {
				const meta = { key: 'title', env: TITLE_SETTING.env }
				return HttpResponse.json({ error: 'setting locked', code: 'setting_locked', meta }, { status: 422 })
			}
			return HttpResponse.json(notesWithSettings(LOCKED_TITLE_SETTING, NEW_PER_PAGE_SETTING))
		}),
	)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await typeNewPerPage()
	serveNotesSettings(notesWithSettings(LOCKED_TITLE_SETTING, PER_PAGE_SETTING))
	await pressSaveChanges()
	await waitFor(() => expect(titleBox).toBeDisabled())
	expect(titleBox).toHaveValue('Server Notes')
	expect(getPerPageBox()).toHaveValue(20)
	expect(saveChangesButton()).toHaveFocus()
	expect(screen.queryByText(/^Could not save/, { selector: '.godmin-toast' })).not.toBeInTheDocument()
	await pressSaveChanges()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ title: 'Site Notes', per_page: '20' }, { per_page: '20' }])
})

test.each([
	{
		change: 'locked',
		answer: { code: 'setting_locked', meta: { key: 'open', env: OPEN_SETTING.env } },
		settings: [LOCKED_OPEN_SETTING, PER_PAGE_SETTING],
		words:
			'Your server sets open with GOPHENBERG_PLUGIN_NOTES__OPEN, so it cannot be changed here. ' +
			'Ask whoever looks after your site to change it.',
	},
	{
		change: 'gone',
		answer: { code: 'plugin_setting_unknown', meta: { plugin: 'notes', key: 'open' } },
		settings: [PER_PAGE_SETTING],
		words: 'The notes plugin has no setting called open. Reload the page and try again.',
	},
])('says in a toast why a save failed once the only setting it changed is $change', async (setting) => {
	serveNotesSettings(notesWithSettings(OPEN_SETTING, PER_PAGE_SETTING))
	rejectNotesSaves(setting.answer.code, setting.answer.meta)
	renderAt(PATH)

	await userEvent.click(await screen.findByRole('checkbox', { name: /^Open to every reader/ }))
	serveNotesSettings(notesWithSettings(...setting.settings))
	await pressSaveChanges()

	expect(await findToast(`Could not save the settings. ${setting.words}`)).toBeInTheDocument()
	await waitUntilNothingToSave()
	expectNoSavedToast()
})

test.each([
	{ change: 'locked at the value it sent', settings: [LOCKED_OPEN_SETTING, PER_PAGE_SETTING] },
	{ change: 'gone', settings: [PER_PAGE_SETTING] },
])('says that a save without an answer failed once the only setting it changed is $change', async ({ settings }) => {
	serveNotesSettings(notesWithSettings(OPEN_SETTING, PER_PAGE_SETTING))
	loseSaveAnswers()
	renderAt(PATH)

	await userEvent.click(await screen.findByRole('checkbox', { name: /^Open to every reader/ }))
	serveNotesSettings(notesWithSettings(...settings))
	await pressSaveChanges()

	expect(await findToast(`Could not save the settings. ${GENERAL_FAILURE_WORDS}`)).toBeInTheDocument()
	await waitUntilNothingToSave()
	expectNoSavedToast()
})

test('never says that a rejected save worked though the server holds the title it sent', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)

	await typeTitle('Site Notes')
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()

	expect(await findToast('Could not save the settings. The disk is full.')).toBeInTheDocument()
	expectNoSavedToast()
})

test.each(['Site Notes', 'Site Notes '])('says that saving "%s" worked when its answer was lost', async (title) => {
	loseSaveAnswers()
	renderAt(PATH)

	const titleBox = await typeTitle(title)
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilNothingToSave()
	expect(titleBox).toHaveValue('Site Notes')
	expect(screen.queryByText(NOTICE_TITLE)).not.toBeInTheDocument()
	await userEvent.type(titleBox, ' here')
	expect(titleBox).toHaveValue('Site Notes here')
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_TITLE)
	await typeTitle('Field Notes')
	await pressSaveChanges()

	await waitFor(() => expect(saveBodies).toEqual([{ title: 'Field Notes' }]))
})

test('keeps the notice of a save without an answer while the server stores only one of its changes', async () => {
	loseSaveAnswers()
	const { client } = renderWithRouterAt(PATH)

	await typeTitle('Site Notes')
	await typeNewPerPage()
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	await waitFor(() => expect(client.isFetching()).toBe(0))
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_TITLE)
	await pressTryAgain()

	await waitFor(() => expect(saveBodies).toEqual([{ per_page: '20' }]))
})

test('takes the notice of a save whose answer was lost away with another box changed while it ran', async () => {
	const answer = gate()
	loseSaveAnswers(answer.held)
	renderAt(PATH)

	await typeTitle('Site Notes')
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await typeNewPerPage()
	answer.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitFor(() => expect(screen.queryByText(NOTICE_TITLE)).not.toBeInTheDocument())
	expect(getPerPageBox()).toHaveValue(20)
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test('says that a save worked once the reader comes back after its answer and the next read were lost', async () => {
	const { client } = renderWithRouterAt(PATH, adminUser, Fragment, 0)
	await loseTitleSaveAndNextRead(client)
	serveNotesSettings(NOTES_WITH_NEW_TITLE)

	comeBackToTab()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilNothingToSave()
})

test('says nothing of a save whose answer was lost once a later save runs', async () => {
	const laterSave = gate()
	loseSaveAnswers()
	const { client } = renderWithRouterAt(PATH)
	await typeTitle('Site Notes')
	const readGate = delayReads(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	rejectNotesSaves('disk_full', {}, laterSave.held)
	await typeTitle('Other Notes')
	await pressSaveChanges()
	readGate.release()
	await waitFor(() => expect(client.isFetching()).toBe(0))
	laterSave.release()

	expect(await findFailureNotice('The disk is full.')).toBeInTheDocument()
	expectNoSavedToast()
})

test.each([
	{ title: 'Site Notes', answerKind: 'new', pluginSettings: NOTES_WITH_NEW_TITLE },
	{ title: 'Field Notes ', answerKind: 'unchanged', pluginSettings: NOTES_SETTINGS },
])('moves the focus from Try again to Save changes when a read of $answerKind settings takes the notice away', async ({
	title,
	pluginSettings,
}) => {
	loseSaveAnswers()
	renderAt(PATH)
	await typeTitle(title)
	const readGate = delayReads(pluginSettings)
	await pressSaveChanges()
	const notice = await findFailureNotice(GENERAL_FAILURE_WORDS)
	act(() => within(notice).getByRole('button', { name: 'Try again' }).focus())
	readGate.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(notice).not.toBeInTheDocument()
	expect(saveChangesButton()).toHaveFocus()
})

test('moves the focus from the title to Save changes when the read after a save sent with Enter locks it', async () => {
	rejectNotesSaves('setting_locked', { key: 'title', env: TITLE_SETTING.env })
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	serveNotesSettings(notesWithSettings(LOCKED_TITLE_SETTING, PER_PAGE_SETTING))
	expect(titleBox).toHaveFocus()
	await pressEnter()
	await waitFor(() => expect(titleBox).toBeDisabled())

	expect(saveChangesButton()).toHaveFocus()
})

test('leaves the focus in the box a reader types in when the read after a failed save ends', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	serveNotesSettings(NOTES_WITH_NEW_PER_PAGE)
	await pressEnter()
	await waitFor(() => expect(getPerPageBox()).toHaveValue(20))

	expect(titleBox).toHaveFocus()
})

test('leaves the focus on the page after a click beside the boxes though the next read locks the title', async () => {
	rejectNotesSaves('setting_locked', { key: 'title', env: TITLE_SETTING.env })
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	const readGate = delayReads(notesWithSettings(LOCKED_TITLE_SETTING, PER_PAGE_SETTING))
	await pressEnter()
	await userEvent.click(screen.getByRole('heading', { name: 'Settings' }))
	readGate.release()
	await waitFor(() => expect(titleBox).toBeDisabled())

	expect(document.body).toHaveFocus()
})

test('keeps a title typed back during a save whose answer was lost as unsaved', async () => {
	const answer = gate()
	loseSaveAnswers(answer.held)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await typeTitle('Field Notes')
	answer.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(titleBox).toHaveValue('Field Notes')
	expect(screen.queryByText(NOTICE_TITLE)).not.toBeInTheDocument()
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await waitFor(() => expect(saveBodies).toEqual([{ title: 'Field Notes' }]))
})

test('asks before a link leaves with a title typed back during a save whose answer was lost', async () => {
	const answerGate = gate()
	loseSaveAnswers(answerGate.held)
	const { router } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	const readGate = delayReads(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await typeTitle('Field Notes')
	await followMediaLink()
	answerGate.release()

	const discardDialog = await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })
	await userEvent.click(within(discardDialog).getByRole('button', { name: 'Keep editing' }))
	readGate.release()
	await waitUntilSaveIsOn()
	expect(router.state.location.pathname).toBe(PATH)
	expect(titleBox).toHaveValue('Field Notes')
})

test('leaves without an answer to the question once a read shows that the server holds the typed title', async () => {
	const answerGate = gate()
	loseSaveAnswers(answerGate.held)
	const { router } = renderWithRouterAt(PATH)
	await typeTitle('Site Notes')
	const readGate = delayReads(NOTES_SETTINGS)
	await pressSaveChanges()
	await typeTitle('Field Notes')
	await followMediaLink()
	answerGate.release()
	await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })

	readGate.release()

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
})

test('keeps a title typed back before the read tells that a save without an answer stored the new one', async () => {
	loseSaveAnswers()
	renderAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	const readGate = delayReads(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	await typeTitle('Field Notes')
	readGate.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(titleBox).toHaveValue('Field Notes')
})

test('says from Try again that a lost save was stored, the old title typed back kept as unsaved', async () => {
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await loseTitleSaveAndNextRead(client)
	await typeTitle('Field Notes')
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressTryAgain()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(titleBox).toHaveValue('Field Notes')
	expect(screen.queryByText(NOTICE_TITLE)).not.toBeInTheDocument()
})

test('takes the notice of a lost save away once Try again reads the title typed back', async () => {
	const { client } = renderWithRouterAt(PATH)
	await loseTitleSaveAndNextRead(client)
	await typeTitle('Field Notes')
	serveNotesSettings(NOTES_SETTINGS)
	await pressTryAgain()

	await waitFor(() => expect(screen.queryByText(NOTICE_TITLE)).not.toBeInTheDocument())
	await waitUntilNothingToSave()
	expect(saveChangesButton()).toHaveFocus()
	expectNoSavedToast()
})

test('keeps a title typed back when only a later save tells that the one before it stored the new one', async () => {
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await loseTitleSaveAndNextRead(client)
	await typeTitle('Field Notes')
	await typeNewPerPage()
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(saveBodies).toEqual([{ per_page: '20' }])
	expect(titleBox).toHaveValue('Field Notes')
})

test('keeps a title typed back though another box changes while the save after a lost one runs', async () => {
	const laterSave = gate()
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await loseTitleSaveAndNextRead(client)
	await typeTitle('Field Notes')
	await typeNewPerPage()
	storeNotesSaves(NOTES_WITH_NEW_TITLE, laterSave.held)
	await pressSaveChanges()
	await typePerPageBack()
	laterSave.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(titleBox).toHaveValue('Field Notes')
})

test('keeps a title typed back though the server rejects the save after a lost one', async () => {
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await loseTitleSaveAndNextRead(client)
	await typeTitle('Field Notes')
	await typeNewPerPage()
	rejectNotesSaves('disk_full', {})
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()
	await findFailureNotice('The disk is full.')
	await waitFor(() => expect(client.isFetching()).toBe(0))
	expect(titleBox).toHaveValue('Field Notes')
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()

	await waitFor(() => expect(saveBodies).toEqual([{ title: 'Field Notes', per_page: '20' }]))
})

test('keeps a title typed back during a second save though the read after the first ran as it started', async () => {
	const secondSave = gate()
	loseSaveAnswers()
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	const readGate = delayReads(NOTES_SETTINGS)
	await pressSaveChanges()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	storeNotesSaves(NOTES_SETTINGS, secondSave.held)
	await pressSaveChanges()
	readGate.release()
	await waitFor(() => expect(client.isFetching()).toBe(0))
	await typeTitle('Field Notes')
	secondSave.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(titleBox).toHaveValue('Field Notes')
})

test('says nothing of a save without an answer before the next read though the server held the same text', async () => {
	loseSaveAnswers()
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Field Notes ')
	const readGate = delayReads(notesWithSettings(OTHER_TITLE_SETTING, PER_PAGE_SETTING))
	await pressSaveChanges()
	const notice = await findFailureNotice(GENERAL_FAILURE_WORDS)
	readGate.release()
	await waitFor(() => expect(client.isFetching()).toBe(0))

	expectNoSavedToast()
	expect(notice).toBeInTheDocument()
	expect(titleBox).toHaveValue('Field Notes ')
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test('shows a title stored elsewhere in a box typed back after a read that found the save not stored', async () => {
	loseSaveAnswers()
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	await pressSaveChanges()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	await waitFor(() => expect(client.isFetching()).toBe(0))
	await typeTitle('Field Notes')
	await typeNewPerPage()
	storeNotesSaves(notesWithSettings(OTHER_TITLE_SETTING, PER_PAGE_SETTING))
	await pressSaveChanges()

	await waitFor(() => expect(titleBox).toHaveValue('Other Notes'))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('shows a title stored elsewhere in a box typed back before a read that finds the save not stored', async () => {
	const answer = gate()
	loseSaveAnswers(answer.held)
	const { client } = renderWithRouterAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await pressSaveChanges()
	await typeNewPerPage()
	await typeTitle('Field Notes')
	answer.release()
	await findFailureNotice(GENERAL_FAILURE_WORDS)
	await waitFor(() => expect(client.isFetching()).toBe(0))
	storeNotesSaves(notesWithSettings(OTHER_TITLE_SETTING, PER_PAGE_SETTING))
	await pressSaveChanges()

	await waitFor(() => expect(titleBox).toHaveValue('Other Notes'))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('shows a title stored elsewhere in a box typed back during a save the server rejects', async () => {
	const answer = gate()
	rejectNotesSaves('disk_full', {}, answer.held)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await pressSaveChanges()
	await typeTitle('Field Notes')
	serveNotesSettings(notesWithSettings(OTHER_TITLE_SETTING, PER_PAGE_SETTING))
	answer.release()

	await waitFor(() => expect(titleBox).toHaveValue('Other Notes'))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('shows a title stored elsewhere in a box typed back before the read after a rejected save ends', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	const readGate = delayReads(notesWithSettings(OTHER_TITLE_SETTING, PER_PAGE_SETTING))
	await pressSaveChanges()
	await findFailureNotice('The disk is full.')
	await typeTitle('Field Notes')
	readGate.release()

	await waitFor(() => expect(titleBox).toHaveValue('Other Notes'))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test.each([
	{
		result: 'works',
		answer: () => HttpResponse.json(notesWithSettings(NEW_TITLE_SETTING, NEW_PER_PAGE_SETTING)),
		sentNext: [],
	},
	{
		result: 'fails',
		answer: () => HttpResponse.json({ error: 'The disk is full.', code: 'disk_full' }, { status: 422 }),
		sentNext: [{ title: 'Site Notes' }],
	},
])('shows a number stored elsewhere in a box typed back during a save that $result', async ({ answer, sentNext }) => {
	const answerGate = gate()
	server.use(
		http.patch(NOTES_SETTINGS_URL, async () => {
			await answerGate.held
			return answer()
		}),
	)
	renderAt(PATH)

	await typeTitle('Site Notes')
	await pressSaveChanges()
	await typePerPageBack()
	serveNotesSettings(NOTES_WITH_NEW_PER_PAGE)
	answerGate.release()
	await waitFor(() => expect(getPerPageBox()).toHaveValue(20))
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_PER_PAGE)
	await pressSaveChanges()

	await waitUntilNothingToSave()
	expect(saveBodies).toEqual(sentNext)
})

test('shows what the server stores in each box left as it was after a failed save and never sends it', async () => {
	serveNotesSettings(notesWithSettings(TITLE_SETTING, TAGS_SETTING, PER_PAGE_SETTING))
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)

	await typeTitle('Site Notes')
	await typePerPageBack()
	const newTagsSetting: Setting = { ...TAGS_SETTING, value: 'events', source: 'saved' }
	const notesChangedElsewhere = notesWithSettings(TITLE_SETTING, newTagsSetting, NEW_PER_PAGE_SETTING)
	serveNotesSettings(notesChangedElsewhere)
	await pressSaveChanges()
	const notice = await findFailureNotice('The disk is full.')
	expect(await screen.findByText('events')).toBeInTheDocument()
	expect(getPerPageBox()).toHaveValue(20)
	const saveBodies = storeNotesSaves(notesChangedElsewhere)
	await userEvent.click(within(notice).getByRole('button', { name: 'Try again' }))

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ title: 'Site Notes' }])
})

test('shows what the server stores once the reader comes back to the tab after a failed save and read', async () => {
	rejectNotesSaves('disk_full', {})
	const { client } = renderWithRouterAt(PATH, adminUser, Fragment, 0)
	const titleBox = await typeTitle('Site Notes')
	server.use(http.get(NOTES_SETTINGS_URL, () => HttpResponse.error()))
	await pressSaveChanges()
	await findFailureNotice('The disk is full.')
	await waitFor(() => expect(client.isFetching()).toBe(0))
	const saveBodies = storeNotesSaves(NOTES_WITH_NEW_PER_PAGE)

	comeBackToTab()
	await waitFor(() => expect(getPerPageBox()).toHaveValue(20))
	expect(titleBox).toHaveValue('Site Notes')
	await pressSaveChanges()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ title: 'Site Notes' }])
})

test('reads the settings again after a second failed save though the read after the first still runs', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)
	await typeTitle('Site Notes')
	const firstReadGate = delayReads(NOTES_SETTINGS)
	await pressSaveChanges()
	await findFailureNotice('The disk is full.')
	loseSaveAnswers()
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	await pressSaveChanges()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilNothingToSave()
	firstReadGate.release()
})

test('keeps a title typed back during a second save though the reader came back to the tab meanwhile', async () => {
	const secondSave = gate()
	const { client } = renderWithRouterAt(PATH, adminUser, Fragment, 0)
	const titleBox = await loseTitleSaveAndNextRead(client)
	storeNotesSaves(NOTES_SETTINGS, secondSave.held)
	await pressSaveChanges()
	comeBackToTab()
	await waitFor(() => expect(client.isFetching()).toBe(0))
	await typeTitle('Field Notes')
	secondSave.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	expect(titleBox).toHaveValue('Field Notes')
})

test('drops a read of the settings that a later save overtook', async () => {
	rejectNotesSaves('disk_full', {})
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	const readGate = delayReads(NOTES_SETTINGS)
	await pressSaveChanges()
	await findFailureNotice('The disk is full.')
	server.use(http.patch(NOTES_SETTINGS_URL, () => HttpResponse.json(NOTES_WITH_NEW_TITLE)))
	await pressSaveChanges()
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	readGate.release()
	await waitFor(() => expect(client.isFetching()).toBe(0))

	expect(titleBox).toHaveValue('Site Notes')
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('keeps the notice and the typed title when the settings cannot be read again after a failed save', async () => {
	rejectNotesSaves('disk_full', {})
	const { client } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	server.use(http.get(NOTES_SETTINGS_URL, () => HttpResponse.error()))
	await pressSaveChanges()
	const notice = await findFailureNotice('The disk is full.')
	await waitFor(() => expect(client.isFetching()).toBe(0))

	expect(notice).toBeInTheDocument()
	expect(titleBox).toHaveValue('Site Notes')
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test('says that the site has no such plugin once a failed save finds it gone', async () => {
	const body = { error: 'plugin unknown', code: 'plugin_unknown', meta: { plugin: 'notes' } }
	/**
	 * Returns the answer to a request about a plugin the site does not have.
	 * @returns The answer.
	 */
	const pluginUnknownAnswer = () => HttpResponse.json(body, { status: 404 })
	renderAt(PATH)
	await typeTitle('Site Notes')
	server.use(
		http.get(NOTES_SETTINGS_URL, pluginUnknownAnswer),
		http.patch(NOTES_SETTINGS_URL, pluginUnknownAnswer),
	)
	await pressSaveChanges()

	const words = 'No plugin called notes is part of this site. Go back to Plugins to see the ones it has.'
	await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent(words))
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
})

test('keeps a number box emptied while a save runs empty once the save ends', async () => {
	const answer = gate()
	const saveBodies = storeNotesSaves(NOTES_SETTINGS, answer.held)
	renderAt(PATH)

	await typeTitle('Site Notes')
	await pressSaveChanges()
	await userEvent.clear(getPerPageBox())
	answer.release()
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilSaveIsOn()
	await userEvent.type(getPerPageBox(), '20')

	expect(getPerPageBox()).toHaveValue(20)
	await pressSaveChanges()
	await waitFor(() => expect(saveBodies).toEqual([{ title: 'Site Notes' }, { per_page: '20' }]))
})

test.each([
	{ cause: 'a save that worked', answer: () => HttpResponse.json(NOTES_WITH_NEW_TITLE) },
	{ cause: 'a save whose answer was lost', answer: () => HttpResponse.error() },
])('never puts the old title back in its box after $cause', async ({ answer }) => {
	renderAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	const writeTitle = vi.spyOn(titleBox as HTMLInputElement, 'value', 'set')
	serveNotesSettings(NOTES_WITH_NEW_TITLE)
	server.use(http.patch(NOTES_SETTINGS_URL, answer))
	await pressSaveChanges()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitUntilNothingToSave()
	expect(writeTitle).not.toHaveBeenCalledWith('Field Notes')
	expect(titleBox).toHaveValue('Site Notes')
})
