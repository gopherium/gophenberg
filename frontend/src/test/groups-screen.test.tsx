// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { badgeClasses, buttonClasses, stubLayout } from '@gopherium/godmin/testing'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { adminBasepath } from '../basepath'
import { placementOf } from '../content/GroupsScreen'
import { groupErrorMessage } from '../content/groups'
import { catalogFor } from '../i18n/catalog'
import { enclosingBadge } from './enclosingBadge'
import { gate } from './gate'
import { NO_FIELDS } from './groupFieldsFixtures'
import { findMoreOptionsButton, openMoreOptions, pressMoreOptionsItem } from './moreOptions'
import { renderAt, renderWithRouterAt } from './render'
import { siteSettings } from './siteSettings'
import { declarations } from './stylesheet'
import { cellBoxes } from './tableCells'
import { expectReadOnly, findToast, waitBusy } from './typeFixtures'

const POST_TYPE = {
	key: 'post',
	singular_label: 'Post',
	plural_label: 'Posts',
	description: '',
	route_word: '',
	hierarchical: false,
	revisions: true,
	revision_cap: 100,
	page_kind: 'single',
	default: true,
	active: true,
	fields: [],
}

const RECIPE_TYPE = {
	...POST_TYPE,
	key: 'recipe',
	singular_label: 'Recipe',
	plural_label: 'Recipes',
	route_word: 'recipes',
	default: false,
}

const SUBTITLE = {
	key: 'subtitle',
	label: 'Subtitle',
	kind: 'text',
	many: false,
	required: false,
	created_at: '2026-08-01T10:00:00Z',
	updated_at: '2026-08-01T10:00:00Z',
}

const DETAILS_GROUP = {
	id: 3,
	key: 'article-details',
	title: 'Article details',
	location: [[{ source: 'content_type', operator: '==', value: 'post' }]],
	position: 1,
	active: true,
	fields: [SUBTITLE],
	created_at: '2026-08-01T10:00:00Z',
	updated_at: '2026-08-01T10:00:00Z',
}

const EXTRAS_GROUP = {
	...DETAILS_GROUP,
	id: 4,
	key: 'extras',
	title: 'Extras',
	position: 2,
	fields: [],
}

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

/** Serves the given groups from the listing endpoint. */
function listing(groups: unknown[]) {
	server.use(http.get('/api/groups', () => HttpResponse.json({ items: groups })))
}

beforeEach(() => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, RECIPE_TYPE] })))
	server.use(http.get('/api/groups/params', () => HttpResponse.json(SOURCES)))
	listing([DETAILS_GROUP, EXTRAS_GROUP])
})

test('lists every group with where it appears and how many fields it holds', async () => {
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })

	const details = within(table).getByRole('row', { name: /Article details/ })
	expect(within(details).getByText('Posts')).toBeInTheDocument()
	expect(within(details).getByText('1 field')).toBeInTheDocument()
	expect(within(table).getByText('Extras')).toBeInTheDocument()
	expect(within(within(table).getByRole('row', { name: /Extras/ })).getByText('0 fields')).toBeInTheDocument()
})

test('writes how many fields a group holds in the site format', async () => {
	server.use(
		http.get('/api/settings', () => HttpResponse.json({ ...siteSettings, format_locale: 'es-ES-u-nu-deva' })),
	)
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })

	const details = within(table).getByRole('row', { name: /Article details/ })
	expect(within(details).getByText('१ field')).toBeInTheDocument()
})

test('draws only a compact solid Add Field Group and then More options at the top', async () => {
	renderAt('/field-groups')

	const addButton = await screen.findByRole('button', { name: 'Add Field Group' })

	const moreOptionsButton = await findMoreOptionsButton()
	expect([...addButton.classList]).toEqual(buttonClasses('solid', 'compact'))
	expect([...(addButton.parentElement as HTMLElement).children]).toEqual([addButton, moreOptionsButton])
})

