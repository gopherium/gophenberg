// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { buttonClasses, stubLayout } from '@gopherium/godmin/testing'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { Fragment } from 'react'
import { beforeAll, beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import { screenList } from './adminFrame'
import { gate } from './gate'
import { findMoreOptionsButton, openMoreOptions, pressMoreOptionsItem, queryMoreOptionsButton } from './moreOptions'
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
	await pressMoreOptionsItem('Empty Trash')
	return screen.findByRole('alertdialog')
}

/**
 * Empties the trash from its confirm once it opens.
 * @returns The More options button the confirm opened from.
 */
async function confirmEmptyTrash(): Promise<HTMLElement> {
	await openTrashView()
	const moreOptionsButton = await findMoreOptionsButton()
	await pressMoreOptionsItem('Empty Trash')
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Empty trash' }))
	return moreOptionsButton
}

test('offers to empty the trash only in the trash view', async () => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: bin, total: bin.length })))
	renderAt('/content/post')
	await screen.findByText('Old Notes')

	expect(queryMoreOptionsButton()).not.toBeInTheDocument()
	await openTrashView()

	const menuItems = within(await openMoreOptions()).getAllByRole('menuitem')
	expect(menuItems.map((item) => item.textContent)).toEqual(['Empty Trash'])
})

test('hides More options on the All tab after a visit to the trash', async () => {
	server.use(
		http.get('/api/content', ({ request }) => {
			const isTrashAsked = new URL(request.url).searchParams.get('status') === 'trash'
			const posts = isTrashAsked ? bin : [{ ...SPARE, status: 'draft' }]
			return HttpResponse.json({ items: posts, total: posts.length })
		}),
	)
	const { router } = renderWithRouterAt('/content/post?status=trash')
	await findMoreOptionsButton()

	await openList(router, 'post')

	expect(await screen.findByText('Spare Draft')).toBeInTheDocument()
	expect(queryMoreOptionsButton()).not.toBeInTheDocument()
})

test('draws only Add Post and then More options at the top of the trash view', async () => {
	renderAt('/content/post?status=trash')

	const moreOptionsButton = await findMoreOptionsButton()

	const addButton = screen.getByRole('button', { name: 'Add Post' })
	expect([...(addButton.parentElement as HTMLElement).children]).toEqual([addButton, moreOptionsButton])
})

test('offers no empty trash to a role that may change only its own work', async () => {
	renderAt('/content/post', { ...adminUser, role: 'author', capabilities: [] })

	await openTrashView()

	expect(screen.getByText('Older Notes')).toBeInTheDocument()
	expect(queryMoreOptionsButton()).not.toBeInTheDocument()
})

test('hides More options while the trash view lists nothing', async () => {
	bin = []
	renderAt('/content/post')

	await pickTrashTab()

	expect(await screen.findByText('Trash is empty')).toBeInTheDocument()
	expect(queryMoreOptionsButton()).not.toBeInTheDocument()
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

	await pressMoreOptionsItem('Empty Trash')

	const dialog = await screen.findByRole('alertdialog')
	await waitFor(() => expect(within(dialog).getByRole('button', { name: 'Cancel' })).toHaveFocus())
})

test.each([
	{ way: 'Cancel', close: () => userEvent.click(screen.getByRole('button', { name: 'Cancel' })) },
	{ way: 'Escape', close: () => userEvent.keyboard('{Escape}') },
])('gives the focus back to More options once $way closes the empty trash confirm', async ({ close }) => {
	renderAt('/content/post')
	await openTrashView()
	const moreOptionsButton = await findMoreOptionsButton()
	stubLayout()
	await pressMoreOptionsItem('Empty Trash')
	await screen.findByRole('alertdialog')

	await close()

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	await waitFor(() => expect(moreOptionsButton).toHaveFocus())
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
	const menu = await openMoreOptions()
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))

	await userEvent.click(within(menu).getByRole('menuitem'))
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
		itemCount: 'one item',
		total: 1,
		title: '¿Vaciar la papelera?',
		warning: '1 elemento de la papelera se borrará permanentemente. Esta acción no se puede deshacer.',
	},
	{
		locale: 'es-ES',
		itemCount: 'an exact million items',
		total: 1000000,
		title: '¿Vaciar la papelera?',
		warning: '1.000.000 de elementos de la papelera se borrarán permanentemente. Esta acción no se puede deshacer.',
	},
	{
		locale: 'fr-FR',
		itemCount: 'an exact million items',
		total: 1000000,
		title: 'Vider la corbeille ?',
		warning: '1.000.000 d’éléments de la corbeille sont supprimés définitivement. Cette action est irréversible.',
	},
])('warns about $itemCount in the trash in its own $locale plural form', async ({ locale, total, title, warning }) => {
	server.use(
		http.get('/api/content', ({ request }) => {
			const query = new URL(request.url).searchParams
			const items = query.get('status') === 'trash' ? bin : []
			return HttpResponse.json({ items, total: query.get('per_page') === '1' ? total : items.length })
		}),
	)
	renderAt('/content/post')
	await openTrashView()
	const menu = await openMoreOptions()
	setLocaleData(await catalogFor(locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))

	await userEvent.click(within(menu).getByRole('menuitem'))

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

	await pressMoreOptionsItem('Empty Trash')

	const dialog = await screen.findByRole('alertdialog')
	expect(dialog).toHaveTextContent('The 3 items in the trash are deleted for good. This action cannot be undone.')
	const countQuery = asked.find((query) => query.get('per_page') === '1')
	expect(countQuery?.get('status')).toBe('trash')
	expect(countQuery?.has('search')).toBe(false)
})

