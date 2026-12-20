// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { buttonClasses } from '@gopherium/godmin/testing'
import { defaultUser } from '@gopherium/react-auth/testing'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { findSaveFailedNotice, listenAt } from './announcements'
import { gate } from './gate'
import { adminUser, renderAt, renderWithRouterAt } from './render'
import { siteSettings, writeLimitIntoPage } from './siteSettings'
import { declarations } from './stylesheet'
import { findToast } from './typeFixtures'

const PATH = '/settings'

/** A time limit far shorter than any test. */
const SHORT_LIMIT = 20

/** The label of the box for the page size. */
const SIZE_BOX = 'Posts per page'

/** The label of the box for the picture quality. */
const QUALITY_BOX = 'Picture quality'

/** The words under a box that holds no whole number. */
const NOT_WHOLE = 'Type a whole number.'

/** The words the server's answer about a page size of 500 reads as. */
const TOO_MANY =
	'A listing carries between 1 and 100 items, so 500 is not a size Gophenberg takes. Pick a number inside that range.'

/**
 * Returns the answer to a save that worked.
 * @returns The answer.
 */
function saved() {
	return HttpResponse.json({ locale_default: '', content_per_page: 20, jpeg_quality: 82 })
}

/**
 * Returns the server's answer about a page size of 500.
 * @returns The answer.
 */
function sizeRefused() {
	return HttpResponse.json(
		{ error: 'per page invalid', code: 'per_page_invalid', meta: { value: '500', max: 100 } },
		{ status: 422 },
	)
}

/**
 * Answers every save with the server's words about a page size of 500.
 * @param held - The promise the answer waits on.
 */
function refuseSize(held: Promise<void> = Promise.resolve()) {
	server.use(
		http.patch('/api/settings', async () => {
			await held
			return sizeRefused()
		}),
	)
}

/**
 * Keeps what each save sends and answers it.
 * @param answer - The answer each save gets.
 * @returns What the saves have sent so far.
 */
function recordSaves(answer: () => Response = saved): unknown[] {
	const sent: unknown[] = []
	server.use(
		http.patch('/api/settings', async ({ request }) => {
			sent.push(await request.json())
			return answer()
		}),
	)
	return sent
}

/**
 * Stores what each save sends once the gate opens, and answers each read with the settings stored so far.
 * @param answerGate - The promise each save waits on before it stores.
 * @returns What the saves have sent so far.
 */
function storeSaves(answerGate: Promise<void>): unknown[] {
	const storedSettings = { ...siteSettings, locale_default: '', content_per_page: 20, jpeg_quality: 82 }
	const saveBodies: unknown[] = []
	server.use(
		http.get('/api/settings', () => HttpResponse.json(storedSettings)),
		http.patch('/api/settings', async ({ request }) => {
			const sentSettings = (await request.json()) as Partial<typeof storedSettings>
			saveBodies.push(sentSettings)
			await answerGate
			Object.assign(storedSettings, sentSettings)
			return HttpResponse.json(storedSettings)
		}),
	)
	return saveBodies
}

/**
 * Returns the Save changes button of the page header.
 * @returns The button.
 */
function saveChangesButton() {
	return screen.getByRole('button', { name: 'Save changes' })
}

/**
 * Sends the form from the Save changes button.
 * @returns The press.
 */
function pressSave() {
	return userEvent.click(saveChangesButton())
}

/**
 * Presses Enter in the box holding the focus and sends the form through its first submit button, as a browser does.
 */
async function pressEnter() {
	const box = document.activeElement as HTMLInputElement
	await userEvent.keyboard('{Enter}')
	const firstSubmitButton = Array.from((box.form as HTMLFormElement).elements).find(
		(element) => element instanceof HTMLButtonElement && element.type === 'submit',
	)
	fireEvent.click(firstSubmitButton as HTMLButtonElement)
}

/** The press that sends the form, by the control a reader presses. */
const SEND_PRESSES = { 'Save changes': pressSave, Enter: pressEnter }

/**
 * Types 500, a size the server refuses, into the page size box.
 * @returns The box.
 */
async function typeTooMany() {
	const field = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(field)
	await userEvent.type(field, '500')
	return field
}

