// SPDX-License-Identifier: Apache-2.0

import { Button, Notice } from '@gophenberg/frontend-sdk'
import { ErrorNotice, LoadingScreen, Page, PageBreadcrumb, PageBreadcrumbs } from '@gopherium/godmin'
import { UnsavedChangesDialog } from '@gopherium/godmin/router'
import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from '@tanstack/react-router'
import { __, sprintf } from '@wordpress/i18n'
import { useId, useRef, useState } from 'react'
import type { ReactNode } from 'react'

import { SaveFailedNotice } from '../SaveFailedNotice'
import { changedFieldParts, changedPaths, draftsAfterSave, isAtOrUnder } from './fieldDraft'
import { notesAfterSave, notesAtSaveStart, openPathsAfterSave, withoutPaths } from './fieldNotes'
import { GroupDetails, StaleGroupNotice, useGroupDetails } from './GroupDetails'
import { GroupFields } from './GroupFields'
import { useGroupSave } from './groupSave'
import { shadowings, shadowingSentence } from './GroupsScreen'
import { groupsQueryKey, listGroups } from './groups'
import { groupsMenuItem, typesQueryKey } from './nav'
import { listTypes } from './types'
import type { FieldWork } from './fieldControls'
import type { FieldDraft, FieldDrafts, RebasedField } from './fieldDraft'
import type { FieldFailure, FieldNotes } from './fieldNotes'
import type { FieldGroup } from './groups'
import type { Shadowing } from './GroupsScreen'
import type { ContentField, ContentType } from './types'

/**
 * Returns the title the page of a group carries: the group's own, else the name of the kind of record.
 * @param title - The title the group holds or the reader typed, none while the groups load or when no group holds
 * the address.
 * @returns The page title, the name of the kind of record while the title is blank.
 */
function titleOf(title: string | undefined): string {
	return title === undefined || title.trim() === '' ? __('Field Group', 'gophenberg') : title
}

/**
 * Renders the page of one field group, read afresh for each address.
 * @returns The field group screen element.
 */
export function FieldGroupScreen() {
	const { groupId } = useParams({ from: '/framed/admin/field-groups/$groupId' })
	return <GroupScreen key={groupId} groupId={groupId} />
}

/**
 * Renders the page of the group an address names in whichever state the read of the groups is in.
 * @param props - The id the address names.
 * @returns The page element.
 */
function GroupScreen(props: { groupId: string }) {
	const groupsQuery = useQuery({ queryKey: groupsQueryKey, queryFn: listGroups })
	const typesQuery = useQuery({ queryKey: typesQueryKey, queryFn: listTypes })
	const groups = groupsQuery.data ?? []
	const group = groups.find((candidateGroup) => String(candidateGroup.id) === props.groupId)
	const origin = group?.origin ?? ''
	if (group !== undefined && origin === '') {
		return (
			<SiteGroupPage
				group={group}
				groups={groups}
				types={typesQuery.data}
				hasGroupsReadFailed={groupsQuery.isError}
				hasTypesReadFailed={typesQuery.isError}
			/>
		)
	}
	return (
		<GroupPage title={titleOf(group?.title)}>
			<GroupState
				group={group}
				origin={origin}
				areGroupsLoaded={groupsQuery.data !== undefined}
				hasGroupsReadFailed={groupsQuery.isError}
			/>
		</GroupPage>
	)
}

/** What the frame of a group's page holds beside its main work. */
interface GroupPageProps {
	title: string
	actions?: ReactNode
	aside?: ReactNode
	children: ReactNode
}

/**
 * Renders the frame of a group's page: the breadcrumb back to the list, the title, the header actions and the details.
 * @param props - The title, the header actions and the details, both absent when the page edits nothing, and the
 * main work.
 * @returns The page element.
 */
