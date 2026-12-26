// SPDX-License-Identifier: Apache-2.0

import { ACTIVATE_PLUGINS, Notice, can, speak, useSession } from '@gophenberg/frontend-sdk'
import '@gophenberg/frontend-sdk/dataviews'
import { ErrorNotice, LoadingScreen, Page, PageBreadcrumb, PageBreadcrumbs, useToaster } from '@gopherium/godmin'
import { SettingsForm, canShowRejection, formValues, settingChanges } from '@gopherium/godmin/settings-form'
import type { Setting, SettingChanges, SettingRejection, SettingValues } from '@gopherium/godmin/settings-form'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { __, sprintf } from '@wordpress/i18n'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'

import { DiscardChangesDialog } from '../DiscardChangesDialog'
import { errorText } from '../i18n/errors'
import { PausedReason } from '../pluginspage'
import { pluginsMenuItem } from '../pluginsscreen/nav'
import { pausedSentence } from '../pluginsscreen/words'
import { SaveChangesButton } from '../SaveChangesButton'
import { SaveFailedNotice } from '../SaveFailedNotice'
import { SettingsCard } from '../settings/SettingsCard'
import { useWriteTimeout } from '../settings/useListSettings'
import { timeLimitSignal } from '../timeLimitSignal'
import { PluginSettingsError, fetchPluginSettings, savePluginSettings } from './api'
import type { PluginSettings } from './api'
import { settingsFormLabels, translatedPluginSettings } from './words'

/**
 * Returns the key the settings of a plugin are cached under.
 * @param pluginId - The id of the plugin.
 * @returns The query key.
 */
function pluginSettingsQueryKey(pluginId: string): string[] {
	return ['plugin-settings', pluginId]
}

/**
 * Renders the settings page of one plugin, read afresh for each address.
 * @returns The plugin settings screen element.
 */
export function PluginSettingsScreen() {
	const { pluginId } = useParams({ from: '/framed/admin/plugins/$pluginId/settings' })
	return <SettingsOfPlugin key={pluginId} pluginId={pluginId} />
}

/**
 * Renders the settings page of the plugin an address names in whichever state the read of its settings is in.
 * @param props - The id the address names.
 * @returns The page element.
 */
function SettingsOfPlugin({ pluginId }: { pluginId: string }) {
	const settingsQuery = useQuery({
		queryKey: pluginSettingsQueryKey(pluginId),
		queryFn: ({ signal }) => fetchPluginSettings(pluginId, signal),
		select: (storedPluginSettings) => storedPluginSettings && translatedPluginSettings(storedPluginSettings),
		staleTime: Infinity,
		gcTime: 0,
	})
	const pluginSettings = settingsQuery.data
	if (pluginSettings === undefined) {
		return (
			<PluginSettingsPage>
				{settingsQuery.isError ? (
					<ErrorNotice>
						{__('The settings could not be read, so nothing can be changed here yet.', 'gophenberg')}
					</ErrorNotice>
				) : (
					<LoadingScreen label={__('Loading the settings.', 'gophenberg')} />
				)}
			</PluginSettingsPage>
		)
	}
	if (pluginSettings === null) {
		return (
			<PluginSettingsPage>
				<ErrorNotice>
					{errorText({ error: '', code: 'plugin_unknown', meta: { plugin: pluginId } })}
				</ErrorNotice>
			</PluginSettingsPage>
		)
	}
	if (pluginSettings.settings.length === 0) {
		return (
			<PluginSettingsPage pluginName={pluginSettings.name}>
				<div className="gophenberg-settings">
					<NoSettingsNotice pluginSettings={pluginSettings} />
				</div>
			</PluginSettingsPage>
		)
	}
	return <PluginSettingsEditor pluginSettings={pluginSettings} />
}

/** What the frame of the settings page of a plugin takes. */
interface PluginSettingsPageProps {
	/** The name of the plugin, none before its settings are read. */
	pluginName?: string
	/** The header actions, none while the page has nothing to save. */
	actions?: ReactNode
	/** The content of the page. */
	children: ReactNode
}

/**
 * Renders the frame of a plugin's settings page, with a link back to Plugins for a reader who may open that screen.
 * @param props - The name of the plugin, the header actions and the content.
 * @returns The page element, titled after the plugin once its name is read.
 */
