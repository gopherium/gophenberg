// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { collectParks } from './parks'
import type { Park } from './parks'
import { renderAt } from './render'
import { storedPost } from './postFixture'
import { restoreRealTimers } from './timers'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const WRITTEN_AT = '2026-07-28T11:00:00Z'

let patched: Record<string, unknown>[] = []

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	const sink: Record<string, unknown>[] = []
	patched = sink
	vi.useFakeTimers({ shouldAdvanceTime: true })
	server.use(
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(storedPost)),
		http.patch(`/api/content/${storedPost.id}`, async ({ request }) => {
			const body = (await request.json()) as Record<string, unknown>
			sink.push(body)
			return HttpResponse.json({ ...storedPost, ...body, updated_at: WRITTEN_AT })
		}),
	)
})

afterEach(restoreRealTimers)

/**
 * Advances the clock inside a React update.
 * @param ms - The milliseconds to advance.
 */
async function tick(ms: number) {
	await act(async () => {
		await vi.advanceTimersByTimeAsync(ms)
	})
}

/**
 * Answers autosaves with the given target and saved time.
 * @param target - Where the server parked the buffer.
 * @param savedAt - The time the server reported.
 * @returns The autosaves this test sent.
 */
function autosaveLands(target: string, savedAt: string): Park[] {
	return collectParks({ target, title: 'Welcome to Gophenberg!', saved_at: savedAt })
}

/**
 * Types into the title and saves the post.
 */
async function editAndSave() {
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))
}

test('states the version it loaded with', async () => {
	renderAt(EDITOR_PATH)

	await editAndSave()

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ updated_at: storedPost.updated_at })
})

test('states the version the server wrote back', async () => {
	renderAt(EDITOR_PATH)
	await editAndSave()
	await waitFor(() => expect(patched).toHaveLength(1))

	await editAndSave()

	await waitFor(() => expect(patched).toHaveLength(2))
	expect(patched[1]).toMatchObject({ updated_at: WRITTEN_AT })
})

test('states its version when parking a buffer', async () => {
	const parked = autosaveLands('autosave', WRITTEN_AT)
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')

	await tick(60000)

	await waitFor(() => expect(parked).toHaveLength(1))
	expect(parked[0].body).toMatchObject({ updated_at: storedPost.updated_at })
})

test('takes the version and the words of an autosave that reached the post', async () => {
	autosaveLands('post', WRITTEN_AT)
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await tick(60000)
	await waitFor(() =>
		expect(screen.getByRole('button', { name: 'Save draft' })).toHaveAttribute('aria-disabled', 'true'),
	)
	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), '?')

	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ updated_at: WRITTEN_AT })
})

test('keeps its version when an autosave was only parked', async () => {
	autosaveLands('autosave', WRITTEN_AT)
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await tick(60000)

	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ updated_at: storedPost.updated_at })
})

test('states the version when publishing, not only when saving', async () => {
	renderAt(EDITOR_PATH)
	await screen.findByRole('textbox', { name: 'Title' })

	await userEvent.click(screen.getByRole('button', { name: 'Publish' }))

	await waitFor(() => expect(patched).toHaveLength(1))
	expect(patched[0]).toMatchObject({ status: 'published', updated_at: storedPost.updated_at })
})