function GroupPage(props: GroupPageProps) {
	return (
		<Page
			title={props.title}
			headingLevel={2}
			breadcrumbs={
				<PageBreadcrumbs label={__('Breadcrumbs', 'gophenberg')}>
					<PageBreadcrumb render={<Link to="/field-groups" activeOptions={{ exact: true }} />}>
						{groupsMenuItem.label}
					</PageBreadcrumb>
				</PageBreadcrumbs>
			}
			actions={props.actions}
			aside={props.aside}
			asideLabel={props.aside === undefined ? undefined : __('Field group settings', 'gophenberg')}
		>
			{props.children}
		</Page>
	)
}

/**
 * Returns the overlaps a group takes part in, as the group serving a field or as the group losing it.
 * @param group - The group of the page.
 * @param groups - Every group read.
 * @param types - The registered types the rules may reach.
 * @returns The overlaps naming the group.
 */
function overlapsOf(group: FieldGroup, groups: FieldGroup[], types: ContentType[]): Shadowing[] {
	return shadowings(groups, types).filter((overlap) => overlap.winnerID === group.id || overlap.loserID === group.id)
}

/** What the page of a group the site declared reads. */
interface SiteGroupProps {
	group: FieldGroup
	groups: FieldGroup[]
	types: ContentType[] | undefined
	hasGroupsReadFailed: boolean
	hasTypesReadFailed: boolean
}

/**
 * Returns the drafts held with one field's draft set, or dropped when given none or once it holds no change.
 * @param drafts - The drafts held.
 * @param path - The dotted path of the field.
 * @param draft - The field's draft, none to drop it.
 * @param isSaveRunning - Whether a run of the header Save is on its way, which keeps a draft holding no change.
 * @returns The drafts to hold.
 */
function withDraft(drafts: FieldDrafts, path: string, draft: FieldDraft | null, isSaveRunning = false): FieldDrafts {
	const otherDrafts = Object.fromEntries(Object.entries(drafts).filter(([draftPath]) => draftPath !== path))
	if (draft === null || !shouldKeepDraft(draft, isSaveRunning)) {
		return otherDrafts
	}
	return { ...otherDrafts, [path]: draft }
}

/**
 * Reports whether the page keeps a field's draft: one holding a change, or any while a header Save runs.
 * @param draft - The field's draft.
 * @param isSaveRunning - Whether a run of the header Save is on its way.
 * @returns Whether the draft stays.
 */
function shouldKeepDraft(draft: FieldDraft, isSaveRunning: boolean): boolean {
	return isSaveRunning || changedFieldParts(draft).length > 0
}

/**
 * Returns the dotted paths of the open fields with one field opened or closed.
 * @param openPaths - The paths of the fields standing open.
 * @param path - The dotted path of the field.
 * @param isOpen - Whether the field stands open.
 * @returns The paths to hold.
 */
function withOpen(openPaths: ReadonlySet<string>, path: string, isOpen: boolean): ReadonlySet<string> {
	const nextOpenPaths = new Set(openPaths)
	if (isOpen) {
		nextOpenPaths.add(path)
	} else {
		nextOpenPaths.delete(path)
	}
	return nextOpenPaths
}

/**
 * Returns the drafts, open fields and notes of a page's fields, with what changes them.
 * @returns The drafts, the fields standing open, what each shows of its saves, what changes them, and what a run of
 * the header Save tells them.
 */
