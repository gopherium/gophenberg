// SPDX-License-Identifier: Apache-2.0

import {
	Badge,
	Button,
	IconButton,
	InputControl,
	Menu,
	Notice,
	Stack,
	chevronDown,
	chevronUp,
} from '@gophenberg/frontend-sdk'
import { __, _n, _x, sprintf } from '@wordpress/i18n'
import { ConfirmDialog, ErrorNotice, FormDialog, LoadingScreen, Page, useToaster } from '@gopherium/godmin'
import { formatNumber } from '@gopherium/gottext'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'

import { unlessTimedOut } from '../dialogAnswer'
import { irreversible } from '../lists/itemWords'
import { MoreOptionsMenu } from '../MoreOptionsMenu'
import {
	anyType,
	createGroup,
	deleteGroup,
	groupErrorMessage,
	groupsQueryKey,
	listGroups,
	reorderGroups,
	StaleWriteError,
	staleGroupMessage,
	typeSource,
	updateGroup,
} from './groups'
import { definitionsDownloadPath } from './definitions'
import { MismatchNotices } from './MismatchNotices'
import { typesQueryKey } from './nav'
import { ImportDefinitionsDialog, useDefinitionsImport } from './ImportDefinitions'
import { PluginFieldsDialog } from './PluginFieldsDialog'
import { pluralOf } from './typeText'
import { listTypes } from './types'
import type { FieldGroup, GroupEdit, Location, LocationRule } from './groups'
import type { ContentType } from './types'

/** A content type as the placement sentence reads it. */
interface NamedType {
	key: string
	pluralLabel: string
	origin?: string
}

/**
 * Returns the sentence naming where a group's rules place it.
 * @param location - The rules the group carries.
 * @param types - The registered types the rules may name.
 * @returns The sentence the list column shows.
 */
export function placementOf(location: Location, types: NamedType[]): string {
	if (location.length === 0) {
		return __('Nowhere', 'gophenberg')
	}
	return location.map((group) => group.map((rule) => ruleSentence(rule, types)).join(__(' and ', 'gophenberg')))
		.join(__(' or ', 'gophenberg'))
}

/**
 * Returns the phrase one rule reads as.
 * @param rule - The rule to phrase.
 * @param types - The registered types the rule may name.
 * @returns The phrase for that rule.
 */
function ruleSentence(rule: { source: string; operator: string; value: string }, types: NamedType[]): string {
	if (rule.source !== typeSource) {
		return sprintf(__('%(source)s is %(value)s', 'gophenberg'), { source: rule.source, value: rule.value })
	}
	const matchedType = types.find((namedType) => namedType.key === rule.value)
	const typeLabel = rule.value === anyType
		? __('Every content type', 'gophenberg')
		: (matchedType === undefined ? rule.value : pluralOf(matchedType))
	if (rule.operator === '!=') {
		return sprintf(__('Not %(type)s', 'gophenberg'), { type: typeLabel })
	}
	return typeLabel
}

/**
 * Returns whether one rule holds on the type, as the server evaluates it.
 * @param rule - The rule to evaluate.
 * @param typeKey - The type the screen would show.
 * @returns Whether the rule holds.
 */
function ruleHolds(rule: LocationRule, typeKey: string): boolean {
	if (rule.source !== typeSource) {
		return false
	}
	const matched = rule.value === anyType || rule.value === typeKey
	return rule.operator === '!=' ? !matched : matched
}

/**
 * Returns whether a location places its group on the type.
 * @param location - The rules the group carries.
 * @param typeKey - The type the screen would show.
 * @returns Whether any rule set fully holds.
 */
function matchesType(location: Location, typeKey: string): boolean {
	return location.some((set) => set.length > 0 && set.every((rule) => ruleHolds(rule, typeKey)))
}

/** One field key a group holds, as the overlap walk reads it. */
interface FieldKey {
	key: string
}

