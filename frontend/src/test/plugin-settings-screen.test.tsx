// SPDX-License-Identifier: Apache-2.0

import { ACTIVATE_PLUGINS, MANAGE_SETTINGS, Notice } from '@gophenberg/frontend-sdk'
import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import type { Setting } from '@gopherium/godmin/settings-form'
import { seedSession } from '@gopherium/react-auth/testing'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { Fragment } from 'react'
import { beforeAll, beforeEach, expect, onTestFinished, test } from 'vitest'

import { findSaveFailedNotice, listenAt } from './announcements'
import { classesOf } from './classes'
import { gate } from './gate'
import {
	API_KEY_SETTING,
	KEEP_FOR_SETTING,
	NOTES_SETTINGS,
	NOTES_SETTINGS_URL,
	OPEN_SETTING,
	ORDER_SETTING,
	PER_PAGE_SETTING,
	TAGS_SETTING,
	TITLE_SETTING,
	notesWithSettings,
	serveNotesSettings,
} from './pluginSettingsFixtures'
import { GENERAL_FAILURE_WORDS, findTitleBox, rejectNotesSaves, storeNotesSaves, typeTitle } from './pluginSettingsPage'
import { adminCapabilities, adminUser, renderAt, renderWithRouterAt } from './render'
import { followMediaLink, pressEnter, saveChangesButton } from './settingsPage'
import { writeLimitIntoPage } from './siteSettings'
import { findToast } from './typeFixtures'

/** The address of the settings page of the plugin called Notes. */
const PATH = '/plugins/notes/settings'

/** The administrator without the capability the page asks for. */
const USER_WITHOUT_MANAGE_SETTINGS = {
	...adminUser,
	capabilities: adminCapabilities.filter((capability) => capability !== MANAGE_SETTINGS),
}

/** The administrator who may change settings and may not open Plugins. */
const USER_WITHOUT_ACTIVATE_PLUGINS = {
	...adminUser,
	capabilities: adminCapabilities.filter((capability) => capability !== ACTIVATE_PLUGINS),
}

/** A time limit far shorter than any test. */
const SHORT_LIMIT = 20

/** The words of a failed read of the settings. */
const READ_FAILURE = 'The settings could not be read, so nothing can be changed here yet.'

/** The error the paused plugin of these cases holds. */
const NOTES_ERROR = 'open the notes folder: permission denied'

/** The plugin called Notes as the server answers it while it is paused. */
const PAUSED_NOTES = {
	...NOTES_SETTINGS,
	status: 'paused' as const,
	paused_step: 'start',
	paused_reason: NOTES_ERROR,
}

/** The press that sends the form, by the control a reader presses. */
const SEND_PRESSES = { 'Save changes': () => userEvent.click(saveChangesButton()), Enter: pressEnter }

/** Serves the settings of the plugin called Feed, with the title Site Feed. */
function serveFeedSettings() {
	const feedSettings = {
		...notesWithSettings({ ...TITLE_SETTING, value: 'Site Feed' }),
		plugin: 'feed',
		name: 'Feed',
	}
	server.use(http.get('/api/plugin-admin/feed/settings', () => HttpResponse.json(feedSettings)))
}

/**
 * Saves the title Site Notes and leaves the page before that save ends.
 * @param answerGate - The promise the save waits on before it stores.
 * @returns The query client and the function that opens the settings page of a plugin.
 */
async function leavePageDuringSave(answerGate: Promise<void>) {
	storeNotesSaves(NOTES_SETTINGS, answerGate)
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
	const { client, router } = renderWithRouterAt(PATH)
	await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	act(() => seedSession(client, USER_WITHOUT_MANAGE_SETTINGS))
	await waitFor(() => expect(router.state.location.pathname).toBe('/content/post'))
	/**
	 * Opens the settings page of a plugin as an administrator.
	 * @param pluginId - The id of the plugin.
	 */
	const openSettingsPage = async (pluginId: string) => {
		act(() => seedSession(client, adminUser))
		await act(() => router.navigate({ to: '/plugins/$pluginId/settings', params: { pluginId } }))
	}
	return { client, openSettingsPage }
}

