// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { formatNumber } from '@gopherium/gottext'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeAll, beforeEach, expect, onTestFinished, test, vi } from 'vitest'
import type { BulkFailure } from '@gopherium/godmin'

import { deleteDescription, postName, restoreWords, trashWords } from '../content/actionWords'
import type { Post } from '../content/api'
import { deleteTitle, deleteWords } from '../lists/itemWords'
import { catalogFor } from '../i18n/catalog'
import type { Router } from './anotherPost'
import { bulkBar } from './bulkBar'
import { gate } from './gate'
import { renderAt, renderWithRouterAt } from './render'
import { storedPost } from './postFixture'
import { findActionToast } from './typeFixtures'
import { warmPostsScreen } from './warm'

warmPostsScreen()

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

const RESTORED_AT = '2026-07-29T09:00:00Z'

const TRASHED = {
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

const SECOND_ID = '019fb000-0000-7000-8000-000000000004'

const FRESH = { ...TRASHED, id: '019fb000-0000-7000-8000-000000000005', title: 'Fresh Notes', status: 'draft' }

const OLD_NOTES: Post = {
	id: TRASHED.id,
	type: 'post',
	parentId: null,
	parentTitle: '',
	path: TRASHED.slug,
	slug: TRASHED.slug,
	title: 'Old Notes',
	status: 'trash',
	excerpt: '',
	authorId: TRASHED.author_id,
	authorName: 'Maria Perez',
	authorAvatar: '',
	publishedAt: null,
	createdAt: TRASHED.created_at,
	updatedAt: TRASHED.updated_at,
	date: TRASHED.updated_at,
}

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
	created_at: '2026-08-01T10:00:00Z',
	updated_at: '2026-08-01T10:00:00Z',
	fields: [],
}

const PAGE_TYPE = {
	...POST_TYPE,
	key: 'page',
	singular_label: 'Page',
	plural_label: 'Pages',
	route_word: 'pages',
	default: false,
}

const listed: string[] = []
const restored: string[] = []
const deleted: URL[] = []

beforeEach(() => {
	listed.length = 0
	restored.length = 0
	deleted.length = 0
	server.use(
		http.get('/api/content', ({ request }) => {
			listed.push(new URL(request.url).searchParams.get('status') ?? '')
			return HttpResponse.json({ items: [TRASHED], total: 1 })
		}),
		http.post('/api/content/:id/restore', ({ params }) => {
			restored.push(String(params.id))
			return HttpResponse.json({ ...TRASHED, status: 'draft' })
		}),
		http.delete('/api/content/:id', ({ request }) => {
			deleted.push(new URL(request.url))
			return new HttpResponse(null, { status: 204 })
		}),
	)
})

const EDITOR_PATH = `/content/post/${TRASHED.id}/edit`

/**
 * Serves the post in the given status until the list trashes or restores it.
 * @param status - The status the post starts in.
 */
function serveMovable(status: 'draft' | 'trash') {
	let held: Record<string, unknown> | null = { ...storedPost, ...TRASHED, status }
	server.use(
		http.get('/api/content', ({ request }) => {
			listed.push(new URL(request.url).searchParams.get('status') ?? '')
			return HttpResponse.json(held === null ? { items: [], total: 0 } : { items: [held], total: 1 })
		}),
		http.get(`/api/content/${TRASHED.id}`, () =>
			held === null ? HttpResponse.json({}, { status: 404 }) : HttpResponse.json(held),
		),
		http.delete(`/api/content/${TRASHED.id}`, ({ request }) => {
			deleted.push(new URL(request.url))
			if (new URL(request.url).searchParams.get('force') === 'true') {
				held = null
				return new HttpResponse(null, { status: 204 })
			}
			held = { ...held, status: 'trash' }
			return HttpResponse.json(held)
		}),
		http.post(`/api/content/${TRASHED.id}/restore`, () => {
			restored.push(TRASHED.id)
			held = { ...held, status: 'draft', updated_at: RESTORED_AT }
			return HttpResponse.json(held)
		}),
	)
}

/**
 * Serves one post in the trash that leaves the listing once restored or deleted for good.
 */
