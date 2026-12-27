// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'

import { sessionQueryKey } from '@gopherium/react-auth'
import { findAdminMenu } from './adminFrame'
import { renderAt } from './render'

beforeEach(() => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
})

test('shows the signed-in user and a logout control', async () => {
	renderAt('/')

	expect(await screen.findByText('Grace Hopper')).toBeInTheDocument()
	expect(
		screen.getByRole('button', { name: 'Log out' }),
	).toBeInTheDocument()
})

test('clears the session when logging out', async () => {
	server.use(
		http.post('/api/auth/logout', () => new HttpResponse(null, { status: 204 })),
	)
	const client = renderAt('/')

	await userEvent.click(await screen.findByRole('button', { name: 'Log out' }))

	await waitFor(() =>
		expect(client.getQueryData(sessionQueryKey)).toBeNull(),
	)
})

test('shows an error when logging out fails', async () => {
	server.use(
		http.post('/api/auth/logout', () =>
			HttpResponse.json({ error: 'internal error' }, { status: 500 }),
		),
	)
	renderAt('/')

	await userEvent.click(await screen.findByRole('button', { name: 'Log out' }))

	expect(await screen.findByRole('alert')).toHaveTextContent(
		'Logout failed, please try again.',
	)
	expect(screen.getByRole('button', { name: 'Log out' })).toBeInTheDocument()
})

test('omits the account section when no user is present', async () => {
	renderAt('/', null)

	expect(await screen.findByRole('heading', { name: 'Gophenberg' })).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Log out' })).toBeNull()
})

test('shows no version line in the menu and asks the server for no version', async () => {
	let versionRequestCount = 0
	server.use(
		http.get('/api/version', () => {
			versionRequestCount += 1
			return HttpResponse.json({ version: '2.5.1' })
		}),
	)
	const client = renderAt('/')

	expect(await screen.findByText('Grace Hopper')).toBeInTheDocument()
	await waitFor(() => expect(client.isFetching()).toBe(0))

	const sidebar = await findAdminMenu()
	expect(sidebar.querySelector('.godmin-sidebar__footer-note')).toBeNull()
	expect(versionRequestCount).toBe(0)
})