test('holds the export and the import of the definitions in More options', async () => {
	renderAt('/field-groups')

	const menuItems = within(await openMoreOptions()).getAllByRole('menuitem')

	expect(menuItems.map((item) => item.textContent)).toEqual(['Export definitions', 'Import definitions'])
})

test('offers the definitions as a file download that closes More options', async () => {
	renderAt('/field-groups')
	const link = within(await openMoreOptions()).getByRole('menuitem', { name: 'Export definitions' })
	expect(link).toHaveAttribute('href', '/api/definitions')
	expect(link).toHaveAttribute('download')
	link.addEventListener('click', (event) => event.preventDefault())

	await userEvent.click(link)

	await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument())
})

test('gives the focus back to More options once the import opened from it closes', async () => {
	renderAt('/field-groups')
	stubLayout()
	await pressMoreOptionsItem('Import definitions')
	const dialog = await screen.findByRole('dialog', { name: 'Import definitions' })
	const [, footerCloseButton] = within(dialog).getAllByRole('button', { name: 'Close' })

	await userEvent.click(footerCloseButton)

	await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
	const moreOptionsButton = await findMoreOptionsButton()
	await waitFor(() => expect(moreOptionsButton).toHaveFocus())
})

test('says a group with no rules appears nowhere', async () => {
	listing([{ ...DETAILS_GROUP, location: [] }])
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })

	expect(within(table).getByText('Nowhere')).toBeInTheDocument()
})

test('marks a group that is inactive', async () => {
	listing([{ ...DETAILS_GROUP, active: false }])
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	expect([...enclosingBadge(within(row).getByText('Inactive')).classList]).toEqual(badgeClasses('none'))
})

test('names the plugin that declared a group and keeps its shape out of reach', async () => {
	listing([{ ...DETAILS_GROUP, origin: 'events' }, EXTRAS_GROUP])
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const pluginGroupRow = within(table).getByRole('row', { name: /Article details/ })
	const siteGroupRow = within(table).getByRole('row', { name: /Extras/ })

	expect(within(pluginGroupRow).getByText('From events')).toBeInTheDocument()
	expect(within(pluginGroupRow).queryByRole('button', { name: 'Rules' })).not.toBeInTheDocument()
	expect(within(pluginGroupRow).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
	expect(within(pluginGroupRow).getByRole('button', { name: 'Deactivate' })).toBeInTheDocument()
	expect(within(siteGroupRow).getByRole('button', { name: 'Delete' })).toBeInTheDocument()
})

test('offers no Rules button on any row, the rules of a site group living on its page', async () => {
	listing([{ ...DETAILS_GROUP, origin: 'events' }, EXTRAS_GROUP])
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })

	expect(within(table).queryByRole('button', { name: 'Rules' })).not.toBeInTheDocument()
	expect(within(table).getByRole('link', { name: 'Extras' })).toBeInTheDocument()
})

test('links the title of a site group to its page and leaves the title of a plugin group plain', async () => {
	listing([{ ...DETAILS_GROUP, origin: 'events' }, EXTRAS_GROUP])
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const pluginGroupRow = within(table).getByRole('row', { name: /Article details/ })
	const siteGroupRow = within(table).getByRole('row', { name: /Extras/ })

	const title = within(siteGroupRow).getByRole('link', { name: 'Extras' })
	expect(title).toHaveAttribute('href', `${adminBasepath}/field-groups/4`)
	expect(title.closest('td')).toHaveClass('godmin-table__title')
	expect(within(pluginGroupRow).queryByRole('link')).not.toBeInTheDocument()
	expect(within(pluginGroupRow).getByText('Article details').closest('td')).toHaveClass('godmin-table__title')
})

