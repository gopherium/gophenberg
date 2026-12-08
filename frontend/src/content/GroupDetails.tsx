// SPDX-License-Identifier: Apache-2.0

import { Notice, Text } from '@gophenberg/frontend-sdk'
import { ErrorNotice, SectionTitle } from '@gopherium/godmin'
import { formatDate } from '@gopherium/gottext'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { __, _x, sprintf } from '@wordpress/i18n'
import { useState } from 'react'

import { RequiredField } from '../RequiredField'
import { TickBox } from './fieldControls'
import {
	changedElsewhereSentence,
	changedParts,
	draftOf,
	editedParts,
	groupDraftAfterSave,
	rebasedGroupDraft,
	withPick,
	withPicksOfLinkedFields,
} from './groupDraft'
import {
	groupErrorMessage,
	groupsQueryKey,
	listRuleSources,
	ruleSourcesQueryKey,
	StaleWriteError,
	staleGroupMessage,
} from './groups'
import { LinkedSources, LocationRules } from './LocationRules'
import type { DraftPart, GroupDraft } from './groupDraft'
import type { FieldGroup } from './groups'
import type { ContentType } from './types'

/** A draft of a group's details and the group as read when the draft began. */
interface DraftWithBase {
	base: FieldGroup
	draft: GroupDraft
}

/** The details of a group as its page edits them, what moves them onto a saved version and what a save tells them. */
export interface GroupDetailsState {
	/** The group the draft stands on, whose stamp a save sends. */
	base: FieldGroup
	draft: GroupDraft
	isDirty: boolean
	isStale: boolean
	isLoading: boolean
	failureMessage: string
	partsChangedElsewhere: DraftPart[]
	edit: (editedDraft: GroupDraft) => void
	load: () => void
	/** Takes the notices of the last save away as the next one starts. */
	clearSaveNotices: () => void
	/** Keeps the details edits the save did not send, on top of the group as stored. */
	keepUnsentEdits: (sentDraft: GroupDraft, storedGroup: FieldGroup) => void
	/** Keeps the draft and shows why the group was not saved. */
	showSaveFailure: (cause: unknown) => void
}

/**
 * Returns the draft held with only the picks the group as last read still offers, or nothing once it holds no change.
 * @param draftWithBase - The draft held and the group it stands on, none while nothing is held.
 * @param group - The group as last read.
 * @returns The draft to edit and the group it stands on, or nothing while the details follow the group as read.
 */
function changedDraftWithBase(draftWithBase: DraftWithBase | null, group: FieldGroup): DraftWithBase | null {
	if (draftWithBase === null) {
		return null
	}
	const draft = withPicksOfLinkedFields(draftWithBase.draft, group)
	return changedParts(draftWithBase.base, draft).length === 0 ? null : { base: draftWithBase.base, draft }
}

/**
 * Returns the draft of a group's details, the move onto a saved version, and what a save reports back to.
 * @param group - The group as last read.
 * @returns The details state.
 */
export function useGroupDetails(group: FieldGroup): GroupDetailsState {
	const client = useQueryClient()
	const [draftWithBase, setDraftWithBase] = useState<DraftWithBase | null>(null)
	const [isStale, setIsStale] = useState(false)
	const [failureMessage, setFailureMessage] = useState('')
	const [partsChangedElsewhere, setPartsChangedElsewhere] = useState<DraftPart[]>([])
	const draftWithOfferedPicks = changedDraftWithBase(draftWithBase, group)
	const base = draftWithOfferedPicks?.base ?? group
	const draft = draftWithOfferedPicks?.draft ?? draftOf(group)
	const changedDraftParts = changedParts(base, draft)

	/**
	 * Keeps a draft on the group it stands on, or follows the group as read again once the draft holds no change.
	 * @param baseGroup - The group the draft stands on.
	 * @param editedDraft - The draft.
	 */
	function keepDraft(baseGroup: FieldGroup, editedDraft: GroupDraft) {
		setDraftWithBase(
			changedParts(baseGroup, editedDraft).length === 0 ? null : { base: baseGroup, draft: editedDraft },
		)
	}

	/**
	 * Holds the draft as edited, dropping the line on each part the edit touched and the notices once nothing changed.
	 * @param editedDraft - The draft as edited.
	 */
	function edit(editedDraft: GroupDraft) {
		const partsOfEdit = editedParts(draft, editedDraft)
		setPartsChangedElsewhere((currentPartsChangedElsewhere) =>
			currentPartsChangedElsewhere.filter((part) => !partsOfEdit.includes(part)),
		)
		if (changedParts(base, editedDraft).length === 0) {
			setIsStale(false)
			setFailureMessage('')
		}
		keepDraft(base, editedDraft)
	}

	/** Takes the notices of the last save away as the next one starts. */
	function clearSaveNotices() {
		setFailureMessage('')
		setIsStale(false)
	}

	/**
	 * Keeps the details edits the save did not send, on top of the group as stored.
	 * @param sentDraft - The draft the save sent.
	 * @param storedGroup - The group as the save stored it.
	 */
	function keepUnsentEdits(sentDraft: GroupDraft, storedGroup: FieldGroup) {
		keepDraft(storedGroup, groupDraftAfterSave(draft, sentDraft, storedGroup))
		setPartsChangedElsewhere([])
	}

	/**
	 * Keeps the draft and shows why the group was not saved: someone saved it first, or the server's words.
	 * @param cause - What the save of the group failed with.
	 */
	function showSaveFailure(cause: unknown) {
		if (cause instanceof StaleWriteError) {
			setIsStale(true)
			return
		}
		setFailureMessage(groupErrorMessage(cause))
	}

	const loadSavedVersionMutation = useMutation({
		mutationFn: async () => {
			await client.refetchQueries({ queryKey: groupsQueryKey }, { throwOnError: true })
			return client.getQueryData<FieldGroup[]>(groupsQueryKey)?.find((cachedGroup) => cachedGroup.id === base.id)
		},
		onMutate: () => setFailureMessage(''),
		onSuccess: (groupReadAgain) => {
			if (groupReadAgain === undefined) {
				return
			}
			const rebasedDraft = rebasedGroupDraft(base, draft, groupReadAgain)
			keepDraft(groupReadAgain, rebasedDraft.draft)
			setPartsChangedElsewhere(rebasedDraft.partsChangedElsewhere)
			setIsStale(false)
		},
	})
	return {
		base,
		draft,
		isDirty: changedDraftParts.length > 0,
		isStale,
		isLoading: loadSavedVersionMutation.isPending,
		failureMessage,
		partsChangedElsewhere,
		edit,
		load: () => loadSavedVersionMutation.mutate(),
		clearSaveNotices,
		keepUnsentEdits,
		showSaveFailure,
	}
}

