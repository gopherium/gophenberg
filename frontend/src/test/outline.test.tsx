// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen, within } from '@testing-library/react'
import { beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { createAppRouter } from '../router'
import { DETAILS, listing } from './groupFieldsFixtures'
import { serveNotesSettings } from './pluginSettingsFixtures'
import { renderAt } from './render'
import { storedPost } from './postFixture'
import { siteSettings } from './siteSettings'
import { serveBackupFiles, serveUpdates, sqliteUpToDate } from './updatesOverview'

const TITLES: Record<string, string> = {
	'/': 'Posts',
	'/content/$typeKey': 'Posts',
	'/content-types': 'Content Types',
	'/field-groups': 'Field Groups',
	'/field-groups/$groupId': 'Field Group',
	'/media': 'Media',
	'/users': 'Users',
	'/users/new': 'Add User',
	'/themes': 'Themes',
	'/plugins': 'Plugins',
	'/plugins/$pluginId/settings': 'Notes',
	'/language': 'Language',
	'/settings': 'Settings',
	'/update-core': 'Gophenberg Updates',
}

const FRAMED = Object.keys(TITLES)

const VISITABLE = [
	...Object.entries(TITLES).map(([path, title]) => [
		path.replace('$typeKey', 'post').replace('$groupId', '3').replace('$pluginId', 'notes'),
		title,
	]),
	['/nowhere', 'Route not found'],
]

/** The sections of the screens, each by the address of its screen and its title. */
const SECTIONS = [
	['/content/post', 'No items yet'],
	['/media', 'No media items yet'],
	['/plugins', 'No plugins yet'],
	['/plugins/notes/settings', 'Settings'],
	['/field-groups/3', 'Location rules'],
	['/field-groups/3', 'Add a field'],
	['/settings', 'Reading'],
	['/settings', 'Media'],
	['/update-core', 'You have the latest version of Gophenberg.'],
	['/update-core', 'Backups'],
]

const EDITOR_ROUTES = ['/content/$typeKey/$postId/edit']

const EDITOR_URL = `/content/post/${storedPost.id}/edit`

beforeAll(async () => {
	await import('../content/EditorScreen')
}, 120000)

beforeEach(() => {
	serveNotesSettings()
	server.use(
		http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })),
		http.get('/api/users', () => HttpResponse.json([])),
		http.get('/api/themes', () => HttpResponse.json({ themes: [] })),
		http.get('/api/plugin-admin', () => HttpResponse.json({ plugins: [] })),
		http.get('/api/media', () => HttpResponse.json({ items: [], total: 0, per_page: siteSettings.list_page_size })),
		http.get('/api/locale', () => HttpResponse.json({ locale: 'en-US', supported: ['en-US'] })),
		http.get('/api/definitions/mismatches', () => HttpResponse.json({ orphans: [], collisions: [], nesting_kept: [] })),
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json(storedPost)),
		http.get(`/api/content/${storedPost.id}/autosave`, () =>
			HttpResponse.json({}, { status: 404 }),
		),
	)
})

test('covers every route the application serves', () => {
	const served = new Set(
		Object.values(createAppRouter().routesById)
			.map((route) => route.fullPath)
			.filter((path) => path !== ''),
	)

	expect([...served].sort()).toEqual([...FRAMED, ...EDITOR_ROUTES].sort())
})

test.each(VISITABLE)('titles %s as %s at the second level, under the sidebar title', async (path, title) => {
	renderAt(path)

	const main = await screen.findByRole('main')

	await within(main).findByRole('heading', { level: 2, name: title })
	expect(within(main).getAllByRole('heading', { level: 2 })).toHaveLength(1)
	expect(within(main).queryAllByRole('heading', { level: 1 })).toHaveLength(0)
})

test.each(SECTIONS)('titles a section of %s as %s one level under the page title', async (path, sectionTitle) => {
	listing([DETAILS])
	serveUpdates(sqliteUpToDate)
	serveBackupFiles([])
	renderAt(path)

	const main = await screen.findByRole('main')

	await within(main).findByRole('heading', { level: 3, name: sectionTitle })
	expect(within(main).getAllByRole('heading', { level: 2 })).toHaveLength(1)
})

test.each(VISITABLE)('leaves %s the sidebar title as its only first level heading', async (path, title) => {
	renderAt(path)

	await within(await screen.findByRole('main')).findByRole('heading', { level: 2, name: title })

	const sidebar = screen.getByRole('region', { name: 'Navigation' })
	expect(screen.getAllByRole('heading', { level: 1 })).toEqual([
		within(sidebar).getByRole('heading', { level: 1, name: 'Gophenberg' }),
	])
})

test('titles a type registry the root could not read at the second level, under the sidebar title', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/')

	const main = await screen.findByRole('main')

	await within(main).findByRole('heading', { level: 2, name: 'Content' })
	expect(within(main).queryAllByRole('heading', { level: 1 })).toHaveLength(0)
})

test('leaves the design canvas without a page heading', async () => {
	renderAt(EDITOR_URL)

	await screen.findByRole('textbox', { name: 'Title' })

	expect(screen.queryAllByRole('heading', { level: 1 })).toHaveLength(0)
})

test('titles a trashed post at the second level, leaving the sidebar title the only first level heading', async () => {
	server.use(
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json({ ...storedPost, status: 'trash' })),
	)
	renderAt(EDITOR_URL)

	await within(await screen.findByRole('main')).findByRole('heading', { level: 2, name: storedPost.title })

	const sidebar = screen.getByRole('region', { name: 'Navigation' })
	expect(screen.getAllByRole('heading', { level: 1 })).toEqual([
		within(sidebar).getByRole('heading', { level: 1, name: 'Gophenberg' }),
	])
})