beforeAll(async () => {
	await import('../pluginsettingsscreen/PluginSettingsScreen')
}, 120000)

beforeEach(() => serveNotesSettings())

test('titles the page with the name of the plugin, a link back to Plugins before it, a sentence under it', async () => {
	renderAt(PATH)

	const title = await screen.findByRole('heading', { level: 2, name: 'Notes' })

	const breadcrumbs = within(title.closest('header') as HTMLElement).getByRole('navigation', { name: 'Breadcrumbs' })
	const pluginsLink = within(breadcrumbs).getByRole('link', { name: 'Plugins' })
	expect(pluginsLink).toHaveAttribute('href', '/admin/plugins')
	expect(pluginsLink).not.toHaveAttribute('aria-current')
	expect(screen.getByText('Choose how the Notes plugin works.')).toHaveClass('godmin-page__subtitle')
})

test('shows no link back to Plugins to a reader who may not open Plugins', async () => {
	renderAt(PATH, USER_WITHOUT_ACTIVATE_PLUGINS)

	const title = await screen.findByRole('heading', { level: 2, name: 'Notes' })

	const header = within(title.closest('header') as HTMLElement)
	expect(header.queryByRole('navigation', { name: 'Breadcrumbs' })).not.toBeInTheDocument()
	expect(header.queryByRole('link', { name: 'Plugins' })).not.toBeInTheDocument()
	expect(await findTitleBox()).toBeEnabled()
})

test('shows each setting with its value and its help in a card titled Settings', async () => {
	renderAt(PATH)

	const titleBox = await findTitleBox()
	const perPageBox = screen.getByRole('spinbutton', { name: /^Notes per page/ })

	expect(titleBox).toHaveValue('Field Notes')
	expect(titleBox).toHaveAccessibleDescription('Shown above the notes.')
	expect(perPageBox).toHaveValue(10)
	expect(perPageBox).toHaveAccessibleDescription('How many notes a page holds.')
	expect(perPageBox).toHaveAttribute('min', '1')
	expect(perPageBox).toHaveAttribute('max', '50')
	const cardTitle = screen.getByRole('heading', { level: 3, name: 'Settings' })
	expect(cardTitle.parentElement?.parentElement).toContainElement(titleBox)
	expect(cardTitle.closest('.gophenberg-settings')).toContainElement(perPageBox)
})

test('shows the key of a setting that has no label', async () => {
	serveNotesSettings(notesWithSettings({ ...TITLE_SETTING, label: undefined, help: undefined }))
	renderAt(PATH)

	expect(await screen.findByRole('textbox', { name: /^title/ })).toHaveAccessibleDescription('')
})

test('says how to end an item of a list that has no help', async () => {
	serveNotesSettings(notesWithSettings(TAGS_SETTING))
	renderAt(PATH)

	expect(await screen.findByRole('combobox', { name: /^Tags/ })).toHaveAccessibleDescription(
		'Separate with commas or the Enter key.',
	)
})