/** A group as the overlap walk reads it. */
interface PlacedGroup {
	id: number
	title: string
	active: boolean
	location: Location
	fields: FieldKey[]
}

/** One field key a group holds without showing it, and who serves it instead. */
export interface Shadowing {
	key: string
	winner: string
	winnerID: number
	loser: string
	loserID: number
	where: string[]
}

/**
 * Returns every field key a later group holds while an earlier one serves it.
 * @param groups - The groups in the order the listing serves them.
 * @param types - The registered types the rules may reach.
 * @returns The overlaps, each naming the winning and the losing group.
 */
export function shadowings(groups: PlacedGroup[], types: NamedType[]): Shadowing[] {
	const activeGroups = groups.filter((group) => group.active)
	const shadowingsByKeyAndPair = new Map<string, Shadowing>()
	for (const namedType of types) {
		const groupsOnType = activeGroups.filter((group) => matchesType(group.location, namedType.key))
		for (const overlap of overlapsAmong(groupsOnType)) {
			noteOverlap(shadowingsByKeyAndPair, overlap, pluralOf(namedType))
		}
	}
	return [...shadowingsByKeyAndPair.values()]
}

/** One field key two groups on the same type both hold. */
interface Overlap {
	key: string
	winner: PlacedGroup
	loser: PlacedGroup
}

/**
 * Returns every field key a later group holds while an earlier one serves it.
 * @param groupsOnType - The active groups that reach one type, in listing order.
 * @returns The overlaps in the order they were found.
 */
function overlapsAmong(groupsOnType: PlacedGroup[]): Overlap[] {
	const servingGroupByKey = new Map<string, PlacedGroup>()
	const overlaps: Overlap[] = []
	for (const group of groupsOnType) {
		for (const field of group.fields) {
			const servingGroup = servingGroupByKey.get(field.key)
			if (servingGroup === undefined) {
				servingGroupByKey.set(field.key, group)
			} else {
				overlaps.push({ key: field.key, winner: servingGroup, loser: group })
			}
		}
	}
	return overlaps
}

/**
 * Records the overlap between two groups on one type.
 * @param noted - The overlaps already found, by key and pair, in the order they were found.
 * @param overlap - The field key and the two groups holding it.
 * @param label - The plural label of the type both reach.
 */
function noteOverlap(noted: Map<string, Shadowing>, { key, winner, loser }: Overlap, label: string) {
	const at = `${key}:${winner.id}:${loser.id}`
	const known = noted.get(at)
	if (known !== undefined) {
		known.where.push(label)
		return
	}
	noted.set(at, {
		key,
		winner: winner.title,
		winnerID: winner.id,
		loser: loser.title,
		loserID: loser.id,
		where: [label],
	})
}

/**
 * Returns the sentence one overlap warns with.
 * @param shadowing - The overlap to phrase.
 * @returns The sentence the notice shows.
 */
export function shadowingSentence(shadowing: Shadowing): string {
	return sprintf(
		__('%(key)s is served by %(winner)s, so %(loser)s does not show it on %(where)s.', 'gophenberg'),
		{
			key: shadowing.key,
			winner: shadowing.winner,
			loser: shadowing.loser,
			where: shadowing.where.join(__(' and ', 'gophenberg')),
		},
	)
}

/**
 * Renders the field groups screen.
 * @returns The field groups screen element.
 */