beforeAll(async () => {
	await import('../settings/SettingsScreen')
}, 120000)

beforeEach(() => {
	server.use(
		http.get('/api/settings', () =>
			HttpResponse.json({ ...siteSettings, locale_default: '', content_per_page: 20, jpeg_quality: 82 }),
		),
	)
})

test('keeps the Settings title and shows a spinner under it while the settings are on their way', async () => {
	let reads = 0
	server.use(
		http.get('/api/settings', () => {
			reads += 1
			return reads === 1 ? HttpResponse.json(siteSettings) : new Promise<never>(() => {})
		}),
	)
	renderAt(PATH, adminUser)

	const main = await screen.findByRole('main')

	expect(await within(main).findByRole('heading', { level: 2 })).toHaveTextContent('Settings')
	const status = await within(main).findByRole('status')
	expect(status).toHaveTextContent('Loading the settings.')
	expect(status.closest('.godmin-loading-screen')).not.toBeNull()
})

test('shows what the site chose for itself', async () => {
	renderAt(PATH, adminUser)

	expect(await screen.findByLabelText(SIZE_BOX)).toHaveValue(20)
	expect(await screen.findByLabelText(QUALITY_BOX)).toHaveValue(82)
})

test('puts the page size in a Reading card and the picture quality in a Media card, titled at level 3', async () => {
	renderAt(PATH, adminUser)

	const sizeBox = await screen.findByLabelText(SIZE_BOX)
	const main = screen.getByRole('main')
	const reading = within(main).getByRole('heading', { level: 3, name: 'Reading' })
	const media = within(main).getByRole('heading', { level: 3, name: 'Media' })
	const elementsInPageOrder = [reading, sizeBox, media, screen.getByLabelText(QUALITY_BOX)]

	for (const [index, element] of elementsInPageOrder.slice(1).entries()) {
		const elementBefore = elementsInPageOrder[index]
		expect(elementBefore.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	}
	expect(reading.parentElement?.parentElement).not.toContainElement(media)
})

test('caps the settings column at the WPDS surface-width-xl, the cards stacked in it', async () => {
	renderAt(PATH, adminUser)

	const form = (await screen.findByLabelText(SIZE_BOX)).closest('form') as HTMLFormElement

	expect(form).toHaveClass('gophenberg-settings')
	expect(declarations('.gophenberg-settings')).toEqual({
		display: 'flex',
		'flex-direction': 'column',
		gap: expect.stringMatching(/^var\(--wpds-dimension-gap-lg[,)]/),
		'inline-size': '100%',
		'max-inline-size': expect.stringMatching(/^var\(--wpds-dimension-surface-width-xl[,)]/),
		'margin-inline': 'auto',
	})
})

test('puts Save changes in the page header, naming the settings form', async () => {
	renderAt(PATH, adminUser)

	const button = (await screen.findByRole('button', { name: 'Save changes' })) as HTMLButtonElement
	const title = within(screen.getByRole('main')).getByRole('heading', { level: 2, name: 'Settings' })
	const form = screen.getByLabelText(SIZE_BOX).closest('form') as HTMLFormElement

	expect(title.closest('header')).toContainElement(button)
	expect(button).toHaveAttribute('type', 'submit')
	expect(button).toHaveAttribute('form', form.id)
	expect(button.form).toBe(form)
	expect([...button.classList]).toEqual(buttonClasses('solid', 'compact'))
})

test(
	'keeps Save changes off until a box differs from what the site holds, and on while a box holds no whole number',
	async () => {
		renderAt(PATH, adminUser)

		const sizeBox = await screen.findByLabelText(SIZE_BOX)
		expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')

		await userEvent.type(sizeBox, '5')
		expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')

		await userEvent.type(sizeBox, '{Backspace}')
		expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')

		await userEvent.clear(sizeBox)
		expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
	},
)

test('sends nothing from Enter while every box holds what the site stores', async () => {
	const saveBodies = recordSaves()
	renderAt(PATH, adminUser)

	const sizeBox = await screen.findByLabelText(SIZE_BOX)
	await userEvent.click(sizeBox)
	await pressEnter()
	await userEvent.type(sizeBox, '5')
	await pressEnter()

	await waitFor(() => expect(saveBodies).toHaveLength(1))
	expect(saveBodies[0]).toMatchObject({ content_per_page: 205 })
})

test('sends nothing more from Enter while the settings save', async () => {
	const answer = gate()
	const saveBodies = storeSaves(answer.held)
	const client = renderAt(PATH, adminUser)

	const sizeBox = await screen.findByLabelText(SIZE_BOX)
	await userEvent.type(sizeBox, '5')
	await pressSave()
	await userEvent.click(sizeBox)
	await pressEnter()
	answer.release()

	await waitFor(() => expect(client.isMutating()).toBe(0))
	expect(saveBodies).toEqual([{ content_per_page: 205, jpeg_quality: 82 }])
})

test('says Saving changes to a screen reader while the settings save', async () => {
	const answer = gate()
	storeSaves(answer.held)
	const client = renderAt(PATH, adminUser)

	await userEvent.type(await screen.findByLabelText(SIZE_BOX), '5')
	const politeMessages = listenAt('polite')
	await pressSave()

	await waitFor(() => expect(politeMessages()).toEqual(['Saving changes']))
	answer.release()
	await waitFor(() => expect(client.isMutating()).toBe(0))
})

test(
	'keeps a number typed while the settings save as the only unsaved change, Save changes on again once the save ends',
	async () => {
		const answer = gate()
		const saveBodies = storeSaves(answer.held)
		renderAt(PATH, adminUser)

		const sizeBox = await screen.findByLabelText(SIZE_BOX)
		const qualityBox = screen.getByLabelText(QUALITY_BOX)
		await userEvent.clear(sizeBox)
		await userEvent.type(sizeBox, '30')
		await pressSave()
		await userEvent.clear(qualityBox)
		await userEvent.type(qualityBox, '70')
		expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
		answer.release()

		await waitFor(() => expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true'))
		expect(qualityBox).toHaveValue(70)
		expect(sizeBox).toHaveValue(30)
		expect(saveBodies).toEqual([{ content_per_page: 30, jpeg_quality: 82 }])

		await userEvent.clear(qualityBox)
		await userEvent.type(qualityBox, '82')
		expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
	},
)

test.each([
	{ box: SIZE_BOX, typedText: '5', sentSettings: { content_per_page: 5 }, sendControl: 'Save changes' },
	{ box: QUALITY_BOX, typedText: '30', sentSettings: { jpeg_quality: 30 }, sendControl: 'Save changes' },
	{ box: SIZE_BOX, typedText: '5', sentSettings: { content_per_page: 5 }, sendControl: 'Enter' },
] as const)(
	'stores what $box holds when $sendControl is pressed',
	async ({ box, typedText, sentSettings, sendControl }) => {
		const saveBodies = recordSaves()
		renderAt(PATH, adminUser)

		const field = await screen.findByLabelText(box)
		await userEvent.clear(field)
		expect(field).toHaveValue(null)
		await userEvent.type(field, typedText)
		await SEND_PRESSES[sendControl]()

		await waitFor(() => expect(saveBodies[0]).toMatchObject(sentSettings))
	},
)

test.each([SIZE_BOX, QUALITY_BOX])('stores nothing while %s holds nothing', async (box) => {
	const sent = recordSaves()
	renderAt(PATH, adminUser)

	const field = await screen.findByLabelText(box)
	await userEvent.clear(field)
	await pressEnter()

	await waitFor(() => expect(field).toHaveAccessibleDescription(NOT_WHOLE))
	expect(sent).toHaveLength(0)
})

test(`stores nothing while ${SIZE_BOX} holds part of a number`, async () => {
	const sent = recordSaves()
	renderAt(PATH, adminUser)

	const field = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(field)
	await userEvent.type(field, '2.5')
	await pressEnter()

	await waitFor(() => expect(field).toHaveAccessibleDescription(NOT_WHOLE))
	expect(sent).toHaveLength(0)
})

test('shows the words under each box that holds no whole number', async () => {
	renderAt(PATH, adminUser)

	const size = await screen.findByLabelText(SIZE_BOX)
	const quality = screen.getByLabelText(QUALITY_BOX)
	await userEvent.clear(size)
	await userEvent.clear(quality)
	await pressSave()

	await waitFor(() => expect(size).toHaveAccessibleDescription(NOT_WHOLE))
	expect(quality).toHaveAccessibleDescription(NOT_WHOLE)
})

test('leaves the box that holds a whole number without words', async () => {
	renderAt(PATH, adminUser)

	const quality = await screen.findByLabelText(QUALITY_BOX)
	await userEvent.clear(quality)
	await pressSave()

	await waitFor(() => expect(quality).toHaveAccessibleDescription(NOT_WHOLE))
	expect(screen.getByLabelText(SIZE_BOX)).toHaveAccessibleDescription('')
})

test.each([
	{ failure: 'no whole number', typedText: '2.5', words: NOT_WHOLE, sendControl: 'Enter', spokenMessages: [NOT_WHOLE] },
	{ failure: 'a refused value', typedText: '500', words: TOO_MANY, sendControl: 'Enter', spokenMessages: [TOO_MANY] },
	{ failure: 'no whole number', typedText: '2.5', words: NOT_WHOLE, sendControl: 'Save changes', spokenMessages: [] },
	{ failure: 'a refused value', typedText: '500', words: TOO_MANY, sendControl: 'Save changes', spokenMessages: [] },
] as const)(
	'says why a box holds $failure after $sendControl, and speaks it only when the focus stayed in the box',
	async ({ typedText, words, sendControl, spokenMessages }) => {
		const assertiveMessages = listenAt('assertive')
		refuseSize()
		renderAt(PATH, adminUser)

		const field = await screen.findByLabelText(SIZE_BOX)
		await userEvent.clear(field)
		await userEvent.type(field, typedText)
		await SEND_PRESSES[sendControl]()

		await waitFor(() => expect(field).toHaveAccessibleDescription(words))
		expect(field).toHaveFocus()
		expect(assertiveMessages()).toEqual(spokenMessages)
	},
)

test.each([
	{ from: SIZE_BOX, failing: [QUALITY_BOX], lands: QUALITY_BOX },
	{ from: QUALITY_BOX, failing: [SIZE_BOX, QUALITY_BOX], lands: SIZE_BOX },
])('leaves the words to the focus when Enter in $from moves it to $lands', async ({ from, failing, lands }) => {
	const assertive = listenAt('assertive')
	renderAt(PATH, adminUser)

	await screen.findByLabelText(SIZE_BOX)
	for (const box of failing) {
		await userEvent.clear(screen.getByLabelText(box))
	}
	await userEvent.click(screen.getByLabelText(from))
	await pressEnter()

	await waitFor(() => expect(screen.getByLabelText(lands)).toHaveFocus())
	expect(assertive()).toEqual([])
})

test('sends a number outside the range on, so the server names the range', async () => {
	const sent = recordSaves(sizeRefused)
	renderAt(PATH, adminUser)

	await typeTooMany()
	await pressSave()

	await waitFor(() => expect(sent[0]).toMatchObject({ content_per_page: 500 }))
})

test('offers each box the bounds the server keeps', async () => {
	renderAt(PATH, adminUser)

	const size = await screen.findByLabelText(SIZE_BOX)
	expect(size).toHaveAttribute('min', '1')
	expect(size).toHaveAttribute('max', '100')
	expect(size).toHaveAttribute('step', '1')
	expect(await screen.findByLabelText(QUALITY_BOX)).toHaveAttribute('max', '100')
})

test.each([
	{ box: SIZE_BOX, other: QUALITY_BOX, code: 'per_page_invalid' },
	{ box: QUALITY_BOX, other: SIZE_BOX, code: 'jpeg_quality_invalid' },
])('says under $box why a refused value was not stored, and nothing under $other', async ({ box, other, code }) => {
	server.use(
		http.patch('/api/settings', () =>
			HttpResponse.json({ error: 'out of range', code, meta: { value: '50', max: 100 } }, { status: 422 }),
		),
	)
	renderAt(PATH, adminUser)

	const field = await screen.findByLabelText(box)
	const beside = screen.getByLabelText(other)
	for (const holding of [beside, field]) {
		await userEvent.clear(holding)
		await userEvent.type(holding, '50')
	}
	await pressSave()

	await waitFor(() => expect(field).toHaveAccessibleDescription(expect.stringContaining('100')))
	expect(beside).toHaveAccessibleDescription('')
})

test('stops saying why once the box holds another value', async () => {
	refuseSize()
	renderAt(PATH, adminUser)

	const field = await typeTooMany()
	await pressSave()
	await waitFor(() => expect(field).toHaveAccessibleDescription(TOO_MANY))

	await userEvent.type(field, '{Backspace}')

	expect(field).toHaveValue(50)
	await waitFor(() => expect(field).toHaveAccessibleDescription(''))
})

test('forgets why a value was refused once a save works', async () => {
	refuseSize()
	renderAt(PATH, adminUser)

	const field = await typeTooMany()
	await pressSave()
	await waitFor(() => expect(field).toHaveAccessibleDescription(TOO_MANY))

	const saveBodies = recordSaves()
	await userEvent.type(field, '{Backspace}')
	await pressSave()
	await waitFor(() => expect(saveBodies[0]).toMatchObject({ content_per_page: 50 }))
	await waitFor(() => expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true'))
	await userEvent.type(field, '0')

	expect(field).toHaveValue(500)
	expect(field).not.toHaveAccessibleDescription(TOO_MANY)
})

test('confirms a save that worked in a toast reading Settings saved.', async () => {
	recordSaves()
	renderAt(PATH, adminUser)
	const field = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(field)
	await userEvent.type(field, '5')

	await pressSave()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
})

test('says in the notice at the top why a value was not stored when the box changed before the answer', async () => {
	const answer = gate()
	refuseSize(answer.held)
	renderAt(PATH, adminUser)

	const field = await typeTooMany()
	await pressSave()
	await userEvent.type(field, '{Backspace}')
	answer.release()

	expect(await findSaveFailedNotice(screen.getByRole('main'), TOO_MANY)).toBeInTheDocument()
	expect(field).toHaveAccessibleDescription('')
	expect(field).toHaveValue(50)
	expect(screen.queryByText(`Could not save the settings. ${TOO_MANY}`)).toBeNull()
})

test('says in a toast why a value was not stored when a read of the settings failed before the answer', async () => {
	const answer = gate()
	refuseSize(answer.held)
	const client = renderAt(PATH, adminUser)

	await typeTooMany()
	await pressSave()
	server.use(http.get('/api/settings', () => HttpResponse.json({ error: 'boom' }, { status: 500 })))
	await act(async () => {
		await client.refetchQueries({ queryKey: ['site-settings'] })
	})
	await screen.findByText('The settings could not be read, so nothing can be changed here yet.')
	answer.release()

	expect(await findToast(`Could not save the settings. ${TOO_MANY}`)).toBeInTheDocument()
})

/** Follows the Media link of the sidebar, a move away from the Settings screen. */
async function followMediaLink() {
	const sidebar = screen.getByRole('region', { name: 'Navigation' })
	await userEvent.click(within(sidebar).getByRole('link', { name: 'Media' }))
}

test('asks before a link leaves with a box changed, stays on Keep editing and leaves on Discard changes', async () => {
	const { router } = renderWithRouterAt(PATH, adminUser)
	const field = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(field)
	await userEvent.type(field, '5')

	await followMediaLink()
	const discardDialog = await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })
	expect(within(discardDialog).getByText('If you leave, your changes will be lost.')).toBeInTheDocument()
	await userEvent.click(within(discardDialog).getByRole('button', { name: 'Keep editing' }))

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(router.state.location.pathname).toBe(PATH)
	expect(field).toHaveValue(5)

	await followMediaLink()
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }))

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
})