test('keeps what the boxes hold when the reader comes back to the tab, with no second read', async () => {
	let readCount = 0
	server.use(
		http.get(NOTES_SETTINGS_URL, () => {
			readCount += 1
			return HttpResponse.json(notesWithSettings({ ...TITLE_SETTING, value: `Notes of read ${readCount}` }))
		}),
	)
	const { client } = renderWithRouterAt(PATH, adminUser, Fragment, 0)
	const titleBox = await findTitleBox()

	act(() => {
		window.dispatchEvent(new Event('visibilitychange'))
	})
	await waitFor(() => expect(client.isFetching()).toBe(0))

	expect(readCount).toBe(1)
	expect(titleBox).toHaveValue('Notes of read 1')
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('saves only the changed setting, says so in a toast and shows the text the server stored', async () => {
	const saveBodies = storeNotesSaves()
	renderAt(PATH)

	const titleBox = await typeTitle(' Site Notes ')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ title: ' Site Notes ' }])
	await waitFor(() => expect(titleBox).toHaveValue('Site Notes'))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('keeps Save changes off until a box differs from what the plugin holds', async () => {
	renderAt(PATH)

	const titleBox = await findTitleBox()
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')

	await userEvent.type(titleBox, '5')
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')

	await userEvent.type(titleBox, '{Backspace}')
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('turns a setting the server sets off and names the variable that sets it', async () => {
	serveNotesSettings(notesWithSettings({ ...TITLE_SETTING, source: 'environment' }, PER_PAGE_SETTING))
	renderAt(PATH)

	const titleBox = await findTitleBox()

	expect(titleBox).toBeDisabled()
	expect(titleBox).toHaveValue('Field Notes')
	expect(titleBox).toHaveAccessibleDescription(
		'Your server sets this with GOPHENBERG_PLUGIN_NOTES__TITLE, so it cannot be changed here. ' +
			'Ask whoever looks after your site to change it.',
	)
	expect(screen.getByRole('spinbutton', { name: /^Notes per page/ })).toBeEnabled()
})

test.each([
	{
		kind: 'that holds a value',
		source: 'environment' as const,
		shownText: '••••••••',
		help: 'Your server sets this secret with GOPHENBERG_PLUGIN_NOTES__API_KEY. Its value never shows here.',
	},
	{
		kind: 'that holds none',
		source: 'default' as const,
		shownText: '',
		help: 'Ask whoever looks after your site to set GOPHENBERG_PLUGIN_NOTES__API_KEY on the server.',
	},
])('turns a secret $kind off and says where the server sets it', async ({ source, shownText, help }) => {
	serveNotesSettings(notesWithSettings({ ...API_KEY_SETTING, source }))
	renderAt(PATH)

	const secretBox = await screen.findByLabelText(/^API key/)

	expect(secretBox).toBeDisabled()
	expect(secretBox).toHaveValue(shownText)
	expect(secretBox).toHaveAttribute('placeholder', 'Not set')
	expect(secretBox).toHaveAccessibleDescription(help)
})

test('saves a count as text', async () => {
	const saveBodies = storeNotesSaves()
	renderAt(PATH)

	const perPageBox = await screen.findByRole('spinbutton', { name: /^Notes per page/ })
	await userEvent.clear(perPageBox)
	await userEvent.type(perPageBox, '25')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ per_page: '25' }])
	expect(perPageBox).toHaveValue(25)
})

test('saves a flag from its checkbox', async () => {
	const saveBodies = storeNotesSaves(notesWithSettings(OPEN_SETTING))
	renderAt(PATH)

	const checkbox = await screen.findByRole('checkbox', { name: /^Open to every reader/ })
	expect(checkbox).toBeChecked()
	await userEvent.click(checkbox)
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ open: 'false' }])
	expect(checkbox).not.toBeChecked()
})

test('says how to write a duration after its help and saves it as typed', async () => {
	const saveBodies = storeNotesSaves(notesWithSettings(KEEP_FOR_SETTING))
	renderAt(PATH)

	const durationBox = await screen.findByRole('textbox', { name: /^Keep a note for/ })
	expect(durationBox).toHaveValue('720h')
	expect(durationBox).toHaveAccessibleDescription(
		'How long a note stays. Write a number and a unit, such as 30s, 15m or 2h.',
	)
	await userEvent.clear(durationBox)
	await userEvent.type(durationBox, '15m')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ keep_for: '15m' }])
})

test('saves the option picked for a choice', async () => {
	const saveBodies = storeNotesSaves(notesWithSettings(ORDER_SETTING))
	renderAt(PATH)

	const orderSelect = await screen.findByRole('combobox', { name: /^Order/ })
	expect(orderSelect).toHaveValue('newest')
	await userEvent.selectOptions(orderSelect, 'oldest')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ order: 'oldest' }])
	expect(orderSelect).toHaveValue('oldest')
})

test('saves a list as text, its items apart by commas', async () => {
	const saveBodies = storeNotesSaves(notesWithSettings(TAGS_SETTING))
	renderAt(PATH)

	await userEvent.type(await screen.findByRole('combobox', { name: /^Tags/ }), 'events,')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ tags: 'news, events' }])
})

