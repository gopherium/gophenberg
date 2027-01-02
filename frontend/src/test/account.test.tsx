// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'

import { sessionQueryKey } from '@gopherium/react-auth'
import { findAdminMenu } from './adminFrame'
import { adminUser, openAccountMenu, renderAt } from './render'

beforeEach(() => {
	server.use(http.get('/api/content', () => HttpResponse.json({ items: [], total: 0 })))
})

/** Signs out from the Account menu. */
async function logOut() {
	await openAccountMenu()
	await userEvent.click(await screen.findByRole('menuitem', { name: 'Log out' }))
}

test('draws the initials of the signed-in user on the Account button', async () => {
	renderAt('/', { ...adminUser, name: 'Maria Perez' })

	expect(await screen.findByRole('button', { name: 'Account' })).toHaveTextContent(/^MP$/)
})

test('offers Log out alone in the Account menu', async () => {
	renderAt('/')

	await openAccountMenu()

	const rows = within(await screen.findByRole('menu')).getAllByRole('menuitem')
	expect(rows.map((row) => row.textContent)).toEqual(['Log out'])
})

test('clears the session when logging out', async () => {
	server.use(
		http.post('/api/auth/logout', () => new HttpResponse(null, { status: 204 })),
	)
	const client = renderAt('/')

	await logOut()

	await waitFor(() =>
		expect(client.getQueryData(sessionQueryKey)).toBeNull(),
	)
})

test('says in a toast that logging out failed and keeps the account signed in', async () => {
	server.use(
		http.post('/api/auth/logout', () =>
			HttpResponse.json({ error: 'internal error' }, { status: 500 }),
		),
	)
	const client = renderAt('/')

	await logOut()

	expect(
		await screen.findByText('Logout failed, please try again.', { selector: '.godmin-toast' }),
	).toBeInTheDocument()
	expect(client.getQueryData(sessionQueryKey)).toEqual(adminUser)
	expect(screen.getByRole('button', { name: 'Account' })).toBeInTheDocument()
})

test('omits the Account menu when no user is present', async () => {
	renderAt('/', null)

	expect(await findAdminMenu()).toBeInTheDocument()
	expect(screen.queryByRole('button', { name: 'Account' })).toBeNull()
})

test('asks the server for no version', async () => {
	let versionRequestCount = 0
	server.use(
		http.get('/api/version', () => {
			versionRequestCount += 1
			return HttpResponse.json({ version: '2.5.1' })
		}),
	)
	const client = renderAt('/')

	expect(await screen.findByRole('button', { name: 'Account' })).toBeInTheDocument()
	await waitFor(() => expect(client.isFetching()).toBe(0))

	expect(versionRequestCount).toBe(0)
})