function serveLeaving() {
	let left = false
	server.use(
		http.get('/api/content', ({ request }) => {
			listed.push(new URL(request.url).searchParams.get('status') ?? '')
			return HttpResponse.json(left ? { items: [], total: 0 } : { items: [TRASHED], total: 1 })
		}),
		http.post('/api/content/:id/restore', () => {
			left = true
			return HttpResponse.json({ ...TRASHED, status: 'draft' })
		}),
		http.delete('/api/content/:id', () => {
			left = true
			return new HttpResponse(null, { status: 204 })
		}),
	)
}

/**
 * Moves the admin to the posts list.
 * @param router - The router the admin runs on.
 */
async function goToList(router: Router) {
	await act(async () => {
		await router.navigate({ to: '/content/$typeKey', params: { typeKey: 'post' } })
	})
}

/**
 * Moves the admin to the editor of the post the trash tests move.
 * @param router - The router the admin runs on.
 */
async function goToEditor(router: Router) {
	await act(async () => {
		await router.navigate({
			to: '/content/$typeKey/$postId/edit',
			params: { typeKey: 'post', postId: TRASHED.id },
		})
	})
}

/**
 * Trashes the only listed post through its row actions and waits for the toast.
 */
async function trashTheListedPost() {
	await userEvent.click(await screen.findByRole('button', { name: 'Actions' }))
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Trash' }))
	await findActionToast('"Old Notes" moved to the trash.')
}

/**
 * Serves two posts in the trash, recording each restore and each permanent delete.
 * @param refused - The post whose calls the server refuses, none to accept every call.
 * @param held - What each restore waits on before the server answers it.
 */
function serveTwoTrashed(refused?: string, held: Promise<void> = Promise.resolve()) {
	const second = { ...TRASHED, id: '019fb000-0000-7000-8000-000000000004', title: 'Older Notes' }
	server.use(
		http.get('/api/content', ({ request }) => {
			listed.push(new URL(request.url).searchParams.get('status') ?? '')
			return HttpResponse.json({ items: [TRASHED, second], total: 2 })
		}),
		http.post('/api/content/:id/restore', async ({ params }) => {
			await held
			if (String(params.id) === refused) {
				return HttpResponse.json({}, { status: 500 })
			}
			restored.push(String(params.id))
			return HttpResponse.json({ ...TRASHED, id: String(params.id), status: 'draft' })
		}),
		http.delete('/api/content/:id', ({ request }) => {
			deleted.push(new URL(request.url))
			return new HttpResponse(null, { status: 204 })
		}),
	)
}

/**
 * Returns the tab of the status filter carrying the label, once the list shows it.
 * @param label - The label of the tab.
 * @returns The tab link.
 */
async function tab(label: string): Promise<HTMLElement> {
	return within(await screen.findByRole('navigation', { name: 'Filter by status' })).getByRole('link', { name: label })
}

/**
 * Opens the trash view holding two posts and ticks both.
 */
async function tickBothTrashed() {
	await userEvent.click(await tab('Trash'))
	await screen.findByText('Older Notes')
	await userEvent.click(screen.getByRole('checkbox', { name: 'Select Old Notes' }))
	await userEvent.click(screen.getByRole('checkbox', { name: 'Select Older Notes' }))
}

/**
 * Opens the row actions of the only post listed in the trash view.
 */
async function openTrashedRowActions() {
	await userEvent.click(await tab('Trash'))
	await waitFor(() => expect(listed).toContain('trash'))
	await userEvent.click(await screen.findByRole('button', { name: 'Actions' }))
}

/**
 * Presses Delete permanently in the open confirm.
 */
async function confirmDelete() {
	const confirm = await screen.findByRole('alertdialog')
	await userEvent.click(within(confirm).getByRole('button', { name: 'Delete permanently' }))
}

test('swaps the row actions in the trash view, the restore first', async () => {
	renderAt('/content/post')

	await openTrashedRowActions()

	await screen.findByRole('menuitem', { name: 'Restore' })
	expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Restore', 'Permanently delete'])
	expect(screen.queryByRole('menuitem', { name: 'Trash' })).not.toBeInTheDocument()
	expect(screen.queryByRole('menuitem', { name: 'Edit' })).not.toBeInTheDocument()
})

