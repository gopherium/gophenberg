// SPDX-License-Identifier: Apache-2.0

import { Badge, Collapsible, Icon, Stack, Text, VisuallyHidden, chevronDown, list } from '@gophenberg/frontend-sdk'
import { ErrorNotice, ListEmpty, RowControls, SectionTitle, useRowOrder, useToaster } from '@gopherium/godmin'
import { formatList } from '@gopherium/gottext'
import { __, _x, sprintf } from '@wordpress/i18n'
import { useQueryClient } from '@tanstack/react-query'
import { useLayoutEffect, useRef, useState } from 'react'
import type { ReactNode, RefObject } from 'react'

import { groupErrorMessage, groupsQueryKey, reorderFieldsInGroup, reorderSubFields, StaleWriteError } from './groups'
import { AddField } from './AddField'
import { DeleteConfirm, deleteName } from './DeleteField'
import { holdsDraft } from './fieldDraft'
import { MoveField } from './MoveField'
import { OpenField } from './OpenField'
import { holdsFields, holdsLayouts, pickedLabel } from './types'
import { typesQueryKey } from './nav'
import type { FieldPlace } from './AddField'
import type { FieldWork, FieldWrite, Reporter } from './fieldControls'
import type { FieldGroup } from './groups'
import type { ContentField, ContentType } from './types'

/** Where the fields of a group stand: the group, every group, the types, and the keys an earlier group serves. */
interface FieldsPlace {
	fieldGroup: FieldGroup
	groups: FieldGroup[]
	types: ContentType[]
	shadowedKeys: Set<string>
}

/** Where the fields of a group stand and what the page holds for the fields it edits in place. */
interface FieldsWork extends FieldsPlace {
	work: FieldWork
}

/** The columns of the fields table: Label, Kind, API name and the actions. */
const COLUMNS = 4

/** Finds the row of each field one table holds, the first row of each of its row groups. */
const FIELD_ROWS = ':scope > table > tbody > tr:first-child'

/** Finds the Delete button among the controls of a field's row. */
const DELETE_BUTTON = '.godmin-rows__remove'

/** Finds the region godmin's toasts show in. */
const TOASTS = '.godmin-toasts'

/**
 * Returns the toast naming a field write that failed, its reason left to fill in.
 * @param write - The kind of write that failed.
 * @returns The toast before the reason is written in.
 */
function failedWrite(write: FieldWrite) {
	const sentences = {
		save: __('Could not save the field. %s', 'gophenberg'),
		add: __('Could not add the field. %s', 'gophenberg'),
		order: __('Could not order the fields. %s', 'gophenberg'),
		delete: __('Could not delete the field. %s', 'gophenberg'),
	}
	return sentences[write]
}

/**
 * Renders the fields a group holds, the controls managing them and the notice naming the last failed write.
 * @param props - The group, the other groups, the types, the keys an earlier group serves in its place, and what the
 * page holds for the fields it edits in place.
 * @returns The fields element.
 */
export function GroupFields(props: FieldsWork) {
	const client = useQueryClient()
	const toaster = useToaster()
	const [notice, setNotice] = useState('')

	/**
	 * Reports what a field write did in a toast, when it names it, and refreshes what the screen holds.
	 * @param message - The sentence naming what was done, none for a write that shows no toast.
	 */
	async function reportWrite(message?: string) {
		setNotice('')
		if (message !== undefined) {
			toaster.show(message)
		}
		await Promise.all([
			client.invalidateQueries({ queryKey: groupsQueryKey }),
			client.invalidateQueries({ queryKey: typesQueryKey }),
		])
	}

	/**
	 * Reports why a field write was turned away, in a toast naming what failed and above the fields.
	 * @param cause - What the write failed with.
	 * @param write - The kind of write that failed, a field save when none is given.
	 */
	async function reportWriteError(cause: unknown, write: FieldWrite = 'save') {
		const errorMessage = groupErrorMessage(cause)
		setNotice(errorMessage)
		toaster.show(sprintf(failedWrite(write), errorMessage))
		if (cause instanceof StaleWriteError) {
			await client.invalidateQueries({ queryKey: groupsQueryKey })
		}
	}

	return (
		<Stack direction="column" gap="md">
			{notice !== '' && <ErrorNotice>{notice}</ErrorNotice>}
			<FieldsBody
				fieldGroup={props.fieldGroup}
				groups={props.groups}
				types={props.types}
				shadowedKeys={props.shadowedKeys}
				work={props.work}
				onDone={reportWrite}
				onRefused={reportWriteError}
			/>
		</Stack>
	)
}

