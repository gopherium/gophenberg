// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, test } from 'vitest'

import { adminUser, renderAt, renderWithRouterAt } from './render'
import { siteSettings } from './siteSettings'
import { findToast } from './typeFixtures'

const PATH = '/language'

beforeAll(async () => {
	await import('../i18n/LanguageScreen')
}, 120000)

beforeEach(() => {
	server.use(
		http.get('/api/locale', () =>
			HttpResponse.json({ locale: 'en-US', supported: ['en-US', 'es-ES'] }),
		),
		http.get('/api/settings', () => HttpResponse.json({ ...siteSettings, locale_default: '' })),
	)
})

test('offers every language the site answers in', async () => {
	renderAt(PATH)

	await userEvent.click(await screen.findByLabelText('Your language'))

	expect(await screen.findByRole('option', { name: 'es-ES' })).toBeInTheDocument()
})

test('names the browser as the site default when the site chose none', async () => {
	const { client } = renderWithRouterAt(PATH)

	await screen.findByLabelText('The site default')
	await waitFor(() => expect(client.getQueryData(['site-locale'])).toBe(''))

	await waitFor(() => expect(screen.getByLabelText('The site default')).toHaveTextContent('Follow the browser'))
})

test('shows the language the reader chose and the one the site answers in', async () => {
	server.use(
		http.get('/api/locale', () => HttpResponse.json({ locale: 'es-ES', supported: ['en-US', 'es-ES'] })),
		http.get('/api/settings', () => HttpResponse.json({ ...siteSettings, locale_default: 'en-US' })),
	)
	renderAt(PATH)

	const readerSelect = await screen.findByLabelText('Your language')
	const siteSelect = await screen.findByLabelText('The site default')

	await waitFor(() => expect(readerSelect).toHaveTextContent('es-ES'))
	await waitFor(() => expect(siteSelect).toHaveTextContent('en-US'))
})

test('stores the language a reader chose', async () => {
	const sentBodies: string[] = []
	server.use(
		http.patch('/api/locale', async ({ request }) => {
			sentBodies.push(JSON.stringify(await request.json()))
			return HttpResponse.json({ locale: 'es-ES', supported: ['en-US', 'es-ES'] })
		}),
	)
	renderAt(PATH)

	await userEvent.click(await screen.findByLabelText('Your language'))
	await userEvent.click(await screen.findByRole('option', { name: 'es-ES' }))

	await waitFor(() => expect(sentBodies[0]).toBe('{"locale":"es-ES"}'))
})

test('stores the language the site answers in', async () => {
	const sentBodies: string[] = []
	server.use(
		http.patch('/api/settings', async ({ request }) => {
			sentBodies.push(JSON.stringify(await request.json()))
			return HttpResponse.json({ locale_default: 'es-ES' })
		}),
	)
	renderAt(PATH)

	await userEvent.click(await screen.findByLabelText('The site default'))
	await userEvent.click(await screen.findByRole('option', { name: 'es-ES' }))

	await waitFor(() => expect(sentBodies[0]).toBe('{"locale_default":"es-ES"}'))
})

test('stores an empty site default once an administrator picks Follow the browser', async () => {
	const sentBodies: string[] = []
	server.use(
		http.get('/api/settings', () => HttpResponse.json({ ...siteSettings, locale_default: 'es-ES' })),
		http.patch('/api/settings', async ({ request }) => {
			sentBodies.push(JSON.stringify(await request.json()))
			return HttpResponse.json({ locale_default: '' })
		}),
	)
	renderAt(PATH)

	await userEvent.click(await screen.findByLabelText('The site default'))
	await userEvent.click(await screen.findByRole('option', { name: 'Follow the browser' }))

	await waitFor(() => expect(sentBodies).toEqual(['{"locale_default":""}']))
})

test('reports a refused write in a toast rather than failing quietly', async () => {
	server.use(
		http.patch('/api/locale', () =>
			HttpResponse.json({ error: 'content: locale unknown' }, { status: 422 }),
		),
	)
	renderAt(PATH)

	await userEvent.click(await screen.findByLabelText('Your language'))
	await userEvent.click(await screen.findByRole('option', { name: 'es-ES' }))

	expect(await findToast('Could not save your language. content: locale unknown')).toBeInTheDocument()
	expect(screen.queryByRole('alert')).toBeNull()
})

test('reports a refused site default in a toast rather than failing quietly', async () => {
	server.use(
		http.patch('/api/settings', () =>
			HttpResponse.json({ error: 'content: locale unknown' }, { status: 422 }),
		),
	)
	renderAt(PATH)

	await userEvent.click(await screen.findByLabelText('The site default'))
	await userEvent.click(await screen.findByRole('option', { name: 'es-ES' }))

	expect(await findToast('Could not save the site default. content: locale unknown')).toBeInTheDocument()
	expect(screen.queryByRole('alert')).toBeNull()
})

test('keeps the site default in an administrator s hands alone', async () => {
	renderAt(PATH, { ...adminUser, role: 'author', capabilities: [] })

	expect(await screen.findByLabelText('Your language')).toBeInTheDocument()
	expect(screen.queryByLabelText('The site default')).toBeNull()
})
