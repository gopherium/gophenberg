// SPDX-License-Identifier: Apache-2.0

import { parse, registerCuratedBlocks } from '@gophenberg/frontend-sdk/editor'
import type { Block } from '@gophenberg/frontend-sdk/editor'
import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { QueryClientProvider, QueryClient } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeAll, expect, onTestFinished, test, vi } from 'vitest'

import type { PostDetail } from '../content/api'
import { AdminToaster } from '../toasts'
import type { ContentField } from '../content/types'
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
 * @param declaredFields - The fields the post's type declares.
 * @returns The rendered hook result.
 */
function renderBuffer(storedValues: Partial<PostDetail> = {}, declaredFields: ContentField[] = []) {
	const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
	const post = { ...storedPost, parentId: null, publishedAt: null, ...storedValues } as never
	return renderHook(() => useEditorBuffer(storedPost.id, post, declaredFields), {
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
	await waitFor(() => expect(result.current.isSaving).toBe(true))
	act(() => editDuringWrite?.(result.current))
	answerGate.release()
	await waitFor(() => expect(result.current.isSaving).toBe(false))
	return sentChanges
}

/**
 * Returns a field as a content type declares it.
 * @param key - The key its value is stored under.
 * @param kind - The kind of value it holds.
 * @param settings - The settings it carries.
 * @returns The field.
 */
function declaredField(key: string, kind: string, settings: Record<string, unknown> = {}): ContentField {
	return { key, label: key, kind, relatesTo: '', many: false, required: false, settings, fields: [], updatedAt: '' }
}

/** The fields of a type that shows its sale note only while the post is on sale. */
const saleFields = [
	declaredField('on-sale', 'boolean'),
	declaredField('sale-note', 'text', { conditions: [[{ source: 'on-sale', operator: '==', value: 'true' }]] }),
]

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

	expect(result.current.isDirty).toBe(false)
})

test('counts one empty paragraph in an empty post as no change', () => {
	const { result } = renderBuffer({ content: '' })

	act(() => result.current.onChange(paragraph('')))

	expect(result.current.isDirty).toBe(false)
	expect(result.current.content).toBe('')
})

test('opens a post stored as one empty paragraph with nothing to save', () => {
	const { result } = renderBuffer({ content: '<!-- wp:paragraph -->\n<p></p>\n<!-- /wp:paragraph -->' })

	expect(result.current.isDirty).toBe(false)
})

test('keeps the words of a broken paragraph when a save changes only the title', async () => {
	const consoleErrorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
	onTestFinished(() => consoleErrorSpy.mockRestore())
	const brokenParagraph ='<!-- wp:paragraph -->\n<p><p>Imported words</p></p>\n<!-- /wp:paragraph -->'
	const { result } = renderBuffer({ content: brokenParagraph })
	expect(result.current.isDirty).toBe(false)
	act(() => result.current.setTitle('A new title'))

	const sentChanges = await runWrite(result, 'save', { title: 'A new title', content: brokenParagraph })

	expect(sentChanges).toMatchObject({ title: 'A new title', content: brokenParagraph })
	expect(result.current.isDirty).toBe(false)
})

test('records a committed change as a step it can walk back', () => {
	const { result } = renderBuffer()

	act(() => result.current.onChange(paragraph('Committed words.')))

	expect(result.current.hasUndo).toBe(true)
	expect(result.current.isDirty).toBe(true)
})

test('walks a committed change back and forward again', () => {
	const { result } = renderBuffer()
	act(() => result.current.onChange(paragraph('Committed words.')))

	act(() => result.current.undo())

	expect(result.current.isDirty).toBe(false)
	expect(result.current.hasRedo).toBe(true)
	act(() => result.current.redo())
	expect(result.current.isDirty).toBe(true)
})

test('keeps typing out of the history until it is committed', () => {
	const { result } = renderBuffer()

	act(() => result.current.onInput(paragraph('Typed words.')))

	expect(result.current.isDirty).toBe(true)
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
	expect(result.current.isDirty).toBe(true)
})

test('keeps an excerpt cleared back to its stored value while a save runs', async () => {
	const { result } = renderBuffer()
	act(() => result.current.setExcerpt('Words sent with the save.'))

	await runWrite(result, 'save', { excerpt: 'Words sent with the save.' }, (buffer) => buffer.setExcerpt(''))

	expect(result.current.excerpt).toBe('')
	expect(result.current.isDirty).toBe(true)
})