/**
 * Renders the fields a group holds and the control declaring another.
 * @param props - Where the fields stand, what the page holds for them, and what to report.
 * @returns The body element.
 */
function FieldsBody(props: Reporter & FieldsWork) {
	return (
		<Stack direction="column" gap="lg">
			<FieldList
				fieldGroup={props.fieldGroup}
				groups={props.groups}
				types={props.types}
				shadowedKeys={props.shadowedKeys}
				work={props.work}
				onDone={props.onDone}
				onRefused={props.onRefused}
			/>
			<AddSection
				place={{ group: props.fieldGroup.id, types: props.types, groups: props.groups }}
				title={__('Add a field', 'gophenberg')}
				onDone={props.onDone}
				onRefused={props.onRefused}
			/>
		</Stack>
	)
}

/**
 * Renders the section declaring a field: its title, then its form.
 * @param props - Where the field is declared, the title and its level, and what to report.
 * @returns The section.
 */
function AddSection(props: Reporter & { place: FieldPlace; title: ReactNode; level?: 2 | 3 }) {
	return (
		<Stack direction="column" gap="sm">
			<SectionTitle level={props.level}>{props.title}</SectionTitle>
			<AddField {...props.place} onDone={props.onDone} onRefused={props.onRefused} />
		</Stack>
	)
}

/**
 * Renders the box the fields table scrolls in, holding the table or what shows while the group holds no field.
 * @param props - Where the fields stand, what the page holds for them, and what to report.
 * @returns The box element.
 */
function FieldList(props: Reporter & FieldsWork) {
	const scrollBoxRef = useRef<HTMLDivElement>(null)
	const noteDeletedField = useFocusAfterDelete(scrollBoxRef, props.fieldGroup.fields)
	const hasNoFields = props.fieldGroup.fields.length === 0
	return (
		<div
			ref={scrollBoxRef}
			className="godmin-table-scroll"
			role="region"
			aria-label={__('Fields', 'gophenberg')}
			tabIndex={hasNoFields ? -1 : 0}
		>
			{hasNoFields ? (
				<NoFields />
			) : (
				<FieldTable
					fieldGroup={props.fieldGroup}
					groups={props.groups}
					types={props.types}
					shadowedKeys={props.shadowedKeys}
					work={props.work}
					parentPath=""
					fields={props.fieldGroup.fields}
					noteDeletedField={noteDeletedField}
					onDone={props.onDone}
					onRefused={props.onRefused}
				/>
			)}
		</div>
	)
}

/** A field whose delete landed: its key and its place in its table. */
interface DeletedField {
	key: string
	rowIndex: number
}

/**
 * Reports whether the focus sits where no reader put it: on the page or in the toast region.
 * @returns Whether the focus is lost.
 */
function isFocusLost(): boolean {
	const focusedElement = document.activeElement
	return focusedElement === null || focusedElement === document.body || focusedElement.closest(TOASTS) !== null
}

/**
 * Returns the Delete button of the field at a place in a table, the last field's when the place is past the end.
 * @param scrollBox - The box the table scrolls in, none once it left the page.
 * @param rowIndex - The place.
 * @returns The button, none while the table holds no field.
 */
function deleteButtonAt(scrollBox: HTMLElement | null, rowIndex: number): HTMLElement | null {
	const rows = [...(scrollBox?.querySelectorAll(FIELD_ROWS) ?? [])]
	return rows[Math.min(rowIndex, rows.length - 1)]?.querySelector<HTMLElement>(DELETE_BUTTON) ?? null
}

/**
 * Moves a lost focus to the Delete button of the field now standing where a deleted one stood, else to the box.
 * @param scrollBox - The box the table scrolls in, none once it left with its last field.
 * @param rowIndex - The place the deleted field stood at.
 * @param onEmpty - What takes the focus once the box left, nothing for a box that stays.
 */
