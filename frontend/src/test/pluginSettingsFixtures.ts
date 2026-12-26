// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import type { Setting } from '@gopherium/godmin/settings-form'

import type { PluginSettings } from '../pluginsettingsscreen/api'

/** The address the server answers the settings of the plugin called Notes at. */
export const NOTES_SETTINGS_URL = '/api/plugin-admin/notes/settings'

/** A text setting whose value the site saved. */
export const TITLE_SETTING: Setting = {
	key: 'title',
	type: 'text',
	label: 'Title',
	help: 'Shown above the notes.',
	value: 'Field Notes',
	source: 'saved',
	env: 'GOPHENBERG_PLUGIN_NOTES__TITLE',
}

/** A count setting from 1 to 50 at its default. */
export const PER_PAGE_SETTING: Setting = {
	key: 'per_page',
	type: 'count',
	label: 'Notes per page',
	help: 'How many notes a page holds.',
	min: 1,
	max: 50,
	value: '10',
	source: 'default',
	env: 'GOPHENBERG_PLUGIN_NOTES__PER_PAGE',
}

/** A flag setting whose value the site saved. */
export const OPEN_SETTING: Setting = {
	key: 'open',
	type: 'flag',
	label: 'Open to every reader',
	value: 'true',
	source: 'saved',
	env: 'GOPHENBERG_PLUGIN_NOTES__OPEN',
}

/** A duration setting at its default. */
export const KEEP_FOR_SETTING: Setting = {
	key: 'keep_for',
	type: 'duration',
	label: 'Keep a note for',
	help: 'How long a note stays.',
	value: '720h',
	source: 'default',
	env: 'GOPHENBERG_PLUGIN_NOTES__KEEP_FOR',
}

/** A choice setting of two options at its default. */
export const ORDER_SETTING: Setting = {
	key: 'order',
	type: 'choice',
	label: 'Order',
	options: ['newest', 'oldest'],
	value: 'newest',
	source: 'default',
	env: 'GOPHENBERG_PLUGIN_NOTES__ORDER',
}

/** A list setting of one item at its default, with no help. */
export const TAGS_SETTING: Setting = {
	key: 'tags',
	type: 'lines',
	label: 'Tags',
	value: 'news',
	source: 'default',
	env: 'GOPHENBERG_PLUGIN_NOTES__TAGS',
}

/** A secret setting the server's environment holds no value for. */
export const API_KEY_SETTING: Setting = {
	key: 'api_key',
	type: 'secret',
	label: 'API key',
	source: 'default',
	env: 'GOPHENBERG_PLUGIN_NOTES__API_KEY',
}

/** The settings of an active plugin called Notes as the server answers them. */
export const NOTES_SETTINGS: PluginSettings = {
	plugin: 'notes',
	name: 'Notes',
	status: 'active',
	paused_step: '',
	paused_reason: '',
	settings: [TITLE_SETTING, PER_PAGE_SETTING],
}

/**
 * Returns the active plugin called Notes with the given settings in the place of its own.
 * @param settings - The settings, none for a plugin with nothing to set.
 * @returns The plugin as the server answers it.
 */
export function notesWithSettings(...settings: Setting[]): PluginSettings {
	return { ...NOTES_SETTINGS, settings }
}

/**
 * Serves the settings of the plugin called Notes.
 * @param pluginSettings - The settings each read answers.
 */
export function serveNotesSettings(pluginSettings: PluginSettings = NOTES_SETTINGS) {
	server.use(http.get(NOTES_SETTINGS_URL, () => HttpResponse.json(pluginSettings)))
}