export function GroupsScreen() {
	const client = useQueryClient()
	const navigate = useNavigate()
	const toaster = useToaster()
	const groupsQuery = useQuery({ queryKey: groupsQueryKey, queryFn: listGroups })
	const typesQuery = useQuery({ queryKey: typesQueryKey, queryFn: listTypes })
	const definitionsImport = useDefinitionsImport()
	const overlaps = shadowings(groupsQuery.data ?? [], typesQuery.data ?? [])
	const typesLoadErrorText = __(
		'The content types could not be loaded, so where these groups appear and which fields they shadow are not shown.',
		'gophenberg',
	)
	const typesRefreshErrorText = __(
		'The content types could not be refreshed, so where these groups appear and what they shadow may be out of date.',
		'gophenberg',
	)

	/**
	 * Reports what a group write did, and refreshes what the admin holds.
	 * @param message - The sentence naming what was done.
	 */
	async function reportWrite(message: string) {
		toaster.show(message)
		await client.invalidateQueries({ queryKey: groupsQueryKey })
		await client.invalidateQueries({ queryKey: typesQueryKey })
	}

	/**
	 * Reports why a group write was turned away.
	 * @param cause - What the write failed with.
	 */
	function reportWriteError(cause: unknown) {
		toaster.show(sprintf(__('Could not save the change. %s', 'gophenberg'), groupErrorMessage(cause)))
	}

	/**
	 * Opens the page of a group the server just stored, reads the lists again behind it and says it was created.
	 * @param group - The group the server stored.
	 * @param message - The sentence naming what was done.
	 */
	function openGroupPage(group: FieldGroup, message: string) {
		client.setQueryData<FieldGroup[]>(groupsQueryKey, (cachedGroups) => cachedGroups?.concat(group))
		void client.invalidateQueries({ queryKey: groupsQueryKey })
		void client.invalidateQueries({ queryKey: typesQueryKey })
		void navigate({ to: '/field-groups/$groupId', params: { groupId: String(group.id) } })
		toaster.show(message)
	}

	return (
		<Page
			title={__('Field Groups', 'gophenberg')}
			subtitle={__('Bundles of fields, shown where their rules place them.', 'gophenberg')}
			actions={
				<>
					<AddGroup
						types={typesQuery.data}
						hasTypesLoadFailed={typesQuery.isError && typesQuery.data === undefined}
						onCreated={openGroupPage}
					/>
					<MoreOptionsMenu>
						<Menu.LinkItem href={definitionsDownloadPath} download closeOnClick>
							<Menu.ItemLabel>{__('Export definitions', 'gophenberg')}</Menu.ItemLabel>
						</Menu.LinkItem>
						<Menu.Item onClick={definitionsImport.openDialog}>
							<Menu.ItemLabel>{__('Import definitions', 'gophenberg')}</Menu.ItemLabel>
						</Menu.Item>
					</MoreOptionsMenu>
				</>
			}
		>
			<Stack direction="column" gap="md">
				<MismatchNotices onDone={reportWrite} onRefused={reportWriteError} />
				{typesQuery.isError && (
					<ErrorNotice>{typesQuery.data === undefined ? typesLoadErrorText : typesRefreshErrorText}</ErrorNotice>
				)}
				{overlaps.map((overlap) => {
					const sentence = shadowingSentence(overlap)
					return (
						<Notice.Root key={`${overlap.key}:${overlap.winner}:${overlap.loserID}`} intent="warning">
							<Notice.Description>{sentence}</Notice.Description>
						</Notice.Root>
					)
				})}
				<GroupsBody
					groups={groupsQuery.data ?? []}
					types={typesQuery.data ?? []}
					shadowedGroupIds={new Set(overlaps.map((overlap) => overlap.loserID))}
					isLoading={groupsQuery.isPending}
					hasReadFailed={groupsQuery.isError}
					onDone={reportWrite}
					onRefused={reportWriteError}
				/>
			</Stack>
			<ImportDefinitionsDialog definitionsImport={definitionsImport} />
		</Page>
	)
}

/** What a row reports back when a write finishes. */
interface Reporter {
	onDone: (message: string) => void
	onRefused: (cause: unknown) => void
}

/**
 * Renders the groups in whichever state they are in.
 * @param props - The groups, the types, whether the read is loading or failed, and the reporter.
 * @returns The groups body element.
 */