test('offers Empty Trash only while the narrowed list shows rows, its dialog counting the whole trash', async () => {
	bin = [TRASHED, SECOND, SPARE]
	renderAt('/content/post?status=trash&search=nothing')
	expect(await screen.findByText('No results found')).toBeInTheDocument()
	expect(queryMoreOptionsButton()).not.toBeInTheDocument()

	const search = screen.getByRole('searchbox')
	await userEvent.clear(search)
	await userEvent.type(search, 'spare')

	await screen.findByText('Spare Draft')
	await pressMoreOptionsItem('Empty Trash')
	expect(await screen.findByRole('alertdialog')).toHaveTextContent(
		'The 3 items in the trash are deleted for good. This action cannot be undone.',
	)
})

test('takes More options away once the trash empties', async () => {
	renderAt('/content/post')

	await confirmEmptyTrash()

	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
	await waitFor(() => expect(queryMoreOptionsButton()).not.toBeInTheDocument())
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

test('closes the confirm at once and shows the emptying on More options until it settles', async () => {
	const answer = holdEmptying()
	renderAt('/content/post')

	const moreOptionsButton = await confirmEmptyTrash()

	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	await waitFor(() => expect(moreOptionsButton.className).toMatch(/__is-loading\b/))
	expect(moreOptionsButton).toHaveAttribute('aria-disabled', 'true')
	expect(emptied).toEqual([])
	answer.release()
	expect(await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })).toBeInTheDocument()
})

test('opens no menu when More options is pressed while the trash empties', async () => {
	const answer = holdEmptying()
	renderAt('/content/post')
	const moreOptionsButton = await confirmEmptyTrash()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

	await userEvent.click(moreOptionsButton)

	await expect(screen.findByRole('menu', {}, { timeout: 100 })).rejects.toThrow()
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

test.each([
	{ outcome: 'nothing went', status: 200, toast: '2 items stay in the trash.' },
	{ outcome: 'the server rejected the emptying', status: 500, toast: 'The trash could not be emptied.' },
])('returns the focus to More options when $outcome', async ({ status, toast }) => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.delete('/api/content/trash', () => HttpResponse.json({ deleted: 0, kept: 2 }, { status })))
	renderAt('/content/post')
	await openTrashView()
	stubLayout()
	await pressMoreOptionsItem('Empty Trash')

	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Empty trash' }))

	await screen.findByText(toast, { selector: '.godmin-toast' })
	const moreOptionsButton = await findMoreOptionsButton()
	await waitFor(() => expect(moreOptionsButton).toHaveFocus())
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
			const items = query.get('status') === 'trash' ? trashes[query.get('type') ?? 'post'] : []
			return HttpResponse.json({ items, total: items.length })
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
	await pressMoreOptionsItem('Empty Trash')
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

	const moreOptionsButton = await confirmEmptyTrash()

	expect(await screen.findByText('The trash could not be emptied.', { selector: '.godmin-toast' })).toBeInTheDocument()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	expect(screen.getByText('Old Notes')).toBeInTheDocument()
	await waitFor(() => expect(moreOptionsButton.className).not.toMatch(/__is-loading\b/))
	expect(bin).toHaveLength(2)
})

/**
 * Moves the mounted admin to the list of a type.
 * @param router - The router of the mounted admin.
 * @param typeKey - The key of the type.
 * @param status - The status of the tab to open, the All tab when absent.
 */
