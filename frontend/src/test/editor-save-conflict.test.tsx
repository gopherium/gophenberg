// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { act, cleanup, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { gate } from './gate'
import { storedPost } from './postFixture'
import { adminUser, renderAt } from './render'
import { writeLimitIntoPage } from './siteSettings'
import { restoreRealTimers } from './timers'

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const AUTOSAVE_INTERVAL = 60000

const AUTOSAVED_AT = '2026-07-28T10:00:00Z'

const SAVED_AT = '2026-07-28T11:00:00Z'

const WRITE_LIMIT = 30000

const CONFLICT_MESSAGE = 'This post changed elsewhere. Reload before saving again.'

const RIVAL_CHANGES = { title: 'Their title', updated_at: '2026-07-28T10:30:00Z' }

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
	saveAnswerGate: Promise<void>
	conflictCount: number
	sentAutosaves: Record<string, unknown>[]
}

/**
 * Serves a draft of the signed-in author that takes saves and autosaves only over its newest version.
 * @param autosaveAnswerGate - What the server waits for between storing an autosave and answering it.
 * @param autosaveStatus - The status code an autosave is answered with.
 * @returns The state of the fake server, which a test may change.
 */
function servePost(autosaveAnswerGate: Promise<void>, autosaveStatus = 200): ServerState {
	const state: ServerState = {
		post: { ...storedPost, author_id: adminUser.id, fields: { color: 'red' } },
		savedChanges: [],
		saveAnswerGate: Promise.resolve(),
		conflictCount: 0,
		sentAutosaves: [],
	}
	server.use(
		http.get('/api/types', () => HttpResponse.json({ items: [TYPE_WITH_FIELDS] })),
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(state.post)),
		http.post(`/api/content/${storedPost.id}/autosave`, async ({ request }) => {
			const { updated_at: version, ...autosavedValues } = (await request.json()) as Record<string, unknown>
			const isOwnDraft = state.post.status === 'draft' && state.post.author_id === adminUser.id
			const target = isOwnDraft && version === state.post.updated_at ? 'post' : 'autosave'
			if (target === 'post') {
				state.post = { ...state.post, ...autosavedValues, updated_at: AUTOSAVED_AT }
			}
			state.sentAutosaves.push(autosavedValues)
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
			await state.saveAnswerGate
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
	await waitFor(() => expect(state.sentAutosaves).toHaveLength(1))
}

/**
 * Opens the post, changes its title and lets the editor autosave it.
 * @param state - The state of the fake server.
 */
async function autosaveTitle(state: ServerState) {
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await startAutosave(state)
}

/**
 * Presses a save button and waits until the server rejected the save for its old version.
 * @param state - The state of the fake server.
 * @param buttonName - The name of the button.
 */
async function pressSaveOverOldVersion(state: ServerState, buttonName: string) {
	await userEvent.click(screen.getByRole('button', { name: buttonName }))
	await waitFor(() => expect(state.conflictCount).toBe(1))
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
	await autosaveTitle(state)
	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), '?')
	await pressSaveOverOldVersion(state, buttonName)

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
	await pressSaveOverOldVersion(state, 'Save draft')

	answerGate.release()

	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.post.fields).toEqual({ color: 'red' })
})

test.each([
	{ cause: 'someone saved it after its own autosave', autosaveStatus: 200, rivalChanges: RIVAL_CHANGES },
	{ cause: 'the answer of its own autosave is lost', autosaveStatus: 500, rivalChanges: {} },
])('says the post changed elsewhere when $cause', async ({ autosaveStatus, rivalChanges }) => {
	const answerGate = gate()
	const state = servePost(answerGate.held, autosaveStatus)
	await autosaveTitle(state)
	state.post = { ...state.post, ...rivalChanges }
	await pressSaveOverOldVersion(state, 'Save draft')

	answerGate.release()

	expect(await screen.findByText(CONFLICT_MESSAGE)).toBeInTheDocument()
	expect(state.conflictCount).toBe(1)
	expect(state.savedChanges).toEqual([])
})

test.each([
	{ postName: 'a published post', postValues: { status: 'published' }, buttonName: 'Update' },
	{ postName: 'a draft of somebody else', postValues: { author_id: storedPost.author_id }, buttonName: 'Save draft' },
])('says at once that $postName changed elsewhere during an autosave', async ({ postValues, buttonName }) => {
	const answerGate = gate()
	const state = servePost(answerGate.held)
	state.post = { ...state.post, ...postValues }
	await autosaveTitle(state)
	state.post = { ...state.post, ...RIVAL_CHANGES }

	await pressSaveOverOldVersion(state, buttonName)

	expect(await screen.findByText(CONFLICT_MESSAGE)).toBeInTheDocument()
	answerGate.release()
	cleanup()
	await waitFor(() => expect(state.sentAutosaves).toHaveLength(2))
})

test('waits for its own autosave until the time limit of a write and still takes a later answer', async () => {
	writeLimitIntoPage(String(WRITE_LIMIT))
	const answerGate = gate()
	const state = servePost(answerGate.held)
	await autosaveTitle(state)
	await pressSaveOverOldVersion(state, 'Save draft')
	expect(screen.queryByText(CONFLICT_MESSAGE)).not.toBeInTheDocument()

	await advanceClock(WRITE_LIMIT)
	expect(await screen.findByText(CONFLICT_MESSAGE)).toBeInTheDocument()

	answerGate.release()
	expect(await screen.findByText('Saved')).toBeInTheDocument()
})

test('sends no other autosave after a minute while a save waits for an earlier one', async () => {
	writeLimitIntoPage(String(2 * AUTOSAVE_INTERVAL))
	const answerGate = gate()
	const state = servePost(answerGate.held)
	await autosaveTitle(state)
	await pressSaveOverOldVersion(state, 'Publish')

	await advanceClock(AUTOSAVE_INTERVAL)

	expect(state.sentAutosaves).toHaveLength(1)
	answerGate.release()
	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.savedChanges).toHaveLength(1)
})

test('sends no autosave while a save repeated after an earlier autosave is in flight', async () => {
	const autosaveAnswerGate = gate()
	const saveAnswerGate = gate()
	const state = servePost(autosaveAnswerGate.held)
	state.saveAnswerGate = saveAnswerGate.held
	await autosaveTitle(state)
	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), '?')
	await pressSaveOverOldVersion(state, 'Save draft')
	autosaveAnswerGate.release()
	await waitFor(() => expect(state.savedChanges).toHaveLength(1))

	await advanceClock(AUTOSAVE_INTERVAL)
	window.dispatchEvent(new Event('beforeunload'))
	saveAnswerGate.release()

	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.sentAutosaves).toHaveLength(1)
})

test('autosaves the newest words as the page closes while a save waits for an earlier autosave', async () => {
	const answerGate = gate()
	const state = servePost(answerGate.held)
	await autosaveTitle(state)
	await pressSaveOverOldVersion(state, 'Save draft')
	await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), '?')

	window.dispatchEvent(new Event('beforeunload'))

	await waitFor(() => expect(state.sentAutosaves).toHaveLength(2))
	expect(state.sentAutosaves[1]).toMatchObject({ title: 'Welcome to Gophenberg!?' })
	answerGate.release()
	expect(await screen.findByText('Unsaved changes')).toBeInTheDocument()
	expect(state.post).toMatchObject({ title: 'Welcome to Gophenberg!' })
})
