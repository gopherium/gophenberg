// SPDX-License-Identifier: Apache-2.0

import type { CanvasMode } from '@gophenberg/frontend-sdk'
import { Frame } from '@gopherium/godmin'
import { createAuthQueryClient } from '@gopherium/react-auth'
import { defaultUser, seedSession } from '@gopherium/react-auth/testing'
import { QueryClientProvider } from '@tanstack/react-query'
import {
	RouterProvider,
	createMemoryHistory,
	createRootRoute,
	createRoute,
	createRouter,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import '../index.css'
import { Layout } from '../Layout'

const BLEED = 'godmin-layout__canvas--bleed'

const SIDEBAR_TOKEN = '--wpds-color-background-surface-neutral-weak'

const LINE_TOKEN = '--wpds-color-stroke-surface-neutral-weak'

/**
 * Renders a section whose route and parent declare the given canvas modes.
 * @param sectionMode - The mode the section route declares, or nothing.
 * @param outerMode - The mode the route above it declares, or nothing.
 */
function renderCanvas(sectionMode?: CanvasMode, outerMode?: CanvasMode) {
	const rootRoute = createRootRoute({ component: Layout })
	const outerRoute = createRoute({
		getParentRoute: () => rootRoute,
		id: 'outer',
		staticData: outerMode === undefined ? {} : { canvas: outerMode },
	})
	const sectionRoute = createRoute({
		getParentRoute: () => outerRoute,
		path: '/section',
		staticData: sectionMode === undefined ? {} : { canvas: sectionMode },
		component: function SectionCanvas() {
			return <p>section canvas</p>
		},
	})
	const router = createRouter({
		routeTree: rootRoute.addChildren([outerRoute.addChildren([sectionRoute])]),
		history: createMemoryHistory({ initialEntries: ['/section'] }),
	})
	const client = createAuthQueryClient({ queries: { retry: false, staleTime: Infinity } })
	seedSession(client, defaultUser)
	render(
		<QueryClientProvider client={client}>
			<RouterProvider router={router} />
		</QueryClientProvider>,
	)
}

/**
 * Returns the canvas element the layout rendered.
 * @returns The canvas element.
 */
function canvas(): HTMLElement {
	return document.querySelector('.godmin-layout__canvas') as HTMLElement
}

/**
 * Returns the value one design token takes on the nearest theme around an element.
 * @param element - The element the theme wraps.
 * @param token - The custom property name.
 * @returns The value the nearest theme sets.
 */
function tokenAround(element: Element, token: string): string {
	return (element.closest(`[style*="${token}:"]`) as HTMLElement).style.getPropertyValue(token)
}

/**
 * Returns the sidebar and canvas line colours of the frame on screen.
 * @returns The sidebar background and the canvas line colour.
 */
function frameColours(): { sidebar: string, line: string } {
	return {
		sidebar: tokenAround(document.querySelector('.godmin-layout') as Element, SIDEBAR_TOKEN),
		line: tokenAround(canvas(), LINE_TOKEN),
	}
}

test('pads the canvas of a route that asks for nothing', async () => {
	renderCanvas()

	expect(await screen.findByText('section canvas')).toBeInTheDocument()
	expect(canvas()).not.toHaveClass(BLEED)
})

test('bleeds the canvas where the route asks for it', async () => {
	renderCanvas('bleed')

	expect(await screen.findByText('section canvas')).toBeInTheDocument()
	expect(canvas()).toHaveClass(BLEED)
})

test('pads the canvas where the route asks for it', async () => {
	renderCanvas('padded')

	expect(await screen.findByText('section canvas')).toBeInTheDocument()
	expect(canvas()).not.toHaveClass(BLEED)
})

test('takes the canvas mode from the nearest route that declares one', async () => {
	renderCanvas('padded', 'bleed')

	expect(await screen.findByText('section canvas')).toBeInTheDocument()
	expect(canvas()).not.toHaveClass(BLEED)
})

test('inherits the canvas mode when the route declares none', async () => {
	renderCanvas(undefined, 'bleed')

	expect(await screen.findByText('section canvas')).toBeInTheDocument()
	expect(canvas()).toHaveClass(BLEED)
})

test('paints the frame in the colours the admin kit picks', async () => {
	renderCanvas()
	await screen.findByText('section canvas')
	const painted = frameColours()
	cleanup()

	render(
		<Frame.Root>
			<Frame.Canvas>
				<p>bare canvas</p>
			</Frame.Canvas>
		</Frame.Root>,
	)

	expect(await screen.findByText('bare canvas')).toBeInTheDocument()
	expect(painted).toEqual(frameColours())
})