function GroupsBody(
	props: Reporter & {
		groups: FieldGroup[]
		types: ContentType[]
		shadowedGroupIds: Set<number>
		isLoading: boolean
		hasReadFailed: boolean
	},
) {
	if (props.hasReadFailed) {
		return <ErrorNotice>{__('The field groups could not be loaded.', 'gophenberg')}</ErrorNotice>
	}
	if (props.isLoading) {
		return <LoadingScreen label={__('Loading field groups.', 'gophenberg')} />
	}
	const groupIds = props.groups.map((group) => group.id)
	return (
		<div
			className="godmin-table-scroll"
			role="group"
			aria-label={__('Field Groups', 'gophenberg')}
			tabIndex={0}
		>
			<table className="godmin-table">
				<thead>
					<tr>
						<th scope="col">{__('Group', 'gophenberg')}</th>
						<th scope="col">{__('Appears on', 'gophenberg')}</th>
						<th scope="col">{__('Fields', 'gophenberg')}</th>
						<th scope="col">{_x('Status', 'field group', 'gophenberg')}</th>
						<th scope="col" className="godmin-table__actions">
							{__('Actions', 'gophenberg')}
						</th>
					</tr>
				</thead>
				<tbody>
					{props.groups.map((group, index) => (
						<GroupRow
							key={group.id}
							group={group}
							types={props.types}
							isShadowed={props.shadowedGroupIds.has(group.id)}
							groupIds={groupIds}
							index={index}
							onDone={props.onDone}
							onRefused={props.onRefused}
						/>
					))}
				</tbody>
			</table>
		</div>
	)
}

/**
 * Renders one field group and what may be done to it.
 * @param props - The group, the types, the ids of the groups in order, and the reporter.
 * @returns The row element.
 */
function GroupRow(
	props: Reporter & {
		group: FieldGroup
		types: ContentType[]
		isShadowed: boolean
		groupIds: number[]
		index: number
	},
) {
	const { group } = props
	const origin = group.origin ?? ''
	const isDeclaredByPlugin = origin !== ''
	const editMutation = useMutation({
		mutationFn: (groupEdit: GroupEdit) => updateGroup(group, groupEdit),
		onSuccess: () => props.onDone(sprintf(__('%(group)s updated.', 'gophenberg'), { group: group.title })),
		onError: (cause: unknown) => {
			if (cause instanceof StaleWriteError) {
				props.onDone(sprintf(__('Could not save the field group. %s', 'gophenberg'), staleGroupMessage(group.title)))
				return
			}
			props.onRefused(cause)
		},
	})
	const moveMutation = useMutation({
		mutationFn: (ids: number[]) => reorderGroups(ids),
		onSuccess: () => props.onDone(__('The groups were reordered.', 'gophenberg')),
		onError: props.onRefused,
	})
	return (
		<tr>
			<GroupTitle group={group} isDeclaredByPlugin={isDeclaredByPlugin} />
			<td>
				<div className="godmin-table__cell">{placementOf(group.location, props.types)}</div>
			</td>
			<td>
				<div className="godmin-table__cell gophenberg-groups__count">
					{sprintf(_n('%(count)s field', '%(count)s fields', group.fields.length, 'gophenberg'), {
						count: formatNumber(group.fields.length),
					})}
				</div>
			</td>
			<td>
				<div className="godmin-table__cell">
					<GroupStatus isActive={group.active} isShadowed={props.isShadowed} origin={origin} />
				</div>
			</td>
			<td className="godmin-table__actions">
				<div className="godmin-table__cell">
					<Stack direction="row" gap="xs" justify="flex-end" className="gophenberg-groups__actions">
						<MoveGroup
							group={group}
							groupIds={props.groupIds}
							index={props.index}
							isPending={moveMutation.isPending}
							onMove={moveMutation.mutate}
						/>
						{isDeclaredByPlugin && <PluginFieldsDialog group={group} origin={origin} />}
						<Button variant="outline" size="compact" onClick={() => editMutation.mutate({ active: !group.active })}>
							{group.active ? __('Deactivate', 'gophenberg') : __('Activate', 'gophenberg')}
						</Button>
						{!isDeclaredByPlugin && (
							<RemoveGroup group={group} onDone={props.onDone} onRefused={props.onRefused} />
						)}
					</Stack>
				</div>
			</td>
		</tr>
	)
}

