// SPDX-License-Identifier: Apache-2.0

import type { Setting, SettingsFormLabels } from '@gopherium/godmin/settings-form'
import { __, _x, sprintf } from '@wordpress/i18n'

import { errorText } from '../i18n/errors'
import type { Refused } from '../i18n/errors'
import { everyDecimal } from '../i18n/numbers'
import { manifestText } from '../pluginsscreen/words'
import type { PluginSettings } from './api'

/** The data of an answer about one setting, its reason and bounds about a value the setting does not take. */
interface RejectedSetting {
	/** The key of the setting. */
	key?: string
	/** The reason the setting does not take the value. */
	reason?: string
	/** The least number the setting takes. */
	min?: number
	/** The greatest number the setting takes. */
	max?: number
}

/** What the server answers when it rejects a request about the settings of a plugin. */
export interface RejectedSettingsRequest extends Refused {
	/** The data the answer carries, empty when it carries none. */
	meta: RejectedSetting & Record<string, unknown>
}

/**
 * Returns the sentence of the reason a setting does not take a value, read fresh so the loaded catalogue answers.
 * @param rejectedSetting - The reason and the bounds the server names.
 * @returns The sentence, a bound in the format locale, none for a reason with no sentence or whose bound is missing.
 */
function reasonSentence({ reason, min, max }: RejectedSetting): string | undefined {
	const sentences = new Map<string | undefined, string>([
		['not_whole', __('Type a whole number.', 'gophenberg')],
		['not_duration', __('Use s, m or h after the number, such as 30s, 15m or 2h.', 'gophenberg')],
		['not_positive', __('Enter a length of time above zero.', 'gophenberg')],
		['not_option', __('Choose one of the options.', 'gophenberg')],
	])
	if (min !== undefined) {
		sentences.set('below_min', sprintf(__('Enter %s or more.', 'gophenberg'), everyDecimal(min)))
	}
	if (max !== undefined) {
		sentences.set('above_max', sprintf(__('Enter %s or less.', 'gophenberg'), everyDecimal(max)))
	}
	return sentences.get(reason)
}

/**
 * Returns the words of a rejected request about the settings of a plugin, in the reader's language.
 * @param rejectedRequest - What the server answered.
 * @returns The sentence of the reason a value was rejected, else the words of the code.
 */
export function rejectionText(rejectedRequest: RejectedSettingsRequest): string {
	const valueSentence =
		rejectedRequest.code === 'setting_invalid' ? reasonSentence(rejectedRequest.meta) : undefined
	return valueSentence ?? errorText(rejectedRequest)
}

/**
 * Returns every word the form shows that the settings do not give, read fresh so the loaded catalogue answers.
 * @returns The help of a locked setting and of a secret, the words of an empty secret and the hint of a duration.
 */
export function settingsFormLabels(): SettingsFormLabels {
	return {
		environmentLockHelp: (env) =>
			sprintf(
				__(
					'Your server sets this with %s, so it cannot be changed here. Ask whoever looks after your site to change it.',
					'gophenberg',
				),
				env,
			),
		secretInEnvironmentHelp: (env) =>
			sprintf(__('Your server sets this secret with %s. Its value never shows here.', 'gophenberg'), env),
		emptySecretHelp: (env) =>
			sprintf(__('Ask whoever looks after your site to set %s on the server.', 'gophenberg'), env),
		emptySecretPlaceholder: _x('Not set', 'secret', 'gophenberg'),
		durationHint: __('Write a number and a unit, such as 30s, 15m or 2h.', 'gophenberg'),
	}
}

/**
 * Returns a text a manifest may leave out in the reader's language.
 * @param text - The text, in English as the manifest wrote it, if it wrote one.
 * @returns The catalogue's text, none for a text the manifest leaves out.
 */
function optionalManifestText(text: string | undefined): string | undefined {
	return text === undefined ? undefined : manifestText(text)
}

/**
 * Returns a setting with the label and the help its manifest wrote in the reader's language.
 * @param setting - The setting as the server describes it.
 * @returns The setting, with no label or no help where the manifest leaves it out.
 */
function translatedSetting(setting: Setting): Setting {
	return { ...setting, label: optionalManifestText(setting.label), help: optionalManifestText(setting.help) }
}

/**
 * Returns the settings of a plugin with every text its manifest wrote in the reader's language.
 * @param pluginSettings - The settings as the server answers them.
 * @returns The settings, the name of the plugin translated beside the label and the help of each one.
 */
export function translatedPluginSettings(pluginSettings: PluginSettings): PluginSettings {
	return {
		...pluginSettings,
		name: manifestText(pluginSettings.name),
		settings: pluginSettings.settings.map(translatedSetting),
	}
}