test('opens the page of a site group from its title', async () => {
	const { router } = renderWithRouterAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(within(table).getByRole('link', { name: 'Article details' }))

	expect(await screen.findByRole('heading', { name: 'Article details' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/field-groups/3')
})

test('keeps the Fields button for a plugin group alone, a site group opening its fields from its title', async () => {
	listing([{ ...DETAILS_GROUP, origin: 'events' }, EXTRAS_GROUP])
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const pluginGroupRow = within(table).getByRole('row', { name: /Article details/ })
	const siteGroupRow = within(table).getByRole('row', { name: /Extras/ })

	expect(within(pluginGroupRow).getByRole('button', { name: 'Fields' })).toBeInTheDocument()
	expect(within(siteGroupRow).queryByRole('button', { name: 'Fields' })).not.toBeInTheDocument()
})

test('marks the Actions column as the actions of each row and keeps the words of its buttons whole', async () => {
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	expect(within(table).getByRole('columnheader', { name: 'Actions' })).toHaveClass('godmin-table__actions')
	const actions = within(row).getByRole('button', { name: 'Deactivate' }).parentElement
	expect(actions?.closest('td')).toHaveClass('godmin-table__actions')
	expect(actions).not.toHaveStyle({ flexWrap: 'wrap' })
	expect(actions).toHaveClass('gophenberg-groups__actions')
	expect(declarations('.gophenberg-groups__actions button')).toEqual({ 'overflow-wrap': 'normal' })
})

test('keeps the field count of a group on one line', async () => {
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const [, , count] = cellBoxes(within(table).getByRole('row', { name: /Article details/ }))

	expect(count).toHaveClass('gophenberg-groups__count')
	expect(declarations('.gophenberg-groups__count')).toEqual({ 'white-space': 'nowrap' })
})

test('leaves the Status box empty for an active site group no other group shadows', async () => {
	renderAt('/field-groups')

	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const [, , , status] = cellBoxes(within(table).getByRole('row', { name: /Extras/ }))

	expect(status).toBeEmptyDOMElement()
})

test('puts the first line of each cell of a group row in the cell box', async () => {
	listing([{ ...DETAILS_GROUP, origin: 'events', active: false }, EXTRAS_GROUP])
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })

	const pluginGroupRow = within(table).getByRole('row', { name: /Article details/ })
	const siteGroupRow = within(table).getByRole('row', { name: /Extras/ })

	const boxes = cellBoxes(pluginGroupRow)
	expect(boxes).not.toContain(null)
	const [title, location, count, status, actions] = boxes as HTMLElement[]
	expect(title).toContainElement(within(pluginGroupRow).getByText('Article details'))
	expect(location).toContainElement(within(pluginGroupRow).getByText('Posts'))
	expect(count).toContainElement(within(pluginGroupRow).getByText('1 field'))
	expect(status).toContainElement(within(pluginGroupRow).getByText('Inactive'))
	expect(status).toContainElement(within(pluginGroupRow).getByText('From events'))
	for (const button of within(pluginGroupRow).getAllByRole('button')) {
		expect(actions).toContainElement(button)
	}
	const [link, , , , siteActions] = cellBoxes(siteGroupRow)
	expect(link).toContainElement(within(siteGroupRow).getByRole('link', { name: 'Extras' }))
	expect(siteActions).toContainElement(within(siteGroupRow).getByRole('button', { name: 'Delete' }))
})

test('draws every button of a group row compact, as tall as the cell box', async () => {
	listing([{ ...DETAILS_GROUP, origin: 'events' }, EXTRAS_GROUP])
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })

	const buttons = within(table).getAllByRole('button')

	expect(buttons).toHaveLength(8)
	for (const button of buttons) {
		expect([...button.classList]).toEqual(expect.arrayContaining(buttonClasses('outline', 'compact')))
	}
})

test('shows the fields a plugin declared without offering to change them', async () => {
	const venue = { ...SUBTITLE, key: 'venue', label: 'Venue' }
	const details = { ...SUBTITLE, key: 'details', label: 'Details', kind: 'section', fields: [venue] }
	listing([{ ...DETAILS_GROUP, origin: 'events', fields: [SUBTITLE, details] }])
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const pluginGroupRow = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(pluginGroupRow).getByRole('button', { name: 'Fields' }))

	const dialog = await screen.findByRole('dialog')
	expect(within(dialog).getByRole('listitem', { name: 'Subtitle' })).toBeInTheDocument()
	expect(within(dialog).getByRole('listitem', { name: 'Venue' })).toBeInTheDocument()
	const buttons = within(dialog).getAllByRole('button')
	expect(buttons).toHaveLength(1)
	expect(buttons[0]).toHaveAccessibleName('Close')
})

