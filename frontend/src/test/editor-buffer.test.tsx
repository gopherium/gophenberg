// SPDX-License-Identifier: Apache-2.0

import { parse, registerCuratedBlocks } from '@gophenberg/frontend-sdk/editor'
import type { Block } from '@gophenberg/frontend-sdk/editor'
import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { QueryClientProvider, QueryClient } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeAll, expect, test } from 'vitest'

import type { PostDetail } from '../content/api'
import { AdminToaster } from '../toasts'
import { useEditorBuffer } from '../content/useEditorBuffer'
import type { EditorBuffer } from '../content/useEditorBuffer'
import { gate } from './gate'
import { storedPost } from './postFixture'

beforeAll(() => {
	registerCuratedBlocks()
}, 120000)

/**
 * Renders a buffer over the stored fixture.
 * @param storedValues - The values the post is stored with instead of the fixture's.
 * @returns The rendered hook result.
 */
function renderBuffer(storedValues: Partial<PostDetail> = {}) {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	const post = { ...storedPost, parentId: null, publishedAt: null, ...storedValues } as never
	return renderHook(() => useEditorBuffer(storedPost.id, post), {
		wrapper: ({ children }) => (
			<QueryClientProvider client={client}>
				<AdminToaster>{children}</AdminToaster>
			</QueryClientProvider>
		),
	})
}

/**
 * Saves or publishes a buffer and waits until the server's answer has landed.
 * @param result - The rendered buffer.
 * @param action - The buffer's action that starts the write.
 * @param answeredValues - The values the server answers with instead of the fixture's.
 * @param editDuringWrite - The edit made while the write runs, when the test needs one.
 * @returns The changes the write sent.
 */
async function runWrite(
	result: { current: EditorBuffer },
	action: 'save' | 'publish',
	answeredValues: Record<string, unknown>,
	editDuringWrite?: (buffer: EditorBuffer) => void,
): Promise<unknown> {
	const answerGate = gate()
	let sentChanges: unknown
	server.use(
		http.patch(`/api/content/${storedPost.id}`, async ({ request }) => {
			sentChanges = await request.json()
			await answerGate.held
			return HttpResponse.json({ ...storedPost, updated_at: '2026-07-28T09:05:00Z', ...answeredValues })
		}),
	)
	act(() => result.current[action]())
	await waitFor(() => expect(result.current.saving).toBe(true))
	act(() => editDuringWrite?.(result.current))
	answerGate.release()
	await waitFor(() => expect(result.current.saving).toBe(false))
	return sentChanges
}

/**
 * Returns blocks carrying the given paragraph text.
 * @param text - The words the paragraph holds.
 * @returns The parsed blocks.
 */
function paragraph(text: string): Block[] {
	return parse(`<!-- wp:paragraph -->\n<p>${text}</p>\n<!-- /wp:paragraph -->`)
}

test('opens with no history to walk', () => {
	const { result } = renderBuffer()

	expect(result.current.hasUndo).toBe(false)
	expect(result.current.hasRedo).toBe(false)
})

test('opens a post whose markup does not round trip with nothing to save', () => {
	const { result } = renderBuffer({ content: '<!-- wp:paragraph --><p>Tight</p><!-- /wp:paragraph -->' })

	expect(result.current.dirty).toBe(false)
})

test('records a committed change as a step it can walk back', () => {
	const { result } = renderBuffer()

	act(() => result.current.onChange(paragraph('Committed words.')))

	expect(result.current.hasUndo).toBe(true)
	expect(result.current.dirty).toBe(true)
})

test('walks a committed change back and forward again', () => {
	const { result } = renderBuffer()
	act(() => result.current.onChange(paragraph('Committed words.')))

	act(() => result.current.undo())

	expect(result.current.dirty).toBe(false)
	expect(result.current.hasRedo).toBe(true)
	act(() => result.current.redo())
	expect(result.current.dirty).toBe(true)
})

test('keeps typing out of the history until it is committed', () => {
	const { result } = renderBuffer()

	act(() => result.current.onInput(paragraph('Typed words.')))

	expect(result.current.dirty).toBe(true)
	expect(result.current.hasUndo).toBe(false)
})

test('keeps an excerpt typed while a save runs and shows the slug the server changed', async () => {
	const { result } = renderBuffer()
	act(() => result.current.setExcerpt('Words sent with the save.'))

	await runWrite(result, 'save', { excerpt: 'Words sent with the save.', slug: 'welcome-2' }, (buffer) =>
		buffer.setExcerpt('Typed while the save ran.'),
	)

	expect(result.current.excerpt).toBe('Typed while the save ran.')
	expect(result.current.slug).toBe('welcome-2')
	expect(result.current.dirty).toBe(true)
})

test('keeps an excerpt cleared back to its stored value while a save runs', async () => {
	const { result } = renderBuffer()
	act(() => result.current.setExcerpt('Words sent with the save.'))

	await runWrite(result, 'save', { excerpt: 'Words sent with the save.' }, (buffer) => buffer.setExcerpt(''))

	expect(result.current.excerpt).toBe('')
	expect(result.current.dirty).toBe(true)
})

test('keeps a parent page picked while a save runs', async () => {
	const { result } = renderBuffer()

	await runWrite(result, 'save', { parent_id: null }, (buffer) =>
		buffer.setParentId('019fb000-0000-7000-8000-0000000000aa'),
	)

	expect(result.current.parentId).toBe('019fb000-0000-7000-8000-0000000000aa')
	expect(result.current.dirty).toBe(true)
})
