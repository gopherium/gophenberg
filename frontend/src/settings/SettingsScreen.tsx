// SPDX-License-Identifier: Apache-2.0

import { Button, Stack, Text, ValidatedInputControl, speak } from '@gophenberg/frontend-sdk'
import { __, _x, sprintf } from '@wordpress/i18n'
import { ErrorNotice, LoadingScreen, Page, useToaster } from '@gopherium/godmin'
import { UnsavedChangesDialog } from '@gopherium/godmin/router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Card } from '@wordpress/ui'
import { useEffect, useId, useRef, useState } from 'react'
import type { ComponentProps, ReactNode } from 'react'

import { errorText } from '../i18n/errors'
import { SaveFailedNotice } from '../SaveFailedNotice'
import { SettingError, chooseSiteSettings, fetchSiteSettings } from './api'
import type { SettingField, SettingsAsked, SiteSettings } from './api'
import { useWriteTimeout } from './useListSettings'

/** The query naming the settings the site chose for itself. */
const settingsQueryKey = ['site-settings']

/** The fewest items a listing may carry. */
const minPerPage = 1

/** The most items a listing may carry. */
const maxPerPage = 100

/** The lowest quality a picture copy may be saved at. */
const minQuality = 1

/** The highest quality a picture copy may be saved at. */
const maxQuality = 100

/** What a box holds when it names a whole number. */
const wholeNumberPattern = /^-?\d+$/

/** The server's message about one setting, shown while its box holds the value it is about. */
interface FieldMessage {
	field: SettingField
	message: string
	value: number | undefined
}

/** What a box for a whole number takes beside the props of the WPDS field. */
type NumberBoxProps = Omit<
	ComponentProps<typeof ValidatedInputControl>,
	'value' | 'required' | 'customValidity'
> & {
	/** The text the box holds. */
	value: string
	/** The server's message about the value the box holds, if any. */
	rejectionMessage?: string
}

/**
 * Returns the whole number the typed text names, or nothing when it names none.
 * @param text - The text an administrator typed.
 * @returns The number, or undefined.
 */
function wholeNumberOf(text: string): number | undefined {
	return wholeNumberPattern.test(text) ? Number(text) : undefined
}

/**
 * Renders a box for a whole number, its message under it once the reader leaves it or sends the form.
 * @param props - The text, the server's message about it and the field's own props.
 * @returns The box.
 */
function NumberBox({ rejectionMessage, ...fieldProps }: NumberBoxProps) {
	const notWholeMessage =
		wholeNumberOf(fieldProps.value) === undefined ? __('Type a whole number.', 'gophenberg') : undefined
	const message = rejectionMessage ?? notWholeMessage
	return (
		<ValidatedInputControl
			{...fieldProps}
			customValidity={message === undefined ? undefined : { type: 'invalid', message }}
		/>
	)
}

/**
 * Shows the message of each box that fails, and speaks the one in a box that already held the focus.
 * @param form - The form holding the boxes.
 */
function reportBoxes(form: HTMLFormElement | null) {
	const box = document.activeElement
	form?.reportValidity()
	if (box === document.activeElement && box instanceof HTMLInputElement) {
		speak(box.validationMessage, 'assertive')
	}
}

/**
 * Returns a failed save as a setting error, carrying the plain words when it came from elsewhere.
 * @param error - What the save failed with.
 * @returns The setting error.
 */
function settingFailure(error: Error): SettingError {
	return error instanceof SettingError ? error : new SettingError(errorText({ error: '' }))
}

/**
 * Returns the box a failure names while that box still holds the value sent, or nothing.
 * @param fieldName - The setting the failure names, if any.
 * @param typedSettings - What each box holds now.
 * @param sentSettings - What the save sent.
 * @returns The box that can show the failure.
 */
function fieldStillHoldingSentValue(
	fieldName: SettingField | undefined,
	typedSettings: SettingsAsked,
	sentSettings: SettingsAsked,
) {
	if (fieldName === undefined || typedSettings[fieldName] !== sentSettings[fieldName]) {
		return undefined
	}
	return fieldName
}

