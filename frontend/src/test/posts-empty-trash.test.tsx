// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { buttonClasses, stubLayout } from '@gopherium/godmin/testing'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeAll, beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import { screenList } from './adminFrame'
import { gate } from './gate'
import { expectUnmarked, holdReads, waitMarked, waitUnmarked } from './reloads'
import { adminUser, renderAt, renderWithRouterAt } from './render'
import { storedPost } from './postFixture'
import { warmPostsScreen } from './warm'

warmPostsScreen()

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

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

const SECOND = { ...TRASHED, id: '019fb000-0000-7000-8000-000000000004', title: 'Older Notes' }

const WARNING = 'The 2 items in the trash are deleted for good. This action cannot be undone.'

const SPARE = { ...TRASHED, id: '019fb000-0000-7000-8000-000000000007', title: 'Spare Draft' }

const TRASHED_PAGE = { ...TRASHED, id: '019fb000-0000-7000-8000-000000000005', type: 'page', title: 'Old Page' }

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

let bin: { id: string, title: string }[] = []
const asked: URLSearchParams[] = []
const emptied: URL[] = []
const deletedOneByOne: string[] = []

/**
 * Serves the trash emptying answer with the given counts, in place of emptying the whole bin.
 * @param counts - What the server reports deleted and kept.
 */
function serveEmptied(counts: { deleted: number, kept: number }) {
	server.use(
		http.delete('/api/content/trash', ({ request }) => {
			emptied.push(new URL(request.url))
			return HttpResponse.json(counts)
		}),
	)
}

beforeEach(() => {
	bin = [TRASHED, SECOND]
	asked.length = 0
	emptied.length = 0
	deletedOneByOne.length = 0
	server.use(
		http.get('/api/content', ({ request }) => {
			const query = new URL(request.url).searchParams
			asked.push(query)
			const search = (query.get('search') ?? '').toLowerCase()
			const trashed = query.get('status') === 'trash' ? bin : []
			const matching = trashed.filter((post) => post.title.toLowerCase().includes(search))
			const perPage = Number(query.get('per_page') ?? matching.length)
			return HttpResponse.json({ items: matching.slice(0, perPage), total: matching.length })
		}),
		http.delete('/api/content/trash', ({ request }) => {
			emptied.push(new URL(request.url))
			const deleted = bin.length
			bin = []
			return HttpResponse.json({ deleted, kept: 0 })
		}),
		http.delete('/api/content/:id', ({ params }) => {
			deletedOneByOne.push(String(params.id))
			return new HttpResponse(null, { status: 204 })
		}),
	)
})

/**
 * Picks the Trash tab of the status filter once the list shows it.
 */
async function pickTrashTab() {
	const tabs = await screen.findByRole('navigation', { name: 'Filter by status' })
	await userEvent.click(within(tabs).getByRole('link', { name: 'Trash' }))
}

/**
 * Switches the list to the trash view.
 */
async function openTrashView() {
	await pickTrashTab()
	await screen.findByText('Old Notes')
}

/**
 * Opens the empty trash confirm from the trash view and returns it.
 * @returns The confirm dialog.
 */
async function openEmptyTrash(): Promise<HTMLElement> {
	await openTrashView()
	await userEvent.click(screen.getByRole('button', { name: 'Empty Trash' }))
	return screen.findByRole('alertdialog')
}

/**
 * Empties the trash from its confirm once it opens.
 * @returns The empty trash control the confirm opened from.
 */
async function confirmEmptyTrash(): Promise<HTMLElement> {
	await openTrashView()
	const control = screen.getByRole('button', { name: 'Empty Trash' })
	await userEvent.click(control)
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Empty trash' }))
	return control
}

test('offers to empty the trash only in the trash view', async () => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: bin, total: bin.length })))
	renderAt('/content/post')
	await screen.findByText('Old Notes')

	expect(screen.queryByRole('button', { name: 'Empty Trash' })).not.toBeInTheDocument()
	await openTrashView()

	expect(screen.getByRole('button', { name: 'Empty Trash' })).toBeInTheDocument()
})