test('draws the primary Restore as a button on a trashed row, leaving the permanent delete to the menu', async () => {
	renderAt('/content/post')
	await userEvent.click(await tab('Trash'))

	const row = within((await screen.findByText('Old Notes')).closest('tr') as HTMLElement)

	const drawn = row.getAllByRole('button').map((button) => button.textContent || button.getAttribute('aria-label'))
	expect(drawn).toEqual(['Restore', 'Actions'])
})

test('restores a post out of the trash', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()

	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))

	await waitFor(() => expect(restored).toEqual([TRASHED.id]))
})

test('names the post it restored in a toast', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()

	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))

	expect(await screen.findByText('"Old Notes" has been restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('moves the focus to the list once a restore finishes', async () => {
	serveLeaving()
	renderAt('/content/post')
	await openTrashedRowActions()

	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))

	await screen.findByText('"Old Notes" has been restored.', { selector: '.godmin-toast' })
	await waitFor(() => expect(screen.getByRole('region', { name: 'Posts' })).toHaveFocus())
})

test('restores every ticked post at once and counts them', async () => {
	serveTwoTrashed()
	renderAt('/content/post')
	await tickBothTrashed()

	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))

	expect(await screen.findByText('2 posts have been restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
	expect(restored).toEqual(expect.arrayContaining([TRASHED.id, '019fb000-0000-7000-8000-000000000004']))
})

test('counts only what a partly refused bulk restore could not bring back, in one toast', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	serveTwoTrashed('019fb000-0000-7000-8000-000000000004')
	renderAt('/content/post')
	await tickBothTrashed()

	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))

	expect(await screen.findByText('1 item could not be restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
	await waitFor(() => expect(restored).toEqual([TRASHED.id]))
	expect(document.querySelectorAll('.godmin-toast')).toHaveLength(1)
	expect(screen.queryByText('1 post has been restored.')).not.toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('shows the bulk restore as busy until it settles', async () => {
	const answer = gate()
	serveTwoTrashed(undefined, answer.held)
	renderAt('/content/post')
	await tickBothTrashed()

	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))

	expect(bulkBar().getByRole('button', { name: 'Restore' })).toHaveAttribute('aria-disabled', 'true')
	answer.release()
	await screen.findByText('2 posts have been restored.', { selector: '.godmin-toast' })
	expect(bulkBar().getByRole('button', { name: 'Restore' })).toHaveAttribute('aria-disabled', 'false')
})

/**
 * Starts a bulk restore the server partly refuses and holds, then moves the list to All and ticks a post there.
 * @param held - What each restore waits on before the server answers it.
 */
async function tickInAllWhileRestoring(held: Promise<void>) {
	serveTwoTrashed(SECOND_ID, held)
	server.use(
		http.get('/api/content', ({ request }) => {
			const status = new URL(request.url).searchParams.get('status') ?? ''
			listed.push(status)
			const items = status === 'trash' ? [TRASHED, { ...TRASHED, id: SECOND_ID, title: 'Older Notes' }] : [FRESH]
			return HttpResponse.json({ items, total: items.length })
		}),
	)
	renderAt('/content/post')
	await tickBothTrashed()
	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))
	await userEvent.click(await tab('All'))
	await waitFor(() => expect(listed).toContain('draft,pending,private,scheduled,published'))
	await userEvent.click(await screen.findByRole('checkbox', { name: 'Select Fresh Notes' }))
}

test('reports a run that settles after the list moved to another status in its toast, the new ticks kept', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	const answer = gate()
	await tickInAllWhileRestoring(answer.held)

	answer.release()

	expect(await screen.findByText('1 item could not be restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	expect(screen.getByRole('checkbox', { name: 'Select Fresh Notes' })).toBeChecked()
})

test('leaves the focus alone on the status the list moved to before the run settled', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	const answer = gate()
	await tickInAllWhileRestoring(answer.held)

	answer.release()

	await screen.findByText('1 item could not be restored.', { selector: '.godmin-toast' })
	await waitFor(() => expect(screen.getByRole('checkbox', { name: 'Select Fresh Notes' })).toHaveFocus())
})