test.each([
	{ reason: 'not_whole', bounds: {}, words: 'Type a whole number.' },
	{ reason: 'below_min', bounds: { min: 3 }, words: 'Enter 3 or more.' },
	{ reason: 'above_max', bounds: { max: 4 }, words: 'Enter 4 or less.' },
	{ reason: 'not_duration', bounds: {}, words: 'Use s, m or h after the number, such as 30s, 15m or 2h.' },
	{ reason: 'not_positive', bounds: {}, words: 'Enter a length of time above zero.' },
	{ reason: 'not_option', bounds: {}, words: 'Choose one of the options.' },
	{
		reason: 'not_flag',
		bounds: {},
		words: 'The value of title does not fit this setting. Check what it takes and save again.',
	},
])('says under a box why its value was not saved for the reason $reason', async ({ reason, bounds, words }) => {
	rejectNotesSaves('setting_invalid', { key: 'title', reason, ...bounds })
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(titleBox).toHaveAccessibleDescription(expect.stringContaining(words)))
	expect(titleBox).toHaveFocus()
	expect(titleBox).toHaveValue('Site Notes')
	expect(screen.queryByText('Your changes couldn’t be saved.')).not.toBeInTheDocument()
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test.each([
	{ sendControl: 'Enter', isSpoken: true },
	{ sendControl: 'Save changes', isSpoken: false },
] as const)(
	'speaks why a value was not saved after $sendControl only when the focus stayed in the box',
	async ({ sendControl, isSpoken }) => {
		const words = 'Choose one of the options.'
		const assertiveMessages = listenAt('assertive')
		rejectNotesSaves('setting_invalid', { key: 'title', reason: 'not_option' })
		renderAt(PATH)

		const titleBox = await typeTitle('Site Notes')
		await SEND_PRESSES[sendControl]()

		await waitFor(() => expect(titleBox).toHaveAccessibleDescription(expect.stringContaining(words)))
		expect(titleBox).toHaveFocus()
		expect(assertiveMessages()).toEqual(isSpoken ? [words] : [])
	},
)

test('speaks nothing when Enter in another box moves the focus to the box whose value was rejected', async () => {
	const assertiveMessages = listenAt('assertive')
	rejectNotesSaves('setting_invalid', { key: 'title', reason: 'not_option' })
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(screen.getByRole('spinbutton', { name: /^Notes per page/ }))
	await pressEnter()

	await waitFor(() => expect(titleBox).toHaveFocus())
	expect(assertiveMessages()).toEqual([])
})

test('speaks why a list was not saved though the focus moved to its box', async () => {
	const assertiveMessages = listenAt('assertive')
	serveNotesSettings(notesWithSettings(TAGS_SETTING))
	rejectNotesSaves('setting_invalid', { key: 'tags', reason: 'not_option' })
	renderAt(PATH)

	const tagsBox = await screen.findByRole('combobox', { name: /^Tags/ })
	await userEvent.type(tagsBox, 'events,')
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(tagsBox).toHaveFocus())
	expect(assertiveMessages()).toContain('Choose one of the options.')
})

test.each([
	{
		code: 'setting_locked',
		meta: { key: 'title', env: TITLE_SETTING.env },
		words:
			'Your server sets title with GOPHENBERG_PLUGIN_NOTES__TITLE, so it cannot be changed here. ' +
			'Ask whoever looks after your site to change it.',
	},
	{
		code: 'plugin_setting_unknown',
		meta: { plugin: 'notes', key: 'title' },
		words: 'The notes plugin has no setting called title. Reload the page and try again.',
	},
])('says why a save failed with $code at the top, the focus left on Save changes', async ({ code, meta, words }) => {
	rejectNotesSaves(code, meta)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	expect(await findSaveFailedNotice(screen.getByRole('main'), words)).toBeInTheDocument()
	expect(saveChangesButton()).toHaveFocus()
	expect(titleBox).toHaveAccessibleDescription('Shown above the notes.')
})

test('stops saying why a value was rejected once the box holds another, and for good once a save works', async () => {
	rejectNotesSaves('setting_invalid', { key: 'title', reason: 'not_option' })
	renderAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	await waitFor(() =>
		expect(titleBox).toHaveAccessibleDescription(expect.stringContaining('Choose one of the options.')),
	)

	await userEvent.type(titleBox, ' here')
	expect(titleBox).toHaveAccessibleDescription('Shown above the notes.')
	storeNotesSaves()
	await userEvent.click(saveChangesButton())
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await typeTitle('Site Notes')

	expect(titleBox).toHaveValue('Site Notes')
	expect(titleBox).toHaveAccessibleDescription('Shown above the notes.')
})