/**
 * Renders the badges saying how a group stands, nothing for an active site group no other group shadows.
 * @param props - Whether the group is active, whether another group shadows it, and the plugin declaring it.
 * @returns The badges, or nothing.
 */
function GroupStatus(props: { isActive: boolean; isShadowed: boolean; origin: string }) {
	const isDeclaredByPlugin = props.origin !== ''
	const needsNoStatusBadge = props.isActive && !props.isShadowed && !isDeclaredByPlugin
	if (needsNoStatusBadge) {
		return null
	}
	return (
		<Stack direction="row" gap="xs">
			{!props.isActive && <Badge intent="none">{__('Inactive', 'gophenberg')}</Badge>}
			{props.isShadowed && <Badge intent="high">{__('Shadowed', 'gophenberg')}</Badge>}
			{isDeclaredByPlugin && <Badge>{sprintf(__('From %(plugin)s', 'gophenberg'), { plugin: props.origin })}</Badge>}
		</Stack>
	)
}

/**
 * Renders the title cell of a group, a link to its page unless a plugin declared it.
 * @param props - The group and whether a plugin declared it.
 * @returns The title cell.
 */
function GroupTitle(props: { group: FieldGroup; isDeclaredByPlugin: boolean }) {
	return (
		<td className="godmin-table__title">
			<div className="godmin-table__cell">
				{props.isDeclaredByPlugin ? (
					props.group.title
				) : (
					<Link to="/field-groups/$groupId" params={{ groupId: String(props.group.id) }}>
						{props.group.title}
					</Link>
				)}
			</div>
		</td>
	)
}

/**
 * Renders the controls moving a group through the order.
 * @param props - The group, the ids of the groups in order, its place among them, and what to do.
 * @returns The move controls.
 */
function MoveGroup(props: {
	group: FieldGroup
	groupIds: number[]
	index: number
	isPending: boolean
	onMove: (ids: number[]) => void
}) {
	/**
	 * Returns the order with the group carried one place in the given direction.
	 * @param offset - How far to carry the group.
	 * @returns The order to store.
	 */
	function orderMovedBy(offset: number): number[] {
		const nextOrder = [...props.groupIds]
		const targetIndex = props.index + offset
		;[nextOrder[props.index], nextOrder[targetIndex]] = [nextOrder[targetIndex], nextOrder[props.index]]
		return nextOrder
	}
	return (
		<>
			<IconButton
				label={sprintf(__('Move %(group)s up', 'gophenberg'), { group: props.group.title })}
				icon={chevronUp}
				variant="outline"
				size="compact"
				disabled={props.isPending || props.index === 0}
				onClick={() => props.onMove(orderMovedBy(-1))}
			/>
			<IconButton
				label={sprintf(__('Move %(group)s down', 'gophenberg'), { group: props.group.title })}
				icon={chevronDown}
				variant="outline"
				size="compact"
				disabled={props.isPending || props.index === props.groupIds.length - 1}
				onClick={() => props.onMove(orderMovedBy(1))}
			/>
		</>
	)
}

/**
 * Renders the control removing a group and, while it asks, the red confirm that removes it.
 * @param props - The group and the reporter.
 * @returns The control and its confirm, busy until the delete ends.
 */
