// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeAll, beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import { gate } from './gate'
import { renderAt, renderWithRouterAt } from './render'
import { storedPostWithId } from './postFixture'

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	server.use(
		http.get('/api/content/:id', ({ params }) =>
			HttpResponse.json(storedPostWithId(String(params.id))),
		),
	)
})

const NEW_POST_ID = '019fb000-0000-7000-8000-0000000000aa'

/**
 * Serves a created auto-draft and records the request body.
 * @returns The recorded bodies, filled as requests arrive.
 */
function captureCreate(): { bodies: unknown[] } {
	const bodies: unknown[] = []
	server.use(
		http.post('/api/content', async ({ request }) => {
			bodies.push(await request.json())
			return HttpResponse.json(
				{ id: NEW_POST_ID, type: 'post', slug: 'untitled', title: '', status: 'auto-draft' },
				{ status: 201 },
			)
		}),
	)
	return { bodies }
}

/**
 * Returns the add button the list header holds, the first of that name on the page.
 * @param name - The words the button shows, Add Post unless a test names others.
 * @returns The header's add button.
 */
async function headerAddButton(name = 'Add Post'): Promise<HTMLElement> {
	const [headerButton] = await screen.findAllByRole('button', { name })
	return headerButton
}

test('the add button of an empty list creates an auto-draft and opens it in the editor', async () => {
	const createRequests = captureCreate()
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
	const { router } = renderWithRouterAt('/content/post')
	const emptyStateElement = (await screen.findByText('No items yet')).closest('.godmin-empty') as HTMLElement

	await userEvent.click(within(emptyStateElement).getByRole('button', { name: 'Add Post' }))

	await vi.waitFor(() => expect(router.state.location.pathname).toBe(`/content/post/${NEW_POST_ID}/edit`))
	expect(createRequests.bodies).toEqual([{ type: 'post', title: '', fields: {}, status: 'auto-draft' }])
})

test('holds both add buttons of an empty list while one creates the auto-draft, so only one is made', async () => {
	const answerGate = gate()
	const createdAutoDrafts: unknown[] = []
	const autoDraft = { id: NEW_POST_ID, type: 'post', slug: 'untitled', title: '', status: 'auto-draft' }
	server.use(
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
		http.post('/api/content', async () => {
			createdAutoDrafts.push(autoDraft)
			await answerGate.held
			return HttpResponse.json(autoDraft, { status: 201 })
		}),
	)
	const { router } = renderWithRouterAt('/content/post')
	const emptyStateElement = (await screen.findByText('No items yet')).closest('.godmin-empty') as HTMLElement
	await userEvent.click(within(emptyStateElement).getByRole('button', { name: 'Add Post' }))
	const headerButton = await headerAddButton()
	await vi.waitFor(() => expect(headerButton).toHaveAttribute('aria-disabled', 'true'))

	await userEvent.click(headerButton)
	answerGate.release()

	await vi.waitFor(() => expect(router.state.location.pathname).toBe(`/content/post/${NEW_POST_ID}/edit`))
	expect(createdAutoDrafts).toHaveLength(1)
})

test('the add button of the list header creates an auto-draft and opens it in the editor', async () => {
	const createRequests = captureCreate()
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
	const { router } = renderWithRouterAt('/content/post')

	await userEvent.click(await headerAddButton())

	expect(await screen.findByTitle('Editor canvas')).toBeInTheDocument()
	expect(router.state.location.pathname).toBe(`/content/post/${NEW_POST_ID}/edit`)
	expect(createRequests.bodies).toEqual([{ type: 'post', title: '', fields: {}, status: 'auto-draft' }])
})

test('the add button of the list header reports a failure in a toast without navigating away', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
		http.post('/api/content', () => HttpResponse.json({ error: 'nope' }, { status: 500 })),
	)
	renderAt('/content/post')

	await userEvent.click(await headerAddButton())

	expect(await screen.findByText('The draft could not be created.', { selector: '.godmin-toast' })).toBeInTheDocument()
	expect(screen.queryByRole('alert')).not.toBeInTheDocument()
	expect(screen.queryByTitle('Editor canvas')).not.toBeInTheDocument()
	expect(await headerAddButton()).toHaveFocus()
})