test('says in the notice at the top why a value was not saved when its box changed before the answer', async () => {
	const answer = gate()
	rejectNotesSaves('setting_invalid', { key: 'title', reason: 'not_option' }, answer.held)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	await userEvent.type(titleBox, ' here')
	answer.release()

	expect(await findSaveFailedNotice(screen.getByRole('main'), 'Choose one of the options.')).toBeInTheDocument()
	expect(titleBox).toHaveValue('Site Notes here')
	expect(titleBox).toHaveAccessibleDescription('Shown above the notes.')
})

test('says in the notice at the top why a save failed over a setting the page does not show', async () => {
	rejectNotesSaves('plugin_setting_unknown', { plugin: 'notes', key: 'colour' })
	renderAt(PATH)

	await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	const words = 'The notes plugin has no setting called colour. Reload the page and try again.'
	expect(await findSaveFailedNotice(screen.getByRole('main'), words)).toBeInTheDocument()
})

test('shows a failed save in a notice above the card and sends the changes again from Try again', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	const main = screen.getByRole('main')
	const notice = await findSaveFailedNotice(main, 'The disk is full.')
	expect(within(notice).getByText('Your changes couldn’t be saved.')).toBeInTheDocument()
	const cardTitle = screen.getByRole('heading', { level: 3, name: 'Settings' })
	expect(notice.compareDocumentPosition(cardTitle) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(titleBox).toHaveValue('Site Notes')

	const saveBodies = storeNotesSaves()
	await userEvent.click(within(notice).getByRole('button', { name: 'Try again' }))

	expect(saveChangesButton()).toHaveFocus()
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ title: 'Site Notes' }])
	expect(within(main).queryByText('The disk is full.')).not.toBeInTheDocument()
})

test('takes the notice of a failed save away when the next save is rejected under a box', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)
	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	const main = screen.getByRole('main')
	await findSaveFailedNotice(main, 'The disk is full.')

	rejectNotesSaves('setting_invalid', { key: 'title', reason: 'not_option' })
	await userEvent.click(saveChangesButton())

	await waitFor(() =>
		expect(titleBox).toHaveAccessibleDescription(expect.stringContaining('Choose one of the options.')),
	)
	expect(within(main).queryByText('Your changes couldn’t be saved.')).not.toBeInTheDocument()
})

test('takes the notice of a failed save away once the boxes hold what the plugin holds again', async () => {
	rejectNotesSaves('disk_full', {})
	renderAt(PATH)
	const titleBox = await typeTitle('Field Notes 2')
	await userEvent.click(saveChangesButton())
	const main = screen.getByRole('main')
	await findSaveFailedNotice(main, 'The disk is full.')

	await userEvent.type(titleBox, '{Backspace}{Backspace}')
	expect(within(main).queryByText('The disk is full.')).not.toBeInTheDocument()
	await userEvent.type(titleBox, ' 3')

	expect(within(main).queryByText('The disk is full.')).not.toBeInTheDocument()
})

test.each([
	{ cause: 'the server gave no reason', answer: () => new HttpResponse('not json at all', { status: 500 }) },
	{ cause: 'the connection dropped', answer: () => HttpResponse.error() },
	{ cause: 'the answer could not be read', answer: () => HttpResponse.json({ stored: true }) },
])('says in the notice at the top that a save failed when $cause', async ({ answer }) => {
	server.use(http.patch(NOTES_SETTINGS_URL, answer))
	renderAt(PATH)

	await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	expect(await findSaveFailedNotice(screen.getByRole('main'), GENERAL_FAILURE_WORDS)).toBeInTheDocument()
})

