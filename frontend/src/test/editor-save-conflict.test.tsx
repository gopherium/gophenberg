// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { gate } from './gate'
import { storedPost } from './postFixture'
import { renderAt } from './render'
import { restoreRealTimers } from './timers'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const AUTOSAVE_INTERVAL = 60000

const AUTOSAVED_AT = '2026-07-28T10:00:00Z'

const SAVED_AT = '2026-07-28T11:00:00Z'

const CONFLICT_MESSAGE = 'This post changed elsewhere. Reload before saving again.'

const TYPE_WITH_FIELDS = {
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
	fields: [
		{ key: 'color', label: 'Color', kind: 'text', many: false, required: false, updated_at: '2026-08-01T10:00:00Z' },
	],
}

/** What the fake server holds and has seen. */
interface ServerState {
	post: Record<string, unknown>
	savedChanges: Record<string, unknown>[]
	conflictCount: number
	autosaveCount: number
}

/**
 * Serves a post that takes saves and autosaves only over its newest version, as the server does.
 * @param autosaveAnswerGate - What the server waits for between storing an autosave and answering it.
 * @param autosaveStatus - The status code an autosave is answered with.
 * @returns The state of the fake server, which a test may change.
 */
function servePost(autosaveAnswerGate: Promise<void>, autosaveStatus = 200): ServerState {
	const state: ServerState = {
		post: { ...storedPost, fields: { color: 'red' } },
		savedChanges: [],
		conflictCount: 0,
		autosaveCount: 0,
	}
	server.use(
		http.get('/api/types', () => HttpResponse.json({ items: [TYPE_WITH_FIELDS] })),
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(state.post)),
		http.post(`/api/content/${storedPost.id}/autosave`, async ({ request }) => {
			const { updated_at: version, ...autosavedValues } = (await request.json()) as Record<string, unknown>
			const target = version === state.post.updated_at ? 'post' : 'autosave'
			if (target === 'post') {
				state.post = { ...state.post, ...autosavedValues, updated_at: AUTOSAVED_AT }
			}
			state.autosaveCount += 1
			await autosaveAnswerGate
			return HttpResponse.json({ ...autosavedValues, target, saved_at: AUTOSAVED_AT }, { status: autosaveStatus })
		}),
		http.patch(`/api/content/${storedPost.id}`, async ({ request }) => {
			const { updated_at: version, fields, ...changes } = (await request.json()) as Record<string, unknown>
			if (version !== state.post.updated_at) {
				state.conflictCount += 1
				return HttpResponse.json({ error: 'stale update', code: 'content_stale_update' }, { status: 409 })
			}
			state.savedChanges.push({ ...changes, fields })
			state.post = {
				...state.post,
				...changes,
				fields: { ...(state.post.fields as object), ...(fields as object) },
				updated_at: SAVED_AT,
			}
			return HttpResponse.json(state.post)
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

/**
 * Lets the editor autosave and waits until the server stored the words.
 * @param state - The state of the fake server.
 */
async function startAutosave(state: ServerState) {
	await advanceClock(AUTOSAVE_INTERVAL)
	await waitFor(() => expect(state.autosaveCount).toBe(1))
}

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	vi.useFakeTimers({ shouldAdvanceTime: true })
})

afterEach(restoreRealTimers)

test.each([
	{ buttonName: 'Save draft', status: 'draft' },
	{ buttonName: 'Publish', status: 'published' },
])('stores the words with $buttonName after its own autosave changed the post', async ({ buttonName, status }) => {
	const answerGate = gate()
	const state = servePost(answerGate.held)
	renderAt(EDITOR_PATH)
	const titleBox = await screen.findByRole('textbox', { name: 'Title' })
	await userEvent.type(titleBox, '!')
	await startAutosave(state)
	await userEvent.type(titleBox, '?')
	await userEvent.click(screen.getByRole('button', { name: buttonName }))
	await waitFor(() => expect(state.conflictCount).toBe(1))

	answerGate.release()

	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.savedChanges).toEqual([
		expect.objectContaining({ title: 'Welcome to Gophenberg!?', status, fields: {} }),
	])
	expect(screen.queryByText(CONFLICT_MESSAGE)).not.toBeInTheDocument()
})

test('stores a field value changed back after its own autosave took the change', async () => {
	const answerGate = gate()
	const state = servePost(answerGate.held)
	renderAt(EDITOR_PATH)
	const colorBox = await screen.findByLabelText('Color')
	await userEvent.type(colorBox, 'dish')
	await startAutosave(state)
	await userEvent.clear(colorBox)
	await userEvent.type(colorBox, 'red')
	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), '!')
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))
	await waitFor(() => expect(state.conflictCount).toBe(1))

	answerGate.release()

	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.post.fields).toEqual({ color: 'red' })
})

test('says the post changed elsewhere when someone saved it after its own autosave', async () => {
	const answerGate = gate()
	const state = servePost(answerGate.held)
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await startAutosave(state)
	state.post = { ...state.post, title: 'Their title', updated_at: '2026-07-28T10:30:00Z' }
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))
	await waitFor(() => expect(state.conflictCount).toBe(1))

	answerGate.release()

	expect(await screen.findByText(CONFLICT_MESSAGE)).toBeInTheDocument()
	expect(state.conflictCount).toBe(1)
	expect(state.savedChanges).toEqual([])
})

test('says the post changed elsewhere when the answer of its own autosave is lost', async () => {
	const answerGate = gate()
	const state = servePost(answerGate.held, 500)
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await startAutosave(state)
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))
	await waitFor(() => expect(state.conflictCount).toBe(1))

	answerGate.release()

	expect(await screen.findByText(CONFLICT_MESSAGE)).toBeInTheDocument()
	expect(state.savedChanges).toEqual([])
})
