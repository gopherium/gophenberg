// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { DEFAULT_TEXT_DOMAIN, defaultDomainCatalogFor } from '@gopherium/godmin'
import { getAnnouncement } from '@gopherium/godmin/testing'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { typesQueryKey } from '../content/nav'
import { coreNav } from '../menu/coreNav'
import { plugins } from '../plugins'
import { createAppRouter } from '../router'
import { adminCanvas, findAdminMenu, findScreenList, screenHeadingTexts } from './adminFrame'
import { gate } from './gate'
import { DETAILS } from './groupFieldsFixtures'
import { renderAt, renderWithRouterAt } from './render'
import { warmPostsScreen } from './warm'

warmPostsScreen()

/** The built-in post type, the default one unless a test hands the root to another. */
const builtInType = {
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
	fields: [],
}

/** A second type a test may make the default. */
const pageType = { ...builtInType, key: 'page', singular_label: 'Page', plural_label: 'Pages', route_word: 'pages' }

/**
 * Records every title the browser tab takes until the test ends.
 * @returns The titles, in the order the tab took them.
 */
function recordTabTitles(): string[] {
	const titles: string[] = []
	const observer = new MutationObserver(() => titles.push(document.title))
	observer.observe(document.head, { childList: true, characterData: true, subtree: true })
	onTestFinished(() => observer.disconnect())
	return titles
}

/** Waits for three animation frames. */
async function waitThreeFrames() {
	for (let frame = 0; frame < 3; frame += 1) {
		await new Promise((resolve) => requestAnimationFrame(resolve))
	}
}

beforeEach(() => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
})

test('mounts the application under the admin basepath', () => {
	expect(createAppRouter().options.basepath).toBe('/admin')
})

