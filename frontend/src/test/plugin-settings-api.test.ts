// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { expect, test } from 'vitest'

import { PluginSettingsError, fetchPluginSettings, savePluginSettings } from '../pluginsettingsscreen/api'
import {
	NOTES_SETTINGS,
	NOTES_SETTINGS_URL,
	PER_PAGE_SETTING,
	TITLE_SETTING,
	serveNotesSettings,
} from './pluginSettingsFixtures'

/** The words of a request the server gave no reason for. */
const NO_REASON = 'Something went wrong. Try again.'

/** The requests about the settings of a plugin, each beside what it does. */
const REQUESTS = [
	{ purpose: 'read', send: (signal?: AbortSignal) => fetchPluginSettings('notes', signal) },
	{ purpose: 'save', send: (signal?: AbortSignal) => savePluginSettings('notes', { title: 'Site Notes' }, signal) },
]

/**
 * Answers every read and every save of the settings of the plugin called Notes with the same answer.
 * @param answer - Makes the answer.
 */
function answerWith(answer: () => Response | Promise<never>) {
	server.use(http.get(NOTES_SETTINGS_URL, answer), http.patch(NOTES_SETTINGS_URL, answer))
}

/**
 * Returns the answer about a plugin the site does not have.
 * @returns The answer.
 */
function unknownPluginAnswer(): Response {
	return HttpResponse.json(
		{ error: 'plugin unknown', code: 'plugin_unknown', meta: { plugin: 'notes', key: 'title' } },
		{ status: 404 },
	)
}

/**
 * Returns what a request that must fail fails with.
 * @param request - The request.
 * @returns The failure.
 */
function failureOf(request: Promise<unknown>): Promise<unknown> {
	return request.then(
		() => expect.fail('the request did not fail'),
		(failure: unknown) => failure,
	)
}

test('reads a plugin with its state and each setting it declares, in the order the server gives', async () => {
	serveNotesSettings()

	expect(await fetchPluginSettings('notes')).toEqual(NOTES_SETTINGS)
})

test('reads a setting that has no label, no help and no bounds, and a secret that sends no value', async () => {
	const settings = [
		{ key: 'colour', type: 'text', value: '', source: 'saved', env: 'GOPHENBERG_PLUGIN_NOTES__COLOUR' },
		{ key: 'api_key', type: 'secret', source: 'default', env: 'GOPHENBERG_PLUGIN_NOTES__API_KEY' },
	]
	answerWith(() => HttpResponse.json({ ...NOTES_SETTINGS, settings }))

	expect(await fetchPluginSettings('notes')).toEqual({ ...NOTES_SETTINGS, settings })
})

test('leaves out a key it does not know, so a later field never breaks the page', async () => {
	answerWith(() =>
		HttpResponse.json({
			...NOTES_SETTINGS,
			homepage: 'example.com',
			settings: [
				{ ...TITLE_SETTING, default: 'Notes', locked: false },
				{ ...PER_PAGE_SETTING, default: '10', locked: false },
			],
		}),
	)

	expect(await fetchPluginSettings('notes')).toEqual(NOTES_SETTINGS)
})

test.each([
	{ part: 'a state with no settings page', changes: { status: 'inactive' } },
	{ part: 'a kind of setting no control draws', changes: { settings: [{ ...TITLE_SETTING, type: 'colour' }] } },
	{ part: 'a source it does not know', changes: { settings: [{ ...TITLE_SETTING, source: 'network' }] } },
])('rejects an answer that names $part', async ({ changes }) => {
	answerWith(() => HttpResponse.json({ ...NOTES_SETTINGS, ...changes }))

	await expect(fetchPluginSettings('notes')).rejects.toThrow()
})

test('sends only the changes it was given and answers the settings the server stored', async () => {
	const requestBodies: unknown[] = []
	const storedSettings = { ...NOTES_SETTINGS, settings: [{ ...TITLE_SETTING, value: 'Site Notes' }, PER_PAGE_SETTING] }
	server.use(
		http.patch(NOTES_SETTINGS_URL, async ({ request }) => {
			requestBodies.push(await request.json())
			return HttpResponse.json(storedSettings)
		}),
	)

	expect(await savePluginSettings('notes', { title: ' Site Notes ' })).toEqual(storedSettings)
	expect(requestBodies).toEqual([{ title: ' Site Notes ' }])
})

test('writes the plugin id into the address with its slashes and spaces encoded', async () => {
	const requestPaths: string[] = []
	server.use(
		http.all('/api/plugin-admin/*', ({ request }) => {
			requestPaths.push(new URL(request.url).pathname)
			return HttpResponse.json(NOTES_SETTINGS)
		}),
	)

	await fetchPluginSettings('../my notes')
	await savePluginSettings('../my notes', {})

	expect(requestPaths).toEqual(Array(2).fill('/api/plugin-admin/..%2Fmy%20notes/settings'))
})