function useFieldEdits() {
	const [drafts, setDrafts] = useState<FieldDrafts>({})
	const [openPaths, setOpenPaths] = useState<ReadonlySet<string>>(() => new Set())
	const [notes, setNotes] = useState<FieldNotes>({})
	const isSaveRunningRef = useRef(false)
	return {
		drafts,
		openPaths,
		notes,
		onDraft: (path: string, draft: FieldDraft | null) => {
			const isSaveRunning = isSaveRunningRef.current
			setDrafts((currentDrafts) => withDraft(currentDrafts, path, draft, isSaveRunning))
			if (draft === null || changedFieldParts(draft).length === 0) {
				setNotes((currentNotes) => withoutPaths(currentNotes, (notePath) => notePath === path))
			}
		},
		onOpen: (path: string, isOpen: boolean) =>
			setOpenPaths((currentOpenPaths) => withOpen(currentOpenPaths, path, isOpen)),
		onDrop: (path: string) => {
			const isAtOrUnderDroppedField = (fieldPath: string) => isAtOrUnder(fieldPath, path)
			setDrafts((currentDrafts) => withoutPaths(currentDrafts, isAtOrUnderDroppedField))
			setNotes((currentNotes) => withoutPaths(currentNotes, isAtOrUnderDroppedField))
			setOpenPaths(
				(currentOpenPaths) => new Set([...currentOpenPaths].filter((openPath) => !isAtOrUnderDroppedField(openPath))),
			)
		},
		onRebase: (path: string, rebasedField: RebasedField) => {
			setDrafts((currentDrafts) => withDraft(currentDrafts, path, rebasedField.draft))
			setNotes((currentNotes) => ({
				...currentNotes,
				[path]: { isStale: false, partsChangedElsewhere: rebasedField.lost },
			}))
		},
		onSaveStart: () => {
			isSaveRunningRef.current = true
			setNotes(notesAtSaveStart)
		},
		onSaveEnd: (
			savedFields: Record<string, ContentField>,
			failures: FieldFailure[],
			sentDrafts: FieldDrafts,
			groupFields: Record<string, ContentField>,
		) => {
			const draftsToHold = draftsAfterSave(drafts, sentDrafts, savedFields, groupFields)
			setDrafts(draftsToHold)
			setNotes((currentNotes) => notesAfterSave(currentNotes, Object.keys(savedFields), failures, sentDrafts))
			setOpenPaths((currentOpenPaths) => openPathsAfterSave(failures, currentOpenPaths, Object.keys(draftsToHold)))
			isSaveRunningRef.current = false
		},
	}
}

/**
 * Renders the page of a group the site declared: its fields, its details beside them and the header Save.
 * @param props - The group, every group read, the types last read, and whether the last read of each failed.
 * @returns The page element.
 */
function SiteGroupPage(props: SiteGroupProps) {
	const detailsFormId = useId()
	const saveButtonRef = useRef<HTMLButtonElement>(null)
	const types = props.types ?? []
	const details = useGroupDetails(props.group)
	const edits = useFieldEdits()
	const groupSave = useGroupSave({
		group: props.group,
		groups: props.groups,
		details,
		drafts: edits.drafts,
		fieldCallbacks: { onSaveStart: edits.onSaveStart, onSaveEnd: edits.onSaveEnd },
	})
	const overlaps = overlapsOf(props.group, props.groups, types)
	const shadowedKeys = new Set(
		overlaps.filter((overlap) => overlap.loserID === props.group.id).map((overlap) => overlap.key),
	)
	const canSave = groupSave.isDirty && !groupSave.isSaving
	const saveChanges = () => {
		if (canSave) {
			groupSave.save()
		}
	}
	const submitDetailsForm = () => {
		const detailsForm = document.getElementById(detailsFormId) as HTMLFormElement | null
		detailsForm?.requestSubmit()
	}
	const work: FieldWork = {
		drafts: edits.drafts,
		changedPaths: changedPaths(props.group.fields, edits.drafts),
		openPaths: edits.openPaths,
		notes: edits.notes,
		isSaving: groupSave.isSaving,
		onDraft: edits.onDraft,
		onOpen: edits.onOpen,
		onDrop: edits.onDrop,
		onRebase: edits.onRebase,
		onSave: submitDetailsForm,
	}
	return (
		<GroupPage
			title={titleOf(details.draft.title)}
			actions={
				<Button
					ref={saveButtonRef}
					type="submit"
					form={detailsFormId}
					size="compact"
					disabled={!canSave}
					loading={groupSave.isSaving}
					loadingAnnouncement={__('Saving changes', 'gophenberg')}
				>
					{__('Save changes', 'gophenberg')}
				</Button>
			}
			aside={
				<GroupDetails
					formId={detailsFormId}
					group={props.group}
					groups={props.groups}
					types={types}
					details={details}
					onSave={saveChanges}
				/>
			}
		>
			<SaveFailedNotice failureMessage={groupSave.saveFailureMessage} saveButtonRef={saveButtonRef} />
			<StaleGroupNotice group={props.group} details={details} />
			{overlaps.map((overlap) => (
				<Notice.Root key={`${overlap.key}:${overlap.winnerID}:${overlap.loserID}`} intent="warning">
					<Notice.Description>{shadowingSentence(overlap)}</Notice.Description>
				</Notice.Root>
			))}
			{props.hasGroupsReadFailed && <ReadFailure />}
			{props.hasTypesReadFailed && <TypesFailure hasCachedTypes={props.types !== undefined} />}
			<GroupFields
				fieldGroup={props.group}
				groups={props.groups}
				types={types}
				shadowedKeys={shadowedKeys}
				work={work}
			/>
			<UnsavedChangesDialog
				isDirty={groupSave.isDirty}
				isSaving={groupSave.isSaving}
				title={__('Discard unsaved changes?', 'gophenberg')}
				description={__('If you leave, your changes will be lost.', 'gophenberg')}
				discardLabel={__('Discard changes', 'gophenberg')}
				keepLabel={__('Keep editing', 'gophenberg')}
			/>
		</GroupPage>
	)
}

