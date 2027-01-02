// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen } from '@testing-library/react'
import { beforeAll, beforeEach, expect, test, vi } from 'vitest'

import { createAppRouter } from '../router'
import { adminCanvas, queryAdminMenu } from './adminFrame'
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
	'/$unknownPath': 'Route not found',
}

const FRAMED = Object.keys(TITLES)

const SCREENS = [
	...Object.entries(TITLES).map(([path, title]) => [
		path
			.replace('$typeKey', 'post')
			.replace('$groupId', '3')
			.replace('$pluginId', 'notes')
			.replace('$unknownPath', 'nowhere'),
		title,
	]),
	['/nowhere/deeper', 'Route not found'],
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

/**
 * Returns the words of every first level heading but the menu's own.
 * @returns The words, in page order.
 */
function screenTitles(): string[] {
	const menu = queryAdminMenu()
	return screen
		.getAllByRole('heading', { level: 1 })
		.filter((heading) => menu === null || !menu.contains(heading))
		.map((heading) => heading.textContent)
}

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

test.each(SCREENS)('titles %s as %s once at the first level and names the canvas after it', async (path, title) => {
	renderAt(path)

	await screen.findByRole('heading', { level: 1, name: title })

	expect(screenTitles()).toEqual([title])
	expect(await screen.findByRole('region', { name: title })).toBe(adminCanvas())
})

test.each(SECTIONS)('titles a section of %s as %s one level under the page title', async (path, sectionTitle) => {
	listing([DETAILS])
	serveUpdates(sqliteUpToDate)
	serveBackupFiles([])
	renderAt(path)

	expect(await screen.findByRole('heading', { level: 2, name: sectionTitle })).toBeInTheDocument()
	expect(screenTitles()).toHaveLength(1)
})

test('titles a type registry the root could not read as the only first level heading', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/')

	expect(await screen.findByRole('heading', { level: 1, name: 'Content' })).toBeInTheDocument()
	expect(screenTitles()).toEqual(['Content'])
})

test('leaves the design canvas without a page heading', async () => {
	renderAt(EDITOR_URL)

	await screen.findByRole('textbox', { name: 'Title' })

	expect(screen.queryAllByRole('heading', { level: 1 })).toHaveLength(0)
})

test('titles a trashed post once at the first level', async () => {
	server.use(
		http.get(`/api/content/${storedPost.id}`, () => HttpResponse.json({ ...storedPost, status: 'trash' })),
	)
	renderAt(EDITOR_URL)

	expect(await screen.findByRole('heading', { level: 1, name: storedPost.title })).toBeInTheDocument()
	expect(screenTitles()).toEqual([storedPost.title])
})