test("stops a save past the site's time limit, says so in the notice and turns Save changes on", async () => {
	writeLimitIntoPage(String(SHORT_LIMIT))
	server.use(http.patch(NOTES_SETTINGS_URL, () => new Promise<never>(() => {})))
	renderAt(PATH)

	await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	expect(await findSaveFailedNotice(screen.getByRole('main'), GENERAL_FAILURE_WORDS)).toBeInTheDocument()
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test('keeps a title typed while a save runs as unsaved, with Save changes on again once the save ends', async () => {
	const answer = gate()
	const saveBodies = storeNotesSaves(NOTES_SETTINGS, answer.held)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	await userEvent.type(titleBox, ' here')
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
	answer.release()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	await waitFor(() => expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true'))
	expect(titleBox).toHaveValue('Site Notes here')
	await userEvent.click(saveChangesButton())
	await waitFor(() => expect(saveBodies).toEqual([{ title: 'Site Notes' }, { title: 'Site Notes here' }]))
})

test('shows what the server stored in each box nobody typed in while a save ran, and never sends it back', async () => {
	const answer = gate()
	const saveBodies: unknown[] = []
	server.use(
		http.patch(NOTES_SETTINGS_URL, async ({ request }) => {
			saveBodies.push(await request.json())
			await answer.held
			const storedTitle = { ...TITLE_SETTING, value: 'Site Notes' }
			return HttpResponse.json(notesWithSettings(storedTitle, { ...PER_PAGE_SETTING, value: '20', source: 'saved' }))
		}),
	)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())
	await userEvent.type(titleBox, ' here')
	answer.release()

	const perPageBox = screen.getByRole('spinbutton', { name: /^Notes per page/ })
	await waitFor(() => expect(perPageBox).toHaveValue(20))
	expect(titleBox).toHaveValue('Site Notes here')
	await userEvent.click(saveChangesButton())
	await waitFor(() => expect(saveBodies).toEqual([{ title: 'Site Notes' }, { title: 'Site Notes here' }]))
})

test('shows the value the server sets in a box typed in while the save that found it locked ran', async () => {
	const answer = gate()
	const lockedTitle: Setting = { ...TITLE_SETTING, value: 'Server Notes', source: 'environment' }
	server.use(
		http.patch(NOTES_SETTINGS_URL, async () => {
			await answer.held
			return HttpResponse.json(notesWithSettings(lockedTitle, { ...PER_PAGE_SETTING, value: '20', source: 'saved' }))
		}),
	)
	renderAt(PATH)

	const perPageBox = await screen.findByRole('spinbutton', { name: /^Notes per page/ })
	await userEvent.clear(perPageBox)
	await userEvent.type(perPageBox, '20')
	await userEvent.click(saveChangesButton())
	const titleBox = await typeTitle('Site Notes')
	answer.release()

	await waitFor(() => expect(titleBox).toBeDisabled())
	expect(titleBox).toHaveValue('Server Notes')
	expect(perPageBox).toHaveValue(20)
})

test('shows the title the server trimmed though another box was typed in while the save ran', async () => {
	const answer = gate()
	storeNotesSaves(NOTES_SETTINGS, answer.held)
	renderAt(PATH)

	const titleBox = await typeTitle('Site Notes ')
	await userEvent.click(saveChangesButton())
	await userEvent.type(screen.getByRole('spinbutton', { name: /^Notes per page/ }), '1{Backspace}')
	answer.release()

	await waitFor(() => expect(titleBox).toHaveValue('Site Notes'))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('asks before a link leaves with a box changed, stays on Keep editing and leaves on Discard changes', async () => {
	const { router } = renderWithRouterAt(PATH)
	const titleBox = await typeTitle('Site Notes')

	await followMediaLink()
	const discardDialog = await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })
	await userEvent.click(within(discardDialog).getByRole('button', { name: 'Keep editing' }))
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(router.state.location.pathname).toBe(PATH)
	expect(titleBox).toHaveValue('Site Notes')

	await followMediaLink()
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }))

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
})

test('waits for a running save before a link leaves, then leaves without asking once it saved', async () => {
	const answer = gate()
	storeNotesSaves(NOTES_SETTINGS, answer.held)
	const { router } = renderWithRouterAt(PATH)
	await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	await followMediaLink()
	expect(router.state.location.pathname).toBe(PATH)
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
	answer.release()

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
})

