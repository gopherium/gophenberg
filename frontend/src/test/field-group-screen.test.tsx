// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { formatDate } from '@gopherium/gottext'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { adminBasepath } from '../basepath'
import { groupsQueryKey } from '../content/groups'
import { catalogFor } from '../i18n/catalog'
import { adminCanvas, findAdminMenu } from './adminFrame'
import { findSaveFailedNotice, findVisibleAlert, listenAt, visibleAlerts } from './announcements'
import { gate } from './gate'
import {
	DETAILS,
	EXTRAS,
	fieldRow,
	listing,
	NO_FIELDS,
	openField,
	POST_TYPE,
	READING_TIME,
	showTab,
	SUBTITLE,
} from './groupFieldsFixtures'
import { renderAt, renderWithRouterAt } from './render'
import { saveChangesButton } from './settingsPage'
import { findToast, waitBusy } from './typeFixtures'

const PLUGIN_GROUP = {
	...EXTRAS,
	id: 5,
	key: 'event-details',
	title: 'Event details',
	position: 3,
	origin: 'events',
	fields: [SUBTITLE],
}

const SUMMARY = { ...SUBTITLE, key: 'summary', label: 'Summary' }

const OTHER_SAVE_STAMP = '2026-08-02T09:30:00Z'

const ON_RECIPES = [[{ source: 'content_type', operator: '==', value: 'recipe' }]]

const SOURCES = {
	items: [
		{
			source: 'content_type',
			operators: ['==', '!='],
			values: [
				{ value: '*', label: 'Any content type' },
				{ value: 'post', label: 'Posts' },
				{ value: 'recipe', label: 'Recipes' },
			],
		},
	],
}

const MAKER = { ...SUBTITLE, key: 'maker', label: 'Maker', kind: 'relation', relates_to: 'post' }

const CARS = {
	...EXTRAS,
	id: 6,
	key: 'cars',
	title: 'Cars',
	position: 4,
	fields: [MAKER, { ...MAKER, key: 'rival', label: 'Rival' }],
}

const LINKED_FROM = {
	...SUBTITLE,
	key: 'linked-from',
	label: 'Linked from',
	kind: 'backlinks',
	settings: { source_group: 'cars', source_field: ['maker'] },
}

const CONSTRUCTOR_FIELD = { ...SUBTITLE, key: 'constructor', label: 'Constructor' }

const FIELD_NOT_FOUND_MESSAGE = 'content: the field does not exist'

const CONSTRUCTOR_LINKED_FROM_FIELD = {
	...LINKED_FROM,
	key: 'constructor',
	label: 'Built from',
	settings: { source_group: 'cars', source_field: ['rival'] },
	updated_at: OTHER_SAVE_STAMP,
}

/**
 * Returns the details column of the page.
 * @param main - The canvas the page is drawn in.
 * @returns The details region.
 */
function detailsOf(main: HTMLElement) {
	return within(main).getByRole('region', { name: 'Field group settings' })
}

/**
 * Expects a notice of the header Save to sit above the fields and outside the details.
 * @param main - The canvas the page is drawn in.
 * @param notice - The notice.
 */
async function expectAboveFields(main: HTMLElement, notice: HTMLElement) {
	expect(detailsOf(main)).not.toContainElement(notice)
	const field = await fieldRow(main, 'Subtitle')
	expect(notice.compareDocumentPosition(field) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
}

/**
 * Returns the notice saying someone saved the group first, once it shows above the fields and outside the details.
 * @param main - The canvas the page is drawn in.
 * @returns The notice.
 */
async function staleNotice(main: HTMLElement) {
	const notice = await findVisibleAlert(main)
	await expectAboveFields(main, notice)
	return notice
}

/**
 * Returns the notice of a failed header Save, once it names what failed above the fields and outside the details.
 * @param main - The canvas the page is drawn in.
 * @param words - The words naming what the save could not store.
 * @returns The notice.
 */
async function failureNotice(main: HTMLElement, words: string) {
	const notice = await findSaveFailedNotice(main, words)
	await expectAboveFields(main, notice)
	expect(within(notice).getByText('Your changes couldn’t be saved.')).toBeInTheDocument()
	return notice
}

/**
 * Answers the group edit as the server stores it, lists the group as stored, and records every body the page sent.
 * @param sent - The bodies sent so far.
 * @param stored - The group the edit answers with.
 */
function storing(sent: unknown[], stored: typeof DETAILS) {
	server.use(
		http.patch('/api/groups/3', async ({ request }) => {
			sent.push(await request.json())
			listing([stored, EXTRAS, PLUGIN_GROUP])
			return HttpResponse.json(stored)
		}),
	)
}

/**
 * Returns the main work of the page once it carries the title.
 * @param title - The title the page heading reads.
 * @returns The canvas element.
 */
async function pageTitled(title: string) {
	await screen.findByRole('heading', { name: title })
	return adminCanvas()
}

/**
 * Returns the Label box of the add field form, the one box of that name shown while no field stands open.
 * @param main - The canvas the page is drawn in.
 * @param name - The name the box reads.
 * @returns The box.
 */
function labelBox(main: HTMLElement, name = 'Label') {
	return within(main).getByRole('textbox', { name })
}

/**
 * Returns the link back to the Field Groups list in the breadcrumbs of the page.
 * @returns The breadcrumb link.
 */
function groupsListLink() {
	const breadcrumbs = screen.getByRole('navigation', { name: 'Breadcrumbs' })
	return within(breadcrumbs).getByRole('link', { name: 'Field Groups' })
}

beforeEach(() => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE] })))
	listing([DETAILS, EXTRAS, PLUGIN_GROUP])
})

test('titles the page with the group title under a Field Groups breadcrumb', async () => {
	renderAt('/field-groups/3')

	await pageTitled('Article details')

	const back = groupsListLink()
	expect(back).toHaveAttribute('href', `${adminBasepath}/field-groups`)
	expect(back).not.toHaveAttribute('aria-current')
})