function moveLostFocus(scrollBox: HTMLElement | null, rowIndex: number, onEmpty?: () => void) {
	if (!isFocusLost()) {
		return
	}
	const target = deleteButtonAt(scrollBox, rowIndex) ?? scrollBox
	if (target === null) {
		onEmpty?.()
	} else {
		target.focus()
	}
}

/**
 * Keeps the focus in a fields table once a deleted field left it, and returns what notes a delete that landed.
 * @param scrollBoxRef - The box the table scrolls in.
 * @param fields - The fields the table holds, as last read.
 * @param onEmpty - What takes the focus once the box left with its last field, nothing for a box that stays.
 * @returns What notes the key and the place of a field whose delete landed.
 */
function useFocusAfterDelete(
	scrollBoxRef: RefObject<HTMLDivElement | null>,
	fields: ContentField[],
	onEmpty?: () => void,
) {
	const deletedFieldRef = useRef<DeletedField | null>(null)
	useLayoutEffect(() => {
		const deletedField = deletedFieldRef.current
		if (deletedField === null || fields.some((field) => field.key === deletedField.key)) {
			return
		}
		deletedFieldRef.current = null
		moveLostFocus(scrollBoxRef.current, deletedField.rowIndex, onEmpty)
	}, [scrollBoxRef, fields, onEmpty])
	return (key: string, rowIndex: number) => {
		deletedFieldRef.current = { key, rowIndex }
	}
}

/**
 * Renders what the fields table shows while the group holds no field.
 * @returns The empty state.
 */
function NoFields() {
	return (
		<ListEmpty
			icon={list}
			title={__('No fields yet', 'gophenberg')}
			description={__('Add a field to store more about the items this group shows on.', 'gophenberg')}
		/>
	)
}

/** One level of the fields table: the dotted path holding its fields, empty at the group's top, and those fields. */
interface Level {
	parentPath: string
	fields: ContentField[]
	/** Notes the key and the place of a field whose delete landed, so the focus stays in the table. */
	noteDeletedField: (key: string, rowIndex: number) => void
}

/**
 * Renders the table of the fields one level holds, one row group per field, its arrows moving a field at once.
 * @param props - Where the fields stand, what the page holds for them, the level, and what to report.
 * @returns The table element.
 */
function FieldTable(props: Reporter & FieldsWork & Level) {
	const queryClient = useQueryClient()
	const { parentPath } = props
	const groupId = props.fieldGroup.id
	const fieldOrder = useRowOrder(props.fields, {
		getItemId: (field) => field.key,
		saveOrder: (keys) =>
			parentPath === '' ? reorderFieldsInGroup(groupId, keys) : reorderSubFields(groupId, parentPath, keys),
		onSuccess: () => props.onDone(),
		onError: async (error) => {
			await props.onRefused(error, 'order')
			await queryClient.invalidateQueries({ queryKey: groupsQueryKey })
		},
		successMessage: __('The fields order has been saved.', 'gophenberg'),
	})

	return (
		<table className="godmin-table" style={{ tableLayout: 'fixed', overflowWrap: 'anywhere' }}>
			<colgroup>
				<col />
				<col style={{ width: '25%' }} />
				<col style={{ width: '25%' }} />
				<col style={{ width: '8.5rem' }} />
			</colgroup>
			<thead>
				<tr>
					<th scope="col">{__('Label', 'gophenberg')}</th>
					<th scope="col">{_x('Kind', 'field type', 'gophenberg')}</th>
					<th scope="col">{__('API name', 'gophenberg')}</th>
					<th scope="col" className="godmin-table__actions">
						<VisuallyHidden>{__('Actions', 'gophenberg')}</VisuallyHidden>
					</th>
				</tr>
			</thead>
			{fieldOrder.rows.map((field, index) => (
				<FieldRows
					key={field.key}
					fieldGroup={props.fieldGroup}
					groups={props.groups}
					types={props.types}
					shadowedKeys={props.shadowedKeys}
					work={props.work}
					parentPath={props.parentPath}
					fields={props.fields}
					field={field}
					rowIndex={index}
					count={fieldOrder.rows.length}
					onMove={(offset) => fieldOrder.move(field.key, offset)}
					noteDeletedField={props.noteDeletedField}
					onDone={props.onDone}
					onRefused={props.onRefused}
				/>
			))}
		</table>
	)
}