test('offers no empty trash to a role that may change only its own work', async () => {
	renderAt('/content/post', { ...adminUser, role: 'author', capabilities: [] })

	await openTrashView()

	expect(screen.getByText('Older Notes')).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Empty Trash' })).not.toBeInTheDocument()
})

test('hides the empty trash control while the trash view lists nothing', async () => {
	bin = []
	renderAt('/content/post')

	await pickTrashTab()

	expect(await screen.findByText('Trash is empty')).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Empty Trash' })).not.toBeInTheDocument()
})

test('asks under the heading Empty the trash? with no close button, Empty trash red, before emptying', async () => {
	renderAt('/content/post')

	const dialog = await openEmptyTrash()

	expect(within(dialog).getByRole('heading', { name: 'Empty the trash?' })).toBeInTheDocument()
	expect(within(dialog).queryByRole('button', { name: 'Close' })).not.toBeInTheDocument()
	const [cancel, confirm, ...rest] = within(dialog).getAllByRole('button')
	expect([cancel.textContent, confirm.textContent, rest]).toEqual(['Cancel', 'Empty trash', []])
	expect([...cancel.classList]).toEqual(buttonClasses('minimal', undefined, 'neutral'))
	expect(confirm.className).toMatch(/irreversible/)
	expect(emptied).toEqual([])
})

test('opens the empty trash confirm on Cancel, as the shared confirm does', async () => {
	renderAt('/content/post')
	await openTrashView()
	stubLayout()

	await userEvent.click(screen.getByRole('button', { name: 'Empty Trash' }))

	const dialog = await screen.findByRole('alertdialog')
	await waitFor(() => expect(within(dialog).getByRole('button', { name: 'Cancel' })).toHaveFocus())
})

test('names the empty trash confirm by its title and describes it by its warning for a screen reader', async () => {
	renderAt('/content/post')

	const dialog = await openEmptyTrash()

	expect(dialog).toHaveAccessibleName('Empty the trash?')
	expect(dialog).toHaveAccessibleDescription(WARNING)
	expect(within(dialog).getByText('Empty the trash?')).toBeInTheDocument()
})

test('names Empty Trash and its warning in WordPress es_ES words, and counts exact millions with "de"', async () => {
	serveEmptied({ deleted: 0, kept: 1000000 })
	renderAt('/content/post')
	await openTrashView()
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))

	await userEvent.click(screen.getByRole('button', { name: 'Empty Trash' }))
	const dialog = await screen.findByRole('alertdialog', { name: '¿Vaciar la papelera?' })
	expect(dialog).toHaveAccessibleDescription(
		'Los 2 elementos de la papelera se borrarán permanentemente. Esta acción no se puede deshacer.',
	)
	await userEvent.click(within(dialog).getByRole('button', { name: 'Vaciar papelera' }))

	expect(await screen.findByText('1.000.000 de elementos siguen en la papelera.', { selector: '.godmin-toast' }))
		.toBeInTheDocument()
})

test.each([
	{
		locale: 'es-ES',
		held: 'one item',
		total: 1,
		title: '¿Vaciar la papelera?',
		warning: '1 elemento de la papelera se borrará permanentemente. Esta acción no se puede deshacer.',
	},
	{
		locale: 'es-ES',
		held: 'an exact million items',
		total: 1000000,
		title: '¿Vaciar la papelera?',
		warning: '1.000.000 de elementos de la papelera se borrarán permanentemente. Esta acción no se puede deshacer.',
	},
	{
		locale: 'fr-FR',
		held: 'an exact million items',
		total: 1000000,
		title: 'Vider la corbeille ?',
		warning: '1.000.000 d’éléments de la corbeille sont supprimés définitivement. Cette action est irréversible.',
	},
])('warns about $held in the trash in its own $locale plural form', async ({ locale, total, title, warning }) => {
	server.use(
		http.get('/api/content', ({ request }) => {
			const query = new URL(request.url).searchParams
			const trashed = query.get('status') === 'trash' ? bin : []
			return HttpResponse.json({ items: trashed, total: query.get('per_page') === '1' ? total : trashed.length })
		}),
	)
	renderAt('/content/post')
	await openTrashView()
	setLocaleData(await catalogFor(locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))

	await userEvent.click(screen.getByRole('button', { name: 'Empty Trash' }))

	expect(await screen.findByRole('alertdialog', { name: title })).toHaveAccessibleDescription(warning)
})