/**
 * Renders the notice that the field groups could not be read.
 * @returns The notice element.
 */
function ReadFailure() {
	return <ErrorNotice>{__('The field groups could not be loaded.', 'gophenberg')}</ErrorNotice>
}

/**
 * Renders the notice that the content types could not be read, for the page of one group.
 * @param props - Whether an earlier read of the types succeeded, so what the page shows may only be out of date.
 * @returns The notice element.
 */
function TypesFailure(props: { hasCachedTypes: boolean }) {
	const typesLoadErrorText = __(
		'The content types could not be loaded, so where this group appears, which fields it shadows ' +
			'and what a relation can point at are not shown.',
		'gophenberg',
	)
	const typesRefreshErrorText = __(
		'The content types could not be refreshed, so where this group appears, which fields it shadows ' +
			'and what a relation can point at may be out of date.',
		'gophenberg',
	)
	return <ErrorNotice>{props.hasCachedTypes ? typesRefreshErrorText : typesLoadErrorText}</ErrorNotice>
}

/** What the page of a group with nothing to edit reads. */
interface GroupStateProps {
	group?: FieldGroup
	origin: string
	areGroupsLoaded: boolean
	hasGroupsReadFailed: boolean
}

/**
 * Renders the main work of a page with nothing to edit in whichever state the read of the groups is in.
 * @param props - The group the address names, the plugin that declared it, whether the groups were read, and whether
 * the read failed.
 * @returns The loading screen, the notice of a failed read or of a missing group, or the notice of a plugin group.
 */
function GroupState(props: GroupStateProps) {
	if (!props.areGroupsLoaded) {
		return props.hasGroupsReadFailed ? (
			<ReadFailure />
		) : (
			<LoadingScreen label={__('Loading field groups.', 'gophenberg')} />
		)
	}
	if (props.group === undefined) {
		return (
			<ErrorNotice>
				{__(
					'This field group does not exist, and it may have been deleted. Go back to the list to see what is there.',
					'gophenberg',
				)}
			</ErrorNotice>
		)
	}
	return <PluginGroupNotice group={props.group} origin={props.origin} />
}

/**
 * Renders the notice a group a plugin declared shows in place of its fields.
 * @param props - The group and the plugin that declared it.
 * @returns The notice element.
 */
function PluginGroupNotice(props: { group: FieldGroup; origin: string }) {
	return (
		<Notice.Root intent="info">
			<Notice.Description>
				{sprintf(
					__(
						'%(group)s comes from %(plugin)s, so it is read only. Its fields show from the Field Groups list.',
						'gophenberg',
					),
					{ group: props.group.title, plugin: props.origin },
				)}
			</Notice.Description>
		</Notice.Root>
	)
}
