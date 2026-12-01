// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { expect, test } from 'vitest'

import {
	createType,
	deleteType,
	holdsFields,
	holdsRows,
	keyOfLabel,
	kindsInside,
	listTypes,
	pickedKind,
	pickedLabel,
	updateType,
} from '../content/types'

/**
 * Returns a field as the registry stores it, of the given kind.
 * @param kind - The kind stored.
 * @param settings - The settings stored with it.
 * @param many - Whether the field holds many values.
 * @returns The stored field's kind, many flag and settings.
 */
function storedAs(kind: string, settings: Record<string, unknown> = {}, many = false) {
	return { kind, many, settings }
}

test('reduces a label to the key it declares', () => {
	expect(keyOfLabel('Sold On')).toBe('sold-on')
	expect(keyOfLabel('  Colour!  ')).toBe('colour')
	expect(keyOfLabel('Sold - On')).toBe('sold-on')
	expect(keyOfLabel('Cafés')).toBe('cafes')
	expect(keyOfLabel('Café Ærø Straße')).toBe('cafe-aero-strasse')
	expect(keyOfLabel('Łódź Œuvre')).toBe('lodz-oeuvre')
	expect(keyOfLabel("Été d'été")).toBe('ete-dete')
	expect(keyOfLabel('Été d’été')).toBe('ete-dete')
	expect(keyOfLabel('Tea☕Time')).toBe('tea-time')
})

test('names a stored field by the picker entry it was made from', () => {
	expect(pickedLabel(storedAs('text', { variant: 'email', maxlength: 80 }))).toBe('Email')
	expect(pickedLabel(storedAs('choice', { presentation: 'radio', choices: [] }))).toBe('Radio group')
	expect(pickedLabel(storedAs('choice', { presentation: 'checkbox', multiple: true }))).toBe('Checkbox group')
	expect(pickedLabel(storedAs('number', { presentation: 'range', step: 5 }))).toBe('Range')
	expect(pickedLabel(storedAs('media', {}, true))).toBe('Gallery')
})

test('names a stored field the picker made no variant of by its stored kind', () => {
	expect(pickedLabel(storedAs('text'))).toBe('Text')
	expect(pickedLabel(storedAs('media'))).toBe('Media')
	expect(pickedLabel(storedAs('relation', {}, true))).toBe('Relation')
	expect(pickedLabel(storedAs('flexible'))).toBe('Flexible content')
	expect(pickedLabel(storedAs('layout'))).toBe('Layout')
	expect(pickedLabel(storedAs('backlinks'))).toBe('Linked from')
})

test('names a choice field by how it shows its choices, whether it holds one value or many', () => {
	expect(pickedLabel(storedAs('choice', { presentation: 'checkbox' }))).toBe('Checkbox group')
	expect(pickedLabel(storedAs('choice', { presentation: 'checkbox', multiple: false }))).toBe('Checkbox group')
	expect(pickedLabel(storedAs('choice', { presentation: 'select', multiple: true }))).toBe('Select')
})

test('names a stored field the picker has no entry for by the kind itself', () => {
	expect(pickedLabel(storedAs('choice'))).toBe('Choice')
	expect(pickedLabel(storedAs('choice', { multiple: true }))).toBe('Choice')
	expect(pickedLabel(storedAs('sundial'))).toBe('sundial')
})

test('offers a picker entry for every presentation a field starts as', () => {
	expect(kindsInside().map((held) => held.value)).toEqual([
		'text',
		'textarea',
		'email',
		'url',
		'number',
		'range',
		'boolean',
		'date',
		'select',
		'radio',
		'checkboxes',
		'buttons',
		'media',
		'gallery',
		'relation',
		'backlinks',
		'link',
		'color',
		'section',
		'repeater',
		'flexible',
	])
})

test('names the link kind and reads a color as a text variant', () => {
	expect(pickedLabel(storedAs('link'))).toBe('Link')
	expect(pickedLabel(storedAs('text', { variant: 'color' }))).toBe('Color')
	expect(pickedKind('link')).toEqual({ kind: 'link', many: false })
	expect(pickedKind('color')).toEqual({ kind: 'text', many: false, settings: { variant: 'color' } })
})

test('offers a layout and nothing else inside a flexible content field', () => {
	expect(kindsInside('flexible').map((held) => held.value)).toEqual(['layout'])
})

test('offers no linked from field inside a container', () => {
	expect(kindsInside('repeater').map((held) => held.value)).not.toContain('backlinks')
})

test('names the kinds that declare fields inside them', () => {
	expect(['section', 'repeater', 'flexible', 'layout'].every(holdsFields)).toBe(true)
	expect(holdsFields('text')).toBe(false)
})

test('names the kinds whose settings bound a row count', () => {
	expect(['repeater', 'flexible', 'layout'].every(holdsRows)).toBe(true)
	expect(holdsRows('section')).toBe(false)
})

test('maps a picker entry to the kind and the settings it starts with', () => {
	expect(pickedKind('radio')).toEqual({
		kind: 'choice',
		many: false,
		settings: { presentation: 'radio' },
	})
	expect(pickedKind('checkboxes')).toEqual({
		kind: 'choice',
		many: false,
		settings: { presentation: 'checkbox', multiple: true },
	})
	expect(pickedKind('email')).toEqual({
		kind: 'text',
		many: false,
		settings: { variant: 'email' },
	})
	expect(pickedKind('range')).toEqual({
		kind: 'number',
		many: false,
		settings: { presentation: 'range' },
	})
	expect(pickedKind('section')).toEqual({ kind: 'section', many: false })
	expect(pickedKind('repeater')).toEqual({ kind: 'repeater', many: false })
	expect(pickedKind('gallery')).toEqual({ kind: 'media', many: true })
	expect(pickedKind('text')).toEqual({ kind: 'text', many: false })
	expect(pickedKind('relation')).toEqual({ kind: 'relation', many: false })
})

