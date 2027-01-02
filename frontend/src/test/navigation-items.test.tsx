// SPDX-License-Identifier: Apache-2.0

import {
	brush,
	category,
	customPostType,
	language,
	list,
	media,
	page,
	plugins,
	post,
	settings,
	update,
} from '@gophenberg/frontend-sdk'
import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { render, within } from '@testing-library/react'
import { people } from '@wordpress/icons'
import type { ReactElement } from 'react'
import { beforeEach, expect, test } from 'vitest'

import { findAdminMenu } from './adminFrame'
import { renderAt } from './render'
import { GUIDE_TYPE, PAGE_TYPE, POST_TYPE, serveTypes } from './typeFixtures'

const ROW = 'godmin-navigation-item'

/** The built-in type that groups posts, as the registry answers it. */
const CATEGORY_TYPE = {
	...POST_TYPE,
	key: 'category',
	singular_label: 'Category',
	plural_label: 'Categories',
	description: 'Manage the categories on this site.',
	route_word: 'categories',
	derived_route_word: 'categories',
	default: false,
}

beforeEach(() => {
	server.use(
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
	)
})

/**
 * Returns what a glyph draws, read from the row holding it or from the glyph itself.
 * @param held - The row link holding the glyph, or the glyph.
 * @returns The markup inside its svg.
 */
function drawingOf(held: Element | ReactElement): string | undefined {
	const element = held instanceof Element ? held : render(held).container
	return element.querySelector('svg')?.innerHTML
}

test('dresses a content type row like every other sidebar row', async () => {
	renderAt('/content/post')

	const sidebar = await findAdminMenu()
	expect(await within(sidebar).findByRole('link', { name: 'Posts' })).toHaveClass(ROW)
	expect(within(sidebar).getByRole('link', { name: 'Media' })).toHaveClass(ROW)
})

/**
 * Returns the words of the rows in a part of the menu, in the order it lists them.
 * @param menuPart - The menu or one of its sections.
 * @returns The words of each row.
 */
function rowLabelsOf(menuPart: HTMLElement): string[] {
	return within(menuPart).getAllByRole('listitem').map((row) => row.textContent)
}

/** The rows of each section of the menu, by the name of the section, in the order the menu shows them. */
const SECTION_ROWS = {
	Content: ['Posts', 'Media'],
	Design: ['Themes'],
	Manage: ['Plugins', 'Content Types', 'Field Groups', 'Users', 'Language', 'Settings'],
}

test('lists Updates first, then the rows of the sections Content, Design and Manage', async () => {
	renderAt('/content/post')

	const sidebar = await findAdminMenu()
	await within(sidebar).findByRole('link', { name: 'Posts' })

	expect(rowLabelsOf(sidebar)).toEqual(['Updates', ...Object.values(SECTION_ROWS).flat()])
	for (const [name, rowLabels] of Object.entries(SECTION_ROWS)) {
		expect(rowLabelsOf(within(sidebar).getByRole('group', { name }))).toEqual(rowLabels)
	}
})

test('draws each sidebar row with the glyph WordPress draws for it, other types with the Posts glyph', async () => {
	serveTypes(POST_TYPE, PAGE_TYPE, CATEGORY_TYPE, GUIDE_TYPE)
	renderAt('/content/post')

	const sidebar = within(await findAdminMenu())
	await sidebar.findByRole('link', { name: 'Guides' })

	const rowGlyphs: [string, ReactElement][] = [
		['Posts', post],
		['Pages', page],
		['Categories', category],
		['Guides', post],
		['Media', media],
		['Themes', brush],
		['Plugins', plugins],
		['Content Types', customPostType],
		['Field Groups', list],
		['Users', people],
		['Language', language],
		['Settings', settings],
		['Updates', update],
	]
	for (const [name, glyph] of rowGlyphs) {
		expect(drawingOf(sidebar.getByRole('link', { name })), name).toBe(drawingOf(glyph))
	}
})

test('draws the Posts glyph for a plugin type under a built-in key, as it keeps the plugin words', async () => {
	serveTypes(POST_TYPE, { ...PAGE_TYPE, origin: 'shop' })
	renderAt('/content/post')

	const sidebar = within(await findAdminMenu())
	const row = await sidebar.findByRole('link', { name: 'Pages' })

	expect(drawingOf(row)).toBe(drawingOf(post))
})
