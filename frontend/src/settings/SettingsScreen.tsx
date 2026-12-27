// SPDX-License-Identifier: Apache-2.0

import { speak } from '@gophenberg/frontend-sdk'
import { DataForm } from '@gophenberg/frontend-sdk/dataviews'
import type { Field, FieldValidity, Form, FormValidity } from '@gophenberg/frontend-sdk/dataviews'
import { __, _x, sprintf } from '@wordpress/i18n'
import { ErrorNotice, LoadingScreen, Page, useToaster } from '@gopherium/godmin'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import type { ReactNode } from 'react'

import { DiscardChangesDialog } from '../DiscardChangesDialog'
import { errorText } from '../i18n/errors'
import { SaveChangesButton } from '../SaveChangesButton'
import { SaveFailedNotice } from '../SaveFailedNotice'
import { timeLimitSignal } from '../timeLimitSignal'
import { SettingError, chooseSiteSettings, fetchSiteSettings } from './api'
import type { SettingField, SettingsAsked, SiteSettings } from './api'
import { SettingsCard } from './SettingsCard'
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

/** The settings the page edits, in page order. */
const settingFieldNames: SettingField[] = ['content_per_page', 'jpeg_quality']

/** The DataForm form of the Reading card. */
const readingForm: Form = { layout: { type: 'regular' }, fields: ['content_per_page'] }

/** The DataForm form of the Media card. */
const mediaForm: Form = { layout: { type: 'regular' }, fields: ['jpeg_quality'] }

/** The number each box holds, none for a box that holds no number. */
type TypedSettings = Record<SettingField, number | undefined>

/** The server's message about one setting, shown while its box holds the value it is about. */
interface FieldMessage {
	/** The setting the message is about. */
	field: SettingField
	/** The server's words. */
	message: string
	/** The number the server rejected. */
	value: number | undefined
}

/**
 * Returns the DataForm fields of the settings the page edits.
 * @returns The fields, each a number box that can stay empty.
 */
function settingFields(): Field<TypedSettings>[] {
	return [
		{
			id: 'content_per_page',
			type: 'integer',
			label: __('Posts per page', 'gophenberg'),
			description: __('A theme naming its own page size uses that instead.', 'gophenberg'),
			isValid: { min: minPerPage, max: maxPerPage },
		},
		{
			id: 'jpeg_quality',
			type: 'integer',
			label: __('Picture quality', 'gophenberg'),
			description: __(
				'A higher quality stores larger files, and it applies to pictures uploaded from now on.',
				'gophenberg',
			),
			isValid: { min: minQuality, max: maxQuality },
		},
	]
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
 * Returns the message under a box, the server's own while the box holds the number it rejected.
 * @param fieldRejection - The server's last rejection of one box, if any.
 * @param field - The setting of the box.
 * @param typedNumber - The number the box holds, if any.
 * @returns The message, or undefined.
 */
function boxMessage(fieldRejection: FieldMessage | undefined, field: SettingField, typedNumber: number | undefined) {
	if (typedNumber === undefined) {
		return __('Type a whole number.', 'gophenberg')
	}
	return fieldRejection?.field === field && fieldRejection.value === typedNumber ? fieldRejection.message : undefined
}

/**
 * Returns the message under each box that fails, as DataForm takes them.
 * @param typedSettings - The number each box holds.
 * @param fieldRejection - The server's last rejection of one box, if any.
 * @returns The validity of each box that fails, by setting.
 */
function settingsValidity(typedSettings: TypedSettings, fieldRejection: FieldMessage | undefined): FormValidity {
	const validity: Record<string, FieldValidity> = {}
	for (const field of settingFieldNames) {
		const message = boxMessage(fieldRejection, field, typedSettings[field])
		if (message !== undefined) {
			validity[field] = { custom: { type: 'invalid', message } }
		}
	}
	return validity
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
	const [typedSettings, setTypedSettings] = useState<TypedSettings>({
		content_per_page: storedSettings.content_per_page,
		jpeg_quality: storedSettings.jpeg_quality,
	})
	const formRef = useRef<HTMLFormElement>(null)
	const saveButtonRef = useRef<HTMLButtonElement>(null)
	useEffect(() => {
		if (fieldRejection !== undefined) {
			reportBoxes(formRef.current)
		}
	}, [fieldRejection])
	const hasChanges = settingFieldNames.some((field) => typedSettings[field] !== storedSettings[field])
	if (saveFailureMessage !== undefined && !hasChanges) {
		setSaveFailureMessage(undefined)
	}
	const settingsMutation = useMutation({
		mutationFn: (sentSettings: SettingsAsked) => chooseSiteSettings(sentSettings, timeLimitSignal(writeTimeout)),
		networkMode: 'always',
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
	const submitSettings = () => {
		if (Object.values(typedSettings).includes(undefined)) {
			reportBoxes(formRef.current)
			return
		}
		settingsMutation.mutate(typedSettings)
	}
	const dataFormProps = {
		data: typedSettings,
		fields: settingFields(),
		validity: settingsValidity(typedSettings, fieldRejection),
		onChange: (edits: Partial<TypedSettings>) =>
			setTypedSettings((currentSettings) => ({ ...currentSettings, ...edits })),
	}
	return (
		<SettingsPage
			actions={
				<SaveChangesButton
					buttonRef={saveButtonRef}
					formId={formId}
					hasChanges={hasChanges}
					isSaving={settingsMutation.isPending}
				/>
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
					<DataForm {...dataFormProps} form={readingForm} />
				</SettingsCard>
				<SettingsCard title={_x('Media', 'admin section', 'gophenberg')}>
					<DataForm {...dataFormProps} form={mediaForm} />
				</SettingsCard>
			</form>
			<DiscardChangesDialog isDirty={hasChanges} isSaving={settingsMutation.isPending} />
		</SettingsPage>
	)
}

/** What the frame of the Settings page holds beside its content. */
interface SettingsPageProps {
	/** The header actions, absent while the page edits nothing. */
	actions?: ReactNode
	/** The content under the header. */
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