/** What the details column of a group's page takes. */
interface GroupDetailsProps {
	formId: string
	group: FieldGroup
	groups: FieldGroup[]
	types: ContentType[]
	details: GroupDetailsState
	onSave: () => void
}

/**
 * Renders the notices the header Save leaves: someone saved the group first, or the save failed.
 * @param props - The group as read and the details state.
 * @returns The notices, or nothing while the last save left none.
 */
export function SaveNotices(props: { group: FieldGroup; details: GroupDetailsState }) {
	const { details } = props
	return (
		<>
			{details.isStale && <StaleNotice title={props.group.title} loading={details.isLoading} onLoad={details.load} />}
			{details.failureMessage !== '' && <ErrorNotice>{details.failureMessage}</ErrorNotice>}
		</>
	)
}

/**
 * Renders a group's title, active flag, location rules and Linked from sources as one form, and the day it was made.
 * @param props - The id the header Save submits, the group as read, every group, the types, the details state, and
 * what runs the header Save.
 * @returns The details column.
 */
export function GroupDetails(props: GroupDetailsProps) {
	const { details } = props
	const { draft } = details
	const ruleSourcesQuery = useQuery({ queryKey: ruleSourcesQueryKey, queryFn: listRuleSources })
	return (
		<>
			<form
				id={props.formId}
				className="godmin-form"
				onSubmit={(event) => {
					event.preventDefault()
					props.onSave()
				}}
			>
				<RequiredField
					label={__('Title', 'gophenberg')}
					autoComplete="off"
					value={draft.title}
					missingValueMessage={__('Please enter a title.', 'gophenberg')}
					description={details.partsChangedElsewhere.includes('title') ? changedElsewhereSentence() : undefined}
					onValueChange={(title) => details.edit({ ...draft, title })}
				/>
				<TickBox
					label={_x('Active', 'field group', 'gophenberg')}
					checked={draft.active}
					onChange={(isActive) => details.edit({ ...draft, active: isActive })}
				/>
				<SectionTitle>{__('Location rules', 'gophenberg')}</SectionTitle>
				{details.partsChangedElsewhere.includes('location') && (
					<Text variant="body-sm">{changedElsewhereSentence()}</Text>
				)}
				<LocationRules
					draft={draft.location}
					sources={ruleSourcesQuery.data ?? []}
					types={props.types}
					hasSourcesReadFailed={ruleSourcesQuery.isError}
					onDraft={(location) => details.edit({ ...draft, location })}
				/>
				<LinkedSources
					group={props.group}
					groups={props.groups}
					picks={draft.links}
					partsChangedElsewhere={details.partsChangedElsewhere}
					onPick={(field, pick) => details.edit(withPick(draft, field, pick))}
				/>
			</form>
			<Text className="gophenberg-field-group__created">
				{sprintf(__('Created %(date)s', 'gophenberg'), { date: formatDate(props.group.createdAt) })}
			</Text>
		</>
	)
}

/**
 * Renders the notice that someone saved the group after the page read it, with the control loading their version.
 * @param props - The title of the group, whether the saved version is on its way, and what loads it.
 * @returns The notice.
 */
function StaleNotice(props: { title: string; loading: boolean; onLoad: () => void }) {
	return (
		<Notice.Root intent="warning" role="alert">
			<Notice.Description>{staleGroupMessage(props.title)}</Notice.Description>
			<Notice.Actions>
				<Notice.ActionButton loading={props.loading} onClick={props.onLoad}>
					{__('Load saved version', 'gophenberg')}
				</Notice.ActionButton>
			</Notice.Actions>
		</Notice.Root>
	)
}
