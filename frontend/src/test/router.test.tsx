// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { DEFAULT_TEXT_DOMAIN, defaultDomainCatalogFor } from '@gopherium/godmin'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeEach, expect, onTestFinished, test, vi } from 'vitest'

import { typesQueryKey } from '../content/nav'
import { coreNav } from '../menu/coreNav'
import { plugins } from '../plugins'
import { createAppRouter } from '../router'
import { gate } from './gate'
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

beforeEach(() => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
})

test('mounts the application under the admin basepath', () => {
	expect(createAppRouter().options.basepath).toBe('/admin')
})

test('opens the list of the default content type at the root path', async () => {
	const { router } = renderWithRouterAt('/')

	expect(await screen.findByRole('heading', { name: 'Posts', level: 2 })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/post')
})

test('opens whichever type is the default, not the first one listed', async () => {
	server.use(
		http.get('/api/types', () =>
			HttpResponse.json({ items: [{ ...builtInType, default: false }, { ...pageType, default: true }] }),
		),
	)
	const { router } = renderWithRouterAt('/')

	expect(await screen.findByRole('heading', { name: 'Pages', level: 2 })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/page')
})

test('leaves the root out of the history, so going back never lands on it', async () => {
	const { router } = renderWithRouterAt('/')

	await screen.findByRole('heading', { name: 'Posts', level: 2 })

	expect(router.history.length).toBe(1)
})

test('holds the loading spinner at the root until the type registry answers', async () => {
	const registry = gate()
	server.use(
		http.get('/api/types', async () => {
			await registry.held
			return HttpResponse.json({ items: [builtInType] })
		}),
	)
	const { router } = renderWithRouterAt('/')

	expect(await screen.findByRole('status')).toHaveTextContent('Loading the screen.')
	registry.release()
	await screen.findByRole('heading', { name: 'Posts', level: 2 })
	expect(router.state.location.pathname).toBe('/content/post')
})

test('reports a type registry it could not read in place of the list the root opens', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/')

	expect(await screen.findByRole('alert')).toHaveTextContent('The content types could not be loaded.')
})

test('titles a type registry the root could not read at the second level, under the sidebar title', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	renderAt('/')

	await screen.findByRole('alert')
	const main = screen.getByRole('main')
	expect(within(main).getAllByRole('heading', { level: 2 })).toHaveLength(1)
	expect(within(main).getByRole('heading', { level: 2 })).toHaveTextContent('Content')
	expect(within(main).queryAllByRole('heading', { level: 1 })).toHaveLength(0)
})

test('opens the default list from the types it holds even when their last refresh failed', async () => {
	vi.spyOn(console, 'error').mockImplementation(() => {})
	const { client, router } = renderWithRouterAt('/content-types')
	await screen.findByRole('region', { name: 'Content Types' })
	server.use(http.get('/api/types', () => HttpResponse.json({}, { status: 500 })))
	await client.refetchQueries({ queryKey: typesQueryKey })
	expect(client.getQueryState(typesQueryKey)?.status).toBe('error')

	await router.navigate({ to: '/' })

	expect(await screen.findByRole('heading', { name: 'Posts', level: 2 })).toBeInTheDocument()
	expect(router.state.location.pathname).toBe('/content/post')
})

test('names the site in plain text at the head of the sidebar, as the Site Editor titles its own', async () => {
	renderAt('/')

	const nav = await screen.findByRole('region', { name: 'Navigation' })
	expect(within(nav).getByRole('heading', { name: 'Gophenberg' })).toBeInTheDocument()
	expect(screen.queryByRole('link', { name: 'Gophenberg' })).toBeNull()
})

test('renders a navigation entry for every active type, core and plugin section', async () => {
	renderAt('/')

	const nav = await screen.findByRole('region', { name: 'Navigation' })
	await within(nav).findByRole('link', { name: 'Posts' })
	await within(nav).findByRole('link', { name: 'Updates' })
	expect(within(nav).queryAllByRole('link')).toHaveLength(
		1 + coreNav.length + 1 + plugins.flatMap((plugin) => plugin.nav).length,
	)
})

test('offers the field groups a way in from the menu', async () => {
	renderAt('/')

	const nav = await screen.findByRole('region', { name: 'Navigation' })

	expect(within(nav).getByRole('link', { name: 'Field Groups' })).toHaveAttribute(
		'href',
		'/admin/field-groups',
	)
})

test('frames the active route inside the main content region', async () => {
	renderAt('/')

	const main = await screen.findByRole('main')
	expect(await within(main).findByRole('heading', { name: 'Posts', level: 2 })).toBeInTheDocument()
	expect(within(main).queryByRole('region', { name: 'Navigation' })).toBeNull()
})

test('shows an address no route serves inside the admin frame, under the menu', async () => {
	renderAt('/nowhere')

	const main = await screen.findByRole('main')
	expect(await within(main).findByRole('heading', { name: 'Route not found', level: 2 })).toBeInTheDocument()
	expect(within(main).getByText("The page you're looking for does not exist")).toBeInTheDocument()
	const nav = screen.getByRole('region', { name: 'Navigation' })
	expect(await within(nav).findByRole('link', { name: 'Posts' })).toBeInTheDocument()
})

test('shows an address no route serves in the words of WordPress es_ES for a Spanish reader', async () => {
	setLocaleData(await defaultDomainCatalogFor('es-ES'), DEFAULT_TEXT_DOMAIN)
	onTestFinished(() => resetLocaleData({}, DEFAULT_TEXT_DOMAIN))
	renderAt('/nowhere')

	const main = await screen.findByRole('main')
	expect(await within(main).findByRole('heading', { name: 'Ruta no encontrada', level: 2 })).toBeInTheDocument()
	expect(within(main).getByText('La página que estás buscando no existe')).toBeInTheDocument()
	expect(screen.getByRole('region', { name: 'Navegación' })).toBeInTheDocument()
})

test('shows an address no route serves under the editor inside the admin frame', async () => {
	renderAt('/content/post/1/edit/nowhere')

	const main = await screen.findByRole('main')
	expect(await within(main).findByRole('heading', { name: 'Route not found', level: 2 })).toBeInTheDocument()
	expect(screen.getByRole('region', { name: 'Navigation' })).toBeInTheDocument()
})

test('keeps the focus on the menu row picked at an address no route serves under a known screen', async () => {
	const { router } = renderWithRouterAt('/content/post/1/nowhere')
	const main = await screen.findByRole('main')
	expect(await within(main).findByRole('heading', { name: 'Route not found', level: 2 })).toBeInTheDocument()
	const row = await within(screen.getByRole('region', { name: 'Navigation' })).findByRole('link', { name: 'Posts' })

	row.focus()
	await userEvent.keyboard('{Enter}')

	expect(await screen.findByRole('heading', { name: 'Posts', level: 2 })).toBeInTheDocument()
	await waitFor(() => expect(router.state.status).toBe('idle'))
	expect(row).toHaveFocus()
})

test('sets the router to preload a screen on intent, as the new WordPress admin does', () => {
	expect(createAppRouter().options.defaultPreload).toBe('intent')
})

test('sets no pending screen on the router or on any route', () => {
	const router = createAppRouter()

	expect(router.options.defaultPendingComponent).toBeUndefined()
	expect(Object.values(router.routesById).filter((route) => route.options.pendingComponent)).toEqual([])
})