test('counts the items the trash holds in the warning', async () => {
	renderAt('/content/post')

	const dialog = await openEmptyTrash()

	expect(dialog).toHaveTextContent(WARNING)
})

test('counts every trashed item of the type in the warning while a search narrows the list', async () => {
	bin = [TRASHED, SECOND, SPARE]
	renderAt('/content/post?status=trash&search=spare')
	await screen.findByText('Spare Draft')
	expect(screen.queryByText('Old Notes')).not.toBeInTheDocument()

	await userEvent.click(screen.getByRole('button', { name: 'Empty Trash' }))

	const dialog = await screen.findByRole('alertdialog')
	expect(dialog).toHaveTextContent('The 3 items in the trash are deleted for good. This action cannot be undone.')
	const counted = asked.find((query) => query.get('per_page') === '1')
	expect(counted?.get('status')).toBe('trash')
	expect(counted?.has('search')).toBe(false)
})

test('offers Empty Trash only while the narrowed list shows rows, its dialog counting the whole trash', async () => {
	bin = [TRASHED, SECOND, SPARE]
	renderAt('/content/post?status=trash&search=nothing')
	expect(await screen.findByText('No results found')).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Empty Trash' })).not.toBeInTheDocument()

	const search = screen.getByRole('searchbox')
	await userEvent.clear(search)
	await userEvent.type(search, 'spare')

	await screen.findByText('Spare Draft')
	await userEvent.click(await screen.findByRole('button', { name: 'Empty Trash' }))
	expect(await screen.findByRole('alertdialog')).toHaveTextContent(
		'The 3 items in the trash are deleted for good. This action cannot be undone.',
	)
})

test('takes the empty trash control away once the trash empties', async () => {
	renderAt('/content/post')

	await confirmEmptyTrash()

	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
	await waitFor(() => expect(screen.queryByRole('button', { name: 'Empty Trash' })).not.toBeInTheDocument())
})

test('counts the one item the trash holds in the singular', async () => {
	bin = [TRASHED]
	renderAt('/content/post')

	const dialog = await openEmptyTrash()

	expect(dialog).toHaveTextContent('The 1 item in the trash is deleted for good. This action cannot be undone.')
})

/**
 * Holds the answer to emptying the trash until the returned gate opens.
 * @returns The gate the answer waits on.
 */
function holdEmptying(): ReturnType<typeof gate> {
	const answer = gate()
	server.use(
		http.delete('/api/content/trash', async ({ request }) => {
			await answer.held
			emptied.push(new URL(request.url))
			const deleted = bin.length
			bin = []
			return HttpResponse.json({ deleted, kept: 0 })
		}),
	)
	return answer
}

