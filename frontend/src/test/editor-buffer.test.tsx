// SPDX-License-Identifier: Apache-2.0

import { parse, registerCuratedBlocks } from '@gophenberg/frontend-sdk/editor'
import type { Block } from '@gophenberg/frontend-sdk/editor'
import { QueryClientProvider, QueryClient } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import { beforeAll, expect, test, vi } from 'vitest'

import { AdminToaster } from '../toasts'
import { useEditorBuffer } from '../content/useEditorBuffer'
import { storedPost } from './postFixture'

beforeAll(() => {
	registerCuratedBlocks()
}, 120000)

/**
 * Returns a buffer held over the stored fixture.
 * @param content - The markup the post is stored with.
 * @returns The rendered hook result.
 */
function renderBuffer(content: string = storedPost.content) {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	return renderHook(() => useEditorBuffer(storedPost.id, { ...storedPost, content, publishedAt: null } as never), {
		wrapper: ({ children }) => (
			<QueryClientProvider client={client}>
				<AdminToaster>{children}</AdminToaster>
			</QueryClientProvider>
		),
	})
}

/**
 * Holds every write open until the test answers it, so a save can be read mid-flight.
 * @returns The callbacks answering the writes, in the order they were made.
 */
function holdSaves() {
	const answering: Array<(body: unknown) => void> = []
	vi.stubGlobal('fetch', (_url: string, init?: { method?: string }) => {
		if ((init?.method ?? 'GET') !== 'PATCH') {
			return Promise.resolve(new Response('{}', { status: 200 }))
		}
		return new Promise<Response>((resolve) => {
			answering.push((body) => resolve(new Response(JSON.stringify(body), { status: 200 })))
		})
	})
	return answering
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
	const { result } = renderBuffer('<!-- wp:paragraph --><p>Tight</p><!-- /wp:paragraph -->')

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

test('keeps an edit made while a save was still running', async () => {
	const answering = holdSaves()
	const { result } = renderBuffer()

	act(() => result.current.setExcerpt('Words sent with the save.'))
	await act(async () => {
		result.current.save()
		await Promise.resolve()
	})
	expect(answering).toHaveLength(1)

	act(() => result.current.setExcerpt('Typed while the save ran.'))
	await act(async () => {
		answering[0]?.({
			...storedPost,
			excerpt: 'Words sent with the save.',
			slug: 'welcome-2',
			updated_at: '2026-07-28T09:05:00Z',
		})
		await Promise.resolve()
	})

	expect(result.current.excerpt).toBe('Typed while the save ran.')
	expect(result.current.slug).toBe('welcome-2')
	vi.unstubAllGlobals()
})

test('keeps a field cleared back to its stored value while a save was still running', async () => {
	const answering = holdSaves()
	const { result } = renderBuffer()

	act(() => result.current.setExcerpt('Words sent with the save.'))
	await act(async () => {
		result.current.save()
		await Promise.resolve()
	})

	act(() => result.current.setExcerpt(''))
	await act(async () => {
		answering[0]?.({
			...storedPost,
			excerpt: 'Words sent with the save.',
			updated_at: '2026-07-28T09:05:00Z',
		})
		await Promise.resolve()
	})

	expect(result.current.excerpt).toBe('')
	expect(result.current.dirty).toBe(true)
	vi.unstubAllGlobals()
})

test('keeps a parent page picked while a save was still running', async () => {
	const answering = holdSaves()
	const { result } = renderBuffer()

	await act(async () => {
		result.current.save()
		await Promise.resolve()
	})

	act(() => result.current.setParentId('019fb000-0000-7000-8000-0000000000aa'))
	await act(async () => {
		answering[0]?.({
			...storedPost,
			parent_id: null,
			updated_at: '2026-07-28T09:05:00Z',
		})
		await Promise.resolve()
	})

	expect(result.current.parentId).toBe('019fb000-0000-7000-8000-0000000000aa')
	vi.unstubAllGlobals()
})