function PluginSettingsPage({ pluginName, actions, children }: PluginSettingsPageProps) {
	const canOpenPlugins = can(useSession().data, ACTIVATE_PLUGINS)
	return (
		<Page
			title={pluginName ?? __('Plugin settings', 'gophenberg')}
			headingLevel={2}
			subtitle={
				pluginName === undefined
					? undefined
					: sprintf(__('Choose how the %s plugin works.', 'gophenberg'), pluginName)
			}
			breadcrumbs={
				canOpenPlugins && (
					<PageBreadcrumbs label={__('Breadcrumbs', 'gophenberg')}>
						<PageBreadcrumb render={<Link to="/plugins" activeOptions={{ exact: true }} />}>
							{pluginsMenuItem.label}
						</PageBreadcrumb>
					</PageBreadcrumbs>
				)
			}
			actions={actions}
		>
			{children}
		</Page>
	)
}

/**
 * Renders the notice that takes the place of the form of a plugin with no settings to show.
 * @param props - The plugin and its settings.
 * @returns Why the plugin is paused and whom to ask, or that an active one has no settings.
 */
function NoSettingsNotice({ pluginSettings }: { pluginSettings: PluginSettings }) {
	if (pluginSettings.status === 'paused') {
		return (
			<PausedPluginNotice pluginSettings={pluginSettings}>
				{__('Ask whoever looks after your site to fix it and restart the site.', 'gophenberg')}
			</PausedPluginNotice>
		)
	}
	return (
		<Notice.Root intent="info">
			<Notice.Description>
				{sprintf(__('The %s plugin has no settings.', 'gophenberg'), pluginSettings.name)}
			</Notice.Description>
		</Notice.Root>
	)
}

/**
 * Renders the notice that a plugin is paused, with why it paused and what follows from it.
 * @param props - The plugin and the sentence that says what follows.
 * @returns The notice element.
 */
function PausedPluginNotice({ pluginSettings, children }: { pluginSettings: PluginSettings; children: string }) {
	return (
		<Notice.Root intent="warning">
			<Notice.Title>{sprintf(__('The %s plugin is paused.', 'gophenberg'), pluginSettings.name)}</Notice.Title>
			<Notice.Description>
				<PausedReason plugin={pluginSettings} sentenceOf={pausedSentence} />
			</Notice.Description>
			<Notice.Description>{children}</Notice.Description>
		</Notice.Root>
	)
}

/** One save of the settings of a plugin. */
interface SettingsSave {
	/** The text of each changed setting, by key. */
	changes: SettingChanges
	/** The values the form had when the save started. */
	submittedValues: SettingValues
}

/**
 * Returns a failed save as a plugin settings error, with the general words when the server did not reject it.
 * @param error - What the save failed with.
 * @returns The plugin settings error.
 */
function saveFailure(error: Error): PluginSettingsError {
	return error instanceof PluginSettingsError ? error : new PluginSettingsError(errorText({ error: '' }))
}

/**
 * Returns the values of a form after a save: the stored ones, and each edit made meanwhile that can still be saved.
 * @param storedSettings - The settings as the server stored them.
 * @param submittedValues - The values the form had when the save started.
 * @param currentValues - The values the form has now.
 * @returns The value of each setting, by key.
 */
function valuesAfterSave(
	storedSettings: Setting[],
	submittedValues: SettingValues,
	currentValues: SettingValues,
): SettingValues {
	const editsDuringSave = Object.keys(settingChanges(storedSettings, currentValues))
		.filter((key) => currentValues[key] !== submittedValues[key])
		.map((key) => [key, currentValues[key]])
	return { ...formValues(storedSettings), ...Object.fromEntries(editsDuringSave) }
}

/**
 * Holds the rejection of one value, spoken when it is about a list or showing it leaves the focus where it was.
 * @param settings - The settings of the form.
 * @returns The rejection, if any, the function that shows one and the function that takes it away.
 */
function useSpokenRejection(settings: Setting[]) {
	const [rejection, setRejection] = useState<SettingRejection>()
	const focusedElementAtRejectionRef = useRef<Element>(null)
	const isAboutList = settings.some(({ key, type }) => type === 'lines' && key === rejection?.key)
	useEffect(() => {
		if (rejection === undefined) {
			return
		}
		const isFocusUnmoved = document.activeElement === focusedElementAtRejectionRef.current
		if (isAboutList || isFocusUnmoved) {
			speak(rejection.message, 'assertive')
		}
	}, [rejection, isAboutList])
	/**
	 * Shows a rejection and keeps which element had the focus before it.
	 * @param serverRejection - The key and the message of the rejected setting.
	 */
	const showRejection = (serverRejection: SettingRejection) => {
		focusedElementAtRejectionRef.current = document.activeElement
		setRejection(serverRejection)
	}
	return { rejection, showRejection, clearRejection: () => setRejection(undefined) }
}