test('reads the settings again on a later visit', async () => {
	const { router } = renderWithRouterAt(PATH)
	expect(await findTitleBox()).toHaveValue('Field Notes')
	await followMediaLink()
	await waitFor(() => expect(screen.queryByRole('textbox', { name: /^Title/ })).not.toBeInTheDocument())
	serveNotesSettings(notesWithSettings({ ...TITLE_SETTING, value: 'Site Notes' }))

	await router.navigate({ to: '/plugins/$pluginId/settings', params: { pluginId: 'notes' } })

	expect(await findTitleBox()).toHaveValue('Site Notes')
})

test('reads the settings again on a later visit though the page was gone before its save ended', async () => {
	const answer = gate()
	const { client, openSettingsPage } = await leavePageDuringSave(answer.held)
	answer.release()
	await waitFor(() => expect(client.isMutating()).toBe(0))
	serveNotesSettings(notesWithSettings({ ...TITLE_SETTING, value: 'Later Notes' }))

	await openSettingsPage('notes')

	expect(await findTitleBox()).toHaveValue('Later Notes')
})

test('shows what a save stored on a page opened again before that save ended', async () => {
	const answer = gate()
	const { client, openSettingsPage } = await leavePageDuringSave(answer.held)
	const readGate = gate()
	server.use(
		http.get(NOTES_SETTINGS_URL, async () => {
			await readGate.held
			return HttpResponse.json(notesWithSettings({ ...TITLE_SETTING, value: 'Site Notes' }))
		}),
	)

	await openSettingsPage('notes')
	expect(await screen.findByText('Loading the settings.')).toBeInTheDocument()
	answer.release()
	await waitFor(() => expect(client.isMutating()).toBe(0))
	readGate.release()

	expect(await findTitleBox()).toHaveValue('Site Notes')
})

test('shows the settings of another plugin before the save of the first one ends', async () => {
	const answer = gate()
	const { client, openSettingsPage } = await leavePageDuringSave(answer.held)
	serveFeedSettings()

	await openSettingsPage('feed')

	expect(await findTitleBox()).toHaveValue('Site Feed')
	expect(client.isMutating()).toBe(1)
	answer.release()
	await waitFor(() => expect(client.isMutating()).toBe(0))
})

test('shows the settings of the other plugin when the address moves to its page', async () => {
	serveFeedSettings()
	const { router } = renderWithRouterAt(PATH)
	expect(await findTitleBox()).toHaveValue('Field Notes')

	await router.navigate({ to: '/plugins/$pluginId/settings', params: { pluginId: 'feed' } })

	expect(await screen.findByRole('heading', { level: 2, name: 'Feed' })).toBeInTheDocument()
	expect(await findTitleBox()).toHaveValue('Site Feed')
})