/** One field of a table: the field, its place, how many fields the table holds, and the move it asks for. */
interface FieldInTable {
	field: ContentField
	rowIndex: number
	count: number
	onMove: (offset: number) => void
}

/**
 * Moves the focus to a field's label when it sits inside the field's open part.
 * @param part - The open part of the field, none before it mounted.
 * @param toggle - The label that opens and closes the field, none before it mounted.
 */
function focusToggleFrom(part: HTMLDivElement | null, toggle: HTMLButtonElement | null) {
	if (part?.contains(document.activeElement)) {
		toggle?.focus()
	}
}

/**
 * Moves the focus to a field's label once something other than its own controls closed it, such as a save.
 * @param open - Whether the field stands open.
 * @param part - The open part of the field.
 * @param toggle - The label that opens and closes the field.
 */
function useFocusBackOnClose(
	open: boolean,
	part: RefObject<HTMLDivElement | null>,
	toggle: RefObject<HTMLButtonElement | null>,
) {
	useLayoutEffect(() => {
		if (!open) {
			focusToggleFrom(part.current, toggle.current)
		}
	}, [open, part, toggle])
}

/**
 * Renders the row group of one field: its row, then the row that opens under it.
 * @param props - Where the fields stand, what the page holds for them, the level, the field, its place, the table's
 * length, its move, and what to report.
 * @returns The row group element.
 */
function FieldRows(props: Reporter & FieldsWork & Level & FieldInTable) {
	const { field, work } = props
	const path = props.parentPath === '' ? field.key : `${props.parentPath}.${field.key}`
	const [isDeleteConfirmOpen, setIsDeleteConfirmOpen] = useState(false)
	const toggleRef = useRef<HTMLButtonElement>(null)
	const detailBodyRef = useRef<HTMLDivElement>(null)
	const isRowOpen = work.openPaths.has(path)
	const hasDraft = holdsDraft(work.changedPaths, path)
	useFocusBackOnClose(isRowOpen, detailBodyRef, toggleRef)

	/**
	 * Opens or closes the field, first moving the focus to its label when it sat inside the closing part.
	 * @param isOpen - Whether the field is to stand open.
	 */
	function setRowOpen(isOpen: boolean) {
		if (!isOpen) {
			focusToggleFrom(detailBodyRef.current, toggleRef.current)
		}
		work.onOpen(path, isOpen)
	}

	/** Drops what the page held for the deleted field and keeps the focus in its table. */
	function dropDeletedField() {
		work.onDrop(path)
		props.noteDeletedField(field.key, props.rowIndex)
	}

	return (
		<Collapsible.Root render={<tbody />} open={isRowOpen} onOpenChange={setRowOpen}>
			<tr>
				<td>
					<LabelCell
						group={props.fieldGroup.id}
						groups={props.groups}
						field={field}
						path={path}
						hasDraft={hasDraft}
						isShadowed={props.parentPath === '' && props.shadowedKeys.has(field.key)}
						onDone={props.onDone}
						onRefused={props.onRefused}
					>
						<Collapsible.Trigger ref={toggleRef} className="godmin-table__toggle">
							<Icon icon={chevronDown} className="godmin-table__toggle-icon" />
							{field.label}
						</Collapsible.Trigger>
					</LabelCell>
				</td>
				<td>
					<KindCell field={field} isRowOpen={isRowOpen} />
				</td>
				<td>
					<div className="godmin-table__cell">
						<code>{field.key}</code>
					</div>
				</td>
				<td className="godmin-table__actions">
					<div className="godmin-table__cell">
						<RowControls
							index={props.rowIndex}
							count={props.count}
							labels={{
								moveUp: sprintf(__('Move %(field)s up', 'gophenberg'), { field: field.label }),
								moveDown: sprintf(__('Move %(field)s down', 'gophenberg'), { field: field.label }),
								remove: deleteName(field),
							}}
							onMove={props.onMove}
							onRemove={() => setIsDeleteConfirmOpen(true)}
						/>
					</div>
					{isDeleteConfirmOpen && (
						<DeleteConfirm
							group={props.fieldGroup.id}
							field={field}
							path={props.parentPath === '' ? undefined : path}
							hasDraft={hasDraft}
							onDeleted={dropDeletedField}
							onDone={props.onDone}
							onRefused={props.onRefused}
							onClose={() => setIsDeleteConfirmOpen(false)}
						/>
					)}
				</td>
			</tr>
			<Collapsible.Panel render={<tr />} className="godmin-table__detail" hiddenUntilFound>
				<td colSpan={COLUMNS}>
					<div className="godmin-table__detail-motion">
						<div>
							<div ref={detailBodyRef} className="godmin-table__detail-body">
								<OpenField
									group={props.fieldGroup.id}
									groups={props.groups}
									types={props.types}
									field={field}
									path={path}
									siblings={props.fields}
									work={work}
									subFieldsPart={
										<SubFieldsPart
											fieldGroup={props.fieldGroup}
											groups={props.groups}
											types={props.types}
											shadowedKeys={props.shadowedKeys}
											work={work}
											container={field}
											path={path}
											onEmpty={() => toggleRef.current?.focus()}
											onDone={props.onDone}
											onRefused={props.onRefused}
										/>
									}
									onClose={() => setRowOpen(false)}
								/>
							</div>
						</div>
					</div>
				</td>
			</Collapsible.Panel>
		</Collapsible.Root>
	)
}

