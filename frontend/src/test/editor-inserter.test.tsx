// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { act, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, test } from 'vitest'

import '../content/editor.css'
import { gate } from './gate'
import { renderAt, renderWithRouterAt } from './render'
import { storedPost, storedPostWithId } from './postFixture'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const HARBOR = {
	id: 7,
	type: 'image',
	file: '2026/08/harbor.jpg',
	title: 'Harbor at dawn',
	mime_type: 'image/jpeg',
	width: 1600,
	height: 1000,
	filesize: 254000,
	sizes: {},
	updated_at: '2026-08-10T10:00:00Z',
}

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	server.use(http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(storedPost)))
})

test('offers a way to add a block from the header', async () => {
	renderAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })

	const add = screen.getByRole('button', { name: 'Add block' })

	expect(document.querySelector('.gophenberg-editor__header')?.contains(add)).toBe(true)
})

test('opens the block library on it', async () => {
	renderAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })

	await userEvent.click(screen.getByRole('button', { name: 'Add block' }))

	expect(await screen.findByRole('searchbox', { name: /search/i })).toBeInTheDocument()
})

test('offers the curated blocks in the library', async () => {
	renderAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })

	await userEvent.click(screen.getByRole('button', { name: 'Add block' }))
	await screen.findByRole('searchbox', { name: /search/i })

	expect(await screen.findByRole('option', { name: 'Heading' })).toBeInTheDocument()
})

test('lists the media library in the media tab, a tab for each kind it holds', async () => {
	server.use(http.get('/api/media', () => HttpResponse.json({ items: [HARBOR], total: 1, per_page: 8 })))
	renderAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })

	await userEvent.click(screen.getByRole('button', { name: 'Add block' }))
	await userEvent.click(await screen.findByRole('tab', { name: 'Media' }))

	const mediaPanel = await screen.findByRole('tabpanel', { name: 'Media' })
	expect(await within(mediaPanel).findByRole('button', { name: /Harbor at dawn/ })).toBeInTheDocument()
	for (const kind of ['Images', 'Videos', 'Audio', 'Files']) {
		expect(within(mediaPanel).getByRole('tab', { name: kind })).toBeInTheDocument()
	}
})

test('adds nothing to the next post when the picture picked in the last one arrives late', async () => {
	const pickedPictureRead = gate()
	const nextPost = { ...storedPostWithId('019fb000-0000-7000-8000-000000000002'), title: 'Second Thoughts' }
	server.use(
		http.get(`/api/content/${nextPost.id}`, () => HttpResponse.json(nextPost)),
		http.get('/api/media', async ({ request }) => {
			if (new URL(request.url).searchParams.has('ids')) {
				await pickedPictureRead.held
			}
			return HttpResponse.json({ items: [HARBOR], total: 1, per_page: 8 })
		}),
	)
	const { router } = renderWithRouterAt(EDITOR_PATH)
	await userEvent.click(await screen.findByRole('button', { name: 'Add block' }))
	await userEvent.click(await screen.findByRole('tab', { name: 'Media' }))
	await userEvent.click(await screen.findByRole('button', { name: 'Open Media Library' }))
	const library = await screen.findByRole('dialog', { name: 'Select Media' })
	await userEvent.click(await within(library).findByRole('option', { name: /Harbor at dawn/ }))
	await userEvent.click(within(library).getByRole('button', { name: 'Select' }))
	await act(async () => {
		await router.navigate({
			to: '/content/$typeKey/$postId/edit',
			params: { typeKey: nextPost.type, postId: nextPost.id },
		})
	})
	expect(await screen.findByRole('textbox', { name: 'Title' })).toHaveValue('Second Thoughts')
	await userEvent.click(screen.getByRole('button', { name: 'List view' }))

	pickedPictureRead.release()
	await act(() => new Promise((resolve) => setTimeout(resolve, 50)))

	const outline = within(screen.getByRole('treegrid'))
	expect(outline.getByText('Paragraph')).toBeInTheDocument()
	expect(outline.queryByText('Image')).not.toBeInTheDocument()
})

test('writes the title as a headline rather than a labelled field', async () => {
	renderAt(EDITOR_PATH)

	const title = await screen.findByRole('textbox', { name: 'Title' })

	expect(getComputedStyle(title).fontSize).toBe('32px')
})


test('names the title field without printing a label over it', async () => {
	renderAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })

	const printed = document.querySelector('.gophenberg-editor__title label')

	expect(printed === null || getComputedStyle(printed).position === 'absolute').toBe(true)
})
