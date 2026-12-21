// SPDX-License-Identifier: Apache-2.0

import { SelectControl } from '@gophenberg/frontend-sdk'
import { FormDialog } from '@gopherium/godmin'
import { __, sprintf } from '@wordpress/i18n'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'

import { formAnswer, moveField } from './groups'
import { DialogButton } from './fieldControls'
import { chosenOf } from './select'
import { holdsFields, standsInside } from './types'
import type { Asked, Inside } from './fieldControls'
import type { FieldGroup } from './groups'
import type { ContentField } from './types'

/** Where a field may be moved to: a group's top, or a container inside one, named for the select. */
interface Destination {
	label: string
	value: string
}

/**
 * Returns the containers the site keeps among the fields with the dotted path reaching each, however deep they stand.
 * @param fields - The fields to look through.
 * @param parentPath - The dotted path holding the fields, empty at a group's top.
 * @returns The containers and their paths.
 */
function containersOf(fields: ContentField[], parentPath: string): { label: string; path: string; kind: string }[] {
	const containers: { label: string; path: string; kind: string }[] = []
	for (const field of fields) {
		if (!holdsFields(field.kind) || (field.origin ?? '') !== '') {
			continue
		}
		const path = parentPath === '' ? field.key : `${parentPath}.${field.key}`
		containers.push({ label: field.label, path, kind: field.kind }, ...containersOf(field.fields, path))
	}
	return containers
}

/**
 * Returns whether a container can receive the moved field: not its current one, not itself, and not one inside it.
 * @param isOwnGroup - Whether the container stands in the field's own group.
 * @param containerPath - The container's dotted path.
 * @param fieldPath - The field's dotted path.
 * @param parentPath - The dotted path of the container holding the field, empty at a group's top.
 * @returns Whether the container is offered.
 */
function canReceiveField(isOwnGroup: boolean, containerPath: string, fieldPath: string, parentPath: string): boolean {
	if (!isOwnGroup) {
		return true
	}
	return containerPath !== parentPath && containerPath !== fieldPath && !containerPath.startsWith(`${fieldPath}.`)
}

/** The field being moved: its dotted path, the path of the container holding it, and its kind. */
interface MovingField {
	path: string
	parentPath: string
	kind: string
}

/**
 * Returns the places in one group a field may be moved to: its top and every container, its own place left out.
 * @param group - The group to look through.
 * @param isOwnGroup - Whether the field stands in this group.
 * @param field - The field being moved.
 * @returns The destinations in the group, its top before its containers.
 */
function destinationsInGroup(group: FieldGroup, isOwnGroup: boolean, field: MovingField): Destination[] {
	const destinations: Destination[] = []
	const isTopLevelInOwnGroup = isOwnGroup && field.parentPath === ''
	if (!isTopLevelInOwnGroup && standsInside(field.kind)) {
		destinations.push({ label: group.title, value: String(group.id) })
	}
	for (const container of containersOf(group.fields, '')) {
		if (
			canReceiveField(isOwnGroup, container.path, field.path, field.parentPath) &&
			standsInside(field.kind, container.kind)
		) {
			destinations.push({ label: `${group.title}: ${container.label}`, value: `${group.id}:${container.path}` })
		}
	}
	return destinations
}

/**
 * Returns the places a field may be moved to: the top and every container of each group the site keeps, its own
 * place left out.
 * @param groups - The groups with their fields.
 * @param groupId - The id of the group the field stands in.
 * @param path - The field's dotted path.
 * @param kind - The kind of the field being moved.
 * @returns The destinations in group order, each group's top before its containers.
 */
function destinationsFor(groups: FieldGroup[], groupId: number, path: string, kind: string): Destination[] {
	const parentPath = path.includes('.') ? path.slice(0, path.lastIndexOf('.')) : ''
	return groups
		.filter((candidateGroup) => (candidateGroup.origin ?? '') === '')
		.flatMap((candidateGroup) =>
			destinationsInGroup(candidateGroup, candidateGroup.id === groupId, { path, parentPath, kind }),
		)
}

/**
 * Renders the control moving a field to a group's top or into a container, off while the field holds a draft.
 * @param props - The group, the field, its dotted path, every group it may move to, whether it or a field inside it
 * holds unsaved changes, and what to report.
 * @returns The control and its dialog, or nothing when there is nowhere to move it.
 */
export function MoveField(props: Inside & { groups: FieldGroup[]; path: string; hasDraft: boolean }) {
	const destinations = destinationsFor(props.groups, props.group, props.path, props.field.kind)
	const firstDestination = destinations[0]
	if (firstDestination === undefined) {
		return null
	}
	return (
		<MoveFieldButton
			group={props.group}
			field={props.field}
			path={props.path}
			destinations={destinations}
			firstDestination={firstDestination}
			hasDraft={props.hasDraft}
			onDone={props.onDone}
			onRefused={props.onRefused}
		/>
	)
}

/** Where a field may be moved: the destinations on offer, and the first of them. */
interface FieldDestinations {
	destinations: Destination[]
	firstDestination: Destination
}

/**
 * Renders the control moving a field elsewhere and, while it asks, the form choosing where it goes.
 * @param props - The group, the field, its path, the destinations on offer, the first of them, whether a draft holds
 * the control back, and what to report.
 * @returns The control and its form.
 */
function MoveFieldButton(props: Inside & FieldDestinations & { path: string; hasDraft: boolean }) {
	return (
		<DialogButton
			words={__('Move', 'gophenberg')}
			title={sprintf(__('Move %(field)s elsewhere', 'gophenberg'), { field: props.field.label })}
			disabled={props.hasDraft}
			dialog={(dialogProps) => <MoveFieldForm {...props} {...dialogProps} />}
		/>
	)
}

/**
 * Renders the form choosing where a field goes and moving it there, the first destination picked on each ask.
 * @param props - The group, the field, its path, the destinations, what to report, the title and what takes the form
 * away.
 * @returns The form dialog, kept open after a failure other than a stale write.
 */
function MoveFieldForm(props: Inside & FieldDestinations & Asked & { path: string }) {
	const { path, destinations } = props
	const [pickedDestination, setPickedDestination] = useState(props.firstDestination)
	const destination =
		destinations.find((candidateDestination) => candidateDestination.value === pickedDestination.value) ??
		props.firstDestination
	const moveMutation = useMutation({
		mutationFn: (signal: AbortSignal) => {
			const [destinationGroupId, destinationParentPath] = destination.value.split(':')
			return moveField(
				props.group,
				path,
				{ group: Number(destinationGroupId), parent: destinationParentPath },
				signal,
			)
		},
	})
	const successMessage = sprintf(__('%(field)s moved.', 'gophenberg'), { field: props.field.label })
	const areValuesKept = !path.includes('.') && !destination.value.includes(':')
	return (
		<FormDialog
			title={props.title}
			description={
				areValuesKept
					? __('The field keeps its values on the content both groups reach.', 'gophenberg')
					: __('The values stored under it do not follow.', 'gophenberg')
			}
			submitLabel={__('Move the field', 'gophenberg')}
			cancelLabel={__('Cancel', 'gophenberg')}
			onSubmit={(signal) => formAnswer(moveMutation.mutateAsync(signal), successMessage, props, signal)}
			onClose={props.onClose}
		>
			{(isBusy) => (
				<SelectControl
					label={__('Destination', 'gophenberg')}
					items={destinations}
					value={destination}
					readOnly={isBusy}
					onValueChange={(item) => setPickedDestination(chosenOf(item, destinations, destination))}
				/>
			)}
		</FormDialog>
	)
}
