// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { expect, onTestFinished, test } from 'vitest'

import { adoptDefinition, applyDefinitions, planDefinitions } from '../content/definitions'
import { catalogFor } from '../i18n/catalog'

const DEFINITIONS_WRITES = [
	{ path: '/api/definitions/plan', write: () => planDefinitions('{}') },
	{ path: '/api/definitions/apply', write: () => applyDefinitions('{}', []) },
	{
		path: '/api/definitions/adopt',
		write: () => adoptDefinition({ subject: 'group', key: 'details', origin: 'demo', label: 'Details' }),
	},
]

test.each(DEFINITIONS_WRITES)('carries the reason $path was rejected', async ({ path, write }) => {
	server.use(
		http.post(path, () =>
			HttpResponse.json({ error: 'content: field group not found', code: 'group_not_found' }, { status: 404 }),
		),
	)

	await expect(write()).rejects.toThrow(
		/^That field group no longer exists\. Reload the page to see the groups your site holds now\.$/,
	)
})

test.each(DEFINITIONS_WRITES)('names the definitions unreached when $path never arrives', async ({ path, write }) => {
	server.use(http.post(path, () => HttpResponse.error()))

	await expect(write()).rejects.toThrow(/^The definitions could not be reached\.$/)
})

test('names the definitions unreached for a Spanish reader when a plan never arrives', async () => {
	setLocaleData(await catalogFor('es-ES'), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	server.use(http.post('/api/definitions/plan', () => HttpResponse.error()))

	await expect(planDefinitions('{}')).rejects.toThrow(/^No se ha podido acceder a las definiciones\.$/)
})