test('closes the confirm at once and shows the emptying on Empty Trash until it settles', async () => {
	const answer = holdEmptying()
	renderAt('/content/post')

	const control = await confirmEmptyTrash()

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	await waitFor(() => expect(control.className).toMatch(/__is-loading\b/))
	expect(control).toHaveAttribute('aria-disabled', 'true')
	expect(emptied).toEqual([])
	answer.release()
	expect(await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('asks nothing more when Empty Trash is pressed while the trash empties', async () => {
	const answer = holdEmptying()
	renderAt('/content/post')
	const control = await confirmEmptyTrash()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

	await userEvent.click(control)

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	answer.release()
	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
	expect(emptied).toHaveLength(1)
})

test('empties the trash in one call once confirmed', async () => {
	renderAt('/content/post')

	await confirmEmptyTrash()

	await waitFor(() => expect(emptied).toHaveLength(1))
	expect(emptied[0].searchParams.get('type')).toBe('post')
	expect(deletedOneByOne).toEqual([])
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
})

test('counts the items it deleted for good in a toast', async () => {
	renderAt('/content/post')

	await confirmEmptyTrash()

	expect(await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })).toBeInTheDocument()
	await waitFor(() => expect(screen.queryByText('Old Notes')).not.toBeInTheDocument())
})

test('counts the items as the trash empties and marks the list until the rows come back', async () => {
	renderAt('/content/post')
	await openEmptyTrash()
	const release = holdReads('/api/content', { items: [TRASHED], total: 1 })

	await userEvent.click(await screen.findByRole('button', { name: 'Empty trash' }))

	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
	await waitMarked()
	release()
	await waitUnmarked()
})

test('marks nothing when the trash deleted no item', async () => {
	serveEmptied({ deleted: 0, kept: 2 })
	renderAt('/content/post')
	await openEmptyTrash()
	holdReads('/api/content')

	await userEvent.click(await screen.findByRole('button', { name: 'Empty trash' }))

	await screen.findByText('2 items stay in the trash.', { selector: '.godmin-toast' })
	expectUnmarked()
})

test('moves the focus to the list once the trash empties', async () => {
	renderAt('/content/post')

	await confirmEmptyTrash()

	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
	await waitFor(() => expect(screenList('Posts')).toHaveFocus())
})

test('counts the items it deleted and the items that stay in one toast', async () => {
	serveEmptied({ deleted: 1, kept: 1 })
	renderAt('/content/post')

	await confirmEmptyTrash()

	expect(
		await screen.findByText('1 item permanently deleted. 1 item stays in the trash.', { selector: '.godmin-toast' }),
	).toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
})

test('says only what stays when nothing went', async () => {
	serveEmptied({ deleted: 0, kept: 2 })
	renderAt('/content/post')

	await confirmEmptyTrash()

	expect(await screen.findByText('2 items stay in the trash.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('returns the focus to the empty trash control when nothing went', async () => {
	serveEmptied({ deleted: 0, kept: 2 })
	renderAt('/content/post')
	await openTrashView()
	const control = screen.getByRole('button', { name: 'Empty Trash' })
	stubLayout()
	await userEvent.click(control)

	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Empty trash' }))

	await screen.findByText('2 items stay in the trash.', { selector: '.godmin-toast' })
	await waitFor(() => expect(control).toHaveFocus())
})

test('shows no toast when nothing went and nothing stays', async () => {
	serveEmptied({ deleted: 0, kept: 0 })
	renderAt('/content/post')

	await confirmEmptyTrash()

	await waitFor(() => expect(emptied).toHaveLength(1))
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(document.querySelector('.godmin-toast')).toBeNull()
})

test('empties only the trash of the type on screen', async () => {
	const trashes: Record<string, { id: string, title: string }[]> = { post: [TRASHED], page: [TRASHED_PAGE] }
	server.use(
		http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })),
		http.get('/api/content', ({ request }) => {
			const query = new URL(request.url).searchParams
			const matching = query.get('status') === 'trash' ? trashes[query.get('type') ?? 'post'] : []
			return HttpResponse.json({ items: matching, total: matching.length })
		}),
		http.delete('/api/content/trash', ({ request }) => {
			const type = new URL(request.url).searchParams.get('type') ?? ''
			const deleted = trashes[type].length
			trashes[type] = []
			return HttpResponse.json({ deleted, kept: 0 })
		}),
	)
	renderAt('/content/page')
	await pickTrashTab()
	await screen.findByText('Old Page')
	await userEvent.click(screen.getByRole('button', { name: 'Empty Trash' }))
	const dialog = await screen.findByRole('alertdialog')
	expect(dialog).toHaveTextContent('The 1 item in the trash is deleted for good.')

	await userEvent.click(within(dialog).getByRole('button', { name: 'Empty trash' }))

	await waitFor(() => expect(trashes.page).toEqual([]))
	expect(trashes.post).toEqual([TRASHED])
})