/** What the Label cell of a field shows and acts on. */
interface LabelProps extends Reporter {
	group: number
	groups: FieldGroup[]
	field: ContentField
	path: string
	/** Whether the field, or a field inside it, holds unsaved changes. */
	hasDraft: boolean
	isShadowed: boolean
	/** The label that opens and closes the field. */
	children: ReactNode
}

/**
 * Renders the Label cell of a field: its label as the toggle opening the field in the cell box, then Move and badges.
 * @param props - Where the field stands, the field, its path, its badges, the toggle, and what to report.
 * @returns The cell's content.
 */
function LabelCell(props: LabelProps) {
	const { field } = props
	return (
		<>
			<div className="godmin-table__cell">{props.children}</div>
			<Stack direction="column" gap="xs" align="start" className="gophenberg-fields__label">
				<MoveField
					group={props.group}
					field={field}
					path={props.path}
					groups={props.groups}
					hasDraft={props.hasDraft}
					onDone={props.onDone}
					onRefused={props.onRefused}
				/>
				<FieldBadges field={field} hasDraft={props.hasDraft} isShadowed={props.isShadowed} />
			</Stack>
		</>
	)
}

/**
 * Renders the Kind cell of a field: its kind as a badge in the cell box, then the labels a closed container holds.
 * @param props - The field and whether it stands open.
 * @returns The cell's content.
 */
function KindCell(props: { field: ContentField; isRowOpen: boolean }) {
	const { field } = props
	return (
		<>
			<div className="godmin-table__cell">
				<Badge intent="stable">{pickedLabel(field)}</Badge>
			</div>
			{!props.isRowOpen && field.fields.length > 0 && <Text variant="body-sm">{labelList(field.fields)}</Text>}
		</>
	)
}

/**
 * Returns the labels of the fields a container holds as one list in the reader's language.
 * @param fields - The fields the container holds, in order.
 * @returns The joined labels.
 */
function labelList(fields: ContentField[]) {
	return formatList(fields.map((field) => field.label))
}

/**
 * Renders the badges a field carries: Required, Unsaved changes while it holds a draft, and Shadowed.
 * @param props - The field, whether it or a field inside it holds a draft, and whether an earlier group serves its key.
 * @returns The badges, or nothing when the field carries none.
 */
function FieldBadges(props: { field: ContentField; hasDraft: boolean; isShadowed: boolean }) {
	const showsNoBadges = !props.field.required && !props.hasDraft && !props.isShadowed
	if (showsNoBadges) {
		return null
	}
	return (
		<Stack direction="row" gap="xs" align="center" wrap="wrap">
			{props.field.required && <Badge>{__('Required', 'gophenberg')}</Badge>}
			{props.hasDraft && <Badge intent="draft">{__('Unsaved changes', 'gophenberg')}</Badge>}
			{props.isShadowed && <Badge intent="high">{__('Shadowed', 'gophenberg')}</Badge>}
		</Stack>
	)
}

/** The container whose sub fields a nested table shows, its path, and what takes the focus once its last one left. */
interface Container {
	container: ContentField
	path: string
	onEmpty: () => void
}

