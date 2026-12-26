// SPDX-License-Identifier: Apache-2.0

import type { Setting, SettingChanges } from '@gopherium/godmin/settings-form'
import { z } from 'zod'

import { rejectionText } from './words'
import type { RejectedSettingsRequest } from './words'

/** One setting as the server describes it, any key it does not name left out. */
const settingSchema = z.object({
	key: z.string(),
	type: z.enum(['text', 'count', 'flag', 'duration', 'choice', 'lines', 'secret']),
	label: z.string().optional(),
	help: z.string().optional(),
	min: z.number().optional(),
	max: z.number().optional(),
	options: z.array(z.string()).optional(),
	value: z.string().optional(),
	source: z.enum(['environment', 'saved', 'default']),
	env: z.string(),
})

/** The answer to a read and to a save of the settings of a plugin. */
const pluginSettingsSchema = z.object({
	plugin: z.string(),
	name: z.string(),
	status: z.enum(['active', 'paused']),
	paused_step: z.string(),
	paused_reason: z.string(),
	settings: z.array(settingSchema),
})

/** The answer to a request the server rejects, any other data it carries kept. */
const rejectionSchema = z.object({
	error: z.string(),
	code: z.string().optional(),
	meta: z
		.looseObject({
			key: z.string().optional(),
			reason: z.string().optional(),
			min: z.number().optional(),
			max: z.number().optional(),
		})
		.default({}),
})

/** A plugin with its state and each setting it declares. */
export interface PluginSettings {
	/** The plugin's id. */
	plugin: string
	/** The plugin's name. */
	name: string
	/** The state the plugin stands in. */
	status: 'active' | 'paused'
	/** The step a paused plugin failed at, empty for an active one. */
	paused_step: string
	/** The error of a paused plugin, as it gave it, empty for an active one. */
	paused_reason: string
	/** The settings in the order the manifest declares them, none when they were rejected at start. */
	settings: Setting[]
}

/** The codes of the answers about one setting, whose data names its key. */
const codesAboutOneSetting = new Set<string | undefined>([
	'setting_invalid',
	'setting_locked',
	'plugin_setting_unknown',
])

/** What the server names when it rejects a request about the settings of a plugin. */
interface RejectionDetails {
	/** The code of the answer, if any. */
	code?: string
	/** The key of the setting the answer is about, if it is about one. */
	settingKey?: string
}

/** A failed request about the settings of a plugin, its message in the reader's language. */
export class PluginSettingsError extends Error {
	/** The code the server answered with, if any. */
	readonly code: string | undefined
	/** The key of the setting the message is about, if it is about one. */
	readonly settingKey: string | undefined

	/**
	 * Holds the message, the code and the key of the setting the message is about.
	 * @param message - The words for the reader.
	 * @param details - The code and the key the server names, none when it did not reject the request.
	 */
	constructor(message: string, { code, settingKey }: RejectionDetails = {}) {
		super(message)
		this.code = code
		this.settingKey = settingKey
	}
}

/**
 * Returns the address the server answers the settings of a plugin at.
 * @param pluginId - The id of the plugin.
 * @returns The address.
 */
function pluginSettingsUrl(pluginId: string): string {
	return `/api/plugin-admin/${encodeURIComponent(pluginId)}/settings`
}

/**
 * Returns a plugin with its state and its settings, raising when they cannot be read.
 * @param pluginId - The id of the plugin.
 * @param signal - The signal that stops the request, none for no limit.
 * @returns The plugin and its settings, null for a plugin the site does not have.
 */
export async function fetchPluginSettings(pluginId: string, signal?: AbortSignal): Promise<PluginSettings | null> {
	const response = await fetch(pluginSettingsUrl(pluginId), { signal })
	return pluginSettingsFrom(response).catch(nullForUnknownPlugin)
}

/**
 * Returns null for the error of a plugin the site does not have, raising any other error again.
 * @param error - What the read failed with.
 * @returns Null.
 */
function nullForUnknownPlugin(error: unknown): null {
	if (error instanceof PluginSettingsError && error.code === 'plugin_unknown') {
		return null
	}
	throw error
}

/**
 * Saves changes to the settings of a plugin, raising when they cannot be saved.
 * @param pluginId - The id of the plugin.
 * @param changes - The text of each changed setting, by key.
 * @param signal - The signal that stops the request, none for no limit.
 * @returns The plugin and its settings as the server stored them.
 */
export async function savePluginSettings(
	pluginId: string,
	changes: SettingChanges,
	signal?: AbortSignal,
): Promise<PluginSettings> {
	const response = await fetch(pluginSettingsUrl(pluginId), {
		method: 'PATCH',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(changes),
		signal,
	})
	return pluginSettingsFrom(response)
}

/**
 * Returns the plugin settings an answer holds, raising when the server rejected the request.
 * @param response - The answer the server gave.
 * @returns The plugin and its settings.
 */
async function pluginSettingsFrom(response: Response): Promise<PluginSettings> {
	if (!response.ok) {
		throw await errorFrom(response)
	}
	return pluginSettingsSchema.parse(await response.json())
}

/**
 * Returns the error a rejected request raises.
 * @param response - The answer the server gave.
 * @returns The error, with the general words when the answer cannot be read.
 */
async function errorFrom(response: Response): Promise<PluginSettingsError> {
	const parseResult = rejectionSchema.safeParse(await response.json().catch(() => null))
	const rejectedRequest: RejectedSettingsRequest = parseResult.data ?? { error: '', meta: {} }
	const settingKey = codesAboutOneSetting.has(rejectedRequest.code) ? rejectedRequest.meta.key : undefined
	return new PluginSettingsError(rejectionText(rejectedRequest), { code: rejectedRequest.code, settingKey })
}