test('leaves the Settings screen by a link without asking while every box holds what the site stores', async () => {
	const { router } = renderWithRouterAt(PATH, adminUser)
	await screen.findByLabelText(SIZE_BOX)

	await followMediaLink()

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
})

test('waits for a running save before a link leaves, then leaves without asking once it saved', async () => {
	const answer = gate()
	storeSaves(answer.held)
	const { router } = renderWithRouterAt(PATH, adminUser)
	await saveFivePerPage()

	await followMediaLink()
	expect(router.state.location.pathname).toBe(PATH)
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
	answer.release()

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
})

test('ends a settings save once the settings are stored, though the read after it still runs', async () => {
	const settingsReadGate = gate()
	let isSaveSent = false
	server.use(
		http.get('/api/settings', async () => {
			if (isSaveSent) {
				await settingsReadGate.held
			}
			return HttpResponse.json({ ...siteSettings, locale_default: '', content_per_page: 20, jpeg_quality: 82 })
		}),
		http.patch('/api/settings', () => {
			isSaveSent = true
			return HttpResponse.json({ ...siteSettings, locale_default: '', content_per_page: 5, jpeg_quality: 82 })
		}),
	)
	const { router } = renderWithRouterAt(PATH, adminUser)
	await saveFivePerPage()
	expect(await findToast('Settings saved.')).toBeInTheDocument()

	await followMediaLink()

	await waitFor(() => expect(router.state.location.pathname).toBe('/media'))
	settingsReadGate.release()
})

