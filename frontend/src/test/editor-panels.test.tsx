// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, test } from 'vitest'

import { chosenStatus } from '../content/DocumentPanels'
import { renderAt } from './render'
import { storedPost } from './postFixture'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const patched: Record<string, unknown>[] = []

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	patched.length = 0
	server.use(
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(storedPost)),
		http.patch(`/api/content/${storedPost.id}`, async ({ request }) => {
			const body = (await request.json()) as Record<string, unknown>
			patched.push(body)
			return HttpResponse.json({ ...storedPost, ...body })
		}),
	)
})

test('keeps the current status when the select reports nothing', () => {
	expect(chosenStatus(null, 'published')).toBe('published')
	expect(chosenStatus({ value: null }, 'published')).toBe('published')
})

test('takes the status the select reports', () => {
	expect(chosenStatus({ value: 'pending' }, 'draft')).toBe('pending')
})

test('offers the slug and the excerpt in the document tab', async () => {
	renderAt(EDITOR_PATH)

	expect(await screen.findByRole('textbox', { name: 'Slug' })).toHaveValue('welcome')
	expect(screen.getByRole('textbox', { name: 'Excerpt' })).toBeInTheDocument()
})

test('offers the statuses a post can be authored into', async () => {
	renderAt(EDITOR_PATH)

	await userEvent.click(await screen.findByRole('combobox', { name: 'Status' }))

	expect(await screen.findByRole('option', { name: 'Draft' })).toBeInTheDocument()
	expect(screen.getByRole('option', { name: 'Pending' })).toBeInTheDocument()
	expect(screen.getByRole('option', { name: 'Private' })).toBeInTheDocument()
	expect(screen.queryByRole('option', { name: 'Published' })).not.toBeInTheDocument()
})

test('keeps published in the select once the post holds it', async () => {
	server.use(
		http.get(`/api/content/${storedPost.id}`, () =>
			HttpResponse.json({ ...storedPost, status: 'published' }),
		),
	)
	renderAt(EDITOR_PATH)

	await userEvent.click(await screen.findByRole('combobox', { name: 'Status' }))

	expect(await screen.findByRole('option', { name: 'Published' })).toBeInTheDocument()
})

test('sends the status the author chose with the save', async () => {
	renderAt(EDITOR_PATH)
	await userEvent.click(await screen.findByRole('combobox', { name: 'Status' }))

	await userEvent.click(await screen.findByRole('option', { name: 'Pending' }))
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ status: 'pending' })
})

test('holds a panel edit back until the post is saved', async () => {
	renderAt(EDITOR_PATH)
	const slug = await screen.findByRole('textbox', { name: 'Slug' })

	await userEvent.type(slug, '-again')

	expect(patched).toEqual([])
	expect(screen.getByRole('button', { name: 'Save draft' })).toHaveAttribute(
		'aria-disabled',
		'false',
	)
})

test('sends the edited slug and excerpt with the save', async () => {
	renderAt(EDITOR_PATH)
	const slug = await screen.findByRole('textbox', { name: 'Slug' })
	await userEvent.type(slug, '-again')
	await userEvent.type(screen.getByRole('textbox', { name: 'Excerpt' }), 'A short summary.')

	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ slug: 'welcome-again', excerpt: 'A short summary.' })
})

test('shows the slug the server settled on', async () => {
	server.use(
		http.patch(`/api/content/${storedPost.id}`, async ({ request }) => {
			patched.push((await request.json()) as Record<string, unknown>)
			return HttpResponse.json({ ...storedPost, slug: 'welcome-again-2' })
		}),
	)
	renderAt(EDITOR_PATH)
	const slug = await screen.findByRole('textbox', { name: 'Slug' })
	await userEvent.type(slug, '-again')

	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(screen.getByRole('textbox', { name: 'Slug' })).toHaveValue('welcome-again-2'))
})

/** A post opened with the add button, before anyone wrote its title. */
const untitledPost = { ...storedPost, slug: 'untitled-2', title: '' }

/**
 * Serves the untitled post, and answers a save with the slug the server settles on.
 * @param settledSlug - The slug the answer carries.
 */
function serveUntitledPost(settledSlug: string) {
	server.use(
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(untitledPost)),
		http.patch(`/api/content/${storedPost.id}`, async ({ request }) => {
			const body = (await request.json()) as Record<string, unknown>
			patched.push(body)
			const publishedAt = body.status === 'published' ? '2026-08-01T10:00:00Z' : null
			return HttpResponse.json({ ...untitledPost, ...body, slug: settledSlug, published_at: publishedAt })
		}),
	)
}

test('shows the slug of the title while the author writes it, and leaves the stored one to the server', async () => {
	serveUntitledPost('untitled-2')
	renderAt(EDITOR_PATH)
	const slug = await screen.findByRole('textbox', { name: 'Slug' })
	expect(slug).toHaveValue('untitled-2')

	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), 'Summer hours')
	expect(slug).toHaveValue('summer-hours')
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ title: 'Summer hours', slug: 'untitled-2' })
	const saveButton = screen.getByRole('button', { name: 'Save draft' })
	await waitFor(() => expect(saveButton).toHaveAttribute('aria-disabled', 'true'))
	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), ' in July')
	expect(slug).toHaveValue('summer-hours-in-july')
})

test('publishes with the stored slug, so the server makes the one of the title', async () => {
	serveUntitledPost('summer-hours')
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'Summer hours')

	await userEvent.click(screen.getByRole('button', { name: 'Publish' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ title: 'Summer hours', status: 'published', slug: 'untitled-2' })
})

test('sends the slug the author edits, and a later title change leaves it alone', async () => {
	serveUntitledPost('summer-hours-2027')
	renderAt(EDITOR_PATH)
	const title = await screen.findByRole('textbox', { name: 'Title' })
	const slug = screen.getByRole('textbox', { name: 'Slug' })
	await userEvent.type(title, 'Summer hours')

	await userEvent.type(slug, '-2027')
	await userEvent.type(title, ' in July')
	expect(slug).toHaveValue('summer-hours-2027')
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ title: 'Summer hours in July', slug: 'summer-hours-2027' })
})

test('keeps every letter of a typed slug that starts like the one of no title', async () => {
	serveUntitledPost('untitled-poems')
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'Poems')
	const slug = screen.getByRole('textbox', { name: 'Slug' })

	await userEvent.clear(slug)
	await userEvent.type(slug, 'untitled-poems')
	expect(slug).toHaveValue('untitled-poems')
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ title: 'Poems', slug: 'untitled-poems' })
})

test('leaves the slug field empty for an author who clears it', async () => {
	serveUntitledPost('untitled')
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'Summer hours')
	const slug = screen.getByRole('textbox', { name: 'Slug' })

	await userEvent.clear(slug)

	expect(slug).toHaveValue('')
})

test('keeps the address of a post that was published without a title before the editor opened', async () => {
	const publishedPost = { ...untitledPost, status: 'published', published_at: '2026-08-01T10:00:00Z' }
	server.use(http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(publishedPost)))
	renderAt(EDITOR_PATH)

	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'Summer hours')

	expect(screen.getByRole('textbox', { name: 'Slug' })).toHaveValue('untitled-2')
})

test('keeps the address of a post published without a title when it gets one', async () => {
	serveUntitledPost('untitled-2')
	renderAt(EDITOR_PATH)
	await userEvent.click(await screen.findByRole('button', { name: 'Publish' }))
	await screen.findByRole('button', { name: 'Update' })

	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), 'Summer hours')

	expect(screen.getByRole('textbox', { name: 'Slug' })).toHaveValue('untitled-2')
})