/**
 * Returns the values and the save of a form over the settings of a plugin.
 * @param pluginSettings - The plugin and its settings as the server last answered them.
 * @returns The values, their edit, whether they changed, the save, whether it runs and how the last one failed.
 */
function usePluginSettingsForm({ plugin, settings }: PluginSettings) {
	const queryClient = useQueryClient()
	const toaster = useToaster()
	const writeTimeout = useWriteTimeout()
	const [values, setValues] = useState(() => formValues(settings))
	const { rejection, showRejection, clearRejection } = useSpokenRejection(settings)
	const [failureMessage, setFailureMessage] = useState<string>()
	const unsavedChanges = settingChanges(settings, values)
	const hasChanges = Object.keys(unsavedChanges).length > 0
	if (failureMessage !== undefined && !hasChanges) {
		setFailureMessage(undefined)
	}
	const saveMutation = useMutation({
		mutationFn: ({ changes }: SettingsSave) => savePluginSettings(plugin, changes, timeLimitSignal(writeTimeout)),
		networkMode: 'always',
		onMutate: () => {
			clearRejection()
			setFailureMessage(undefined)
		},
		onSuccess: (storedPluginSettings, { submittedValues }) => {
			toaster.show(__('Settings saved.', 'gophenberg'))
			queryClient.setQueryData<PluginSettings>(pluginSettingsQueryKey(plugin), (cachedPluginSettings) =>
				cachedPluginSettings === undefined ? undefined : storedPluginSettings,
			)
			setValues((currentValues) => valuesAfterSave(storedPluginSettings.settings, submittedValues, currentValues))
		},
		onError: (error, { changes }) => {
			const { message, settingKey } = saveFailure(error)
			const isRejectedTextInForm = settingKey !== undefined && unsavedChanges[settingKey] === changes[settingKey]
			if (isRejectedTextInForm && canShowRejection(settings, settingKey)) {
				showRejection({ key: settingKey, message })
				return
			}
			setFailureMessage(message)
		},
	})
	return {
		values,
		editValues: (edits: Partial<SettingValues>) => setValues((currentValues) => ({ ...currentValues, ...edits })),
		hasChanges,
		saveChanges: (changes: SettingChanges) => saveMutation.mutate({ changes, submittedValues: values }),
		isSaving: saveMutation.isPending,
		rejection,
		failureMessage,
	}
}

/**
 * Renders the settings page of a plugin with the form of its settings, starting from what the server answers.
 * @param props - The plugin and its settings.
 * @returns The page element, Save changes in its header and a failed save in a notice above the card.
 */
function PluginSettingsEditor({ pluginSettings }: { pluginSettings: PluginSettings }) {
	const formId = useId()
	const saveButtonRef = useRef<HTMLButtonElement>(null)
	const labels = useMemo(() => settingsFormLabels(), [])
	const settingsForm = usePluginSettingsForm(pluginSettings)
	const { hasChanges, isSaving } = settingsForm
	return (
		<PluginSettingsPage
			pluginName={pluginSettings.name}
			actions={
				<SaveChangesButton
					buttonRef={saveButtonRef}
					formId={formId}
					hasChanges={hasChanges}
					isSaving={isSaving}
				/>
			}
		>
			<div className="gophenberg-settings">
				<SaveFailedNotice failureMessage={settingsForm.failureMessage} saveButtonRef={saveButtonRef} />
				{pluginSettings.status === 'paused' && (
					<PausedPluginNotice pluginSettings={pluginSettings}>
						{__('Saved changes reach it when the site restarts.', 'gophenberg')}
					</PausedPluginNotice>
				)}
				<SettingsCard title={__('Settings', 'gophenberg')}>
					<SettingsForm
						id={formId}
						settings={pluginSettings.settings}
						values={settingsForm.values}
						onChange={settingsForm.editValues}
						isSaving={isSaving}
						onSave={settingsForm.saveChanges}
						rejection={settingsForm.rejection}
						labels={labels}
					/>
				</SettingsCard>
			</div>
			<DiscardChangesDialog isDirty={hasChanges} isSaving={isSaving} />
		</PluginSettingsPage>
	)
}