const POST_ROW = {
	key: 'post',
	singular_label: 'Post',
	plural_label: 'Posts',
	description: 'Manage the posts on this site.',
	route_word: '',
	hierarchical: false,
	revisions: true,
	revision_cap: 100,
	page_kind: 'single',
	default: true,
	active: true,
	created_at: '2026-08-01T10:00:00Z',
	updated_at: '2026-08-01T10:00:00Z',
	fields: [],
}

const PAGE_ROW = { ...POST_ROW, key: 'page', singular_label: 'Page', plural_label: 'Pages', description: '' }

test('reads every registered type', async () => {
	server.use(http.get('/api/types', () => HttpResponse.json({ items: [POST_ROW, PAGE_ROW] })))

	const types = await listTypes()

	expect(types.map((registered) => registered.key)).toEqual(['post', 'page'])
	expect(types[0].pluralLabel).toBe('Posts')
	expect(types[0].isDefault).toBe(true)
	expect(types[1].routeWord).toBe('')
	expect(types.map((registered) => registered.description)).toEqual(['Manage the posts on this site.', ''])
})

test('reports a registry it could not read', async () => {
	server.use(http.get('/api/types', () => HttpResponse.json({ error: 'nope' }, { status: 500 })))

	await expect(listTypes()).rejects.toThrow(/500/)
})

test('registers a type from its labels and route word', async () => {
	const sent: unknown[] = []
	server.use(
		http.post('/api/types', async ({ request }) => {
			sent.push(await request.json())
			return HttpResponse.json(PAGE_ROW, { status: 201 })
		}),
	)

	const created = await createType({
		key: 'page',
		singularLabel: 'Page',
		pluralLabel: 'Pages',
		description: 'Manage the pages on this site.',
		routeWord: 'pages',
	})

	expect(sent[0]).toEqual({
		key: 'page',
		singular_label: 'Page',
		plural_label: 'Pages',
		description: 'Manage the pages on this site.',
		route_word: 'pages',
	})
	expect(created.key).toBe('page')
})

test('carries the reason a type was refused', async () => {
	server.use(
		http.post('/api/types', () =>
			HttpResponse.json({ error: 'content: the route word is taken' }, { status: 422 }),
		),
	)

	await expect(
		createType({ key: 'page', singularLabel: 'Page', pluralLabel: 'Pages', description: '', routeWord: 'pages' }),
	).rejects.toThrow(/route word is taken/)
})

test('edits only the fields it was given', async () => {
	const sent: unknown[] = []
	server.use(
		http.patch('/api/types/page', async ({ request }) => {
			sent.push(await request.json())
			return HttpResponse.json(PAGE_ROW)
		}),
	)

	await updateType('page', { routeWord: 'sections' })

	expect(sent[0]).toEqual({ route_word: 'sections' })
})

test('removes a type that holds nothing', async () => {
	let asked = ''
	server.use(
		http.delete('/api/types/page', ({ request }) => {
			asked = new URL(request.url).pathname
			return new HttpResponse(null, { status: 204 })
		}),
	)

	await deleteType('page')

	expect(asked).toBe('/api/types/page')
})

test('reports an edit the registry could not take', async () => {
	server.use(http.patch('/api/types/page', () => new HttpResponse(null, { status: 503 })))

	await expect(updateType('page', { active: false })).rejects.toThrow(/something went wrong/i)
})

test('sends every field an edit names', async () => {
	const sent: unknown[] = []
	server.use(
		http.patch('/api/types/page', async ({ request }) => {
			sent.push(await request.json())
			return HttpResponse.json(PAGE_ROW)
		}),
	)

	await updateType('page', {
		singularLabel: 'Section',
		pluralLabel: 'Sections',
		description: 'Manage the sections on this site.',
		routeWord: 'sections',
		hierarchical: false,
		isDefault: true,
		active: true,
	})

	expect(sent[0]).toEqual({
		singular_label: 'Section',
		plural_label: 'Sections',
		description: 'Manage the sections on this site.',
		route_word: 'sections',
		hierarchical: false,
		default: true,
		active: true,
	})
})

test('sends an emptied description', async () => {
	const sent: unknown[] = []
	server.use(
		http.patch('/api/types/page', async ({ request }) => {
			sent.push(await request.json())
			return HttpResponse.json(PAGE_ROW)
		}),
	)

	await updateType('page', { description: '' })

	expect(sent[0]).toEqual({ description: '' })
})

test('sends the nesting flag on its own', async () => {
	const sent: unknown[] = []
	server.use(
		http.patch('/api/types/page', async ({ request }) => {
			sent.push(await request.json())
			return HttpResponse.json(PAGE_ROW)
		}),
	)

	await updateType('page', { hierarchical: true })

	expect(sent[0]).toEqual({ hierarchical: true })
})

test('reports a removal the registry could not take', async () => {
	server.use(http.delete('/api/types/page', () => new HttpResponse(null, { status: 503 })))

	await expect(deleteType('page')).rejects.toThrow(/something went wrong/i)
})

test('says something a reader can act on when the server body is unreadable', async () => {
	server.use(http.post('/api/types', () => new HttpResponse(null, { status: 500 })))

	const guide = { key: 'guide', singularLabel: 'Guide', pluralLabel: 'Guides', description: '', routeWord: 'guides' }

	await expect(createType(guide)).rejects.toThrow(/something went wrong/i)
})
