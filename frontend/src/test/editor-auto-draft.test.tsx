// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { setViewport } from '@gopherium/godmin/testing'
import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { gate } from './gate'
import { storedPost } from './postFixture'
import { adminUser, renderAt } from './render'
import { restoreRealTimers } from './timers'
import { warmPostsScreen } from './warm'

warmPostsScreen()

const EDITOR_PATH = `/content/post/${storedPost.id}/edit`

const AUTOSAVE_INTERVAL = 60000

const SAVED_AT = '2026-08-01T12:00:00Z'

const OTHER_ACCOUNT_ID = storedPost.author_id

/** A new post the signed-in account created and nobody saved yet. */
const autoDraft = {
	...storedPost,
	slug: 'untitled',
	title: '',
	content: '',
	status: 'auto-draft',
	author_id: adminUser.id,
}

/** What the fake server stores and which requests it received. */
interface ServerState {
	post: Record<string, unknown>
	savedChanges: Record<string, unknown>[]
	autosaveCount: number
	listRequestCount: number
	autosaveGate: Promise<void> | null
	autosaveAnswerGate: Promise<void> | null
}

/**
 * Stores an autosave the way the server does, beside the post when it holds new words the post cannot take.
 * @param state - The state of the fake server.
 * @param words - The title, the content and the excerpt of the autosave.
 * @returns The answer of the server.
 */
function storeAutosave(state: ServerState, words: Record<string, unknown>) {
	const { post } = state
	const hasNewWords = Object.keys(words).some((key) => words[key] !== post[key])
	const status = post.status === 'auto-draft' && hasNewWords ? 'draft' : post.status
	const isKeptInPost = !hasNewWords || (status === 'draft' && post.author_id === adminUser.id)
	const savedAt = hasNewWords ? SAVED_AT : post.updated_at
	state.post = isKeptInPost ? { ...post, ...words, status, updated_at: savedAt } : { ...post, status }
	return { target: isKeptInPost ? 'post' : 'autosave', status, content_id: post.id, ...words, saved_at: savedAt }
}

/**
 * Serves a post nobody saved yet, its saves, its autosaves and the list that leaves it out.
 * @param changes - The values the post holds instead of those of an empty new post.
 * @returns The state of the fake server, which a test may change.
 */
