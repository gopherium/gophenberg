// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { storedPost } from './postFixture'
import { renderAt } from './render'
import { restoreRealTimers } from './timers'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const AUTOSAVE_INTERVAL = 60000

const SAVED_AT = '2026-08-01T12:00:00Z'

/** A new post nobody saved yet. */
const autoDraft = { ...storedPost, slug: 'untitled', title: '', content: '', status: 'auto-draft' }

/** What the fake server received. */
interface ServerState {
	savedChanges: Record<string, unknown>[]
	autosaveCount: number
}

/**
 * Serves a post nobody saved yet, its saves and its autosaves, each of which turns it into a draft.
 * @param autosaveTarget - Where the server keeps the words of an autosave.
 * @returns What the fake server received so far.
 */
function serveAutoDraft(autosaveTarget: 'post' | 'autosave' = 'post'): ServerState {
	const state: ServerState = { savedChanges: [], autosaveCount: 0 }
	server.use(
		http.get(`/api/content/${autoDraft.id}`, () => HttpResponse.json(autoDraft)),
		http.patch(`/api/content/${autoDraft.id}`, async ({ request }) => {
			const changes = (await request.json()) as Record<string, unknown>
			state.savedChanges.push(changes)
			return HttpResponse.json({ ...autoDraft, ...changes, updated_at: SAVED_AT })
		}),
		http.post(`/api/content/${autoDraft.id}/autosave`, async ({ request }) => {
			const words = (await request.json()) as Record<string, unknown>
			state.autosaveCount += 1
			return HttpResponse.json({
				...words,
				target: autosaveTarget,
				status: 'draft',
				content_id: autoDraft.id,
				saved_at: SAVED_AT,
			})
		}),
	)
	return state
}

/**
 * Advances the clock inside a React update.
 * @param milliseconds - The time to advance.
 */
async function advanceClock(milliseconds: number) {
	await act(async () => {
		await vi.advanceTimersByTimeAsync(milliseconds)
	})
}

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	vi.useFakeTimers({ shouldAdvanceTime: true })
})

afterEach(restoreRealTimers)

test('shows a post nobody saved as a draft, with the three statuses an author sets', async () => {
	serveAutoDraft()
	renderAt(EDITOR_PATH)
	const statusSelect = await screen.findByRole('combobox', { name: 'Status' })
	expect(statusSelect).toHaveTextContent('Draft')

	await userEvent.click(statusSelect)

	const options = await screen.findAllByRole('option')
	expect(options.map((option) => option.textContent)).toEqual(['Draft', 'Pending', 'Private'])
})

test('sends no autosave of a post nobody saved while its author changes nothing', async () => {
	const state = serveAutoDraft()
	renderAt(EDITOR_PATH)
	expect(await screen.findByRole('textbox', { name: 'Title' })).toHaveValue('')

	await advanceClock(AUTOSAVE_INTERVAL)

	expect(state.autosaveCount).toBe(0)
})

test.each(['post', 'autosave'] as const)(
	'saves a post nobody saved as a draft after an autosave the server keeps in the %s',
	async (autosaveTarget) => {
		const state = serveAutoDraft(autosaveTarget)
		renderAt(EDITOR_PATH)
		const title = await screen.findByRole('textbox', { name: 'Title' })
		await userEvent.type(title, 'First words')
		await advanceClock(AUTOSAVE_INTERVAL)
		await waitFor(() => expect(state.autosaveCount).toBe(1))
		await userEvent.type(title, ' again')

		await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

		expect(await screen.findByText('Saved')).toBeInTheDocument()
		expect(state.savedChanges).toEqual([expect.objectContaining({ title: 'First words again', status: 'draft' })])
	},
)