test.each([
	{
		code: 'setting_locked',
		meta: { key: 'title', env: TITLE_SETTING.env },
		words: /^Your server sets title with/,
		settingKey: undefined,
	},
	{
		code: 'plugin_setting_unknown',
		meta: { plugin: 'notes', key: 'title' },
		words: 'The notes plugin has no setting called title. Reload the page and try again.',
		settingKey: undefined,
	},
	{
		code: 'setting_invalid',
		meta: { key: 'title', reason: 'not_flag' },
		words: 'The value of title does not fit this setting. Check what it takes and save again.',
		settingKey: 'title',
	},
	{
		code: 'setting_invalid',
		meta: { key: 'title' },
		words: 'The value of title does not fit this setting. Check what it takes and save again.',
		settingKey: 'title',
	},
])('names the setting whose value a $code answer rejects, if any', async ({ code, meta, words, settingKey }) => {
	answerWith(() => HttpResponse.json({ error: 'not saved', code, meta }, { status: 422 }))

	const failure = await failureOf(savePluginSettings('notes', { title: '' }))

	expect(failure).toBeInstanceOf(PluginSettingsError)
	expect(failure).toMatchObject({ code, settingKey, message: expect.stringMatching(words) as string })
})

test.each([
	{ reason: 'not_whole', meta: {}, words: 'Type a whole number.' },
	{ reason: 'below_min', meta: { min: 1000 }, words: 'Enter 1.000 or more.' },
	{ reason: 'above_max', meta: { max: 25000 }, words: 'Enter 25.000 or less.' },
	{ reason: 'not_duration', meta: {}, words: 'Use s, m or h after the number, such as 30s, 15m or 2h.' },
	{ reason: 'not_positive', meta: {}, words: 'Enter a length of time above zero.' },
	{ reason: 'not_option', meta: { options: ['newest', 'oldest'] }, words: 'Choose one of the options.' },
])('says why a value was not saved for the reason $reason', async ({ reason, meta, words }) => {
	answerWith(() =>
		HttpResponse.json(
			{ error: 'setting invalid', code: 'setting_invalid', meta: { key: 'per_page', reason, ...meta } },
			{ status: 422 },
		),
	)

	const failure = await failureOf(savePluginSettings('notes', { per_page: '0' }))

	expect(failure).toMatchObject({ message: words, settingKey: 'per_page' })
})

test.each(['below_min', 'above_max', 'environment_only', 'constructor'])(
	'says in the words of the code why a value was not saved for the reason %s with no bound',
	async (reason) => {
		answerWith(() =>
			HttpResponse.json(
				{ error: 'setting invalid', code: 'setting_invalid', meta: { key: 'per_page', reason } },
				{ status: 422 },
			),
		)

		const failure = await failureOf(savePluginSettings('notes', { per_page: '0' }))

		expect(failure).toMatchObject({
			message: 'The value of per_page does not fit this setting. Check what it takes and save again.',
		})
	},
)

test('names no setting when an answer that rejects a value leaves its key out', async () => {
	answerWith(() => HttpResponse.json({ error: 'setting invalid', code: 'setting_invalid' }, { status: 422 }))

	const failure = await failureOf(savePluginSettings('notes', { title: '' }))

	expect(failure).toMatchObject({ code: 'setting_invalid', settingKey: undefined, message: 'setting invalid' })
})

test('reads null, not a failure to try again, for a plugin the site does not have', async () => {
	answerWith(unknownPluginAnswer)

	expect(await fetchPluginSettings('notes')).toBeNull()
})

test('names the unknown plugin and no setting when a save finds no plugin', async () => {
	answerWith(unknownPluginAnswer)

	expect(await failureOf(savePluginSettings('notes', { title: '' }))).toMatchObject({
		code: 'plugin_unknown',
		settingKey: undefined,
		message: 'No plugin called notes is part of this site. Go back to Plugins to see the ones it has.',
	})
})

test.each(REQUESTS)('says something went wrong when a $purpose fails with no reason', async ({ send }) => {
	answerWith(() => new HttpResponse('not json at all', { status: 500 }))

	expect(await failureOf(send())).toMatchObject({ code: undefined, settingKey: undefined, message: NO_REASON })
})

test.each(REQUESTS)('stops a $purpose when the signal it was handed ends', async ({ send }) => {
	answerWith(() => new Promise<never>(() => {}))
	const requestController = new AbortController()

	const request = send(requestController.signal)
	requestController.abort()

	await expect(request).rejects.toThrow()
})