function serveAutoDraft(changes: Record<string, unknown> = {}): ServerState {
	const state: ServerState = {
		post: { ...autoDraft, ...changes },
		savedChanges: [],
		autosaveCount: 0,
		listRequestCount: 0,
		autosaveGate: null,
		autosaveAnswerGate: null,
	}
	server.use(
		http.get('/api/content', () => {
			state.listRequestCount += 1
			const items = state.post.status === 'auto-draft' ? [] : [state.post]
			return HttpResponse.json({ items, total: items.length })
		}),
		http.get(`/api/content/${autoDraft.id}`, () => HttpResponse.json(state.post)),
		http.patch(`/api/content/${autoDraft.id}`, async ({ request }) => {
			const sentChanges = (await request.json()) as Record<string, unknown>
			if (sentChanges.updated_at !== state.post.updated_at) {
				return HttpResponse.json({ error: 'the post changed elsewhere', code: 'content_conflict' }, { status: 409 })
			}
			state.savedChanges.push(sentChanges)
			state.post = { ...state.post, ...sentChanges, updated_at: SAVED_AT }
			return HttpResponse.json(state.post)
		}),
		http.post(`/api/content/${autoDraft.id}/autosave`, async ({ request }) => {
			const { title, content, excerpt } = (await request.json()) as Record<string, unknown>
			state.autosaveCount += 1
			await state.autosaveGate
			const answer = storeAutosave(state, { title, content, excerpt })
			await state.autosaveAnswerGate
			return HttpResponse.json(answer)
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

test('offers no Move to trash on a post nobody saved', async () => {
	serveAutoDraft()
	renderAt(EDITOR_PATH)

	expect(await screen.findByRole('textbox', { name: 'Slug' })).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Move to trash' })).not.toBeInTheDocument()
})

test.each([
	{ valuesDescription: 'no value', changes: {} },
	{ valuesDescription: 'only the default values of its fields', changes: { fields: { rating: 5 } } },
])(
	'shows no save state in the header of a post nobody saved that holds $valuesDescription, only a disabled Save draft',
	async ({ changes }) => {
		serveAutoDraft(changes)
		renderAt(EDITOR_PATH)

		expect(await screen.findByRole('button', { name: 'Save draft' })).toHaveAttribute('aria-disabled', 'true')
		expect(screen.queryByText('Saved')).not.toBeInTheDocument()
		expect(screen.queryByText('Unsaved changes')).not.toBeInTheDocument()
	},
)

test.each([{ width: 700 }, { width: 500 }])(
	'names the save button of a post nobody saved Save draft at $width pixels, disabled',
	async ({ width }) => {
		setViewport({ width })
		serveAutoDraft()
		renderAt(EDITOR_PATH)

		expect(await screen.findByRole('button', { name: 'Save draft' })).toHaveAttribute('aria-disabled', 'true')
		expect(screen.queryByRole('button', { name: 'Saved' })).not.toBeInTheDocument()
	},
)

test.each([
	{ part: 'title', words: { title: 'Opening hours' } },
	{ part: 'excerpt', words: { excerpt: 'When we open.' } },
	{ part: 'content', words: { content: '<!-- wp:paragraph -->\n<p>We open at nine.</p>\n<!-- /wp:paragraph -->' } },
])('saves a post nobody saved that was created with its $part as a draft, unchanged', async ({ words }) => {
	const state = serveAutoDraft(words)
	renderAt(EDITOR_PATH)
	const saveButton = await screen.findByRole('button', { name: 'Save draft' })
	expect(saveButton).not.toHaveAttribute('aria-disabled', 'true')
	expect(screen.queryByText('Saved')).not.toBeInTheDocument()

	await userEvent.click(saveButton)

	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.savedChanges).toEqual([expect.objectContaining({ ...words, status: 'draft' })])
	expect(saveButton).toHaveAttribute('aria-disabled', 'true')
})

test('turns a post nobody saved into a draft with its first save', async () => {
	const state = serveAutoDraft()
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'First words')
	expect(screen.getByText('Unsaved changes')).toBeInTheDocument()

	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

	expect(await screen.findByRole('button', { name: 'Move to trash' })).toBeInTheDocument()
	expect(screen.getByText('Saved')).toBeInTheDocument()
	expect(state.savedChanges).toEqual([expect.objectContaining({ title: 'First words', status: 'draft' })])
})

test.each([{ autosaveCount: 0 }, { autosaveCount: 1 }])(
	'saves a post nobody saved with the status its author chose after $autosaveCount autosaves',
	async ({ autosaveCount }) => {
		const state = serveAutoDraft()
		renderAt(EDITOR_PATH)
		await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'First words')
		const statusSelect = screen.getByRole('combobox', { name: 'Status' })
		await userEvent.click(statusSelect)
		await userEvent.click(await screen.findByRole('option', { name: 'Pending' }))
		await advanceClock(autosaveCount * AUTOSAVE_INTERVAL)
		await waitFor(() => expect(state.autosaveCount).toBe(autosaveCount))

		await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))

		expect(await screen.findByText('Saved')).toBeInTheDocument()
		expect(state.savedChanges).toEqual([expect.objectContaining({ title: 'First words', status: 'pending' })])
		expect(statusSelect).toHaveTextContent('Pending')
	},
)

test.each([
	{ target: 'post', authorId: adminUser.id, headerText: 'Saved' },
	{ target: 'autosave', authorId: OTHER_ACCOUNT_ID, headerText: 'Unsaved changes' },
])(
	'turns a post nobody saved into a draft with an autosave the server keeps in the $target',
	async ({ authorId, headerText }) => {
		serveAutoDraft({ author_id: authorId })
		renderAt(EDITOR_PATH)
		await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'First words')

		await advanceClock(AUTOSAVE_INTERVAL)

		expect(await screen.findByRole('button', { name: 'Move to trash' })).toBeInTheDocument()
		expect(screen.getByText(headerText)).toBeInTheDocument()
	},
)