/**
 * Returns a signal that fires once a time limit passes, none for no limit.
 * @param limit - The time limit in milliseconds, Infinity for none.
 * @returns The signal, or undefined.
 */
function timeLimitSignal(limit: number): AbortSignal | undefined {
	return Number.isFinite(limit) ? AbortSignal.timeout(limit) : undefined
}

/**
 * Returns the server's message about a box while the box holds the value it is about.
 * @param fieldRejection - The server's last rejection of one box, if any.
 * @param field - The box asking.
 * @param typedNumber - The number the box names.
 * @returns The message, or undefined.
 */
function messageFor(fieldRejection: FieldMessage | undefined, field: SettingField, typedNumber: number | undefined) {
	return fieldRejection?.field === field && fieldRejection.value === typedNumber ? fieldRejection.message : undefined
}

/**
 * Renders the Settings page with the fields an administrator edits, starting from what the site stores.
 * @param props - The settings the site stores.
 * @returns The page element, Save changes in its header and a failed save in a notice above the cards.
 */
function SiteSettingsEditor({ storedSettings }: { storedSettings: SiteSettings }) {
	const formId = useId()
	const queryClient = useQueryClient()
	const toaster = useToaster()
	const writeTimeout = useWriteTimeout()
	const [fieldRejection, setFieldRejection] = useState<FieldMessage>()
	const [saveFailureMessage, setSaveFailureMessage] = useState<string>()
	const [perPage, setPerPage] = useState(String(storedSettings.content_per_page))
	const [quality, setQuality] = useState(String(storedSettings.jpeg_quality))
	const formRef = useRef<HTMLFormElement>(null)
	const saveButtonRef = useRef<HTMLButtonElement>(null)
	useEffect(() => {
		if (fieldRejection !== undefined) {
			reportBoxes(formRef.current)
		}
	}, [fieldRejection])
	const typedSettings = { content_per_page: wholeNumberOf(perPage), jpeg_quality: wholeNumberOf(quality) }
	const hasChanges =
		typedSettings.content_per_page !== storedSettings.content_per_page ||
		typedSettings.jpeg_quality !== storedSettings.jpeg_quality
	if (saveFailureMessage !== undefined && !hasChanges) {
		setSaveFailureMessage(undefined)
	}
	const settingsMutation = useMutation({
		mutationFn: (typedSettings: SettingsAsked) => chooseSiteSettings(typedSettings, timeLimitSignal(writeTimeout)),
		onMutate: () => setSaveFailureMessage(undefined),
		onSuccess: async (savedSettings) => {
			setFieldRejection(undefined)
			toaster.show(__('Settings saved.', 'gophenberg'))
			await queryClient.cancelQueries({ queryKey: settingsQueryKey })
			queryClient.setQueryData(settingsQueryKey, savedSettings)
		},
		onError: (error, sentSettings) => {
			const { field: rejectedFieldName, message } = settingFailure(error)
			if (formRef.current === null) {
				toaster.show(sprintf(__('Could not save the settings. %s', 'gophenberg'), message))
				return
			}
			const field = fieldStillHoldingSentValue(rejectedFieldName, typedSettings, sentSettings)
			if (field === undefined) {
				setSaveFailureMessage(message)
				return
			}
			setFieldRejection({ field, message, value: sentSettings[field] })
		},
	})
	const rejectionMessageOf = (field: SettingField) => messageFor(fieldRejection, field, typedSettings[field])
	const canSave = hasChanges && !settingsMutation.isPending
	const submitSettings = () => {
		if (typedSettings.content_per_page === undefined || typedSettings.jpeg_quality === undefined) {
			reportBoxes(formRef.current)
			return
		}
		settingsMutation.mutate(typedSettings)
	}
	return (
		<SettingsPage
			actions={
				<Button
					ref={saveButtonRef}
					type="submit"
					form={formId}
					size="compact"
					disabled={!canSave}
					loading={settingsMutation.isPending}
					loadingAnnouncement={__('Saving changes', 'gophenberg')}
				>
					{__('Save changes', 'gophenberg')}
				</Button>
			}
		>
			<form
				id={formId}
				ref={formRef}
				className="gophenberg-settings"
				noValidate
				onSubmit={(event) => {
					event.preventDefault()
					submitSettings()
				}}
			>
				<SaveFailedNotice failureMessage={saveFailureMessage} saveButtonRef={saveButtonRef} />
				<SettingsCard title={__('Reading', 'gophenberg')}>
					<NumberBox
						label={__('Posts per page', 'gophenberg')}
						type="number"
						min={minPerPage}
						max={maxPerPage}
						step={1}
						autoComplete="off"
						value={perPage}
						onValueChange={setPerPage}
						rejectionMessage={rejectionMessageOf('content_per_page')}
					/>
					<Text variant="body-sm">
						{__('A theme naming its own page size uses that instead.', 'gophenberg')}
					</Text>
				</SettingsCard>
				<SettingsCard title={_x('Media', 'admin section', 'gophenberg')}>
					<NumberBox
						label={__('Picture quality', 'gophenberg')}
						type="number"
						min={minQuality}
						max={maxQuality}
						step={1}
						autoComplete="off"
						value={quality}
						onValueChange={setQuality}
						rejectionMessage={rejectionMessageOf('jpeg_quality')}
					/>
					<Text variant="body-sm">
						{__('A higher quality stores larger files, and it applies to pictures uploaded from now on.', 'gophenberg')}
					</Text>
				</SettingsCard>
			</form>
			<UnsavedChangesDialog
				isDirty={hasChanges}
				isSaving={settingsMutation.isPending}
				title={__('Discard unsaved changes?', 'gophenberg')}
				description={__('If you leave, your changes will be lost.', 'gophenberg')}
				discardLabel={__('Discard changes', 'gophenberg')}
				keepLabel={__('Keep editing', 'gophenberg')}
			/>
		</SettingsPage>
	)
}