test('the add button of the list header reports the reason the server gave in a toast', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
		http.post('/api/content', () =>
			HttpResponse.json({ error: 'content: type inactive', code: 'type_inactive' }, { status: 422 }),
		),
	)
	renderAt('/content/post')

	await userEvent.click(await headerAddButton())

	expect(
		await screen.findByText(
			'This content type is turned off, so its content is not served or edited. Activate it first.',
			{ selector: '.godmin-toast' },
		),
	).toBeInTheDocument()
})

/** The post type whose rating field names a default of 5. */
const RATED_TYPE = {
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
	fields: [
		{
			key: 'rating',
			label: 'Rating',
			kind: 'number',
			many: false,
			required: false,
			settings: { default: 5 },
			updated_at: '2026-08-01T10:00:00Z',
		},
		{
			key: 'subtitle',
			label: 'Subtitle',
			kind: 'text',
			many: false,
			required: false,
			updated_at: '2026-08-01T10:00:00Z',
		},
	],
}

test('add new starts an auto-draft on the defaults its fields name', async () => {
	server.use(
		http.get('/api/types', () => HttpResponse.json({ items: [RATED_TYPE] })),
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
	)
	const createRequests = captureCreate()
	renderAt('/content/post')

	await userEvent.click(await headerAddButton())
	await screen.findByTitle('Editor canvas')

	expect(createRequests.bodies).toEqual([{ type: 'post', title: '', fields: { rating: 5 }, status: 'auto-draft' }])
})

test('draws no add button until the type registry answers, then creates an auto-draft on its defaults', async () => {
	const answerGate = gate()
	server.use(
		http.get('/api/types', async () => {
			await answerGate.held
			return HttpResponse.json({ items: [RATED_TYPE] })
		}),
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
	)
	const createRequests = captureCreate()
	renderAt('/content/post')
	await screen.findByRole('heading', { name: 'Content' })

	expect(screen.queryByRole('button', { name: 'Add Content' })).not.toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Add Post' })).not.toBeInTheDocument()

	answerGate.release()
	await userEvent.click(await headerAddButton())
	await screen.findByTitle('Editor canvas')
	expect(createRequests.bodies).toEqual([{ type: 'post', title: '', fields: { rating: 5 }, status: 'auto-draft' }])
})

test.each([
	{
		when: 'the type registry fails to load',
		types: () => HttpResponse.json({ error: 'unavailable' }, { status: 500 }),
		path: '/content/post',
	},
	{
		when: 'the registry does not hold the listed type',
		types: () => HttpResponse.json({ items: [RATED_TYPE] }),
		path: '/content/missing',
	},
])('draws no add button when $when', async ({ types, path }) => {
	server.use(
		http.get('/api/types', types),
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
	)
	renderAt(path)
	await screen.findByText('No items yet')

	expect(screen.queryByRole('button', { name: 'Add Content' })).not.toBeInTheDocument()
})

/**
 * Returns a type a person registered, with no field.
 * @param key - The type key.
 * @param singular - The singular name the person typed.
 * @param plural - The plural name the person typed.
 * @returns The type as the registry serves it.
 */
function registeredType(key: string, singular: string, plural: string) {
	return {
		...RATED_TYPE,
		key,
		singular_label: singular,
		plural_label: plural,
		route_word: key,
		default: false,
		fields: [],
	}
}

/**
 * Serves the built-in post type beside one type a person registered, and an empty list.
 * @param registered - The type the person registered.
 */
function serveTypes(registered: ReturnType<typeof registeredType>) {
	server.use(
		http.get('/api/types', () => HttpResponse.json({ items: [RATED_TYPE, registered] })),
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
	)
}

test('names the header button of a type a person registered after its singular name', async () => {
	serveTypes(registeredType('book', 'Book', 'Books'))
	renderAt('/content/book')

	expect(await headerAddButton('Add Book')).toBeInTheDocument()
})

test('names the header button of the posts list as WordPress es_ES does for a Spanish reader', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	serveTypes(registeredType('book', 'Libro', 'Libros'))
	renderAt('/content/post')

	expect(await headerAddButton('Añadir entrada')).toBeInTheDocument()
})

test('names the header button of a registered type with its name as typed for a Spanish reader', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	serveTypes(registeredType('book', 'Libro', 'Libros'))
	renderAt('/content/book')

	expect(await headerAddButton('Añadir Libro')).toBeInTheDocument()
})
