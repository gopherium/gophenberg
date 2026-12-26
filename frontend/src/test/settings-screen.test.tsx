// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { buttonClasses } from '@gopherium/godmin/testing'
import { defaultUser } from '@gopherium/react-auth/testing'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { findSaveFailedNotice, listenAt } from './announcements'
import { gate } from './gate'
import { adminUser, renderAt, renderWithRouterAt } from './render'
import { followMediaLink, goOffline, pressEnter, saveChangesButton } from './settingsPage'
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

/** The help under the box for the page size. */
const SIZE_HELP = 'A theme naming its own page size uses that instead.'

/** The help under the box for the picture quality. */
const QUALITY_HELP = 'A higher quality stores larger files, and it applies to pictures uploaded from now on.'

/** The boxes of the page, each with the help under it. */
const NUMBER_BOXES = [
	{ box: SIZE_BOX, help: SIZE_HELP },
	{ box: QUALITY_BOX, help: QUALITY_HELP },
]

/** The words under a box that holds no whole number. */
const NOT_WHOLE = 'Type a whole number.'

/** The words the server's rejection of a page size of 50 reads as. */
const PAGE_SIZE_REJECTION =
	'A listing carries between 1 and 40 items, so 50 is not a size Gophenberg takes. Pick a number inside that range.'

/**
 * Returns the answer to a save that worked.
 * @returns The answer.
 */
function savedSettingsAnswer() {
	return HttpResponse.json({ locale_default: '', content_per_page: 20, jpeg_quality: 82 })
}

/**
 * Answers every save as a server that takes at most 40 posts per page does to a page size of 50.
 * @param answerGate - The promise the answer waits on.
 */
function rejectPageSize(answerGate: Promise<void> = Promise.resolve()) {
	server.use(
		http.patch('/api/settings', async () => {
			await answerGate
			return HttpResponse.json(
				{ error: 'per page invalid', code: 'per_page_invalid', meta: { value: '50', max: 40 } },
				{ status: 422 },
			)
		}),
	)
}

/**
 * Keeps what each save sends and answers that it worked.
 * @returns What the saves have sent so far.
 */