/**
 * Serves two posts in the trash, holding the first two restores on the gate and refusing the restores asked after.
 * @param held - What the first two restores wait on before the server answers them.
 */
function serveTwoTrashedRefusingLater(held: Promise<void>) {
	serveTwoTrashed(undefined, held)
	let asked = 0
	server.use(
		http.post('/api/content/:id/restore', async ({ params }) => {
			asked += 1
			if (asked > 2) {
				return HttpResponse.json({}, { status: 500 })
			}
			await held
			restored.push(String(params.id))
			return HttpResponse.json({ ...TRASHED, id: String(params.id), status: 'draft' })
		}),
	)
}

test('keeps the focus where a newer run left it once a run from an earlier visit of the status settles', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	const answer = gate()
	serveTwoTrashedRefusingLater(answer.held)
	renderAt('/content/post')
	await tickBothTrashed()
	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))
	await userEvent.click(await tab('All'))
	await waitFor(() => expect(listed).toContain('draft,pending,private,scheduled,published'))
	await userEvent.click(await tab('Trash'))
	await screen.findByText('Older Notes')
	expect(screen.getByRole('checkbox', { name: 'Select Old Notes' })).not.toBeChecked()
	await userEvent.click(screen.getAllByRole('button', { name: 'Actions' })[0])
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))
	await screen.findByText('The item could not be restored.', { selector: '.godmin-toast' })
	await waitFor(() => expect(screen.getAllByRole('button', { name: 'Actions' })[0]).toHaveFocus())

	answer.release()

	await screen.findByText('2 posts have been restored.', { selector: '.godmin-toast' })
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	await waitFor(() => expect(screen.getAllByRole('button', { name: 'Actions' })[0]).toHaveFocus())
	expect(screen.getByRole('region', { name: 'Posts' })).not.toHaveFocus()
})

test('reports a run that settles after the list moved to another type in its toast, above no list', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	const answer = gate()
	serveTwoTrashed('019fb000-0000-7000-8000-000000000004', answer.held)
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })))
	const { router } = renderWithRouterAt('/content/post')
	await tickBothTrashed()
	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))

	await act(async () => {
		await router.navigate({ to: '/content/$typeKey', params: { typeKey: 'page' } })
	})
	await screen.findByRole('heading', { name: 'Pages', level: 2 })
	answer.release()

	expect(await screen.findByText('1 item could not be restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('counts the pages a bulk restore brought back as pages', async () => {
	serveTwoTrashed()
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })))
	renderAt('/content/page')
	await tickBothTrashed()

	await userEvent.click(bulkBar().getByRole('button', { name: 'Restore' }))

	expect(await screen.findByText('2 pages have been restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('deletes every ticked post for good behind one confirm and counts them', async () => {
	serveTwoTrashed()
	renderAt('/content/post')
	await tickBothTrashed()

	await userEvent.click(screen.getByRole('button', { name: 'Permanently delete' }))
	const dialog = await screen.findByRole('alertdialog')
	expect(dialog).toHaveAccessibleName('Delete 2 items?')
	expect(dialog).toHaveAccessibleDescription(
		'The 2 items are deleted for good, with their revisions and autosaves. This action cannot be undone.',
	)
	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

	expect(await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })).toBeInTheDocument()
	expect(deleted).toHaveLength(2)
})

test('refreshes the listing after a restore', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()
	const listedBefore = listed.length

	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))

	await waitFor(() => expect(listed.length).toBeGreaterThan(listedBefore))
})

test('opens a post trashed from the list as a reading view', async () => {
	serveMovable('draft')
	const { router } = renderWithRouterAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })
	await goToList(router)
	await trashTheListedPost()

	await goToEditor(router)

	expect(await screen.findByText(/This item is in the trash/)).toBeInTheDocument()
	expect(screen.queryByRole('textbox', { name: 'Title' })).not.toBeInTheDocument()
})