test('keeps a parent page picked while a save runs', async () => {
	const { result } = renderBuffer()

	await runWrite(result, 'save', { parent_id: null }, (buffer) =>
		buffer.setParentId('019fb000-0000-7000-8000-0000000000aa'),
	)

	expect(result.current.parentId).toBe('019fb000-0000-7000-8000-0000000000aa')
	expect(result.current.isDirty).toBe(true)
})

test('takes the excerpt and the parent page from the answer when neither changed while the save ran', async () => {
	const { result } = renderBuffer()
	const answeredParentId = '019fb000-0000-7000-8000-0000000000aa'

	await runWrite(result, 'save', { excerpt: 'Words the server stored.', parent_id: answeredParentId })

	expect(result.current.excerpt).toBe('Words the server stored.')
	expect(result.current.parentId).toBe(answeredParentId)
	expect(result.current.isDirty).toBe(false)
})

test('keeps a slug typed while a save runs', async () => {
	const { result } = renderBuffer()

	await runWrite(result, 'save', { slug: 'welcome-2' }, (buffer) => buffer.setSlug('typed-while-saving'))

	expect(result.current.slug).toBe('typed-while-saving')
	expect(result.current.isDirty).toBe(true)
})

test('keeps the word untitled typed as the slug while a publish names the post after its title', async () => {
	const { result } = renderBuffer({ title: 'Summer opening hours', slug: 'untitled' })

	await runWrite(result, 'publish', { slug: 'summer-opening-hours', status: 'published' }, (buffer) =>
		buffer.setSlug('untitled'),
	)

	expect(result.current.slug).toBe('untitled')
	expect(result.current.isDirty).toBe(true)
})

test('keeps a status picked while a publish runs', async () => {
	const { result } = renderBuffer()

	await runWrite(result, 'publish', { status: 'published' }, (buffer) => buffer.setStatus('private'))

	expect(result.current.status).toBe('private')
	expect(result.current.savedStatus).toBe('published')
	expect(result.current.isDirty).toBe(true)
})

test.each([['save', 'pending'], ['publish', 'published']] as const)(
	'keeps every panel value changed back to its stored one while a %s runs',
	async (action, answeredStatus) => {
		const { result } = renderBuffer({ fields: { color: 'red' } })
		const { slug, parentId, excerpt, status, fields } = result.current
		const sentParentId = '019fb000-0000-7000-8000-0000000000aa'
		act(() => {
			result.current.setSlug('sent-slug')
			result.current.setParentId(sentParentId)
			result.current.setExcerpt('Words sent with the save.')
			result.current.setStatus('pending')
			result.current.setFields({ color: 'blue' })
		})
		const answeredValues = {
			slug: 'sent-slug',
			parent_id: sentParentId,
			excerpt: 'Words sent with the save.',
			status: answeredStatus,
			fields: { color: 'blue' },
		}

		await runWrite(result, action, answeredValues, (buffer) => {
			buffer.setSlug(slug)
			buffer.setParentId(parentId)
			buffer.setExcerpt(excerpt)
			buffer.setStatus(status)
			buffer.setFields(fields)
		})

		expect(result.current).toMatchObject({ slug, parentId, excerpt, status, fields, savedStatus: answeredStatus })
		expect(result.current.isDirty).toBe(true)
	},
)

test('sends the published status when a post is saved after its publish', async () => {
	const { result } = renderBuffer()
	await runWrite(result, 'publish', { status: 'published' })
	act(() => result.current.setTitle('Welcome back'))

	const sentChanges = await runWrite(result, 'save', { status: 'published', title: 'Welcome back' })

	expect(sentChanges).toHaveProperty('status', 'published')
	expect(result.current.isDirty).toBe(false)
})

test('keeps a custom field changed while a save runs and takes the others from the answer', async () => {
	const { result } = renderBuffer({ fields: { color: 'red', size: 'M' } })
	act(() => result.current.setFields({ color: ' blue ', size: 'M' }))

	await runWrite(result, 'save', { fields: { color: 'blue', size: 'M' } }, (buffer) =>
		buffer.setFields({ ...buffer.fields, size: 'L' }),
	)

	expect(result.current.fields).toEqual({ color: 'blue', size: 'L' })
	expect(result.current.isDirty).toBe(true)
})

test('leaves nothing to save once the answer drops a cleared custom field', async () => {
	const { result } = renderBuffer({ fields: { color: 'red' } })
	act(() => result.current.setFields({ color: null }))

	await runWrite(result, 'save', { fields: {} })

	expect(result.current.fields).toEqual({})
	expect(result.current.isDirty).toBe(false)
})

