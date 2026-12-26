// SPDX-License-Identifier: Apache-2.0

import { ACTIVATE_PLUGINS, Notice, can, speak, useSession } from '@gophenberg/frontend-sdk'
import '@gophenberg/frontend-sdk/dataviews'
import { ErrorNotice, LoadingScreen, Page, PageBreadcrumb, PageBreadcrumbs, useToaster } from '@gopherium/godmin'
import { SettingsForm, canShowRejection, formValues, settingChanges } from '@gopherium/godmin/settings-form'
import type { Setting, SettingChanges, SettingRejection, SettingValues } from '@gopherium/godmin/settings-form'
import {
	notifyManager,
	queryOptions,
	useIsMutating,
	useMutation,
	useQuery,
	useQueryClient,
} from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { __, sprintf } from '@wordpress/i18n'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import type { ReactNode, RefObject } from 'react'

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
 * Returns the query that reads the settings of a plugin, kept until its page closes.
 * @param pluginId - The id of the plugin.
 * @returns The key, the read and how long its answer is kept.
 */
function pluginSettingsQuery(pluginId: string) {
	return queryOptions({
		queryKey: ['plugin-settings', pluginId],
		queryFn: ({ signal }) => fetchPluginSettings(pluginId, signal),
		staleTime: Infinity,
		gcTime: 0,
	})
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
 * Renders the settings page of the plugin an address names, with no read of its settings while a save runs.
 * @param props - The id the address names.
 * @returns The page element, for whichever state the read of the settings is in.
 */
function SettingsOfPlugin({ pluginId }: { pluginId: string }) {
	const settingsQueryOptions = pluginSettingsQuery(pluginId)
	const isSaving = useIsMutating({ mutationKey: settingsQueryOptions.queryKey }) > 0
	const settingsQuery = useQuery({
		...settingsQueryOptions,
		enabled: !isSaving,
		select: (storedPluginSettings) => storedPluginSettings && translatedPluginSettings(storedPluginSettings),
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
	return <PluginSettingsEditor pluginSettings={pluginSettings} areSettingsStale={settingsQuery.isStale} />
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

/** What the page with the form of a plugin's settings takes. */
interface PluginSettingsEditorProps {
	/** The plugin and its settings as the server last answered them. */
	pluginSettings: PluginSettings
	/** Whether a save failed since that answer. */
	areSettingsStale: boolean
}

/** The edits of a form nobody typed in. */
const NO_EDITS: SettingValues = {}

/** One save of the settings of a plugin. */
interface SettingsSave {
	/** The text of each changed setting, by key. */
	changes: SettingChanges
	/** The value typed for each changed setting, by key. */
	submittedEdits: SettingValues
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
 * Tells whether the answer of a failed save was lost and no read since says what the server stores.
 * @param error - What the last save failed with, null when it did not fail.
 * @param areSettingsStale - Whether a save failed since the server last answered the settings.
 * @returns True while the server may store what the save sent.
 */
function isAnswerLost(error: Error | null, areSettingsStale: boolean): boolean {
	return areSettingsStale && error !== null && saveFailure(error).code === undefined
}

/**
 * Returns the edits that differ from what the server stores for a setting the reader may change.
 * @param storedSettings - The settings as the server stores them.
 * @param edits - The value the reader typed for each setting, by key.
 * @returns The edits a save would send, by key.
 */
function unsavedEdits(storedSettings: Setting[], edits: SettingValues): SettingValues {
	const changes = settingChanges(storedSettings, { ...formValues(storedSettings), ...edits })
	return Object.fromEntries(Object.keys(changes).map((key) => [key, edits[key]]))
}

/**
 * Returns the edits made since a save started, without those the save sent.
 * @param edits - The value the reader typed for each setting, by key.
 * @param submittedEdits - The value typed for each setting the save sent, by key.
 * @returns The edits on a setting the save did not send or with a value typed later, by key.
 */
function editsSinceSave(edits: SettingValues, submittedEdits: SettingValues): SettingValues {
	const laterEdits = Object.entries(edits).filter(
		([key, value]) => !Object.hasOwn(submittedEdits, key) || value !== submittedEdits[key],
	)
	return Object.fromEntries(laterEdits)
}

/**
 * Returns the edits to keep: those a save would send and those on a setting that an unanswered save sent too.
 * @param storedSettings - The settings as the server last answered them.
 * @param edits - The value the reader typed for each setting, by key.
 * @param unansweredEdits - The value typed for each setting a save without an answer sent, by key.
 * @returns The edits to keep, by key.
 */
function editsToKeep(storedSettings: Setting[], edits: SettingValues, unansweredEdits: SettingValues): SettingValues {
	const keysToKeep = { ...unsavedEdits(storedSettings, edits), ...unansweredEdits }
	return Object.fromEntries(Object.entries(edits).filter(([key]) => Object.hasOwn(keysToKeep, key)))
}

/**
 * Tells whether the server stores every change a save sent.
 * @param storedSettings - The settings as the server stores them.
 * @param changes - The text the save sent for each setting, by key.
 * @returns True when the text sent for each setting, its outer spaces aside, is its saved value.
 */
function isEveryChangeStored(storedSettings: Setting[], changes: SettingChanges): boolean {
	const savedSettings = storedSettings.filter(({ source }) => source === 'saved')
	const savedTexts = new Map(savedSettings.map(({ key, value }) => [key, value]))
	return Object.entries(changes).every(([key, text]) => savedTexts.get(key) === text.trim())
}

/**
 * Returns the message that says how a failed save ended, once the settings the server stores tell.
 * @param storedSettings - The settings as the server stores them.
 * @param failedSave - The text and the value of each setting the save sent.
 * @param failure - Why the save failed, with no code when its answer was lost.
 * @returns That a save without an answer worked, why none of the edits can be saved any more, else nothing.
 */
function failedSaveResultMessage(
	storedSettings: Setting[],
	{ changes, submittedEdits }: SettingsSave,
	{ code, message }: PluginSettingsError,
): string | undefined {
	if (code === undefined && isEveryChangeStored(storedSettings, changes)) {
		return __('Settings saved.', 'gophenberg')
	}
	const canSaveAgain = Object.keys(unsavedEdits(storedSettings, submittedEdits)).length > 0
	return canSaveAgain ? undefined : sprintf(__('Could not save the settings. %s', 'gophenberg'), message)
}

/**
 * Returns the ref of the element that has the focus, or had it until the page removed it or turned it off.
 * @returns The ref, empty before the first focus and after a press outside the element.
 */
function useFocusedElementRef(): RefObject<Element | null> {
	const focusedElementRef = useRef<Element>(null)
	useEffect(() => {
		/**
		 * Stores the element that takes the focus.
		 * @param event - The move of the focus.
		 */
		const storeFocusedElement = (event: FocusEvent) => {
			focusedElementRef.current = event.target as Element
		}
		/**
		 * Forgets the element that has the focus once the reader presses outside it.
		 * @param event - The press.
		 */
		const forgetFocusedElement = (event: PointerEvent) => {
			if (!focusedElementRef.current?.contains(event.target as Node)) {
				focusedElementRef.current = null
			}
		}
		document.addEventListener('pointerdown', forgetFocusedElement, true)
		document.addEventListener('focusin', storeFocusedElement, true)
		return () => {
			document.removeEventListener('pointerdown', forgetFocusedElement, true)
			document.removeEventListener('focusin', storeFocusedElement, true)
		}
	}, [])
	return focusedElementRef
}

/**
 * Moves the focus to Save changes when new settings remove or turn off the element that has it.
 * @param saveButtonRef - The Save changes button.
 * @param settings - The settings as the server last answered them.
 */
function useFocusAfterNewSettings(saveButtonRef: RefObject<HTMLButtonElement | null>, settings: Setting[]) {
	const focusedElementRef = useFocusedElementRef()
	useEffect(() => {
		const focusedElement = focusedElementRef.current
		const isFocusLost = focusedElement?.isConnected === false || focusedElement?.matches(':disabled')
		if (isFocusLost) {
			saveButtonRef.current?.focus()
		}
	}, [focusedElementRef, saveButtonRef, settings])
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
 * @param editorProps - The plugin with its settings as the server last answered them, and whether a later read is due.
 * @param saveButtonRef - The Save changes button.
 * @returns The values, their edit, whether they changed, the save, whether it runs and how the last one failed.
 */
function usePluginSettingsForm(
	{ pluginSettings: { plugin, settings }, areSettingsStale }: PluginSettingsEditorProps,
	saveButtonRef: RefObject<HTMLButtonElement | null>,
) {
	const queryClient = useQueryClient()
	const toaster = useToaster()
	const writeTimeout = useWriteTimeout()
	const { queryKey } = pluginSettingsQuery(plugin)
	const [edits, setEdits] = useState<SettingValues>({})
	const values = useMemo(() => ({ ...formValues(settings), ...unsavedEdits(settings, edits) }), [settings, edits])
	const { rejection, showRejection, clearRejection } = useSpokenRejection(settings)
	const [failureMessage, setFailureMessage] = useState<string>()
	const [lastEndedSave, setLastEndedSave] = useState<SettingsSave>()
	const unsavedChanges = settingChanges(settings, values)
	const hasChanges = Object.keys(unsavedChanges).length > 0
	/**
	 * Shows why a save failed, under the box of the rejected setting while it holds the rejected text, else in the notice.
	 * @param failure - The message and the key of the rejected setting, if one was rejected.
	 * @param changes - The text the save sent for each setting, by key.
	 */
	const showFailure = ({ message, settingKey }: PluginSettingsError, changes: SettingChanges) => {
		const isRejectedTextInForm = settingKey !== undefined && unsavedChanges[settingKey] === changes[settingKey]
		if (isRejectedTextInForm && canShowRejection(settings, settingKey)) {
			showRejection({ key: settingKey, message })
			return
		}
		setFailureMessage(message)
	}
	const saveMutation = useMutation({
		mutationKey: queryKey,
		mutationFn: ({ changes }: SettingsSave) => savePluginSettings(plugin, changes, timeLimitSignal(writeTimeout)),
		networkMode: 'always',
		onMutate: () => {
			clearRejection()
			setFailureMessage(undefined)
			return queryClient.cancelQueries({ queryKey })
		},
		onSuccess: (storedPluginSettings, { submittedEdits }) => {
			queryClient.setQueryData(queryKey, (cachedPluginSettings) =>
				cachedPluginSettings === undefined ? undefined : storedPluginSettings,
			)
			toaster.show(__('Settings saved.', 'gophenberg'))
			notifyManager.schedule(() => setEdits((currentEdits) => editsSinceSave(currentEdits, submittedEdits)))
		},
		onError: (error, { changes }) => {
			const failure = saveFailure(error)
			showFailure(failure, changes)
			if (failure.code !== undefined) {
				setEdits((currentEdits) => unsavedEdits(settings, currentEdits))
			}
			void queryClient.invalidateQueries({ queryKey })
		},
	})
	const { isPending: isSaving } = saveMutation
	const submittedEdits = saveMutation.variables?.submittedEdits ?? NO_EDITS
	const resultMessage = saveMutation.isError
		? failedSaveResultMessage(settings, saveMutation.variables, saveFailure(saveMutation.error))
		: undefined
	if (failureMessage !== undefined && !hasChanges) {
		setFailureMessage(undefined)
	}
	if (resultMessage !== undefined && lastEndedSave !== saveMutation.variables) {
		setLastEndedSave(saveMutation.variables)
		setFailureMessage(undefined)
		setEdits(editsSinceSave(edits, submittedEdits))
	}
	useFocusAfterNewSettings(saveButtonRef, settings)
	useEffect(() => {
		if (resultMessage !== undefined) {
			toaster.show(resultMessage)
		}
	}, [resultMessage, toaster])
	const isSaveUnanswered = isSaving || isAnswerLost(saveMutation.error, areSettingsStale)
	const unansweredEdits = isSaveUnanswered ? submittedEdits : NO_EDITS
	return {
		values,
		editValues: (newEdits: Partial<SettingValues>) =>
			setEdits((currentEdits) => editsToKeep(settings, { ...currentEdits, ...newEdits }, unansweredEdits)),
		hasChanges,
		saveChanges: (changes: SettingChanges) => {
			setEdits(editsToKeep(settings, edits, unansweredEdits))
			saveMutation.mutate({ changes, submittedEdits: unsavedEdits(settings, edits) })
		},
		isSaving,
		rejection,
		failureMessage,
	}
}

/**
 * Renders the settings page of a plugin with the form of its settings, starting from what the server answers.
 * @param props - The plugin with its settings and whether a later read is due.
 * @returns The page element, Save changes in its header and a failed save in a notice above the card.
 */
function PluginSettingsEditor({ pluginSettings, areSettingsStale }: PluginSettingsEditorProps) {
	const formId = useId()
	const saveButtonRef = useRef<HTMLButtonElement>(null)
	const labels = useMemo(() => settingsFormLabels(), [])
	const settingsForm = usePluginSettingsForm({ pluginSettings, areSettingsStale }, saveButtonRef)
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
