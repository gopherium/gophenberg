// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { expect, onTestFinished, test } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import { renderAt } from './render'
import { findToast } from './typeFixtures'

/** Serves the given definition mismatches from the mismatches endpoint. */
function serveMismatches(orphans: unknown[], collisions: unknown[], nestingKept: unknown[] = []) {
	server.use(
		http.get('/api/definitions/mismatches', () =>
			HttpResponse.json({ orphans, collisions, nesting_kept: nestingKept }),
		),
	)
}

const ORPHAN = { subject: 'group', key: 'event-details', origin: 'events', label: 'Event details' }
const COLLISION = { subject: 'group', key: 'extras', origin: 'events', label: 'Extras' }
const NESTING_KEPT = { subject: 'type', key: 'event', origin: 'events', label: 'Event' }

test('names a type a plugin declared flat that the site keeps nesting', async () => {
	serveMismatches([], [], [NESTING_KEPT])

	renderAt('/field-groups')

	expect(
		await screen.findByText(
			'The events plugin declares Event flat, and the site keeps it nesting while its items sit inside another.',
		),
	).toBeInTheDocument()
})

test('names a group whose plugin no longer declares it', async () => {
	serveMismatches([ORPHAN], [])

	renderAt('/field-groups')

	expect(
		await screen.findByText('Event details came from the events plugin, which no longer declares it.'),
	).toBeInTheDocument()
})

test('names a key a plugin wanted and the site keeps', async () => {
	serveMismatches([], [COLLISION])

	renderAt('/field-groups')

	expect(
		await screen.findByText('The events plugin also declares Extras, and the site keeps the key.'),
	).toBeInTheDocument()
})

test('takes an orphan over as the site own', async () => {
	let adoptRequestBody = ''
	serveMismatches([ORPHAN], [])
	server.use(
		http.post('/api/definitions/adopt', async ({ request }) => {
			adoptRequestBody = await request.text()
			return new HttpResponse(null, { status: 204 })
		}),
	)

	renderAt('/field-groups')
	await userEvent.click(await screen.findByRole('button', { name: 'Adopt' }))

	await screen.findByText('Event details belongs to the site now.')
	expect(JSON.parse(adoptRequestBody)).toEqual({ subject: 'group', key: 'event-details' })
})

test('says why taking an orphan over was turned away', async () => {
	serveMismatches([ORPHAN], [])
	server.use(
		http.post('/api/definitions/adopt', () =>
			HttpResponse.json({ error: 'gone', code: 'group_not_found' }, { status: 404 }),
		),
	)

	renderAt('/field-groups')
	await userEvent.click(await screen.findByRole('button', { name: 'Adopt' }))

	expect(await findToast(/^Could not save the change\. That field group no longer exists\./)).toBeInTheDocument()
})

test('says taking an orphan over was turned away even with no reason given', async () => {
	serveMismatches([ORPHAN], [])
	server.use(
		http.post('/api/definitions/adopt', () => new HttpResponse('gateway said no', { status: 502 })),
	)

	renderAt('/field-groups')
	await userEvent.click(await screen.findByRole('button', { name: 'Adopt' }))

	expect(await findToast('Could not save the change. Something went wrong. Try again.')).toBeInTheDocument()
})

test('says the definitions could not be reached when the network drops an adopt', async () => {
	serveMismatches([ORPHAN], [])
	server.use(http.post('/api/definitions/adopt', () => HttpResponse.error()))

	renderAt('/field-groups')
	await userEvent.click(await screen.findByRole('button', { name: 'Adopt' }))

	expect(await findToast('Could not save the change. The definitions could not be reached.')).toBeInTheDocument()
})

test('says the definitions could not be reached for a Spanish reader when the network drops an adopt', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	serveMismatches([ORPHAN], [])
	server.use(http.post('/api/definitions/adopt', () => HttpResponse.error()))

	renderAt('/field-groups')
	await userEvent.click(await screen.findByRole('button', { name: 'Adoptar' }))

	expect(
		await findToast('No se ha podido guardar el cambio. No se ha podido acceder a las definiciones.'),
	).toBeInTheDocument()
})

test('shows no mismatch when the site cannot be asked for it', async () => {
	server.use(http.get('/api/definitions/mismatches', () => new HttpResponse(null, { status: 500 })))

	renderAt('/field-groups')

	await screen.findByRole('region', { name: 'Field Groups' })
	expect(screen.queryByRole('button', { name: 'Adopt' })).not.toBeInTheDocument()
})

test('shows nothing when every definition matches what the plugins declare', async () => {
	serveMismatches([], [])

	renderAt('/field-groups')

	await screen.findByRole('region', { name: 'Field Groups' })
	expect(screen.queryByRole('button', { name: 'Adopt' })).not.toBeInTheDocument()
})