test('leaves nothing to save after a save that left out a custom field its conditions hide', async () => {
	const answeredFields = { 'on-sale': false, 'sale-note': 'Half price.' }
	const { result } = renderBuffer({ fields: { 'on-sale': true, 'sale-note': 'Half price.' } }, saleFields)
	act(() => result.current.setFields({ 'on-sale': false, 'sale-note': 'Typed before the sale ended.' }))

	const sentChanges = await runWrite(result, 'save', { fields: answeredFields })

	expect(sentChanges).toHaveProperty('fields', { 'on-sale': false })
	expect(result.current.fields).toEqual(answeredFields)
	expect(result.current.isDirty).toBe(false)
})

test('takes from the answer a custom field typed while a save runs and hidden again before it ends', async () => {
	const storedFields = { 'on-sale': false, 'sale-note': 'Half price.' }
	const { result } = renderBuffer({ fields: storedFields }, saleFields)

	await runWrite(result, 'save', { fields: storedFields }, (buffer) => {
		buffer.setFields({ 'on-sale': true, 'sale-note': 'Typed while the save ran.' })
		buffer.setFields({ 'on-sale': false, 'sale-note': 'Typed while the save ran.' })
	})

	expect(result.current.fields).toEqual(storedFields)
	expect(result.current.isDirty).toBe(false)
})

test('keeps a custom field typed while a save runs when its conditions still show it', async () => {
	const storedFields = { 'on-sale': false, 'sale-note': 'Half price.' }
	const typedFields = { 'on-sale': true, 'sale-note': 'Typed while the save ran.' }
	const { result } = renderBuffer({ fields: storedFields }, saleFields)

	await runWrite(result, 'save', { fields: storedFields }, (buffer) => buffer.setFields(typedFields))

	expect(result.current.fields).toEqual(typedFields)
	expect(result.current.isDirty).toBe(true)
})

test('keeps a custom field typed while a save runs under a field that was hidden when the save started', async () => {
	const typedFields = { 'on-sale': true, 'has-end-day': true, 'end-day': 'Sunday' }
	const { result } = renderBuffer({ fields: { 'on-sale': false } }, [
		declaredField('on-sale', 'boolean'),
		declaredField('has-end-day', 'boolean', { conditions: [[{ source: 'on-sale', operator: '==', value: 'true' }]] }),
		declaredField('end-day', 'text', { conditions: [[{ source: 'has-end-day', operator: '==', value: 'true' }]] }),
	])
	act(() => result.current.setFields({ 'on-sale': false, 'has-end-day': true }))

	await runWrite(result, 'save', { fields: { 'on-sale': false } }, (buffer) => buffer.setFields(typedFields))

	expect(result.current.fields).toEqual(typedFields)
	expect(result.current.isDirty).toBe(true)
})

test.each(['70 percent off.', null])(
	'keeps the value %s of a custom field hidden when a save starts and shown again while it runs',
	async (saleNote) => {
		const { result } = renderBuffer({ fields: { 'on-sale': true, 'sale-note': 'Half price.' } }, saleFields)
		act(() => result.current.setFields({ 'on-sale': false, 'sale-note': saleNote }))

		await runWrite(result, 'save', { fields: { 'on-sale': false, 'sale-note': 'Half price.' } }, (buffer) =>
			buffer.setFields({ ...buffer.fields, 'on-sale': true }),
		)

		expect(result.current.fields).toEqual({ 'on-sale': true, 'sale-note': saleNote })
		const sentChanges = await runWrite(result, 'save', { fields: { 'on-sale': true } })
		expect(sentChanges).toHaveProperty('fields', { 'on-sale': true, 'sale-note': saleNote })
	},
)

test('leaves nothing to save when a section is changed and changed back while a save runs', async () => {
	const { result } = renderBuffer({ fields: { hero: { heading: 'Welcome' } } })

	await runWrite(result, 'save', { fields: { hero: { heading: 'Welcome' } } }, (buffer) => {
		buffer.setFields({ hero: { heading: 'Welcome back' } })
		buffer.setFields({ hero: { heading: 'Welcome' } })
	})

	expect(result.current.isDirty).toBe(false)
})

test('leaves nothing to save once an autosave stores a post that holds a section', () => {
	const { result } = renderBuffer({ fields: { hero: { heading: 'Welcome' } } })
	act(() => result.current.setTitle('Welcome back'))
	expect(result.current.isDirty).toBe(true)

	act(() =>
		result.current.adoptAutosave({
			title: 'Welcome back',
			content: result.current.content,
			excerpt: result.current.excerpt,
			fields: { hero: { heading: 'Welcome' } },
			savedAt: '2026-07-28T09:05:00Z',
		}),
	)

	expect(result.current.isDirty).toBe(false)
})