test('opens the list of the default content type at the root path', async () => {
	const { router } = renderWithRouterAt('/')

	expect(await screen.findByRole('heading', { name: 'Posts' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/post')
})

test('opens whichever type is the default, not the first one listed', async () => {
	server.use(
		http.get('/api/types', () =>
			HttpResponse.json({ items: [{ ...builtInType, default: false }, { ...pageType, default: true }] }),
		),
	)
	const { router } = renderWithRouterAt('/')

	expect(await screen.findByRole('heading', { name: 'Pages' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/page')
})

test('leaves the root out of the history, so going back never lands on it', async () => {
	const { router } = renderWithRouterAt('/')

	await screen.findByRole('heading', { name: 'Posts' })

	expect(router.history.length).toBe(1)
})

test('holds the loading spinner at the root until the type registry answers', async () => {
	const answer = gate()
	server.use(
		http.get('/api/types', async () => {
			await answer.held
			return HttpResponse.json({ items: [builtInType] })
		}),
	)
	const { router } = renderWithRouterAt('/')

	expect(await screen.findByRole('status')).toHaveTextContent('Loading the screen.')
	answer.release()
	await screen.findByRole('heading', { name: 'Posts' })
	expect(router.state.location.pathname).toBe('/content/post')
})

test('reports a type registry it could not read in place of the list the root opens', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/')

	expect(await screen.findByRole('alert')).toHaveTextContent('The content types could not be loaded.')
})

test('titles the screen Content when the root could not read the type registry', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/')

	await screen.findByRole('alert')
	expect(screenHeadingTexts()).toEqual(['Content'])
})

test('opens the default list from the types it holds even when their last refresh failed', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	const { client, router } = renderWithRouterAt('/content-types')
	await findScreenList('Content Types')
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	await client.refetchQueries({ queryKey: typesQueryKey })
	expect(client.getQueryState(typesQueryKey)?.status).toBe('error')

	await router.navigate({ to: '/' })

	expect(await screen.findByRole('heading', { name: 'Posts' })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/post')
})

test('renders a navigation entry for every active type, core and plugin section', async () => {
	renderAt('/')

	const nav = await findAdminMenu()
	await within(nav).findByRole('link', { name: 'Posts' })
	await within(nav).findByRole('link', { name: 'Updates' })
	expect(within(nav).queryAllByRole('link')).toHaveLength(
		1 + coreNav.length + 1 + plugins.flatMap((plugin) => plugin.nav).length,
	)
})

test('offers the field groups a way in from the menu', async () => {
	renderAt('/')

	const nav = await findAdminMenu()

	expect(within(nav).getByRole('link', { name: 'Field Groups' })).toHaveAttribute(
		'href',
		'/admin/field-groups',
	)
})

test('frames the active route in the canvas, named after its screen, beside the menu', async () => {
	renderAt('/')

	const canvas = await screen.findByRole('region', { name: 'Posts' })
	expect(canvas).toBe(adminCanvas())
	expect(await within(canvas).findByRole('searchbox')).toBeInTheDocument()
	expect(within(canvas).queryByRole('navigation', { name: 'Admin' })).toBeNull()
})

test('shows an address no route serves inside the admin frame, under the menu', async () => {
	renderAt('/nowhere')

	expect(await screen.findByRole('heading', { name: 'Route not found' })).toBeInTheDocument()
	expect(adminCanvas()).toContainElement(screen.getByText("The page you're looking for does not exist"))
	const nav = await findAdminMenu()
	expect(await within(nav).findByRole('link', { name: 'Posts' })).toBeInTheDocument()
})

test('shows an address no route serves in the words of WordPress es_ES for a Spanish reader', async () => {
	setLocaleData(await defaultDomainCatalogFor('es-ES'), DEFAULT_TEXT_DOMAIN)
	onTestFinished(() => resetLocaleData({}, DEFAULT_TEXT_DOMAIN))
	renderAt('/nowhere')

	expect(await screen.findByRole('heading', { name: 'Ruta no encontrada' })).toBeInTheDocument()
	expect(adminCanvas()).toContainElement(screen.getByText('La página que estás buscando no existe'))
	expect(await findAdminMenu('Administración')).toBeInTheDocument()
})

test('shows an address no route serves under the editor inside the admin frame', async () => {
	renderAt('/content/post/1/edit/nowhere')

	expect(await screen.findByRole('heading', { name: 'Route not found' })).toBeInTheDocument()
	expect(await findAdminMenu()).toBeInTheDocument()
})

test.each(['/nowhere', '/nowhere/deeper', '/content/post/1/nowhere'])(
	'keeps the focus on the menu row picked at %s, which no route serves',
	async (path) => {
		const { router } = renderWithRouterAt(path)
		expect(await screen.findByRole('heading', { name: 'Route not found' })).toBeInTheDocument()
		const row = await within(await findAdminMenu()).findByRole('link', { name: 'Posts' })

		row.focus()
		await userEvent.keyboard('{Enter}')

		expect(await screen.findByRole('heading', { name: 'Posts' })).toBeInTheDocument()
		await waitFor(() => expect(router.state.status).toBe('idle'))
		expect(row).toHaveFocus()
	},
)

test('names the tab after the group once it loads, never after the kind of record', async () => {
	const answer = gate()
	server.use(
		http.get('/api/groups', async () => {
			await answer.held
			return HttpResponse.json({ items: [DETAILS] })
		}),
	)
	const tabTitles = recordTabTitles()
	renderAt('/field-groups/3')
	await screen.findByText('Loading field groups.')
	await waitThreeFrames()

	answer.release()

	await waitFor(() => expect(document.title).toBe('Article details ‹ Gophenberg'))
	expect(tabTitles).not.toContain('Field Group ‹ Gophenberg')
})

test('names the tab after the content type once the types load, never Content', async () => {
	const answer = gate()
	server.use(
		http.get('/api/types', async () => {
			await answer.held
			return HttpResponse.json({ items: [builtInType, pageType] })
		}),
	)
	const tabTitles = recordTabTitles()
	renderAt('/content/page')
	await screen.findByText('Loading the screen.')
	await waitThreeFrames()

	answer.release()

	await waitFor(() => expect(document.title).toBe('Pages ‹ Gophenberg'))
	expect(tabTitles).not.toContain('Content ‹ Gophenberg')
})

test('speaks the title of the screen a menu row opens', async () => {
	server.use(http.get('/api/media', () => HttpResponse.json({ items: [], total: 0, per_page: 20 })))
	renderAt('/settings')
	await screen.findByRole('heading', { level: 1, name: 'Settings' })

	await userEvent.click(await within(await findAdminMenu()).findByRole('link', { name: 'Media' }))

	await waitFor(() => expect(getAnnouncement('assertive')).toBe('Media'))
})

test('moves the focus to the canvas once the Add button leaves with the users list', async () => {
	server.use(http.get('/api/users', () => HttpResponse.json([])))
	const { router } = renderWithRouterAt('/users')

	await userEvent.click(await within(await screen.findByRole('banner')).findByRole('button', { name: 'Add user' }))

	await waitFor(() => expect(router.state.location.pathname).toBe('/users/new'))
	await waitFor(() => expect(adminCanvas()).toHaveFocus())
})

test('sets the router to preload a screen on intent, as the new WordPress admin does', () => {
	expect(createAppRouter().options.defaultPreload).toBe('intent')
})

test('sets no pending screen on the router or on any route', () => {
	const router = createAppRouter()

	expect(router.options.defaultPendingComponent).toBeUndefined()
	expect(Object.values(router.routesById).filter((route) => route.options.pendingComponent)).toEqual([])
})
