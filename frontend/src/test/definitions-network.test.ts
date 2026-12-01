// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { expect, onTestFinished, test } from 'vitest'

import { adoptDefinition, applyDefinitions, planDefinitions } from '../content/definitions'

const writes = [
	{ path: '/api/definitions/plan', write: () => planDefinitions('{}') },
	{ path: '/api/definitions/apply', write: () => applyDefinitions('{}', []) },
	{
		path: '/api/definitions/adopt',
		write: () => adoptDefinition({ subject: 'group', key: 'details', origin: 'demo', label: 'Details' }),
	},
]

test.each(writes)('localizes a network failure at $path', async ({ path, write }) => {
	const translated = 'Die Definitionen sind nicht erreichbar.'
	setLocaleData({ 'The definitions could not be reached.': [translated] }, 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	server.use(http.post(path, () => HttpResponse.error()))
	await expect(write()).rejects.toThrow(translated)
})

test.each(writes)('keeps the server rejection at $path', async ({ path, write }) => {
	const said = 'This definition cannot be changed.'
	server.use(http.post(path, () => HttpResponse.json({ error: said }, { status: 422 })))
	await expect(write()).rejects.toThrow(said)
})