test('keeps a box typed back during a save as unsaved, though a settings read answers after the save', async () => {
	const answer = gate()
	const settingsReadGate = gate()
	let isSaveSent = false
	server.use(
		http.get('/api/settings', async () => {
			if (isSaveSent) {
				await settingsReadGate.held
			}
			return HttpResponse.json({ ...siteSettings, locale_default: '', content_per_page: 20, jpeg_quality: 82 })
		}),
		http.patch('/api/settings', async () => {
			isSaveSent = true
			await answer.held
			return HttpResponse.json({ ...siteSettings, locale_default: '', content_per_page: 5, jpeg_quality: 82 })
		}),
	)
	const { client, router } = renderWithRouterAt(PATH, adminUser)
	const field = await saveFivePerPage()
	await userEvent.clear(field)
	await userEvent.type(field, '20')
	const settingsRead = client.refetchQueries({ queryKey: ['site-settings'] })
	answer.release()
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	settingsReadGate.release()
	await act(async () => {
		await settingsRead
	})

	await followMediaLink()

	expect(await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe(PATH)
})

test('waits for a running save before a link leaves, then asks once it failed', async () => {
	const answer = gate()
	refuseSize(answer.held)
	const { router } = renderWithRouterAt(PATH, adminUser)
	await typeTooMany()
	await pressSave()

	await followMediaLink()
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
	answer.release()

	expect(await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe(PATH)
})

/**
 * Answers every save with the server's words that the disk is full, words about no box.
 */
function failOnFullDisk() {
	server.use(
		http.patch('/api/settings', () =>
			HttpResponse.json({ error: 'The disk is full.', code: 'disk_full' }, { status: 500 }),
		),
	)
}

/**
 * Types a page size of 5 and sends it from Save changes.
 * @returns The page size box.
 */
async function saveFivePerPage() {
	const field = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(field)
	await userEvent.type(field, '5')
	await pressSave()
	return field
}

test('shows a failed save in a notice with Try again above the cards, the boxes kept and no toast', async () => {
	failOnFullDisk()
	renderAt(PATH, adminUser)

	const field = await saveFivePerPage()

	const notice = await findSaveFailedNotice(screen.getByRole('main'), 'The disk is full.')
	expect(within(notice).getByText('Your changes couldn’t be saved.')).toBeInTheDocument()
	expect(within(notice).getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	const readingTitle = screen.getByRole('heading', { level: 3, name: 'Reading' })
	expect(notice.compareDocumentPosition(readingTitle) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(field).toHaveAccessibleDescription('')
	expect(field).toHaveValue(5)
	expect(screen.queryByText(/^Could not save the settings\./)).toBeNull()
})

test('sends the settings again from Try again, the focus on Save changes once the notice goes', async () => {
	const saveBodies: unknown[] = []
	server.use(
		http.patch('/api/settings', async ({ request }) => {
			saveBodies.push(await request.json())
			if (saveBodies.length === 1) {
				return HttpResponse.json({ error: 'The disk is full.', code: 'disk_full' }, { status: 500 })
			}
			return saved()
		}),
	)
	renderAt(PATH, adminUser)
	await saveFivePerPage()
	const main = screen.getByRole('main')
	const notice = await findSaveFailedNotice(main, 'The disk is full.')

	await userEvent.click(within(notice).getByRole('button', { name: 'Try again' }))

	expect(saveChangesButton()).toHaveFocus()
	expect(await findToast('Settings saved.')).toBeInTheDocument()
	expect(saveBodies).toHaveLength(2)
	expect(saveBodies[1]).toEqual(saveBodies[0])
	expect(within(main).queryByText('The disk is full.')).toBeNull()
	expect(saveChangesButton()).toHaveFocus()
})

test('takes the failure notice away once the boxes hold what the site stores again', async () => {
	failOnFullDisk()
	renderAt(PATH, adminUser)
	const field = await saveFivePerPage()
	const main = screen.getByRole('main')
	expect(await findSaveFailedNotice(main, 'The disk is full.')).toBeInTheDocument()

	await userEvent.clear(field)
	await userEvent.type(field, '20')

	expect(within(main).queryByText('Your changes couldn’t be saved.')).toBeNull()
})

test.each([
	{ cause: 'the server gave no reason', answer: () => new HttpResponse('not json at all', { status: 500 }) },
	{ cause: 'the connection dropped', answer: () => HttpResponse.error() },
	{ cause: 'the answer could not be read', answer: () => HttpResponse.json({ stored: true }) },
])('says in the notice at the top that a save failed when $cause', async ({ answer }) => {
	server.use(http.patch('/api/settings', answer))
	renderAt(PATH, adminUser)

	await userEvent.type(await screen.findByLabelText(SIZE_BOX), '5')
	await pressSave()

	expect(await findSaveFailedNotice(screen.getByRole('main'), 'Something went wrong. Try again.')).toBeInTheDocument()
})

test("stops a settings save past the site's time limit, says so in the notice and turns Save changes on", async () => {
	writeLimitIntoPage(String(SHORT_LIMIT))
	server.use(http.patch('/api/settings', () => new Promise<never>(() => {})))
	renderAt(PATH, adminUser)

	await saveFivePerPage()

	expect(await findSaveFailedNotice(screen.getByRole('main'), 'Something went wrong. Try again.')).toBeInTheDocument()
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
})

test('sends a settings save with no time limit while neither the page nor the first read names one', async () => {
	let settingsReadCount = 0
	server.use(
		http.get('/api/settings', () => {
			settingsReadCount += 1
			return settingsReadCount === 1
				? HttpResponse.json({ error: 'database busy', code: 'database_busy' }, { status: 503 })
				: HttpResponse.json({ ...siteSettings, locale_default: '', content_per_page: 20, jpeg_quality: 82 })
		}),
	)
	recordSaves()
	const fetchSpy = vi.spyOn(globalThis, 'fetch')
	onTestFinished(() => fetchSpy.mockRestore())
	renderAt(PATH, adminUser)

	await saveFivePerPage()

	expect(await findToast('Settings saved.')).toBeInTheDocument()
	const settingsSaveCall = fetchSpy.mock.calls.find(
		([url, init]) => url === '/api/settings' && init?.method === 'PATCH',
	)
	expect(settingsSaveCall?.[1]?.signal).toBeUndefined()
})

test('offers no boxes to save when the settings could not be read', async () => {
	const saveBodies = recordSaves()
	server.use(http.get('/api/settings', () => HttpResponse.json({ error: 'boom' }, { status: 500 })))
	renderAt(PATH, adminUser)

	expect(await screen.findByRole('alert')).toBeInTheDocument()
	expect(screen.queryByLabelText(SIZE_BOX)).not.toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
	expect(saveBodies).toHaveLength(0)
})

test('keeps an author out of the settings', async () => {
	renderAt(PATH, { ...defaultUser, role: 'author' })

	await waitFor(() => expect(screen.queryByLabelText(SIZE_BOX)).not.toBeInTheDocument())
})