test('opens a post restored from the trash view as the editor', async () => {
	serveMovable('trash')
	const { router } = renderWithRouterAt(EDITOR_PATH)
	await screen.findByText(/This item is in the trash/)
	await goToList(router)
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))
	await waitFor(() => expect(restored).toEqual([TRASHED.id]))

	await goToEditor(router)

	expect(await screen.findByRole('textbox', { name: 'Title' })).toBeInTheDocument()
})

test('opens a post deleted for good as a missing post', async () => {
	serveMovable('trash')
	const { router } = renderWithRouterAt(EDITOR_PATH)
	await screen.findByText(/This item is in the trash/)
	await goToList(router)
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))
	await confirmDelete()
	await waitFor(() => expect(deleted).toHaveLength(1))

	await goToEditor(router)

	expect(await screen.findByText('Could not load that post.')).toBeInTheDocument()
})

test('opens a post removed by emptying the trash as a missing post', async () => {
	serveMovable('trash')
	let emptied = false
	server.use(
		http.delete('/api/content/trash', () => {
			emptied = true
			return HttpResponse.json({ deleted: 1, kept: 0 })
		}),
		http.get(`/api/content/${TRASHED.id}`, () =>
			emptied ? HttpResponse.json({}, { status: 404 }) : HttpResponse.json({ ...storedPost, ...TRASHED }),
		),
	)
	const { router } = renderWithRouterAt(EDITOR_PATH)
	await screen.findByText(/This item is in the trash/)
	await goToList(router)
	await userEvent.click(await tab('Trash'))
	await userEvent.click(await screen.findByRole('button', { name: 'Empty Trash' }))
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Empty trash' }))
	await waitFor(() => expect(emptied).toBe(true))

	await goToEditor(router)

	expect(await screen.findByText('Could not load that post.')).toBeInTheDocument()
})

test('asks to confirm before deleting permanently, titled by the question and saying what goes for good', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()

	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))

	const dialog = await screen.findByRole('alertdialog')
	expect(within(dialog).getByRole('heading', { name: 'Delete "Old Notes"?' })).toBeInTheDocument()
	expect(dialog).toHaveAccessibleName('Delete "Old Notes"?')
	expect(dialog).toHaveAccessibleDescription(
		'The item is deleted for good, with its revisions and autosaves. This action cannot be undone.',
	)
	expect(within(dialog).queryByRole('button', { name: 'Close' })).not.toBeInTheDocument()
	expect(within(dialog).getByRole('button', { name: 'Delete permanently' }).className).toMatch(/irreversible/)
	expect(deleted).toEqual([])
})

test('asks the Spanish permanent delete in the words of its title', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))

	expect(deleteTitle([OLD_NOTES], postName)).toBe('¿Borrar «Old Notes»?')
	expect(deleteTitle([OLD_NOTES, { ...OLD_NOTES, id: SECOND_ID }], postName)).toBe('¿Borrar 2 elementos?')
})

test.each([
	{
		locale: 'es-ES',
		one: 'El elemento se borrará permanentemente, con sus revisiones y guardados automáticos.',
		two: 'Los 2 elementos se borrarán permanentemente, con sus revisiones y guardados automáticos.',
		millions: '%s de elementos se borrarán permanentemente, con sus revisiones y guardados automáticos.',
		warning: 'Esta acción no se puede deshacer.',
	},
	{
		locale: 'fr-FR',
		one: "L'élément est supprimé définitivement, avec ses révisions et ses enregistrements automatiques.",
		two: 'Les 2 éléments sont supprimés définitivement, avec leurs révisions et leurs enregistrements automatiques.',
		millions: '%s d’éléments sont supprimés définitivement, avec leurs révisions et leurs enregistrements automatiques.',
		warning: 'Cette action est irréversible.',
	},
])('says what a permanent delete of posts takes with it in $locale, the millions form included', async (words) => {
	setLocaleData(await catalogFor(words.locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))

	const said = [1, 2, 1000000].map((count) => deleteDescription(count))

	const millions = words.millions.replace('%s', formatNumber(1000000))
	expect(said).toEqual([words.one, words.two, millions].map((what) => `${what} ${words.warning}`))
})