test('says why a paused plugin paused above its settings, and saves them all the same', async () => {
	const saveBodies = storeNotesSaves(PAUSED_NOTES)
	renderAt(PATH)

	const noticeTitle = await screen.findByText('The Notes plugin is paused.')
	const notice = noticeTitle.parentElement as HTMLElement
	expect(notice.className).toBe(classesOf(<Notice.Root intent="warning">Words</Notice.Root>))
	expect(notice).toHaveTextContent(`It failed while it started. Error message: ${NOTES_ERROR}`)
	expect(within(notice).getByText(NOTES_ERROR, { selector: 'code' })).toBeInTheDocument()
	expect(within(notice).getByText('Saved changes reach it when the site restarts.')).toBeInTheDocument()
	const cardTitle = screen.getByRole('heading', { level: 3, name: 'Settings' })
	expect(notice.compareDocumentPosition(cardTitle) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

	await typeTitle('Site Notes')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toEqual([{ title: 'Site Notes' }])
	expect(noticeTitle).toBeInTheDocument()
})

test('shows no form for a plugin paused over its own settings, only why it paused and whom to ask', async () => {
	serveNotesSettings({ ...PAUSED_NOTES, paused_step: 'register', settings: [] })
	renderAt(PATH)

	const noticeTitle = await screen.findByText('The Notes plugin is paused.')

	const notice = within(noticeTitle.parentElement as HTMLElement)
	expect(notice.getByText(NOTES_ERROR, { selector: 'code' })).toBeInTheDocument()
	expect(
		notice.getByText('Ask whoever looks after your site to fix it and restart the site.'),
	).toBeInTheDocument()
	expect(screen.queryByText('Saved changes reach it when the site restarts.')).not.toBeInTheDocument()
	expect(screen.queryByRole('heading', { level: 3, name: 'Settings' })).not.toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
})

test('says that an active plugin has no settings, with no form and no Save changes', async () => {
	serveNotesSettings(notesWithSettings())
	renderAt(PATH)

	const words = await screen.findByText('The Notes plugin has no settings.')

	expect(words.parentElement?.className).toBe(classesOf(<Notice.Root intent="info">Words</Notice.Root>))
	expect(screen.getByRole('heading', { level: 2, name: 'Notes' })).toBeInTheDocument()
	expect(screen.queryByText('The Notes plugin is paused.')).not.toBeInTheDocument()
	expect(screen.queryByRole('heading', { level: 3, name: 'Settings' })).not.toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
})

test.each([
	{
		cause: 'the site has no such plugin',
		answer: () =>
			HttpResponse.json({ error: 'plugin unknown', code: 'plugin_unknown', meta: { plugin: 'notes' } }, { status: 404 }),
		words: 'No plugin called notes is part of this site. Go back to Plugins to see the ones it has.',
	},
	{
		cause: 'the server is busy',
		answer: () => HttpResponse.json({ error: 'database busy', code: 'database_busy' }, { status: 503 }),
		words: READ_FAILURE,
	},
	{ cause: 'the connection dropped', answer: () => HttpResponse.error(), words: READ_FAILURE },
])('says why it shows no settings when $cause', async ({ answer, words }) => {
	server.use(http.get(NOTES_SETTINGS_URL, answer))
	renderAt(PATH)

	expect(await screen.findByRole('alert')).toHaveTextContent(words)

	expect(screen.getByRole('heading', { level: 2, name: 'Plugin settings' })).toBeInTheDocument()
	expect(screen.queryByText(/^Choose how the/)).not.toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
})

test('shows a spinner under the title Plugin settings while the settings are on their way', async () => {
	server.use(http.get(NOTES_SETTINGS_URL, () => new Promise<never>(() => {})))
	renderAt(PATH)

	const main = await screen.findByRole('main')

	const status = await within(main).findByRole('status')
	expect(status).toHaveTextContent('Loading the settings.')
	expect(status.closest('.godmin-loading-screen')).not.toBeNull()
	expect(within(main).getByRole('heading', { level: 2 })).toHaveTextContent('Plugin settings')
	expect(within(main).queryByText(/^Choose how the/)).not.toBeInTheDocument()
	expect(within(main).getByRole('link', { name: 'Plugins' })).toBeInTheDocument()
})

test('sends a reader who may not change settings to the default list', async () => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
	const { router } = renderWithRouterAt(PATH, USER_WITHOUT_MANAGE_SETTINGS)

	expect(await screen.findByRole('heading', { level: 2, name: 'Posts' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/post')
})

test('shows the name of the plugin and the label and help of a setting in the words of the catalogue', async () => {
	setLocaleData(
		{
			'': ['Project-Id-Version: Gophenberg'],
			Notes: ['Post Notes'],
			Title: ['Heading'],
			'Shown above the notes.': ['Readers see it first.'],
			'Field Notes': ['A translated value'],
		},
		'gophenberg',
	)
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	serveNotesSettings(notesWithSettings(TITLE_SETTING, OPEN_SETTING))
	renderAt(PATH)

	const headingBox = await screen.findByRole('textbox', { name: /^Heading/ })

	expect(screen.getByRole('heading', { level: 2, name: 'Post Notes' })).toBeInTheDocument()
	expect(screen.getByText('Choose how the Post Notes plugin works.')).toBeInTheDocument()
	expect(headingBox).toHaveAccessibleDescription('Readers see it first.')
	expect(headingBox).toHaveValue('Field Notes')
	expect(screen.queryByText(/Project-Id-Version/)).not.toBeInTheDocument()
})