/**
 * Renders a card of the Settings page, its title at the third level over the boxes it holds.
 * @param props - The title and the boxes.
 * @returns The card.
 */
function SettingsCard(props: { title: string; children: ReactNode }) {
	return (
		<Card.Root>
			<Card.Header>
				<Card.Title render={<h3 />}>{props.title}</Card.Title>
			</Card.Header>
			<Card.Content>
				<Stack direction="column" gap="md">
					{props.children}
				</Stack>
			</Card.Content>
		</Card.Root>
	)
}

/** What the frame of the Settings page holds beside its content. */
interface SettingsPageProps {
	actions?: ReactNode
	children: ReactNode
}

/**
 * Renders the Settings title, subtitle and level around what it is given, with optional actions.
 * @param props - The header actions, absent while the page edits nothing, and the content.
 * @returns The page element.
 */
function SettingsPage(props: SettingsPageProps) {
	return (
		<Page
			title={__('Settings', 'gophenberg')}
			headingLevel={2}
			subtitle={__('Choose how the site serves its content.', 'gophenberg')}
			actions={props.actions}
		>
			{props.children}
		</Page>
	)
}

/**
 * Renders the screen where an administrator chooses how the site serves its content.
 * @returns The settings screen element.
 */
export function SettingsScreen() {
	const settingsQuery = useQuery({ queryKey: settingsQueryKey, queryFn: fetchSiteSettings })
	if (settingsQuery.isError) {
		return (
			<SettingsPage>
				<ErrorNotice>
					{__('The settings could not be read, so nothing can be changed here yet.', 'gophenberg')}
				</ErrorNotice>
			</SettingsPage>
		)
	}
	if (settingsQuery.data === undefined) {
		return (
			<SettingsPage>
				<LoadingScreen label={__('Loading the settings.', 'gophenberg')} />
			</SettingsPage>
		)
	}
	return <SiteSettingsEditor storedSettings={settingsQuery.data} />
}