test('keeps the trash when the confirm is dismissed', async () => {
	renderAt('/content/post')
	await openEmptyTrash()

	await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }))

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(emptied).toEqual([])
})

test('forgets the cached copy of every item of the type it emptied', async () => {
	server.use(
		http.get(`/api/content/${TRASHED.id}`, () =>
			bin.some((post) => post.id === TRASHED.id)
				? HttpResponse.json({ ...storedPost, ...TRASHED })
				: HttpResponse.json({}, { status: 404 }),
		),
	)
	const { router } = renderWithRouterAt(`/content/post/${TRASHED.id}/edit`)
	await screen.findByText(/This item is in the trash/)
	await act(async () => {
		await router.navigate({ to: '/content/$typeKey', params: { typeKey: 'post' } })
	})
	const dialog = await openEmptyTrash()
	await userEvent.click(within(dialog).getByRole('button', { name: 'Empty trash' }))
	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })

	await act(async () => {
		await router.navigate({
			to: '/content/$typeKey/$postId/edit',
			params: { typeKey: 'post', postId: TRASHED.id },
		})
	})

	expect(await screen.findByText('Could not load that post.')).toBeInTheDocument()
})

test('keeps the cached copy of an item of another type and of an item that never loaded', async () => {
	const missing = '019fb000-0000-7000-8000-000000000006'
	const later = gate()
	let pageReads = 0
	server.use(
		http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })),
		http.get(`/api/content/${TRASHED_PAGE.id}`, async () => {
			pageReads += 1
			if (pageReads > 1) {
				await later.held
			}
			return HttpResponse.json({ ...storedPost, ...TRASHED_PAGE })
		}),
		http.get(`/api/content/${missing}`, () => HttpResponse.json({}, { status: 404 })),
	)
	const { router } = renderWithRouterAt(`/content/page/${TRASHED_PAGE.id}/edit`)
	await screen.findByText(/This item is in the trash/)
	await act(async () => {
		await router.navigate({ to: '/content/$typeKey/$postId/edit', params: { typeKey: 'post', postId: missing } })
	})
	await screen.findByText('Could not load that post.')
	await act(async () => {
		await router.navigate({ to: '/content/$typeKey', params: { typeKey: 'post' } })
	})
	const dialog = await openEmptyTrash()
	await userEvent.click(within(dialog).getByRole('button', { name: 'Empty trash' }))
	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })

	await act(async () => {
		await router.navigate({
			to: '/content/$typeKey/$postId/edit',
			params: { typeKey: 'page', postId: TRASHED_PAGE.id },
		})
	})

	expect(await screen.findByText(/This item is in the trash/)).toBeInTheDocument()
	later.release()
})

test('reports an empty trash the server refused in a toast, the confirm already closed and the list kept', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.delete('/api/content/trash', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/content/post')

	const control = await confirmEmptyTrash()

	expect(await screen.findByText('The trash could not be emptied.', { selector: '.godmin-toast' })).toBeInTheDocument()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	expect(screen.getByText('Old Notes')).toBeInTheDocument()
	await waitFor(() => expect(control.className).not.toMatch(/__is-loading\b/))
	expect(bin).toHaveLength(2)
})

test('asks again from Empty Trash once a refused emptying settles', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.delete('/api/content/trash', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/content/post')
	const control = await confirmEmptyTrash()
	await screen.findByText('The trash could not be emptied.', { selector: '.godmin-toast' })
	await waitFor(() => expect(control.className).not.toMatch(/__is-loading\b/))

	await userEvent.click(control)

	expect(await screen.findByRole('alertdialog', { name: 'Empty the trash?' })).toBeInTheDocument()
})
