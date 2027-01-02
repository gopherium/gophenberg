// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { setViewport } from '@gopherium/godmin/testing'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'

import { adminCanvas } from './adminFrame'
import { gate } from './gate'
import { DETAILS, listing } from './groupFieldsFixtures'
import { pressMoreOptionsItem } from './moreOptions'
import { renderAt } from './render'
import { POST_TYPE, serveTypes } from './typeFixtures'
import { warmPostsScreen } from './warm'

/** A window wide enough for the admin bar to show the actions of a page. */
const WIDE_WINDOW = { width: 1280 }

/** A window where the actions of a page show in the page itself. */
const NARROW_WINDOW = { width: 700 }

const TRASHED_POST = {
	id: '019fb000-0000-7000-8000-000000000003',
	type: 'post',
	slug: 'old-notes-trashed-a1b2c3d4',
	title: 'Old Notes',
	excerpt: '',
	status: 'trash',
	author_id: '019fb000-0000-7000-8000-0000000000ff',
	author_name: 'Maria Perez',
	published_at: null,
	created_at: '2026-07-19T10:00:00Z',
	updated_at: '2026-07-28T09:00:00Z',
}

warmPostsScreen()

beforeEach(() => {
	setViewport(WIDE_WINDOW)
	serveTypes(POST_TYPE)
	listing([DETAILS])
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [TRASHED_POST], total: 1 })))
})

/**
 * Narrows the window until the actions of the page leave the admin bar for the page.
 * @returns The canvas, which holds the actions now.
 */
function narrowWindow(): HTMLElement {
	const canvas = adminCanvas()
	expect(canvas.querySelector('.godmin-page__header')).toBeNull()
	act(() => setViewport(NARROW_WINDOW))
	expect(canvas.querySelector('.godmin-page__header')).not.toBeNull()
	return canvas
}

/**
 * Presses a button of the admin bar, once it shows.
 * @param name - The name of the button.
 */
async function pressBarButton(name: string) {
	await userEvent.click(await screen.findByRole('button', { name }))
}

test('keeps the form of a new content type open with its name when the window narrows', async () => {
	renderAt('/content-types')
	await pressBarButton('Add Content Type')
	const dialog = await screen.findByRole('dialog', { name: 'Add Content Type' })
	await userEvent.type(within(dialog).getByLabelText('Singular name'), 'Lesson')

	narrowWindow()

	expect(screen.getByRole('dialog', { name: 'Add Content Type' })).toBe(dialog)
	expect(within(dialog).getByLabelText('Singular name')).toHaveValue('Lesson')
})

test('keeps the form of a new field group open with its title when the window narrows', async () => {
	renderAt('/field-groups')
	await pressBarButton('Add Field Group')
	const dialog = await screen.findByRole('dialog', { name: 'Create a field group' })
	await userEvent.type(within(dialog).getByLabelText('Title'), 'Extras')

	narrowWindow()

	expect(screen.getByRole('dialog', { name: 'Create a field group' })).toBe(dialog)
	expect(within(dialog).getByLabelText('Title')).toHaveValue('Extras')
})

test('keeps what an import would change on screen when the window narrows', async () => {
	server.use(
		http.post('/api/definitions/plan', () =>
			HttpResponse.json({
				changes: [{ action: 'create', subject: 'group', key: 'event-details', label: 'Event details' }],
				warnings: [],
			}),
		),
	)
	renderAt('/field-groups')
	await pressMoreOptionsItem('Import definitions')
	await userEvent.upload(
		screen.getByLabelText('Definitions file'),
		new File(['{}'], 'definitions.json', { type: 'application/json' }),
	)
	const plannedChange = await screen.findByText('Add Event details')

	narrowWindow()

	expect(plannedChange).toBeInTheDocument()
	expect(screen.getByRole('button', { name: 'Apply' })).toBeInTheDocument()
})

test('keeps asking whether to empty the trash when the window narrows', async () => {
	renderAt('/content/post?status=trash')
	await pressMoreOptionsItem('Empty Trash')
	const dialog = await screen.findByRole('alertdialog', { name: 'Empty the trash?' })

	narrowWindow()

	expect(screen.getByRole('alertdialog', { name: 'Empty the trash?' })).toBe(dialog)
})

test('keeps More options busy when the window narrows while the trash empties', async () => {
	const answer = gate()
	server.use(
		http.delete('/api/content/trash', async () => {
			await answer.held
			return HttpResponse.json({ deleted: 1, kept: 0 })
		}),
	)
	renderAt('/content/post?status=trash')
	await pressMoreOptionsItem('Empty Trash')
	const dialog = await screen.findByRole('alertdialog', { name: 'Empty the trash?' })
	await userEvent.click(within(dialog).getByRole('button', { name: 'Empty trash' }))
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

	const canvas = narrowWindow()

	expect(within(canvas).getByRole('button', { name: 'More options' })).toHaveAttribute('aria-disabled', 'true')
	answer.release()
	expect(await screen.findByText('1 item permanently deleted.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('keeps Upload theme busy when the window narrows while a theme uploads', async () => {
	const answer = gate()
	server.use(
		http.get('/api/themes', () => HttpResponse.json({ themes: [] })),
		http.post('/api/themes', async () => {
			await answer.held
			return HttpResponse.json({ name: 'aurora' }, { status: 201 })
		}),
	)
	renderAt('/themes')
	const barButton = await screen.findByRole('button', { name: 'Upload theme' })
	await userEvent.upload(
		screen.getByLabelText('Upload theme'),
		new File(['a packaged theme'], 'aurora.zip', { type: 'application/zip' }),
	)
	await waitFor(() => expect(barButton).toHaveAttribute('aria-disabled', 'true'))

	const canvas = narrowWindow()

	const canvasButton = within(canvas).getByRole('button', { name: 'Upload theme' })
	expect(canvasButton).toHaveAttribute('aria-disabled', 'true')
	answer.release()
	await waitFor(() => expect(canvasButton).not.toHaveAttribute('aria-disabled', 'true'))
})
