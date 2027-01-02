// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { getAnnouncement, setViewport } from '@gopherium/godmin/testing'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, onTestFinished, test } from 'vitest'

import { AdminHost } from '../AdminHost'
import { adminCanvas, findAdminMenu, queryAdminMenu, screenHeadingTexts } from './adminFrame'
import { adminUser, renderAt, renderWithRouterAt } from './render'
import { storedPost, storedPostWithId } from './postFixture'
import { PAGE_TYPE, POST_TYPE, serveTypes } from './typeFixtures'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const OTHER_POST = { ...storedPostWithId('019fb000-0000-7000-8000-000000000002'), title: 'Another post' }

const author = { ...adminUser, role: 'author', capabilities: [] }

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	server.use(
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(storedPost)),
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
	)
})

test('the editor route carries none of the admin chrome', async () => {
	renderAt(EDITOR_PATH)

	await screen.findByTitle('Editor canvas')

	expect(queryAdminMenu()).not.toBeInTheDocument()
	expect(document.querySelector('.godmin-layout')).toBeNull()
	expect(document.querySelector('.godmin-layout__canvas')).toBeNull()
})

test('framed routes still render the admin chrome', async () => {
	renderAt('/')

	expect(await findAdminMenu()).toBeInTheDocument()
	expect(document.querySelector('.godmin-layout')).not.toBeNull()
})

/**
 * Returns the menu row the admin sidebar draws for posts, once the registry answers.
 * @returns The Posts link in the menu.
 */
async function postsMenuRow(): Promise<HTMLElement> {
	const menu = await findAdminMenu()
	return within(menu).findByRole('link', { name: 'Posts' })
}

test('draws the reading view of a trashed post in the admin frame, beside the menu row of its type', async () => {
	server.use(http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json({ ...storedPost, status: 'trash' })))
	renderAt(EDITOR_PATH)

	const words = await screen.findByText(/This item is in the trash/)

	expect(await postsMenuRow()).toHaveAttribute('aria-current', 'page')
	expect(adminCanvas()).toContainElement(words)
})

test('draws the reading view of a post another account wrote in the admin frame', async () => {
	renderAt(EDITOR_PATH, author)

	const words = await screen.findByText(/another account wrote this/i)

	expect(await postsMenuRow()).toHaveAttribute('aria-current', 'page')
	expect(adminCanvas()).toContainElement(words)
})

test('names a reading view after the post, its only heading', async () => {
	renderAt(EDITOR_PATH, author)

	await screen.findByRole('heading', { name: storedPost.title })

	expect(screenHeadingTexts()).toEqual([storedPost.title])
})

test('reports a post that could not load in the admin frame', async () => {
	server.use(http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json({}, { status: 404 })))
	renderAt(EDITOR_PATH)

	const words = await screen.findByText('Could not load that post.')

	expect(await postsMenuRow()).toBeInTheDocument()
	expect(adminCanvas()).toContainElement(words)
})

test('titles the screen Content when the post could not load', async () => {
	server.use(http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json({}, { status: 404 })))
	renderAt(EDITOR_PATH)

	await screen.findByText('Could not load that post.')

	expect(screenHeadingTexts()).toEqual(['Content'])
	expect(screen.getByRole('region', { name: 'Content' })).toBe(adminCanvas())
})

/**
 * Returns the Title field of the editor on screen.
 * @returns The Title textbox.
 */
function titleField(): HTMLElement {
	return screen.getByRole('textbox', { name: 'Title' })
}

test('keeps the editor and its unsaved words when the post cannot be read again', async () => {
	const client = renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), ' and more')
	server.use(http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json({}, { status: 500 })))

	await act(() => client.refetchQueries({ queryKey: ['post', storedPost.id] }))

	await expect(screen.findByText('Could not load that post.', {}, { timeout: 100 })).rejects.toThrow()
	expect(titleField()).toHaveValue(`${storedPost.title} and more`)
})

test('speaks the title of the list the editor leads back to, and moves the focus to the canvas', async () => {
	Object.defineProperty(navigator, 'userActivation', { configurable: true, value: { hasBeenActive: true } })
	onTestFinished(() => void Reflect.deleteProperty(navigator, 'userActivation'))
	renderAt(EDITOR_PATH)

	await userEvent.click(await screen.findByRole('link', { name: 'Back to posts' }))

	await waitFor(() => expect(getAnnouncement('assertive')).toBe('Posts'))
	expect(adminCanvas()).toHaveFocus()
})

test('keeps the menu hidden on the way back from the editor', async () => {
	setViewport({ width: 1280 })
	const { router } = renderWithRouterAt('/content/post', adminUser, AdminHost)
	await userEvent.click(await screen.findByRole('button', { name: 'Menu' }))
	await act(() =>
		router.navigate({ to: '/content/$typeKey/$postId/edit', params: { typeKey: 'post', postId: storedPost.id } }),
	)

	await userEvent.click(await screen.findByRole('link', { name: 'Back to posts' }))

	expect(await screen.findByRole('button', { name: 'Menu' })).toHaveAttribute('aria-expanded', 'false')
})

test('going back to a post shows that post and not the one just left', async () => {
	server.use(
		http.get(`/api/content/${OTHER_POST.id}`, () => HttpResponse.json(OTHER_POST)),
		http.get('/api/content/:id/autosave', () => HttpResponse.json({}, { status: 404 })),
	)
	const { router } = renderWithRouterAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })
	await waitFor(() => expect(titleField()).toHaveValue(storedPost.title))

	await act(async () => {
		await router.navigate({
			to: '/content/$typeKey/$postId/edit',
			params: { typeKey: 'post', postId: OTHER_POST.id },
		})
	})
	await waitFor(() => expect(titleField()).toHaveValue(OTHER_POST.title))

	await act(async () => {
		router.history.back()
	})
	await waitFor(() => expect(router.state.location.pathname).toContain(storedPost.id))

	await waitFor(() => expect(titleField()).toHaveValue(storedPost.title))
})

/** A text field of a type, its key and label left to the test. */
const TEXT_FIELD = { kind: 'text', many: false, required: false, updated_at: POST_TYPE.updated_at }

test('opens a post under its own type, replacing an address that names another', async () => {
	serveTypes(
		{ ...POST_TYPE, fields: [{ ...TEXT_FIELD, key: 'summary', label: 'Post Summary' }] },
		{ ...PAGE_TYPE, fields: [{ ...TEXT_FIELD, key: 'subtitle', label: 'Page Subtitle' }] },
	)
	const { router } = renderWithRouterAt(`/content/page/${storedPost.id}/edit`)

	await waitFor(() => expect(router.state.location.pathname).toBe(`/content/post/${storedPost.id}/edit`))
	expect(router.history.length).toBe(1)
	expect(await screen.findByRole('link', { name: 'Back to posts' })).toBeInTheDocument()
	expect(await screen.findByLabelText('Post Summary')).toBeInTheDocument()
	expect(screen.queryByLabelText('Page Subtitle')).not.toBeInTheDocument()
})