test('keeps the Field Groups title and shows a spinner under it while the groups are on their way', async () => {
	server.use(http.get('/api/groups', () => new Promise(() => {})))
	renderAt('/field-groups')

	expect(await screen.findByRole('heading', { name: 'Field Groups' })).toBeInTheDocument()
	const status = await screen.findByRole('status')
	expect(status).toHaveTextContent('Loading field groups.')
	expect(status.closest('.godmin-loading-screen')).not.toBeNull()
})

test('reports groups it could not load', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/groups', () => new HttpResponse(null, { status: 500 })))
	renderAt('/field-groups')

	expect(await screen.findByText('The field groups could not be loaded.')).toBeInTheDocument()
})

test('creates a group named after what the operator typed', async () => {
	let sentBody: unknown
	server.use(
		http.post('/api/groups', async ({ request }) => {
			sentBody = await request.json()
			return HttpResponse.json(EXTRAS_GROUP, { status: 201 })
		}),
	)
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	await userEvent.type(await screen.findByLabelText('Title'), 'Extras')
	await userEvent.click(screen.getByRole('button', { name: 'Create' }))

	await waitFor(() => expect(sentBody).toMatchObject({ title: 'Extras' }))
})

test('opens the page of a new group once it is created, read again with the group in it', async () => {
	listing([DETAILS_GROUP])
	server.use(
		http.post('/api/groups', () => {
			listing([DETAILS_GROUP, EXTRAS_GROUP])
			return HttpResponse.json(EXTRAS_GROUP, { status: 201 })
		}),
	)
	const { router } = renderWithRouterAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	await userEvent.type(await screen.findByLabelText('Title'), 'Extras')
	await userEvent.click(screen.getByRole('button', { name: 'Create' }))

	expect(await screen.findByRole('heading', { name: 'Extras' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/field-groups/4')
	expect(screen.getByRole('heading', { name: NO_FIELDS })).toBeInTheDocument()
	expect(await findToast('Extras created.')).toBeInTheDocument()
})

test('opens the page of a new group as soon as the server stores it, while the groups are read again', async () => {
	const rereadGate = gate()
	onTestFinished(rereadGate.release)
	listing([DETAILS_GROUP])
	server.use(
		http.post('/api/groups', () => {
			server.use(
				http.get('/api/groups', async () => {
					await rereadGate.held
					return HttpResponse.json({ items: [DETAILS_GROUP, EXTRAS_GROUP] })
				}),
			)
			return HttpResponse.json(EXTRAS_GROUP, { status: 201 })
		}),
	)
	const { router } = renderWithRouterAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	await userEvent.type(await screen.findByLabelText('Title'), 'Extras')
	await userEvent.click(screen.getByRole('button', { name: 'Create' }))

	await waitFor(() => expect(router.state.location.pathname).toBe('/field-groups/4'))
	expect(await screen.findByRole('heading', { name: 'Extras' })).toBeInTheDocument()
	expect(await findToast('Extras created.')).toBeInTheDocument()
})

test('seeds a new group with a rule so it is never born matching nowhere', async () => {
	let sentBody: { location?: unknown } = {}
	server.use(
		http.post('/api/groups', async ({ request }) => {
			sentBody = (await request.json()) as { location?: unknown }
			return HttpResponse.json(EXTRAS_GROUP, { status: 201 })
		}),
	)
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	await userEvent.type(await screen.findByLabelText('Title'), 'Extras')
	await userEvent.click(screen.getByRole('button', { name: 'Create' }))

	await waitFor(() => expect(sentBody.location).toEqual([[{ source: 'content_type', operator: '==', value: 'post' }]]))
})

test('deactivates a group so it stops appearing anywhere', async () => {
	const sentBodies: unknown[] = []
	server.use(
		http.patch('/api/groups/3', async ({ request }) => {
			sentBodies.push(await request.json())
			return HttpResponse.json({ ...DETAILS_GROUP, active: false })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Deactivate' }))

	await waitFor(() => expect(sentBodies).toEqual([{ active: false, updated_at: DETAILS_GROUP.updated_at }]))
})

test('sends the stamp the list read when a group is turned off', async () => {
	const sentBodies: unknown[] = []
	listing([{ ...DETAILS_GROUP, updated_at: '2026-08-02T09:30:00Z' }, EXTRAS_GROUP])
	server.use(
		http.patch('/api/groups/3', async ({ request }) => {
			sentBodies.push(await request.json())
			return HttpResponse.json({ ...DETAILS_GROUP, active: false })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Deactivate' }))

	await waitFor(() => expect(sentBodies).toEqual([{ active: false, updated_at: '2026-08-02T09:30:00Z' }]))
})

test('says the group was not saved when Activate comes back stale, and reads the groups again', async () => {
	let listedGroups = [DETAILS_GROUP, EXTRAS_GROUP]
	server.use(http.get('/api/groups', () => HttpResponse.json({ items: listedGroups })))
	server.use(
		http.patch('/api/groups/3', () => {
			listedGroups = [{ ...DETAILS_GROUP, active: false, updated_at: '2026-08-02T09:30:00Z' }, EXTRAS_GROUP]
			return HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Deactivate' }))

	const staleMessage = 'Could not save the field group. Someone saved Article details after you opened it.'
	expect(await findToast(staleMessage)).toBeInTheDocument()
	await waitFor(() =>
		expect(within(table).getByRole('row', { name: /Article details/ })).toHaveTextContent('Inactive'),
	)
})

test('deletes a group once the warning is accepted', async () => {
	let isDeleteSent = false
	server.use(
		http.delete('/api/groups/3', () => {
			isDeleteSent = true
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Delete' }))
	const dialog = await screen.findByRole('alertdialog')
	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete the group' }))

	await waitFor(() => expect(isDeleteSent).toBe(true))
})

test('warns in a red confirm titled by the question that deleting a group takes its field values', async () => {
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Delete' }))

	const dialog = await screen.findByRole('alertdialog')
	expect(dialog).toHaveAccessibleName('Delete "Article details"?')
	expect(dialog).toHaveAccessibleDescription(
		'The fields this group holds go with it, and so do the values every item stored in them. '
			+ 'This action cannot be undone.',
	)
	expect(within(dialog).getByRole('button', { name: 'Delete the group' }).className).toMatch(/irreversible/)
})

test('keeps a group when the warning is dismissed', async () => {
	let isDeleteSent = false
	server.use(
		http.delete('/api/groups/3', () => {
			isDeleteSent = true
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Delete' }))
	const dialog = await screen.findByRole('alertdialog')
	await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(isDeleteSent).toBe(false)
})

test('moves a group up the order', async () => {
	let sentBody: unknown
	server.use(
		http.put('/api/groups/order', async ({ request }) => {
			sentBody = await request.json()
			return HttpResponse.json({ items: [EXTRAS_GROUP, DETAILS_GROUP] })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Extras/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Move Extras up' }))

	await waitFor(() => expect(sentBody).toEqual({ order: [4, 3] }))
})

test('moves a group down the order', async () => {
	let sentBody: unknown
	server.use(
		http.put('/api/groups/order', async ({ request }) => {
			sentBody = await request.json()
			return HttpResponse.json({ items: [EXTRAS_GROUP, DETAILS_GROUP] })
		}),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Move Article details down' }))

	await waitFor(() => expect(sentBody).toEqual({ order: [4, 3] }))
})

test('leaves the first group with no way up and the last with no way down', async () => {
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const first = within(table).getByRole('row', { name: /Article details/ })
	const last = within(table).getByRole('row', { name: /Extras/ })

	expect(within(first).getByRole('button', { name: 'Move Article details up' })).toHaveAttribute(
		'aria-disabled',
		'true',
	)
	expect(within(last).getByRole('button', { name: 'Move Extras down' })).toHaveAttribute(
		'aria-disabled',
		'true',
	)
})

test('reports why a group write was turned away', async () => {
	server.use(
		http.patch('/api/groups/3', () =>
			HttpResponse.json({ error: 'content: field key taken', code: 'field_taken' }, { status: 422 }),
		),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Deactivate' }))

	expect(await findToast(/^Could not save the change\. A field with that name already exists/)).toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('says the field groups could not be reached when the network drops a group write', async () => {
	server.use(http.patch('/api/groups/3', () => HttpResponse.error()))
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Deactivate' }))

	expect(await findToast('Could not save the change. The field groups could not be reached.')).toBeInTheDocument()
})

test('reports why the groups could not be reordered', async () => {
	server.use(
		http.put('/api/groups/order', () =>
			HttpResponse.json({ error: 'content: the order misses a group' }, { status: 422 }),
		),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Extras/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Move Extras up' }))

	expect(await findToast('Could not save the change. content: the order misses a group')).toBeInTheDocument()
})

test('closes the warning and reports why a group could not be deleted', async () => {
	server.use(
		http.delete('/api/groups/3', () =>
			HttpResponse.json({ error: 'content: no such group', code: 'group_missing' }, { status: 404 }),
		),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: 'Field Groups' })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: 'Delete' }))
	const dialog = await screen.findByRole('alertdialog')
	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete the group' }))

	expect(await findToast('Could not save the change. content: no such group')).toBeInTheDocument()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
})

test('keeps the form open with the typed title and says inside why a group could not be created', async () => {
	server.use(
		http.post('/api/groups', () =>
			HttpResponse.json({ error: 'content: a group already carries that title', code: 'group_taken' }, {
				status: 422,
			}),
		),
	)
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	const dialog = await screen.findByRole('dialog', { name: 'Create a field group' })
	await userEvent.type(within(dialog).getByLabelText('Title'), 'Extras')
	await userEvent.click(within(dialog).getByRole('button', { name: 'Create' }))

	const saveFailedMessage = 'Could not save the change. content: a group already carries that title'
	expect(await within(dialog).findByText(saveFailedMessage)).toBeInTheDocument()
	expect(screen.getByRole('dialog', { name: 'Create a field group' })).toBe(dialog)
	expect(within(dialog).getByLabelText('Title')).toHaveValue('Extras')
	expect(screen.queryByText(saveFailedMessage, { selector: '.godmin-toast' })).not.toBeInTheDocument()
})

test('keeps the title of a new group read only while it is created, then names the title sent', async () => {
	const answer = gate()
	server.use(
		http.post('/api/groups', async () => {
			await answer.held
			return HttpResponse.json(EXTRAS_GROUP, { status: 201 })
		}),
	)
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	const dialog = await screen.findByRole('dialog', { name: 'Create a field group' })
	await userEvent.type(within(dialog).getByLabelText('Title'), 'Extras')
	await userEvent.click(within(dialog).getByRole('button', { name: 'Create' }))
	await waitBusy(dialog, 'Create')

	expectReadOnly(dialog)
	await userEvent.type(within(dialog).getByLabelText('Title'), ' and more')
	expect(within(dialog).getByLabelText('Title')).toHaveValue('Extras')
	answer.release()

	expect(await findToast('Extras created.')).toBeInTheDocument()
})

test('says a new group starts on a content type when the types could not be read', async () => {
	server.use(http.get('/api/types', () => new HttpResponse(null, { status: 500 })))
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))

	const dialog = await screen.findByRole('dialog', { name: 'Create a field group' })
	expect(dialog).toHaveAccessibleDescription('It starts on a content type, and the rules may be edited afterwards.')
})

test('stores nothing when the create form is abandoned', async () => {
	let isCreateSent = false
	server.use(
		http.post('/api/groups', () => {
			isCreateSent = true
			return HttpResponse.json(EXTRAS_GROUP, { status: 201 })
		}),
	)
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	await userEvent.type(await screen.findByLabelText('Title'), 'Extras')
	await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

	await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
	expect(isCreateSent).toBe(false)
})

test('starts the create form empty after an abandoned one', async () => {
	renderAt('/field-groups')
	await screen.findByRole('group', { name: 'Field Groups' })

	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))
	await userEvent.type(await screen.findByLabelText('Title'), 'Extras')
	await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
	await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
	await userEvent.click(screen.getByRole('button', { name: 'Add Field Group' }))

	expect(await screen.findByLabelText('Title')).toHaveValue('')
})

test('names the fallback when a group write fails without an error', () => {
	expect(groupErrorMessage(new Error('content: a group already carries that title'))).toBe(
		'content: a group already carries that title',
	)
	expect(groupErrorMessage('nonsense')).toBe('The field groups could not be reached.')
})

test('phrases where a group appears from its rules alone', () => {
	const types = [
		{ key: 'post', pluralLabel: 'Posts' },
		{ key: 'recipe', pluralLabel: 'Recipes' },
	]

	expect(placementOf([], types)).toBe('Nowhere')
	expect(placementOf([[{ source: 'content_type', operator: '==', value: '*' }]], types)).toBe(
		'Every content type',
	)
	expect(placementOf([[{ source: 'content_type', operator: '==', value: 'post' }]], types)).toBe('Posts')
	expect(
		placementOf(
			[
				[{ source: 'content_type', operator: '==', value: 'post' }],
				[{ source: 'content_type', operator: '==', value: 'recipe' }],
			],
			types,
		),
	).toBe('Posts or Recipes')
	expect(placementOf([[{ source: 'content_type', operator: '!=', value: 'post' }]], types)).toBe('Not Posts')
	expect(placementOf([[{ source: 'content_type', operator: '==', value: 'vanished' }]], types)).toBe(
		'vanished',
	)
	expect(placementOf([[{ source: 'elsewhere', operator: '==', value: 'x' }]], types)).toBe('elsewhere is x')
})

test('phrases where a group appears with the built-in types in the words of WordPress es_ES', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	const types = [
		{ key: 'post', pluralLabel: 'Posts' },
		{ key: 'page', pluralLabel: 'Leaflets' },
		{ key: 'recipe', pluralLabel: 'Recipes' },
	]

	expect(
		placementOf(
			[
				[{ source: 'content_type', operator: '==', value: 'post' }],
				[{ source: 'content_type', operator: '!=', value: 'page' }],
				[{ source: 'content_type', operator: '==', value: 'recipe' }],
			],
			types,
		),
	).toBe('Entradas o Excepto Leaflets o Recipes')
})

test.each([
	{
		locale: 'es-ES',
		list: 'Grupos de campos',
		deactivate: 'Desactivar',
		staleMessage:
			'No se ha podido guardar el grupo de campos. Alguien guardó Article details después de que lo abrieras.',
	},
	{
		locale: 'fr-FR',
		list: 'Groupes de champs',
		deactivate: 'Désactiver',
		staleMessage:
			"Impossible d’enregistrer le groupe de champs. Quelqu'un a enregistré Article details après que vous l'avez ouvert.",
	},
])('says the group was not saved since someone saved it after it was opened in $locale', async (reader) => {
	setLocaleData(await catalogFor(reader.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	server.use(
		http.patch('/api/groups/3', () =>
			HttpResponse.json({ error: 'content: conflicting update', code: 'content_stale_update' }, { status: 409 }),
		),
	)
	renderAt('/field-groups')
	const table = await screen.findByRole('group', { name: reader.list })
	const row = within(table).getByRole('row', { name: /Article details/ })

	await userEvent.click(within(row).getByRole('button', { name: reader.deactivate }))

	expect(await findToast(reader.staleMessage)).toBeInTheDocument()
})

test('names the built-in type a new group starts on for a Spanish reader', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	renderAt('/field-groups')
	await screen.findByText('Article details')

	await userEvent.click(screen.getByRole('button', { name: 'Añadir grupo de campos' }))

	expect(
		await screen.findByText('Empieza en Entradas, y las reglas se pueden editar después.'),
	).toBeInTheDocument()
})