async function openList(router: ReturnType<typeof renderWithRouterAt>['router'], typeKey: string, status?: string) {
	await act(async () => {
		await router.navigate({ to: '/content/$typeKey', params: { typeKey }, search: { status } })
	})
}

test('drops the question to empty the trash with the tab it was asked on', async () => {
	const { router } = renderWithRouterAt('/content/post')
	await openEmptyTrash()

	await openList(router, 'post')
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	await openList(router, 'post', 'trash')

	expect(await findMoreOptionsButton()).toBeInTheDocument()
	expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
})

test('drops the question to empty the trash of a type once the trash of another type shows', async () => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })))
	const { router } = renderWithRouterAt('/content/page?status=trash')
	await findMoreOptionsButton()
	await openList(router, 'post', 'trash')
	await screen.findByRole('heading', { name: 'Posts' })
	await pressMoreOptionsItem('Empty Trash')
	await screen.findByRole('alertdialog', { name: 'Empty the trash?' })

	await openList(router, 'page', 'trash')

	await screen.findByRole('heading', { name: 'Pages' })
	expect(queryMoreOptionsButton()).toBeInTheDocument()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
})

test('closes More options once the trash of another type shows', async () => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })))
	const { router } = renderWithRouterAt('/content/page?status=trash')
	await findMoreOptionsButton()
	await openList(router, 'post', 'trash')
	await screen.findByRole('heading', { name: 'Posts' })
	await openMoreOptions()

	await openList(router, 'page', 'trash')

	await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument())
	expect(await findMoreOptionsButton()).toBeInTheDocument()
})

test('keeps More options of one type busy while its trash empties, and that of another type free', async () => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })))
	const answer = holdEmptying()
	const { router } = renderWithRouterAt('/content/post')
	await confirmEmptyTrash()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

	await openList(router, 'page', 'trash')
	await screen.findByRole('heading', { name: 'Pages' })
	expect(await findMoreOptionsButton()).not.toHaveAttribute('aria-disabled', 'true')
	await openList(router, 'post', 'trash')
	await screen.findByRole('heading', { name: 'Posts' })

	expect(await findMoreOptionsButton()).toHaveAttribute('aria-disabled', 'true')
	answer.release()
	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
})

test('keeps More options of a type busy until its own trash empties, even if another empties first', async () => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_TYPE, PAGE_TYPE] })))
	const answers = { post: gate(), page: gate() }
	server.use(
		http.delete('/api/content/trash', async ({ request }) => {
			const isPage = new URL(request.url).searchParams.get('type') === 'page'
			await (isPage ? answers.page : answers.post).held
			return HttpResponse.json({ deleted: isPage ? 1 : 2, kept: 0 })
		}),
	)
	const { router } = renderWithRouterAt('/content/post')
	await confirmEmptyTrash()
	await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
	await openList(router, 'page', 'trash')
	await screen.findByRole('heading', { name: 'Pages' })
	await pressMoreOptionsItem('Empty Trash')
	await userEvent.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Empty trash' }))
	await openList(router, 'post', 'trash')
	await screen.findByRole('heading', { name: 'Posts' })
	expect(await findMoreOptionsButton()).toHaveAttribute('aria-disabled', 'true')

	answers.page.release()
	await screen.findByText('1 item permanently deleted.', { selector: '.godmin-toast' })

	expect(await findMoreOptionsButton()).toHaveAttribute('aria-disabled', 'true')
	answers.post.release()
	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
})

test('opens More options for a post trashed after the trash emptied', async () => {
	const { router } = renderWithRouterAt('/content/post', adminUser, Fragment, 0)
	await confirmEmptyTrash()
	await screen.findByText('2 items permanently deleted.', { selector: '.godmin-toast' })
	await waitFor(() => expect(queryMoreOptionsButton()).not.toBeInTheDocument())
	bin = [SPARE]

	await openList(router, 'post')
	await openList(router, 'post', 'trash')

	expect(await openMoreOptions()).toHaveTextContent('Empty Trash')
})

test('asks again from More options once a rejected emptying settles', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.delete('/api/content/trash', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/content/post')
	const moreOptionsButton = await confirmEmptyTrash()
	await screen.findByText('The trash could not be emptied.', { selector: '.godmin-toast' })
	await waitFor(() => expect(moreOptionsButton.className).not.toMatch(/__is-loading\b/))

	await pressMoreOptionsItem('Empty Trash')

	expect(await screen.findByRole('alertdialog', { name: 'Empty the trash?' })).toBeInTheDocument()
})