/** The labels of the section holding an open container's fields: its title, table name, empty line and add title. */
interface SectionLabels {
	title: string
	/** The name of the box the table scrolls in, which a screen reader also hears for the title. */
	tableName: string
	emptyMessage: string
	addTitle: string
	/** The add title as a screen reader hears it, naming the container. */
	spokenAddTitle: string
}

/**
 * Returns the labels of the section holding a container's fields, which are layouts in a flexible content field.
 * @param container - The open container.
 * @returns The labels.
 */
function sectionLabelsOf(container: ContentField): SectionLabels {
	const labelValues = { field: container.label }
	if (holdsLayouts(container.kind)) {
		return {
			title: __('Layouts', 'gophenberg'),
			tableName: sprintf(__('Layouts of %(field)s', 'gophenberg'), labelValues),
			emptyMessage: __('No layouts yet.', 'gophenberg'),
			addTitle: __('Add a layout', 'gophenberg'),
			spokenAddTitle: sprintf(__('Add layout to %(field)s', 'gophenberg'), labelValues),
		}
	}
	return {
		title: __('Sub fields', 'gophenberg'),
		tableName: sprintf(__('Sub fields of %(field)s', 'gophenberg'), labelValues),
		emptyMessage: __('No sub fields yet.', 'gophenberg'),
		addTitle: __('Add a field', 'gophenberg'),
		spokenAddTitle: sprintf(__('Add field to %(field)s', 'gophenberg'), labelValues),
	}
}

/**
 * Renders text shown on screen while a screen reader hears a fuller name in its place.
 * @param props - The text shown and the name a screen reader hears.
 * @returns The text.
 */
function TextWithSpokenName(props: { text: string; spokenName: string }) {
	return (
		<>
			<span aria-hidden="true">{props.text}</span>
			<VisuallyHidden render={<span />}>{props.spokenName}</VisuallyHidden>
		</>
	)
}

/**
 * Renders an open container's sub fields or layouts under their title, then the form adding one.
 * @param props - Where the fields stand, what the page holds for them, the container, its path, what takes the focus
 * once its last sub field left, and what to report.
 * @returns The part, or nothing for a field holding no fields.
 */
function SubFieldsPart(props: Reporter & FieldsWork & Container) {
	const { container } = props
	if (!holdsFields(container.kind)) {
		return null
	}
	const sectionLabels = sectionLabelsOf(container)
	return (
		<Stack direction="column" gap="lg">
			<Stack direction="column" gap="sm">
				<SectionTitle>
					<TextWithSpokenName text={sectionLabels.title} spokenName={sectionLabels.tableName} />
				</SectionTitle>
				<SubFieldList {...props} sectionLabels={sectionLabels} />
			</Stack>
			<AddSection
				place={{
					group: props.fieldGroup.id,
					types: props.types,
					path: props.path,
					parent: container.kind,
					container: container.label,
				}}
				title={<TextWithSpokenName text={sectionLabels.addTitle} spokenName={sectionLabels.spokenAddTitle} />}
				level={3}
				onDone={props.onDone}
				onRefused={props.onRefused}
			/>
		</Stack>
	)
}

/**
 * Renders the box the sub fields or layouts of an open container scroll in, holding a table of the same rows.
 * @param props - Where the fields stand, what the page holds for them, the container, its path, what takes the focus
 * once its last sub field left, the labels around them, and what to report.
 * @returns The box, or the line saying the container holds none yet.
 */
function SubFieldList(props: Reporter & FieldsWork & Container & { sectionLabels: SectionLabels }) {
	const scrollBoxRef = useRef<HTMLDivElement>(null)
	const noteDeletedField = useFocusAfterDelete(scrollBoxRef, props.container.fields, props.onEmpty)
	if (props.container.fields.length === 0) {
		return <Text>{props.sectionLabels.emptyMessage}</Text>
	}
	return (
		<div
			ref={scrollBoxRef}
			className="godmin-table-scroll"
			role="region"
			aria-label={props.sectionLabels.tableName}
			tabIndex={0}
		>
			<FieldTable
				fieldGroup={props.fieldGroup}
				groups={props.groups}
				types={props.types}
				shadowedKeys={props.shadowedKeys}
				work={props.work}
				parentPath={props.path}
				fields={props.container.fields}
				noteDeletedField={noteDeletedField}
				onDone={props.onDone}
				onRefused={props.onRefused}
			/>
		</div>
	)
}