function RemoveGroup(props: Reporter & { group: FieldGroup }) {
	const [isConfirmOpen, setIsConfirmOpen] = useState(false)
	const deleteMutation = useMutation({ mutationFn: (signal: AbortSignal) => deleteGroup(props.group.id, signal) })
	const successMessage = sprintf(__('%(group)s removed.', 'gophenberg'), { group: props.group.title })
	const warning = __(
		'The fields this group holds go with it, and so do the values every item stored in them.',
		'gophenberg',
	)
	return (
		<>
			<Button variant="outline" size="compact" onClick={() => setIsConfirmOpen(true)}>
				{__('Delete', 'gophenberg')}
			</Button>
			{isConfirmOpen ? (
				<ConfirmDialog
					intent="irreversible"
					title={sprintf(__('Delete "%(group)s"?', 'gophenberg'), { group: props.group.title })}
					description={`${warning} ${irreversible()}`}
					confirmLabel={__('Delete the group', 'gophenberg')}
					cancelLabel={__('Cancel', 'gophenberg')}
					onConfirm={(signal) =>
						deleteMutation.mutateAsync(signal).then(
							() => { props.onDone(successMessage) },
							(cause: unknown) => unlessTimedOut(signal, cause, () => props.onRefused(cause)),
						)
					}
					onClose={() => setIsConfirmOpen(false)}
				/>
			) : null}
		</>
	)
}

/** What the control storing a new field group takes. */
interface AddGroupProps {
	types: ContentType[] | undefined
	hasTypesLoadFailed: boolean
	onCreated: (group: FieldGroup, message: string) => void
}

/**
 * Renders the control storing a new field group and, while it asks, its form.
 * @param props - The registered types once read, whether their first read failed, and what opens the group created.
 * @returns The control and its form.
 */
function AddGroup(props: AddGroupProps) {
	const [asking, setAsking] = useState(false)
	return (
		<>
			<Button variant="solid" size="compact" onClick={() => setAsking(true)}>
				{__('Add Field Group', 'gophenberg')}
			</Button>
			{asking ? <AddGroupDialog {...props} onClose={() => setAsking(false)} /> : null}
		</>
	)
}

/**
 * Renders the form storing a new field group, its title empty on each ask and kept after a failure.
 * @param props - The types once read, whether their first read failed, what opens the new group and what closes it.
 * @returns The form dialog, which may be sent once the types are read.
 */
function AddGroupDialog(props: AddGroupProps & { onClose: () => void }) {
	const [title, setTitle] = useState('')
	const firstType = props.types?.at(0)
	const firstTypeKey = firstType?.key ?? ''
	const createMutation = useMutation({
		mutationFn: (signal: AbortSignal) =>
			createGroup(title, [[{ source: typeSource, operator: '==', value: firstTypeKey }]], signal),
	})
	const create = (signal: AbortSignal) =>
		createMutation.mutateAsync(signal).then(
			(createdGroup) =>
				props.onCreated(createdGroup, sprintf(__('%(group)s created.', 'gophenberg'), { group: title })),
			(cause: unknown) =>
				unlessTimedOut(signal, cause, () => ({
					error: sprintf(__('Could not save the change. %s', 'gophenberg'), groupErrorMessage(cause)),
				})),
		)
	return (
		<FormDialog
			title={__('Create a field group', 'gophenberg')}
			description={sprintf(
				__('It starts on %(type)s, and the rules may be edited afterwards.', 'gophenberg'),
				{ type: firstType === undefined ? __('a content type', 'gophenberg') : pluralOf(firstType) },
			)}
			submitLabel={__('Create', 'gophenberg')}
			cancelLabel={__('Cancel', 'gophenberg')}
			canSubmit={firstType !== undefined}
			onSubmit={create}
			onClose={props.onClose}
		>
			{(isBusy) => (
				<>
					<InputControl
						label={__('Title', 'gophenberg')}
						autoComplete="off"
						value={title}
						readOnly={isBusy}
						onValueChange={setTitle}
					/>
					{props.hasTypesLoadFailed && (
						<ErrorNotice>
							{__('The content types could not be loaded, so the group has no content type to start on.', 'gophenberg')}
						</ErrorNotice>
					)}
				</>
			)}
		</FormDialog>
	)
}