test.each([
	{ target: 'post', authorId: adminUser.id },
	{ target: 'autosave', authorId: OTHER_ACCOUNT_ID },
])(
	'saves a post nobody saved as a draft after an autosave the server keeps in the $target',
	async ({ authorId }) => {
		const state = serveAutoDraft({ author_id: authorId })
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

test('offers no Move to trash while an autosave leaves the post one nobody saved', async () => {
	const state = serveAutoDraft()
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Slug' }), '-two')

	await advanceClock(AUTOSAVE_INTERVAL)

	await waitFor(() => expect(state.autosaveCount).toBe(1))
	await advanceClock(100)
	expect(screen.queryByRole('button', { name: 'Move to trash' })).not.toBeInTheDocument()
})

test.each(['Save draft', 'Publish'])(
	'keeps what %s stored when an autosave without new words answers after it, and saves again',
	async (buttonName) => {
		const state = serveAutoDraft()
		const answerGate = gate()
		state.autosaveAnswerGate = answerGate.held
		renderAt(EDITOR_PATH)
		await userEvent.type(await screen.findByRole('textbox', { name: 'Slug' }), '-two')
		await advanceClock(AUTOSAVE_INTERVAL)
		await waitFor(() => expect(state.autosaveCount).toBe(1))
		await userEvent.click(screen.getByRole('button', { name: buttonName }))
		expect(await screen.findByRole('button', { name: 'Move to trash' })).toBeInTheDocument()

		answerGate.release()

		await advanceClock(100)
		expect(screen.getByRole('button', { name: 'Move to trash' })).toBeInTheDocument()
		expect(screen.getByText('Saved')).toBeInTheDocument()
		await userEvent.type(screen.getByRole('textbox', { name: 'Title' }), 'First words')
		await userEvent.click(screen.getByRole('button', { name: /^(Save draft|Update)$/ }))
		expect(await screen.findByText('Saved')).toBeInTheDocument()
		expect(state.savedChanges).toHaveLength(2)
	},
)

test.each([
	{ target: 'post', authorId: adminUser.id },
	{ target: 'autosave', authorId: OTHER_ACCOUNT_ID },
])(
	'lists the post an author left once the server kept its words in the $target',
	async ({ authorId }) => {
		const state = serveAutoDraft({ author_id: authorId })
		const autosaveGate = gate()
		state.autosaveGate = autosaveGate.held
		renderAt(EDITOR_PATH)
		await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), 'First words')

		await userEvent.click(screen.getByRole('link', { name: 'Back to posts' }))
		expect(await screen.findByText('No items yet')).toBeInTheDocument()
		autosaveGate.release()

		expect(await screen.findByRole('table')).toBeInTheDocument()
	},
)

test('opens a new post again without the words the server kept beside it, and saves it', async () => {
	const state = serveAutoDraft({ author_id: OTHER_ACCOUNT_ID })
	renderAt(EDITOR_PATH)
	const title = await screen.findByRole('textbox', { name: 'Title' })
	await userEvent.type(title, 'First words')
	await advanceClock(AUTOSAVE_INTERVAL)
	expect(await screen.findByRole('button', { name: 'Move to trash' })).toBeInTheDocument()
	await userEvent.clear(title)
	await userEvent.click(screen.getByRole('link', { name: 'Back to posts' }))

	await userEvent.click(await screen.findByRole('link', { name: '(no title)' }))

	const reopenedTitle = await screen.findByRole('textbox', { name: 'Title' })
	expect(reopenedTitle).toHaveValue('')
	await userEvent.type(reopenedTitle, 'Second words')
	await userEvent.click(screen.getByRole('button', { name: 'Save draft' }))
	expect(await screen.findByText('Saved')).toBeInTheDocument()
	expect(state.savedChanges).toEqual([expect.objectContaining({ title: 'Second words' })])
})

test('reads the list once when the server keeps the words beside a published post', async () => {
	const state = serveAutoDraft({ ...storedPost, status: 'published' })
	const autosaveGate = gate()
	state.autosaveGate = autosaveGate.held
	renderAt(EDITOR_PATH)
	await userEvent.type(await screen.findByRole('textbox', { name: 'Title' }), '!')
	await userEvent.click(screen.getByRole('link', { name: 'Back to posts' }))
	expect(await screen.findByText(storedPost.title)).toBeInTheDocument()

	autosaveGate.release()

	await advanceClock(100)
	expect(state.autosaveCount).toBe(1)
	expect(state.listRequestCount).toBe(1)
})

test('sends no autosave of a post nobody saved while its author changes nothing', async () => {
	const state = serveAutoDraft()
	renderAt(EDITOR_PATH)
	expect(await screen.findByRole('textbox', { name: 'Title' })).toHaveValue('')

	await advanceClock(AUTOSAVE_INTERVAL)

	expect(state.autosaveCount).toBe(0)
})

test('sends nothing when the author leaves a post nobody saved as it is', async () => {
	const state = serveAutoDraft()
	renderAt(EDITOR_PATH)

	await userEvent.click(await screen.findByRole('link', { name: 'Back to posts' }))

	expect(await screen.findByText('No items yet')).toBeInTheDocument()
	expect(state.autosaveCount).toBe(0)
})