test('leads back to the Field Groups list from the breadcrumb', async () => {
	const { router } = renderWithRouterAt('/field-groups/3')
	await pageTitled('Article details')

	await userEvent.click(groupsListLink())

	expect(await screen.findByRole('group', { name: 'Field Groups' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/field-groups')
})

test('keeps the Field Groups row of the sidebar current on the page of a group', async () => {
	renderAt('/field-groups/3')
	await pageTitled('Article details')

	const sidebar = await findAdminMenu()

	expect(within(sidebar).getByRole('link', { name: 'Field Groups' })).toHaveAttribute('aria-current', 'page')
})

test('keeps the header and shows a loading screen under it while the groups are on their way', async () => {
	const answer = gate()
	server.use(
		http.get('/api/groups', async () => {
			await answer.held
			return HttpResponse.json({ items: [DETAILS] })
		}),
	)
	renderAt('/field-groups/3')

	const main = await pageTitled('Field Group')

	const status = await within(main).findByRole('status')
	expect(status).toHaveTextContent('Loading field groups.')
	expect(status.closest('.godmin-loading-screen')).not.toBeNull()
	expect(groupsListLink()).toBeInTheDocument()
	answer.release()
	expect(await screen.findByRole('heading', { name: 'Article details' })).toBeInTheDocument()
})

test('titles an address no group holds Field Group and says the group does not exist', async () => {
	renderAt('/field-groups/99')

	const main = await pageTitled('Field Group')

	expect(await within(main).findByRole('alert')).toHaveTextContent(
		'This field group does not exist, and it may have been deleted. Go back to the list to see what is there.',
	)
	expect(within(main).queryByRole('button', { name: 'Add field' })).not.toBeInTheDocument()
})

test('names a failed read of the groups under the title', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/groups', () => new HttpResponse(null, { status: 500 })))
	renderAt('/field-groups/3')

	const main = await pageTitled('Field Group')

	expect(await within(main).findByRole('alert')).toHaveTextContent('The field groups could not be loaded.')
})

test('says a group a plugin declared is read only and offers nothing to change on its page', async () => {
	renderAt('/field-groups/5')

	const main = await pageTitled('Event details')

	expect(
		within(main).getByText(
			'Event details comes from events, so it is read only. Its fields show from the Field Groups list.',
		),
	).toBeInTheDocument()
	expect(within(main).queryByRole('textbox')).not.toBeInTheDocument()
	expect(within(main).queryByRole('button', { name: 'Add field' })).not.toBeInTheDocument()
	expect(within(main).queryByRole('button', { name: 'Move Subtitle elsewhere' })).not.toBeInTheDocument()
	expect(within(main).queryByRole('button', { name: 'Delete Subtitle' })).not.toBeInTheDocument()
	expect(within(main).queryAllByRole('button')).toEqual([])
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
})

test('shows the fields of a site group in the main work with no dialog over them', async () => {
	renderAt('/field-groups/3')

	const main = await pageTitled('Article details')

	expect(await fieldRow(main, 'Subtitle')).toBeInTheDocument()
	expect(await fieldRow(main, 'Reading time')).toBeInTheDocument()
	expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('declares a field from the page, reports it in a toast and shows it once the groups are read again', async () => {
	let sent: unknown
	server.use(
		http.post('/api/groups/3/fields', async ({ request }) => {
			sent = await request.json()
			listing([{ ...DETAILS, fields: [...DETAILS.fields, SUMMARY] }, EXTRAS, PLUGIN_GROUP])
			return HttpResponse.json(SUMMARY, { status: 201 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	await userEvent.type(labelBox(main), 'Summary')
	await userEvent.click(within(main).getByRole('button', { name: 'Add field' }))

	await waitFor(() => expect(sent).toMatchObject({ key: 'summary', label: 'Summary' }))
	expect(await findToast('Summary declared.')).toBeInTheDocument()
	expect(await fieldRow(main, 'Summary')).toBeInTheDocument()
})

test('lays the add field form out in one row with its button at its own width', async () => {
	renderAt('/field-groups/3')

	const main = await pageTitled('Article details')

	const form = within(main).getByRole('button', { name: 'Add field' }).parentElement
	expect(form).toHaveClass('godmin-form', 'godmin-form--inline')
	expect(labelBox(main).closest('.godmin-form__row')?.parentElement).toBe(form)
})

test('keeps Add field off while a field is being declared, so Enter sends it once', async () => {
	const answer = gate()
	const sent: unknown[] = []
	server.use(
		http.post('/api/groups/3/fields', async ({ request }) => {
			sent.push(await request.json())
			await answer.held
			return HttpResponse.json(SUMMARY, { status: 201 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const name = labelBox(main)
	const add = within(main).getByRole('button', { name: 'Add field' })

	await userEvent.type(name, 'Summary{Enter}')
	await waitFor(() => expect(sent).toHaveLength(1))
	expect(add).toHaveAttribute('aria-disabled', 'true')
	await userEvent.type(name, '{Enter}')
	answer.release()

	expect(await findToast('Summary declared.')).toBeInTheDocument()
	expect(sent).toHaveLength(1)
})

test('names a field that could not be added in a toast as well as above the fields', async () => {
	const reason = 'content: the field key is taken'
	server.use(http.post('/api/groups/3/fields', () => HttpResponse.json({ error: reason }, { status: 422 })))
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	await userEvent.type(labelBox(main), 'Subtitle')
	await userEvent.click(within(main).getByRole('button', { name: 'Add field' }))

	expect(await findToast(`Could not add the field. ${reason}`)).toBeInTheDocument()
	expect(await findVisibleAlert(main)).toHaveTextContent(reason)
})

const LOCKED = 'content: the field group is locked'

/**
 * Answers a field write with the reason it was rejected.
 * @returns The rejected answer.
 */
function rejectedWrite() {
	return HttpResponse.json({ error: LOCKED }, { status: 422 })
}

const FIELD_WRITES = [
	{
		write: 'a new order of the fields',
		failed: 'Could not order the fields.',
		answer: http.put('/api/groups/3/fields/order', rejectedWrite),
		press: async (main: HTMLElement) => {
			await userEvent.click(within(main).getByRole('button', { name: 'Move Subtitle down' }))
		},
	},
	{
		write: 'a deleted field',
		failed: 'Could not delete the field.',
		answer: http.delete('/api/groups/3/fields/subtitle', rejectedWrite),
		press: async (main: HTMLElement) => {
			await userEvent.click(within(main).getByRole('button', { name: 'Delete Subtitle' }))
			const asking = await screen.findByRole('alertdialog')
			await userEvent.click(within(asking).getByRole('button', { name: 'Delete the field' }))
		},
	},
]

test.each(FIELD_WRITES)('names what failed in the toast when $write is rejected', async (asked) => {
	server.use(asked.answer)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	await asked.press(main)

	expect(await findToast(`${asked.failed} ${LOCKED}`)).toBeInTheDocument()
	expect(await findVisibleAlert(main)).toHaveTextContent(LOCKED)
})

test('names the field and why at the top when the header Save of a field it made required is rejected', async () => {
	server.use(http.patch('/api/groups/3/fields/subtitle', rejectedWrite))
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const part = await openField(main, 'Subtitle')

	await showTab(part, 'Validation')
	await userEvent.click(within(part).getByRole('checkbox', { name: 'Required' }))
	await userEvent.click(saveChangesButton())

	expect(await failureNotice(main, `Could not save Subtitle. ${LOCKED}`)).toBeInTheDocument()
	expect(within(part).getByRole('checkbox', { name: 'Required' })).toBeChecked()
	expect(within(part).getByRole('alert')).toHaveTextContent(LOCKED)
})

test('keeps the fields in view and names the failed read when the groups cannot be read again', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(
		http.post('/api/groups/3/fields', () => {
			server.use(http.get('/api/groups', () => new HttpResponse(null, { status: 500 })))
			return HttpResponse.json(SUMMARY, { status: 201 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	await userEvent.type(labelBox(main), 'Summary')
	await userEvent.click(within(main).getByRole('button', { name: 'Add field' }))

	expect(await findVisibleAlert(main)).toHaveTextContent('The field groups could not be loaded.')
	expect(await fieldRow(main, 'Subtitle')).toBeInTheDocument()
	expect(within(main).getByRole('button', { name: 'Add field' })).toBeInTheDocument()
})

test('holds the title, the active flag, the rules and the day the group was made beside the fields', async () => {
	renderAt('/field-groups/3')

	const main = await pageTitled('Article details')
	const details = detailsOf(main)

	expect(within(details).getByRole('textbox', { name: 'Title (Required)' })).toHaveValue('Article details')
	expect(within(details).getByRole('checkbox', { name: 'Active' })).toBeChecked()
	expect(within(details).getByRole('heading', { name: 'Location rules' })).toBeInTheDocument()
	expect(within(details).getByRole('group', { name: 'Rule 1 of set 1' })).toBeInTheDocument()
	expect(within(details).getByText(`Created ${formatDate(DETAILS.created_at)}`)).toBeInTheDocument()
	expect(details).not.toContainElement(await fieldRow(main, 'Subtitle'))
})

test('keeps Save off until a part of the group changes, and off again once the change is undone', async () => {
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')

	await userEvent.type(title, ' here')
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')

	await userEvent.clear(title)
	await userEvent.type(title, 'Article details')
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
})

test('keeps Save changes on with a blank title, sends nothing, and asks before the draft is left', async () => {
	const sentBodies: unknown[] = []
	storing(sentBodies, DETAILS)
	const { router } = renderWithRouterAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })

	await userEvent.clear(title)
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
	await userEvent.click(saveChangesButton())
	await waitFor(() => expect(title).toHaveAccessibleDescription('Please enter a title.'))
	await userEvent.click(groupsListLink())

	expect(await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/field-groups/3')
	expect(sentBodies).toEqual([])
})

test('takes a title of spaces only for an empty one, sending nothing and showing the words under it', async () => {
	const sentBodies: unknown[] = []
	storing(sentBodies, DETAILS)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })

	await userEvent.clear(title)
	await userEvent.type(title, '   ')
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(title).toHaveAccessibleDescription('Please enter a title.'))
	expect(sentBodies).toEqual([])
})

test('names the header button Save changes and says Saving changes to a screen reader while it runs', async () => {
	const answer = gate()
	const storedGroup = { ...DETAILS, title: 'Article details here', updated_at: OTHER_SAVE_STAMP }
	server.use(
		http.patch('/api/groups/3', async () => {
			await answer.held
			listing([storedGroup, EXTRAS, PLUGIN_GROUP])
			return HttpResponse.json(storedGroup)
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	await userEvent.type(within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' }), ' here')
	const politeMessages = listenAt('polite')

	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(politeMessages()).toEqual(['Saving changes']))
	answer.release()
	expect(await findToast('Article details here updated.')).toBeInTheDocument()
})

test('titles the page with the title as it is typed, and Field Group while it is empty or only spaces', async () => {
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })

	await userEvent.clear(title)
	expect(screen.getByRole('heading', { name: 'Field Group' })).toBeInTheDocument()

	await userEvent.type(title, '   ')
	expect(screen.getByRole('heading', { name: 'Field Group' })).toBeInTheDocument()

	await userEvent.clear(title)
	await userEvent.type(title, 'Car details')
	expect(screen.getByRole('heading', { name: 'Car details' })).toBeInTheDocument()
})

test('sends the title alone with the stamp the page read, then says so and turns Save off', async () => {
	const sentBodies: unknown[] = []
	storing(sentBodies, { ...DETAILS, title: 'Car details', updated_at: OTHER_SAVE_STAMP })
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })

	await userEvent.clear(title)
	await userEvent.type(title, 'Car details')
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(sentBodies).toEqual([{ title: 'Car details', updated_at: DETAILS.updated_at }]))
	expect(await findToast('Car details updated.')).toBeInTheDocument()
	await waitFor(() => expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true'))
	expect(title).toHaveValue('Car details')
})

test(
	'keeps a title typed while the header Save runs as an unsaved change, the header Save on again, ' +
		'and sends the next save on the stamp the first one stored',
	async () => {
		const answer = gate()
		const sentBodies: unknown[] = []
		const storedGroup = { ...DETAILS, title: 'Car details', updated_at: OTHER_SAVE_STAMP }
		server.use(
			http.patch('/api/groups/3', async ({ request }) => {
				sentBodies.push(await request.json())
				await answer.held
				listing([storedGroup, EXTRAS, PLUGIN_GROUP])
				return HttpResponse.json(storedGroup)
			}),
		)
		renderAt('/field-groups/3')
		const main = await pageTitled('Article details')
		const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
		await userEvent.clear(title)
		await userEvent.type(title, 'Car details')

		await userEvent.click(saveChangesButton())
		await waitBusy(document.body, 'Save changes')
		await userEvent.type(title, ' and vans')
		answer.release()

		expect(await findToast('Car details updated.')).toBeInTheDocument()
		await waitFor(() => expect(saveChangesButton()).not.toHaveClass(/__is-loading\b/))
		expect(title).toHaveValue('Car details and vans')
		expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
		await userEvent.click(saveChangesButton())
		await waitFor(() =>
			expect(sentBodies).toEqual([
				{ title: 'Car details', updated_at: DETAILS.updated_at },
				{ title: 'Car details and vans', updated_at: OTHER_SAVE_STAMP },
			]),
		)
	},
)

test('sends the active flag alone once the box is cleared', async () => {
	const sentBodies: unknown[] = []
	storing(sentBodies, { ...DETAILS, active: false })
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	await userEvent.click(within(detailsOf(main)).getByRole('checkbox', { name: 'Active' }))
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(sentBodies).toEqual([{ active: false, updated_at: DETAILS.updated_at }]))
})

test('sends the rules alone once a rule changes', async () => {
	server.use(http.get('/api/groups/params', () => HttpResponse.json(SOURCES)))
	const sentBodies: unknown[] = []
	storing(sentBodies, { ...DETAILS, location: ON_RECIPES })
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	const rule = within(detailsOf(main)).getByRole('group', { name: 'Rule 1 of set 1' })
	await userEvent.click(within(rule).getByLabelText('Value'))
	await userEvent.click(await screen.findByRole('option', { name: 'Recipes' }))
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(sentBodies).toEqual([{ location: ON_RECIPES, updated_at: DETAILS.updated_at }]))
})

test('asks before the breadcrumb leaves a draft, stays on Keep editing and leaves on Discard changes', async () => {
	const { router } = renderWithRouterAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
	await userEvent.type(title, ' here')

	await userEvent.click(groupsListLink())
	const discardDialog = await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })
	expect(within(discardDialog).getByText('If you leave, your changes will be lost.')).toBeInTheDocument()
	await userEvent.click(within(discardDialog).getByRole('button', { name: 'Keep editing' }))

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(router.state.location.pathname).toBe('/field-groups/3')
	expect(title).toHaveValue('Article details here')

	await userEvent.click(groupsListLink())
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }))

	expect(await screen.findByRole('group', { name: 'Field Groups' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/field-groups')
})

test('leaves by the breadcrumb without asking while no draft is held', async () => {
	const { router } = renderWithRouterAt('/field-groups/3')
	await pageTitled('Article details')

	await userEvent.click(groupsListLink())

	expect(await screen.findByRole('group', { name: 'Field Groups' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/field-groups')
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
})

test(
	'keeps a title typed back to its first value during the header Save as unsaved, though the groups are read again',
	async () => {
		const answer = gate()
		const storedGroup = { ...DETAILS, title: 'Article details here', updated_at: OTHER_SAVE_STAMP }
		server.use(
			http.patch('/api/groups/3', async () => {
				await answer.held
				return HttpResponse.json(storedGroup)
			}),
		)
		const client = renderAt('/field-groups/3')
		const main = await pageTitled('Article details')
		const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
		await userEvent.type(title, ' here')
		await userEvent.click(saveChangesButton())
		await userEvent.clear(title)
		await userEvent.type(title, 'Article details')

		listing([storedGroup, EXTRAS, PLUGIN_GROUP])
		await act(async () => {
			await client.invalidateQueries({ queryKey: groupsQueryKey })
		})
		expect(title).toHaveValue('Article details')
		answer.release()
		await waitFor(() => expect(saveChangesButton()).not.toHaveClass(/__is-loading\b/))

		expect(title).toHaveValue('Article details')
		expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
	},
)

test(
	'waits for a running header Save before the breadcrumb leaves, then leaves without asking once nothing is unsaved',
	async () => {
		const answer = gate()
		const storedGroup = { ...DETAILS, title: 'Article details here', updated_at: OTHER_SAVE_STAMP }
		server.use(
			http.patch('/api/groups/3', async () => {
				await answer.held
				listing([storedGroup, EXTRAS, PLUGIN_GROUP])
				return HttpResponse.json(storedGroup)
			}),
		)
		const { router } = renderWithRouterAt('/field-groups/3')
		const main = await pageTitled('Article details')
		await userEvent.type(within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' }), ' here')
		await userEvent.click(saveChangesButton())

		await userEvent.click(groupsListLink())
		expect(router.state.location.pathname).toBe('/field-groups/3')
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
		answer.release()

		expect(await screen.findByRole('group', { name: 'Field Groups' })).toBeInTheDocument()
		expect(router.state.location.pathname).toBe('/field-groups')
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
	},
)

test(
	'waits for a running header Save before the breadcrumb leaves, then asks once a title typed during it is unsaved',
	async () => {
		const answer = gate()
		const storedGroup = { ...DETAILS, title: 'Article details here', updated_at: OTHER_SAVE_STAMP }
		server.use(
			http.patch('/api/groups/3', async () => {
				await answer.held
				listing([storedGroup, EXTRAS, PLUGIN_GROUP])
				return HttpResponse.json(storedGroup)
			}),
		)
		const { router } = renderWithRouterAt('/field-groups/3')
		const main = await pageTitled('Article details')
		const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
		await userEvent.type(title, ' here')
		await userEvent.click(saveChangesButton())
		await userEvent.type(title, ' again')

		await userEvent.click(groupsListLink())
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
		answer.release()

		expect(await screen.findByRole('alertdialog', { name: 'Discard unsaved changes?' })).toBeInTheDocument()
		expect(router.state.location.pathname).toBe('/field-groups/3')
		expect(title).toHaveValue('Article details here again')
	},
)

test('ends the header Save once the group is stored, though the groups read after it still runs', async () => {
	const groupsReadGate = gate()
	let isSaveSent = false
	const storedGroup = { ...DETAILS, title: 'Article details here', updated_at: OTHER_SAVE_STAMP }
	server.use(
		http.get('/api/groups', async () => {
			if (isSaveSent) {
				await groupsReadGate.held
			}
			return HttpResponse.json({ items: [isSaveSent ? storedGroup : DETAILS, EXTRAS, PLUGIN_GROUP] })
		}),
		http.patch('/api/groups/3', () => {
			isSaveSent = true
			return HttpResponse.json(storedGroup)
		}),
	)
	const { router } = renderWithRouterAt('/field-groups/3')
	const main = await pageTitled('Article details')
	await userEvent.type(within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' }), ' here')
	await userEvent.click(saveChangesButton())
	expect(await findToast('Article details here updated.')).toBeInTheDocument()

	await userEvent.click(groupsListLink())

	await waitFor(() => expect(router.state.location.pathname).toBe('/field-groups'))
	groupsReadGate.release()
})

test('shows a rejected save in a notice with Try again above the fields, the draft kept, no toast', async () => {
	const reason = 'content: another group already claims those items'
	server.use(
		http.patch('/api/groups/3', () => HttpResponse.json({ error: reason, code: 'group_collides' }, { status: 422 })),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })

	await userEvent.type(title, ' here')
	await userEvent.click(saveChangesButton())

	const words = `Could not save the field group. ${reason}`
	const notice = await failureNotice(main, words)
	expect(within(notice).getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	expect(title).toHaveValue('Article details here')
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')
	expect(screen.queryByText(words, { selector: '.godmin-toast' })).toBeNull()
	expect(visibleAlerts(main)).toEqual([])
})

test('sends the save again from Try again and moves the focus to Save changes', async () => {
	const reason = 'content: another group already claims those items'
	const sentBodies: unknown[] = []
	const storedGroup = { ...DETAILS, title: 'Article details here' }
	server.use(
		http.patch('/api/groups/3', async ({ request }) => {
			sentBodies.push(await request.json())
			if (sentBodies.length === 1) {
				return HttpResponse.json({ error: reason, code: 'group_collides' }, { status: 422 })
			}
			listing([storedGroup, EXTRAS, PLUGIN_GROUP])
			return HttpResponse.json(storedGroup)
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	await userEvent.type(within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' }), ' here')
	await userEvent.click(saveChangesButton())
	const notice = await failureNotice(main, `Could not save the field group. ${reason}`)

	await userEvent.click(within(notice).getByRole('button', { name: 'Try again' }))

	expect(saveChangesButton()).toHaveFocus()
	expect(await findToast('Article details here updated.')).toBeInTheDocument()
	expect(sentBodies).toHaveLength(2)
	expect(within(main).queryByText('Your changes couldn’t be saved.')).toBeNull()
	expect(saveChangesButton()).toHaveFocus()
})

test('keeps the draft on a save someone else beat, then moves it onto theirs with its changes on top', async () => {
	server.use(http.get('/api/groups/params', () => HttpResponse.json(SOURCES)))
	let listedGroups: unknown[] = [DETAILS, EXTRAS]
	const sentBodies: unknown[] = []
	server.use(http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })))
	server.use(
		http.patch('/api/groups/3', async ({ request }) => {
			const body = (await request.json()) as { updated_at?: string }
			if (body.updated_at === DETAILS.updated_at) {
				const otherVersion = { ...DETAILS, active: false, location: ON_RECIPES, updated_at: OTHER_SAVE_STAMP }
				listedGroups = [otherVersion, EXTRAS]
				return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
			}
			sentBodies.push(body)
			return HttpResponse.json(DETAILS)
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const details = detailsOf(main)
	const title = within(details).getByRole('textbox', { name: 'Title (Required)' })
	await userEvent.clear(title)
	await userEvent.type(title, 'Car details')
	const rule = within(details).getByRole('group', { name: 'Rule 1 of set 1' })
	await userEvent.click(within(rule).getByLabelText('Value'))
	await userEvent.click(await screen.findByRole('option', { name: 'Any content type' }))

	await userEvent.click(saveChangesButton())

	const notice = await staleNotice(main)
	expect(notice).toHaveTextContent('Someone saved Article details after you opened it.')
	const words = 'Could not save the field group. Someone saved Article details after you opened it.'
	expect(await failureNotice(main, words)).toBeInTheDocument()
	expect(title).toHaveValue('Car details')
	expect(within(details).getByRole('checkbox', { name: 'Active' })).toBeChecked()

	await userEvent.click(within(notice).getByRole('button', { name: 'Load saved version' }))

	await waitFor(() => expect(within(details).getByRole('checkbox', { name: 'Active' })).not.toBeChecked())
	expect(title).toHaveValue('Car details')
	expect(within(rule).getByLabelText('Value')).toHaveTextContent('Recipes')
	expect(within(details).getByText('Changed elsewhere too. Your edit was not kept.')).toBeInTheDocument()
	expect(within(main).queryByText('Someone saved Article details after you opened it.')).not.toBeInTheDocument()

	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(sentBodies).toEqual([{ title: 'Car details', updated_at: OTHER_SAVE_STAMP }]))
})

test('stores a Linked from pick in the same Save that renames its field, on the stamp that rename left', async () => {
	let listedGroups: unknown[] = [{ ...DETAILS, fields: [LINKED_FROM] }, CARS]
	const storedField = { ...LINKED_FROM, label: 'Linked cars', updated_at: OTHER_SAVE_STAMP }
	const sentBodies: unknown[] = []
	server.use(http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })))
	server.use(
		http.patch('/api/groups/3/fields/linked-from', async ({ request }) => {
			sentBodies.push(await request.json())
			listedGroups = [{ ...DETAILS, fields: [storedField] }, CARS]
			return HttpResponse.json(storedField)
		}),
		http.patch('/api/groups/3', async ({ request }) => {
			const body = (await request.json()) as { backlinks?: Record<string, { updated_at?: string }> }
			sentBodies.push(body)
			if (body.backlinks?.['linked-from'].updated_at !== OTHER_SAVE_STAMP) {
				return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
			}
			return HttpResponse.json({ ...DETAILS, fields: [storedField] })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const linkedFromSource = within(detailsOf(main)).getByRole('group', { name: 'Linked from' })
	await userEvent.click(within(linkedFromSource).getByRole('combobox', { name: 'Through' }))
	await userEvent.click(await screen.findByRole('option', { name: 'Rival' }))

	const part = await openField(main, 'Linked from')
	const box = within(part).getByRole('textbox', { name: 'Label' })
	await userEvent.clear(box)
	await userEvent.type(box, 'Linked cars')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Article details updated.')).toBeInTheDocument()
	expect(sentBodies).toEqual([
		{ label: 'Linked cars', required: false, settings: LINKED_FROM.settings, updated_at: LINKED_FROM.updated_at },
		{
			backlinks: { 'linked-from': { source_group: 'cars', source_field: ['rival'], updated_at: OTHER_SAVE_STAMP } },
			updated_at: DETAILS.updated_at,
		},
	])
	expect(await fieldRow(main, 'Linked cars')).toBeInTheDocument()
})

test('opens a field keyed constructor and sends its new label from the header Save', async () => {
	const sentEdits: unknown[] = []
	listing([{ ...DETAILS, fields: [CONSTRUCTOR_FIELD, READING_TIME] }, EXTRAS, PLUGIN_GROUP])
	server.use(
		http.patch('/api/groups/3/fields/:path', async ({ request, params }) => {
			sentEdits.push({ path: String(params.path), body: await request.json() })
			return HttpResponse.json({ ...CONSTRUCTOR_FIELD, label: 'Builder', updated_at: OTHER_SAVE_STAMP })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const part = await openField(main, 'Constructor')
	const labelBox = within(part).getByRole('textbox', { name: 'Label' })
	expect(labelBox).toHaveValue('Constructor')
	expect(within(part).queryByRole('button', { name: 'Discard changes' })).not.toBeInTheDocument()

	await userEvent.clear(labelBox)
	await userEvent.type(labelBox, 'Builder')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Article details updated.')).toBeInTheDocument()
	expect(sentEdits).toEqual([
		{
			path: 'constructor',
			body: { label: 'Builder', required: false, settings: {}, updated_at: CONSTRUCTOR_FIELD.updated_at },
		},
	])
})

test('keeps the page, with nothing left to try again, once a field the header Save sends is deleted', async () => {
	const fieldSaveGate = gate()
	const patchedPaths: string[] = []
	let listedGroups: unknown[] = [{ ...DETAILS, fields: [CONSTRUCTOR_FIELD, READING_TIME] }, EXTRAS, PLUGIN_GROUP]
	server.use(
		http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })),
		http.patch('/api/groups/3/fields/:path', async ({ params }) => {
			patchedPaths.push(String(params.path))
			await fieldSaveGate.held
			return HttpResponse.json({ error: FIELD_NOT_FOUND_MESSAGE, code: 'field_not_found' }, { status: 404 })
		}),
		http.delete('/api/groups/3/fields/constructor', () => {
			listedGroups = [{ ...DETAILS, fields: [READING_TIME] }, EXTRAS, PLUGIN_GROUP]
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const part = await openField(main, 'Constructor')
	const constructorLabelBox = within(part).getByRole('textbox', { name: 'Label' })
	await userEvent.clear(constructorLabelBox)
	await userEvent.type(constructorLabelBox, 'Builder')
	await userEvent.click(saveChangesButton())
	await waitFor(() => expect(patchedPaths).toEqual(['constructor']))

	await userEvent.click(within(main).getByRole('button', { name: 'Delete Constructor' }))
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete the field' }))
	expect(await findToast('Constructor deleted.')).toBeInTheDocument()
	fieldSaveGate.release()

	await waitFor(() => expect(saveChangesButton()).not.toHaveClass(/__is-loading\b/))
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
	expect(within(main).queryByText('Your changes couldn’t be saved.')).toBeNull()
	expect(screen.queryByText(/^Could not save Constructor\./)).toBeNull()
	expect(screen.queryByText('Something went wrong!')).not.toBeInTheDocument()
	expect(await pageTitled('Article details')).toBeInTheDocument()
	expect(await fieldRow(main, 'Reading time')).toBeInTheDocument()
})

test('sends the settings of a field exactly as read beside its new label from the header Save', async () => {
	const paddedSubtitle = { ...SUBTITLE, settings: { default: ' padded ', placeholder: '', instructions: 'Minutes.\n' } }
	const sentEdits: unknown[] = []
	listing([{ ...DETAILS, fields: [paddedSubtitle, READING_TIME] }, EXTRAS])
	server.use(
		http.patch('/api/groups/3/fields/:path', async ({ request, params }) => {
			sentEdits.push({ path: String(params.path), body: await request.json() })
			return HttpResponse.json({ ...paddedSubtitle, label: 'Standfirst', updated_at: OTHER_SAVE_STAMP })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const part = await openField(main, 'Subtitle')

	const labelInput = within(part).getByRole('textbox', { name: 'Label' })
	await userEvent.clear(labelInput)
	await userEvent.type(labelInput, 'Standfirst')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Article details updated.')).toBeInTheDocument()
	expect(sentEdits).toEqual([
		{
			path: 'subtitle',
			body: {
				label: 'Standfirst',
				required: false,
				settings: paddedSubtitle.settings,
				updated_at: SUBTITLE.updated_at,
			},
		},
	])
})

test('shows the source a Linked from field keyed constructor reads and stores a pick on its stamp', async () => {
	const sentBodies: unknown[] = []
	listing([{ ...DETAILS, fields: [CONSTRUCTOR_LINKED_FROM_FIELD] }, CARS])
	storing(sentBodies, { ...DETAILS, fields: [CONSTRUCTOR_LINKED_FROM_FIELD] })
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const builtFromSource = within(detailsOf(main)).getByRole('group', { name: 'Built from' })
	expect(within(builtFromSource).getByRole('combobox', { name: 'Through' })).toHaveTextContent('Rival')

	await userEvent.click(within(builtFromSource).getByRole('combobox', { name: 'Through' }))
	await userEvent.click(await screen.findByRole('option', { name: 'Maker' }))
	await userEvent.click(saveChangesButton())

	await waitFor(() =>
		expect(sentBodies).toEqual([
			{
				backlinks: { constructor: { source_group: 'cars', source_field: ['maker'], updated_at: OTHER_SAVE_STAMP } },
				updated_at: DETAILS.updated_at,
			},
		]),
	)
})

test('draws no Save and no details on the page of a group a plugin declared', async () => {
	renderAt('/field-groups/5')

	const main = await pageTitled('Event details')

	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
	expect(within(main).queryByRole('region', { name: 'Field group settings' })).not.toBeInTheDocument()
})

test('shows the fields as the save answered with them while the groups are read again', async () => {
	const rereadGate = gate()
	let isSaveSent = false
	server.use(
		http.get('/api/groups', async () => {
			if (isSaveSent) {
				await rereadGate.held
			}
			return HttpResponse.json({ items: [DETAILS, EXTRAS, PLUGIN_GROUP] })
		}),
		http.patch('/api/groups/3', () => {
			isSaveSent = true
			return HttpResponse.json({
				...DETAILS,
				title: 'Car details',
				updated_at: OTHER_SAVE_STAMP,
				fields: [{ ...SUBTITLE, label: 'Subheading', updated_at: OTHER_SAVE_STAMP }, READING_TIME],
			})
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })

	await userEvent.clear(title)
	await userEvent.type(title, 'Car details')
	await userEvent.click(saveChangesButton())

	expect(await findToast('Car details updated.')).toBeInTheDocument()
	expect(await fieldRow(main, 'Subheading')).toBeInTheDocument()
	expect(within(main).queryByRole('heading', { name: NO_FIELDS })).not.toBeInTheDocument()
	rereadGate.release()
})

test('forgets a Linked from pick once its field leaves the group, and saves the other parts alone', async () => {
	let listedGroups: unknown[] = [{ ...DETAILS, fields: [LINKED_FROM] }, CARS]
	const sentBodies: unknown[] = []
	server.use(
		http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })),
		http.delete('/api/groups/3/fields/linked-from', () => {
			listedGroups = [{ ...DETAILS, fields: [] }, CARS]
			return new HttpResponse(null, { status: 204 })
		}),
		http.patch('/api/groups/3', async ({ request }) => {
			sentBodies.push(await request.json())
			return HttpResponse.json({ ...DETAILS, title: 'Article details here', fields: [] })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const linkedFromSource = within(detailsOf(main)).getByRole('group', { name: 'Linked from' })
	await userEvent.click(within(linkedFromSource).getByRole('combobox', { name: 'Through' }))
	await userEvent.click(await screen.findByRole('option', { name: 'Rival' }))
	expect(saveChangesButton()).not.toHaveAttribute('aria-disabled', 'true')

	await userEvent.click(within(main).getByRole('button', { name: 'Delete Linked from' }))
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete the field' }))
	expect(await within(main).findByRole('heading', { name: NO_FIELDS })).toBeInTheDocument()

	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
	await userEvent.type(within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' }), ' here')
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(sentBodies).toEqual([{ title: 'Article details here', updated_at: DETAILS.updated_at }]))
})

test('keeps the stale notice and names the failed read when the saved version cannot be loaded', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(
		http.patch('/api/groups/3', () => {
			server.use(http.get('/api/groups', () => new HttpResponse(null, { status: 500 })))
			return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const details = detailsOf(main)
	await userEvent.type(within(details).getByRole('textbox', { name: 'Title (Required)' }), ' here')
	await userEvent.click(saveChangesButton())

	await userEvent.click(within(await staleNotice(main)).getByRole('button', { name: 'Load saved version' }))

	await within(main).findAllByText('The field groups could not be loaded.')
	expect(within(main).getAllByText('The field groups could not be loaded.')).toHaveLength(1)
	expect(within(main).getByText('Someone saved Article details after you opened it.')).toBeInTheDocument()
	expect(within(details).queryByRole('alert')).not.toBeInTheDocument()
	expect(within(details).getByRole('textbox', { name: 'Title (Required)' })).toHaveValue('Article details here')
})

test('says only that the group does not exist once the saved version shows someone deleted it', async () => {
	let listedGroups: unknown[] = [DETAILS, EXTRAS]
	server.use(
		http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })),
		http.patch('/api/groups/3', () => {
			listedGroups = [EXTRAS]
			return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const details = detailsOf(main)
	await userEvent.type(within(details).getByRole('textbox', { name: 'Title (Required)' }), ' here')
	await userEvent.click(saveChangesButton())
	let hasReadFailed = false
	const observer = new MutationObserver(() => {
		hasReadFailed ||= within(main).queryByText('The field groups could not be loaded.') !== null
	})
	observer.observe(main, { childList: true, subtree: true })
	onTestFinished(() => observer.disconnect())

	await userEvent.click(await within(main).findByRole('button', { name: 'Load saved version' }))

	expect(await within(main).findByText(/^This field group does not exist/)).toBeInTheDocument()
	expect(screen.getByRole('heading', { name: 'Field Group' })).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument()
	expect(hasReadFailed).toBe(false)
})

test('drops the line saying a part changed elsewhere once that part is edited again', async () => {
	let listedGroups: unknown[] = [DETAILS, EXTRAS]
	server.use(
		http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })),
		http.patch('/api/groups/3', () => {
			listedGroups = [{ ...DETAILS, title: 'Car details', updated_at: OTHER_SAVE_STAMP }, EXTRAS]
			return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const details = detailsOf(main)
	const title = within(details).getByRole('textbox', { name: 'Title (Required)' })
	await userEvent.type(title, ' here')
	await userEvent.click(saveChangesButton())
	await userEvent.click(await within(main).findByRole('button', { name: 'Load saved version' }))
	expect(await within(details).findByText('Changed elsewhere too. Your edit was not kept.')).toBeInTheDocument()

	await userEvent.type(title, ' again')

	expect(within(details).queryByText('Changed elsewhere too. Your edit was not kept.')).not.toBeInTheDocument()
})

test('takes the notice of a rejected save away once the draft is undone', async () => {
	const reason = 'content: another group already claims those items'
	server.use(
		http.patch('/api/groups/3', () => HttpResponse.json({ error: reason, code: 'group_collides' }, { status: 422 })),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
	await userEvent.type(title, ' here')
	await userEvent.click(saveChangesButton())
	expect(await failureNotice(main, `Could not save the field group. ${reason}`)).toBeInTheDocument()

	await userEvent.clear(title)
	await userEvent.type(title, 'Article details')

	expect(within(main).queryByText('Your changes couldn’t be saved.')).toBeNull()
	expect(visibleAlerts(main)).toEqual([])
})

test('takes the stale notice away once the draft is undone', async () => {
	server.use(
		http.patch('/api/groups/3', () =>
			HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 }),
		),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const title = within(detailsOf(main)).getByRole('textbox', { name: 'Title (Required)' })
	await userEvent.type(title, ' here')
	await userEvent.click(saveChangesButton())
	expect(await staleNotice(main)).toHaveTextContent('Someone saved Article details')

	await userEvent.clear(title)
	await userEvent.type(title, 'Article details')

	expect(visibleAlerts(main)).toEqual([])
	expect(within(main).queryByText('Your changes couldn’t be saved.')).toBeNull()
})

test('heads the add field form with its own section title', async () => {
	renderAt('/field-groups/3')

	const main = await pageTitled('Article details')

	const heading = within(main).getByRole('heading', { name: 'Add a field' })
	expect(heading.parentElement).toContainElement(within(main).getByRole('button', { name: 'Add field' }))
})

test('leaves a large gap between the fields table and the add field section under it', async () => {
	renderAt('/field-groups/3')

	const main = await pageTitled('Article details')

	const body = within(main).getByRole('group', { name: 'Fields' }).parentElement as HTMLElement
	expect(body).toContainElement(within(main).getByRole('heading', { name: 'Add a field' }))
	expect(body.style.gap).toMatch(/^var\(--wpds-dimension-gap-lg[,)]/)
})

const READERS = [
	{
		locale: 'es-ES',
		title: 'Grupo de campos',
		list: 'Grupos de campos',
		breadcrumbs: 'Migas de pan',
		missing: 'Este grupo de campos no existe, y puede que se haya borrado. Vuelve a la lista para ver qué hay.',
		declared:
			'Event details viene de events, así que es de solo lectura. ' +
			'Sus campos se muestran desde la lista Grupos de campos.',
	},
	{
		locale: 'fr-FR',
		title: 'Groupe de champs',
		list: 'Groupes de champs',
		breadcrumbs: 'Fil d’Ariane',
		missing:
			"Ce groupe de champs n'existe pas, et il a peut-être été supprimé. " +
			"Revenez à la liste pour voir ce qui s'y trouve.",
		declared:
			'Event details vient de events, donc il est en lecture seule. ' +
			"Ses champs s'affichent depuis la liste Groupes de champs.",
	},
]

const ADD_READERS = [
	{ locale: 'es-ES', label: 'Etiqueta', add: 'Añadir campo', failed: 'No se ha podido añadir el campo.' },
	{ locale: 'fr-FR', label: 'Libellé', add: 'Ajouter un champ', failed: 'Impossible d’ajouter le champ.' },
]

test.each(ADD_READERS)('names a field that could not be added in its toast in $locale', async (texts) => {
	setLocaleData(await catalogFor(texts.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	server.use(http.post('/api/groups/3/fields', rejectedWrite))
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	await userEvent.type(labelBox(main, texts.label), 'Subtitle')
	await userEvent.click(within(main).getByRole('button', { name: texts.add }))

	expect(await findToast(`${texts.failed} ${LOCKED}`)).toBeInTheDocument()
})

test.each(READERS)('titles an address no group holds and says the group does not exist in $locale', async (texts) => {
	setLocaleData(await catalogFor(texts.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	renderAt('/field-groups/99')

	const main = await pageTitled(texts.title)

	expect(await within(main).findByRole('alert')).toHaveTextContent(texts.missing)
	const breadcrumbs = screen.getByRole('navigation', { name: texts.breadcrumbs })
	expect(within(breadcrumbs).getByRole('link', { name: texts.list })).toBeInTheDocument()
})

const SETTINGS_READERS = [
	{
		locale: 'es-ES',
		list: 'Grupos de campos',
		breadcrumbs: 'Migas de pan',
		settings: 'Ajustes del grupo de campos',
		rules: 'Reglas de ubicación',
		addTitle: 'Añadir un campo',
		active: 'Activo',
		created: 'Creado el',
		ask: '¿Descartar los cambios sin guardar?',
		lose: 'Si sales, se perderán tus cambios.',
		keep: 'Seguir editando',
		discard: 'Descartar los cambios',
	},
	{
		locale: 'fr-FR',
		list: 'Groupes de champs',
		breadcrumbs: 'Fil d’Ariane',
		settings: 'Réglages du groupe de champs',
		rules: "Règles d'emplacement",
		addTitle: 'Ajouter un champ',
		active: 'Actif',
		created: 'Créé le',
		ask: 'Abandonner les modifications non enregistrées ?',
		lose: 'Si vous quittez la page, vos modifications seront perdues.',
		keep: 'Continuer à modifier',
		discard: 'Abandonner les modifications',
	},
]

test.each(SETTINGS_READERS)('names the details of a group, asks before a draft is left in $locale', async (texts) => {
	setLocaleData(await catalogFor(texts.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')

	const details = within(main).getByRole('region', { name: texts.settings })
	expect(within(details).getByRole('heading', { name: texts.rules })).toBeInTheDocument()
	expect(within(main).getByRole('heading', { name: texts.addTitle })).toBeInTheDocument()
	expect(within(details).getByText(`${texts.created} ${formatDate(DETAILS.created_at)}`)).toBeInTheDocument()
	await userEvent.click(within(details).getByRole('checkbox', { name: texts.active }))
	const breadcrumbs = screen.getByRole('navigation', { name: texts.breadcrumbs })
	await userEvent.click(within(breadcrumbs).getByRole('link', { name: texts.list }))

	const discardDialog = await screen.findByRole('alertdialog', { name: texts.ask })
	expect(within(discardDialog).getByText(texts.lose)).toBeInTheDocument()
	expect(within(discardDialog).getByRole('button', { name: texts.keep })).toBeInTheDocument()
	expect(within(discardDialog).getByRole('button', { name: texts.discard })).toBeInTheDocument()
})

const STALE_READERS = [
	{
		locale: 'es-ES',
		settings: 'Ajustes del grupo de campos',
		save: 'Guardar cambios',
		load: 'Cargar la versión guardada',
		lost: 'También se cambió en otro sitio. Tu cambio no se ha conservado.',
	},
	{
		locale: 'fr-FR',
		settings: 'Réglages du groupe de champs',
		save: 'Enregistrer les modifications',
		load: 'Charger la version enregistrée',
		lost: "Modifié ailleurs aussi. Votre modification n'a pas été conservée.",
	},
]

test.each(STALE_READERS)('offers the version someone else saved, naming the part it won in $locale', async (texts) => {
	setLocaleData(await catalogFor(texts.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	let listedGroups: unknown[] = [DETAILS, EXTRAS]
	server.use(http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })))
	server.use(
		http.patch('/api/groups/3', () => {
			listedGroups = [{ ...DETAILS, title: 'Car details', updated_at: OTHER_SAVE_STAMP }, EXTRAS]
			return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
		}),
	)
	renderAt('/field-groups/3')
	const main = await pageTitled('Article details')
	const details = within(main).getByRole('region', { name: texts.settings })
	await userEvent.type(within(details).getByRole('textbox'), ' here')
	await userEvent.click(screen.getByRole('button', { name: texts.save }))

	await userEvent.click(await within(main).findByRole('button', { name: texts.load }))

	expect(await within(details).findByText(texts.lost)).toBeInTheDocument()
	expect(within(details).getByRole('textbox')).toHaveValue('Car details')
})

test.each(READERS)('says a group a plugin declared is read only in $locale', async (texts) => {
	setLocaleData(await catalogFor(texts.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	renderAt('/field-groups/5')

	const main = await pageTitled('Event details')

	expect(within(main).getByText(texts.declared)).toBeInTheDocument()
})