test('counts exact millions with "de" in the Spanish trash, restore and delete words', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	const million = 1000000
	const failure: BulkFailure<Post> = { item: OLD_NOTES, error: new Error('refused') }
	const picked = Array.from({ length: million }, () => OLD_NOTES)
	const refused = Array.from({ length: million }, () => failure)

	expect(deleteTitle(picked, postName)).toBe('¿Borrar 1.000.000 de elementos?')
	expect(trashWords().done(million, undefined)).toBe('1.000.000 de elementos movidos a la papelera.')
	expect(trashWords().failed(refused, million)).toBe('No se han podido mover 1.000.000 de elementos a la papelera.')
	expect(restoreWords('page').done(million, undefined)).toBe('Se han restaurado 1.000.000 de páginas.')
	expect(restoreWords('post').done(million, undefined)).toBe('Se han restaurado 1.000.000 de entradas.')
	expect(restoreWords('post').failed(refused, million))
		.toBe('No se han podido restaurar 1.000.000 de elementos.')
	expect(deleteWords(postName).done(million, undefined)).toBe('1.000.000 de elementos borrados permanentemente.')
	expect(deleteWords(postName).failed(refused, million))
		.toBe('No se han podido borrar permanentemente 1.000.000 de elementos.')
})

test('counts exact millions with "de" in the French permanent delete title', async () => {
	setLocaleData(await catalogFor('fr-FR'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	const million = 1000000

	expect(deleteTitle(Array.from({ length: million }, () => OLD_NOTES), postName))
		.toBe(`Supprimer ${formatNumber(million)} d’éléments ?`)
})

test('deletes for good once confirmed', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))

	await confirmDelete()

	await waitFor(() => expect(deleted).toHaveLength(1))
	expect(deleted[0].pathname).toBe(`/api/content/${TRASHED.id}`)
	expect(deleted[0].searchParams.get('force')).toBe('true')
})

test('names the post it deleted for good in a toast', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))

	await confirmDelete()

	expect(await screen.findByText('"Old Notes" permanently deleted.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('moves the focus to the list once a permanent delete finishes', async () => {
	serveLeaving()
	renderAt('/content/post')
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))

	await confirmDelete()

	await screen.findByText('"Old Notes" permanently deleted.', { selector: '.godmin-toast' })
	await waitFor(() => expect(screen.getByRole('region', { name: 'Posts' })).toHaveFocus())
})

test('keeps the post when the permanent delete is dismissed', async () => {
	renderAt('/content/post')
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))

	await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }))

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(deleted).toEqual([])
})

test('reports a restore the server refused in a toast, never above the list', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.post('/api/content/:id/restore', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/content/post')
	await openTrashedRowActions()

	await userEvent.click(await screen.findByRole('menuitem', { name: 'Restore' }))

	expect(await screen.findByText('The item could not be restored.', { selector: '.godmin-toast' })).toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('reports a permanent delete the server refused in a toast, never above the list', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.delete('/api/content/:id', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/content/post')
	await openTrashedRowActions()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Permanently delete' }))

	await confirmDelete()

	expect(await screen.findByText('The item could not be permanently deleted.', { selector: '.godmin-toast' }))
		.toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
})

test('counts only the posts a partly refused bulk permanent delete could not remove, in one toast', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	serveTwoTrashed()
	server.use(
		http.delete('/api/content/:id', ({ params, request }) => {
			if (String(params.id) === TRASHED.id) {
				return HttpResponse.json({}, { status: 500 })
			}
			deleted.push(new URL(request.url))
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/content/post')
	await tickBothTrashed()
	await userEvent.click(screen.getByRole('button', { name: 'Permanently delete' }))

	await confirmDelete()

	expect(await screen.findByText('1 item could not be permanently deleted.', { selector: '.godmin-toast' }))
		.toBeInTheDocument()
	await waitFor(() => expect(deleted).toHaveLength(1))
	expect(document.querySelectorAll('.godmin-toast')).toHaveLength(1)
	expect(screen.queryByText('1 item permanently deleted.')).not.toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})