function recordSaves(): unknown[] {
	const saveBodies: unknown[] = []
	server.use(
		http.patch('/api/settings', async ({ request }) => {
			saveBodies.push(await request.json())
			return savedSettingsAnswer()
		}),
	)
	return saveBodies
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
 * Sends the form from the Save changes button.
 * @returns The press.
 */
function pressSave() {
	return userEvent.click(saveChangesButton())
}

/** The press that sends the form, by the control a reader presses. */
const SEND_PRESSES = { 'Save changes': pressSave, Enter: pressEnter }

/**
 * Types 50, a size the box takes and the server rejects, into the page size box.
 * @returns The box.
 */
async function typeRejectedPageSize() {
	const sizeBox = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(sizeBox)
	await userEvent.type(sizeBox, '50')
	return sizeBox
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

test('stacks the cards in a column capped at the WPDS surface-width-xl that breaks a long name', async () => {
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
		'overflow-wrap': 'anywhere',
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
	expect(saveBodies[0]).toMatchObject({ content_per_page: 100 })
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
	expect(saveBodies).toEqual([{ content_per_page: 100, jpeg_quality: 82 }])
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

test.each(NUMBER_BOXES)('reads the help of $box with the box', async ({ box, help }) => {
	renderAt(PATH, adminUser)

	expect(await screen.findByLabelText(box)).toHaveAccessibleDescription(help)
})

test.each([
	{ typedText: '500', shownNumber: 100, sendControl: 'Save changes' },
	{ typedText: '500', shownNumber: 100, sendControl: 'Enter' },
	{ typedText: '0', shownNumber: 1, sendControl: 'Save changes' },
	{ typedText: '0', shownNumber: 1, sendControl: 'Enter' },
	{ typedText: '2.5', shownNumber: 3, sendControl: 'Save changes' },
	{ typedText: '2.5', shownNumber: 3, sendControl: 'Enter' },
] as const)(
	'turns a page size of $typedText into $shownNumber when $sendControl is pressed, and sends the number the box shows',
	async ({ typedText, shownNumber, sendControl }) => {
		const saveBodies = recordSaves()
		renderAt(PATH, adminUser)

		const sizeBox = await screen.findByLabelText(SIZE_BOX)
		await userEvent.clear(sizeBox)
		await userEvent.type(sizeBox, typedText)
		await SEND_PRESSES[sendControl]()

		await waitFor(() => expect(saveBodies).toEqual([{ content_per_page: shownNumber, jpeg_quality: 82 }]))
		expect(sizeBox).toHaveValue(shownNumber)
	},
)

test.each(NUMBER_BOXES)('turns 500 in $box into 100 once left, with no words but its help', async ({ box, help }) => {
	renderAt(PATH, adminUser)

	const numberBox = await screen.findByLabelText(box)
	await userEvent.clear(numberBox)
	await userEvent.type(numberBox, '500')
	expect(numberBox).toHaveValue(500)
	await userEvent.tab()

	expect(numberBox).toHaveValue(100)
	expect(numberBox).toHaveAccessibleDescription(help)
})

test.each(NUMBER_BOXES)('stores nothing while $box holds nothing', async ({ box, help }) => {
	const saveBodies = recordSaves()
	renderAt(PATH, adminUser)

	const numberBox = await screen.findByLabelText(box)
	await userEvent.clear(numberBox)
	await pressEnter()

	await waitFor(() => expect(numberBox).toHaveAccessibleDescription(`${help} ${NOT_WHOLE}`))
	expect(saveBodies).toHaveLength(0)
})

test('keeps an emptied box empty once left, and Save changes sends nothing and moves the focus to it', async () => {
	const saveBodies = recordSaves()
	renderAt(PATH, adminUser)

	const sizeBox = await screen.findByLabelText(SIZE_BOX)
	await userEvent.clear(sizeBox)
	await userEvent.tab()
	expect(sizeBox).not.toHaveFocus()
	expect(sizeBox).toHaveValue(null)
	await pressSave()

	await waitFor(() => expect(sizeBox).toHaveFocus())
	expect(sizeBox).toHaveValue(null)
	expect(saveBodies).toHaveLength(0)
})

test('shows the words under each box that holds no whole number', async () => {
	renderAt(PATH, adminUser)

	const sizeBox = await screen.findByLabelText(SIZE_BOX)
	const qualityBox = screen.getByLabelText(QUALITY_BOX)
	await userEvent.clear(sizeBox)
	await userEvent.clear(qualityBox)
	await pressSave()

	await waitFor(() => expect(sizeBox).toHaveAccessibleDescription(`${SIZE_HELP} ${NOT_WHOLE}`))
	expect(qualityBox).toHaveAccessibleDescription(`${QUALITY_HELP} ${NOT_WHOLE}`)
})

test('leaves the box that holds a whole number without words', async () => {
	renderAt(PATH, adminUser)

	const qualityBox = await screen.findByLabelText(QUALITY_BOX)
	await userEvent.clear(qualityBox)
	await pressSave()

	await waitFor(() => expect(qualityBox).toHaveAccessibleDescription(`${QUALITY_HELP} ${NOT_WHOLE}`))
	expect(screen.getByLabelText(SIZE_BOX)).toHaveAccessibleDescription(SIZE_HELP)
})

test.each([
	{ failure: 'no whole number', keys: '5{Backspace}', words: NOT_WHOLE, sendControl: 'Enter', isSpoken: true },
	{ failure: 'a rejected value', keys: '50', words: PAGE_SIZE_REJECTION, sendControl: 'Enter', isSpoken: true },
	{ failure: 'no whole number', keys: '5{Backspace}', words: NOT_WHOLE, sendControl: 'Save changes', isSpoken: false },
	{ failure: 'a rejected value', keys: '50', words: PAGE_SIZE_REJECTION, sendControl: 'Save changes', isSpoken: false },
] as const)(
	'says why a box holds $failure after $sendControl, and speaks it only when the focus stayed in the box',
	async ({ keys, words, sendControl, isSpoken }) => {
		const assertiveMessages = listenAt('assertive')
		rejectPageSize()
		renderAt(PATH, adminUser)

		const sizeBox = await screen.findByLabelText(SIZE_BOX)
		await userEvent.clear(sizeBox)
		await userEvent.type(sizeBox, keys)
		await SEND_PRESSES[sendControl]()

		await waitFor(() => expect(sizeBox).toHaveAccessibleDescription(`${SIZE_HELP} ${words}`))
		expect(sizeBox).toHaveFocus()
		expect(assertiveMessages()).toEqual(isSpoken ? [words] : [])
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

test('offers each box the bounds the server keeps', async () => {
	renderAt(PATH, adminUser)

	await screen.findByLabelText(SIZE_BOX)
	for (const numberBox of [screen.getByLabelText(SIZE_BOX), screen.getByLabelText(QUALITY_BOX)]) {
		expect(numberBox).toHaveAttribute('min', '1')
		expect(numberBox).toHaveAttribute('max', '100')
		expect(numberBox).toHaveAttribute('step', '1')
	}
})

test.each([
	{ box: SIZE_BOX, other: QUALITY_BOX, otherHelp: QUALITY_HELP, code: 'per_page_invalid' },
	{ box: QUALITY_BOX, other: SIZE_BOX, otherHelp: SIZE_HELP, code: 'jpeg_quality_invalid' },
])('says under $box why a rejected value was not stored, and nothing under $other', async (example) => {
	const rejectionMeta = { value: '50', max: 40 }
	server.use(
		http.patch('/api/settings', () =>
			HttpResponse.json({ error: 'out of range', code: example.code, meta: rejectionMeta }, { status: 422 }),
		),
	)
	renderAt(PATH, adminUser)

	const rejectedBox = await screen.findByLabelText(example.box)
	const otherBox = screen.getByLabelText(example.other)
	for (const numberBox of [otherBox, rejectedBox]) {
		await userEvent.clear(numberBox)
		await userEvent.type(numberBox, '50')
	}
	await pressSave()

	await waitFor(() => expect(rejectedBox).toHaveAccessibleDescription(expect.stringContaining('40')))
	expect(otherBox).toHaveAccessibleDescription(example.otherHelp)
})

test('stops saying why once the box holds another value', async () => {
	rejectPageSize()
	renderAt(PATH, adminUser)

	const sizeBox = await typeRejectedPageSize()
	await pressSave()
	await waitFor(() => expect(sizeBox).toHaveAccessibleDescription(`${SIZE_HELP} ${PAGE_SIZE_REJECTION}`))

	await userEvent.type(sizeBox, '{Backspace}')

	expect(sizeBox).toHaveValue(5)
	await waitFor(() => expect(sizeBox).toHaveAccessibleDescription(SIZE_HELP))
})

test('forgets why a value was rejected once a save works', async () => {
	rejectPageSize()
	renderAt(PATH, adminUser)

	const sizeBox = await typeRejectedPageSize()
	await pressSave()
	await waitFor(() => expect(sizeBox).toHaveAccessibleDescription(`${SIZE_HELP} ${PAGE_SIZE_REJECTION}`))

	const saveBodies = recordSaves()
	await userEvent.type(sizeBox, '{Backspace}')
	await pressSave()
	await waitFor(() => expect(saveBodies[0]).toMatchObject({ content_per_page: 5 }))
	await waitFor(() => expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true'))
	await userEvent.type(sizeBox, '0')

	expect(sizeBox).toHaveValue(50)
	expect(sizeBox).toHaveAccessibleDescription(SIZE_HELP)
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
	rejectPageSize(answer.held)
	renderAt(PATH, adminUser)

	const sizeBox = await typeRejectedPageSize()
	await pressSave()
	await userEvent.type(sizeBox, '{Backspace}')
	answer.release()

	expect(await findSaveFailedNotice(screen.getByRole('main'), PAGE_SIZE_REJECTION)).toBeInTheDocument()
	expect(sizeBox).toHaveAccessibleDescription(SIZE_HELP)
	expect(sizeBox).toHaveValue(5)
	expect(screen.queryByText(`Could not save the settings. ${PAGE_SIZE_REJECTION}`)).toBeNull()
})

test('says in a toast why a value was not stored when a read of the settings failed before the answer', async () => {
	const answer = gate()
	rejectPageSize(answer.held)
	const client = renderAt(PATH, adminUser)

	await typeRejectedPageSize()
	await pressSave()
	server.use(http.get('/api/settings', () => HttpResponse.json({ error: 'boom' }, { status: 500 })))
	await act(async () => {
		await client.refetchQueries({ queryKey: ['site-settings'] })
	})
	await screen.findByText('The settings could not be read, so nothing can be changed here yet.')
	answer.release()

	expect(await findToast(`Could not save the settings. ${PAGE_SIZE_REJECTION}`)).toBeInTheDocument()
})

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
	rejectPageSize(answer.held)
	const { router } = renderWithRouterAt(PATH, adminUser)
	await typeRejectedPageSize()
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

	const sizeBox = await saveFivePerPage()

	const notice = await findSaveFailedNotice(screen.getByRole('main'), 'The disk is full.')
	expect(within(notice).getByText('Your changes couldn’t be saved.')).toBeInTheDocument()
	expect(within(notice).getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	const readingTitle = screen.getByRole('heading', { level: 3, name: 'Reading' })
	expect(notice.compareDocumentPosition(readingTitle) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(sizeBox).toHaveAccessibleDescription(SIZE_HELP)
	expect(sizeBox).toHaveValue(5)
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
			return savedSettingsAnswer()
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

test('says in the notice at the top that a save failed while the browser is offline', async () => {
	server.use(http.patch('/api/settings', () => HttpResponse.error()))
	renderAt(PATH, adminUser)

	await userEvent.type(await screen.findByLabelText(SIZE_BOX), '5')
	goOffline()
	await pressSave()

	expect(await findSaveFailedNotice(screen.getByRole('main'), 'Something went wrong. Try again.')).toBeInTheDocument()
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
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
