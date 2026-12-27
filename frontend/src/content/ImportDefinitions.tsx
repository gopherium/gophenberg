// SPDX-License-Identifier: Apache-2.0

import { Badge, Button, CheckboxControl, Dialog, Stack, Text } from '@gophenberg/frontend-sdk'
import { ErrorNotice } from '@gopherium/godmin'
import { __, sprintf } from '@wordpress/i18n'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { applyDefinitions, planDefinitions } from './definitions'
import { groupsQueryKey } from './groups'
import { typesQueryKey } from './nav'
import { typeText } from './typeText'
import type { DefinitionKey, DefinitionsPlan, ImportOutcome, PlanChange, PlanWarning } from './definitions'

/**
 * Returns the definitions file a file field holds.
 * @param files - What the file field holds.
 * @returns The chosen file, or null when the field holds none.
 */
export function chosenDefinitions(files: FileList | null): File | null {
	return files?.[0] ?? null
}

/**
 * Returns the name a change goes by, a built-in type named in the reader's language.
 * @param change - The change the plan holds.
 * @returns The name to show.
 */
function changeName(change: PlanChange): string {
	return change.subject === 'type' ? typeText(change, 'singular', change.label) : change.label
}

/**
 * Returns the sentence naming what an import would do to one definition.
 * @param change - The change the plan holds.
 * @returns The sentence to show.
 */
function changeSentence(change: PlanChange): string {
	const name = changeName(change)
	if (change.action === 'create') {
		return sprintf(__('Add %(name)s', 'gophenberg'), { name })
	}
	if (change.action === 'delete') {
		return sprintf(__('Remove %(name)s', 'gophenberg'), { name })
	}
	return sprintf(__('Change %(name)s', 'gophenberg'), { name })
}

/**
 * Returns the word a definition is listed under.
 * @param subject - The definition the change stands over.
 * @returns The word to show.
 */
function subjectWord(subject: string): string {
	if (subject === 'type') {
		return __('Content type', 'gophenberg')
	}
	if (subject === 'group') {
		return __('Field group', 'gophenberg')
	}
	return __('Field', 'gophenberg')
}

/**
 * Returns the sentence naming what happens to the values stored under a definition, when the plan says.
 * @param change - The change the plan named.
 * @returns The sentence to show, or nothing when the plan named no reason.
 */
function reasonSentence(change: PlanChange): string {
	if (change.reason === 'kind_changed') {
		return __('Its kind changed, so its stored values go with it.', 'gophenberg')
	}
	if (change.reason === 'shape_changed') {
		return __('What it points at changed, so its stored values go with it.', 'gophenberg')
	}
	if (change.reason === 'moved') {
		return __('It moves to another group, so its stored values do not follow.', 'gophenberg')
	}
	if (change.reason === 'carried') {
		return change.action === 'delete'
			? __('It moves to another group and keeps its stored values.', 'gophenberg')
			: __('It moves here from another group and keeps its stored values.', 'gophenberg')
	}
	if (change.reason === 'nesting_kept') {
		return __('Its items sit inside one another, so it keeps nesting.', 'gophenberg')
	}
	return ''
}

/**
 * Returns the sentence naming what an import would change beyond the definitions.
 * @param warning - The warning the plan holds.
 * @returns The sentence to show.
 */
function warningSentence(warning: PlanWarning): string {
	if (warning.code === 'root_moved') {
		return sprintf(
			__('%(type)s becomes the type the site opens on, and the old one takes an address.', 'gophenberg'),
			{ type: warning.key },
		)
	}
	if (warning.code === 'nesting_kept') {
		return sprintf(__('%(type)s keeps nesting, because some of its items sit inside another.', 'gophenberg'), {
			type: warning.key,
		})
	}
	return sprintf(__('%(type)s answers on a new address, and stored links move with it.', 'gophenberg'), {
		type: warning.key,
	})
}

/**
 * Returns the key of the definition a change stands over.
 * @param change - The change the plan holds.
 * @returns The subject, key and group of its definition.
 */
function definitionKeyOf(change: PlanChange): DefinitionKey {
	return { subject: change.subject, key: change.key, group: change.group }
}

/**
 * Returns whether the two removals name the same definition.
 * @param removal - The removal to compare.
 * @param otherRemoval - The removal to compare it with.
 * @returns Whether they name the same definition.
 */
function isSameRemoval(removal: DefinitionKey, otherRemoval: DefinitionKey): boolean {
	return (
		removal.subject === otherRemoval.subject &&
		removal.key === otherRemoval.key &&
		removal.group === otherRemoval.group
	)
}

/**
 * Renders one line of the plan.
 * @param props - The change to show.
 * @returns The line element.
 */
function PlanRow(props: { change: PlanChange }) {
	const said = reasonSentence(props.change)
	return (
		<Stack direction="column" gap="xs">
			<Stack direction="row" gap="sm" align="center">
				<Badge>{subjectWord(props.change.subject)}</Badge>
				<Text>{changeSentence(props.change)}</Text>
			</Stack>
			{said !== '' && <Text variant="body-sm">{said}</Text>}
		</Stack>
	)
}

/**
 * Renders one line of the plan the admin has to agree to before it happens.
 * @param props - The change, whether it is confirmed, and the reporter of a change of mind.
 * @returns The line element.
 */
function RemovalRow(props: { change: PlanChange; isConfirmed: boolean; onChange: (isConfirmed: boolean) => void }) {
	const reasonText = reasonSentence(props.change)
	return (
		<Stack direction="column" gap="xs">
			<Stack direction="row" gap="sm" align="center">
				<Badge>{subjectWord(props.change.subject)}</Badge>
				<CheckboxControl
					__nextHasNoMarginBottom
					label={changeSentence(props.change)}
					checked={props.isConfirmed}
					onChange={props.onChange}
				/>
			</Stack>
			{reasonText !== '' && <Text variant="body-sm">{reasonText}</Text>}
		</Stack>
	)
}

/**
 * Renders what the server said a definitions file would change.
 * @param props - The plan, the removals confirmed so far, and the reporter of a change of mind.
 * @returns The plan element.
 */
function PlanView(props: {
	plan: DefinitionsPlan
	confirmedRemovals: DefinitionKey[]
	onConfirmationChange: (change: PlanChange, isConfirmed: boolean) => void
}) {
	if (props.plan.changes.length === 0 && props.plan.warnings.length === 0) {
		return <Text>{__('This file matches the site, so there is nothing to change.', 'gophenberg')}</Text>
	}
	return (
		<Stack direction="column" gap="md">
			{props.plan.warnings.map((warning) => (
				<Text key={`${warning.code}:${warning.key}`} variant="body-sm">
					{warningSentence(warning)}
				</Text>
			))}
			{props.plan.changes.map((change, index) => {
				const rowKey = `${change.subject}:${change.key}:${change.action}:${index}`
				if (change.action !== 'delete') {
					return <PlanRow key={rowKey} change={change} />
				}
				const removal = definitionKeyOf(change)
				return (
					<RemovalRow
						key={rowKey}
						change={change}
						isConfirmed={props.confirmedRemovals.some((confirmedRemoval) =>
							isSameRemoval(confirmedRemoval, removal),
						)}
						onChange={(isConfirmed) => props.onConfirmationChange(change, isConfirmed)}
					/>
				)
			})}
		</Stack>
	)
}

/**
 * Renders what an import did and what it left standing.
 * @param props - The outcome the server answered.
 * @returns The outcome element.
 */
function OutcomeView(props: { outcome: ImportOutcome }) {
	return (
		<Stack direction="column" gap="md">
			<Text>{__('Done. The site now holds what the file describes.', 'gophenberg')}</Text>
			{props.outcome.skipped.length > 0 && (
				<Text variant="body-sm">
					{__('These were left alone, because nobody confirmed losing them.', 'gophenberg')}
				</Text>
			)}
			{props.outcome.skipped.map((held, at) => (
				<PlanRow key={`${held.subject}:${held.key}:${at}`} change={held} />
			))}
		</Stack>
	)
}

/**
 * Holds an import of definitions: its dialog, the plan of the chosen file, the losses confirmed and how it ended.
 * @returns What the import holds beside what plans a file, applies its plan, and opens or closes the dialog.
 */
export function useDefinitionsImport() {
	const [isOpen, setIsOpen] = useState(false)
	const [wasClosedWhileApplying, setWasClosedWhileApplying] = useState(false)
	const [errorMessage, setErrorMessage] = useState('')
	const [plan, setPlan] = useState<DefinitionsPlan | null>(null)
	const [fileText, setFileText] = useState('')
	const [confirmedRemovals, setConfirmedRemovals] = useState<DefinitionKey[]>([])
	const [outcome, setOutcome] = useState<ImportOutcome | null>(null)
	const client = useQueryClient()
	const planMutation = useMutation({
		mutationFn: async (definitionsFile: File) => {
			const definitionsText = await definitionsFile.text()
			return { fileText: definitionsText, plan: await planDefinitions(definitionsText) }
		},
	})
	const applyMutation = useMutation({
		mutationFn: (importRequest: { fileText: string, confirmedRemovals: DefinitionKey[] }) =>
			applyDefinitions(importRequest.fileText, importRequest.confirmedRemovals),
		onSuccess: async (importOutcome) => {
			setErrorMessage('')
			setPlan(null)
			setOutcome(importOutcome)
			await client.invalidateQueries({ queryKey: groupsQueryKey })
			await client.invalidateQueries({ queryKey: typesQueryKey })
		},
		onError: (cause) => setErrorMessage(cause.message),
	})

	/**
	 * Asks the server what a definitions file would change, dropping the plan and the ending of the file before it.
	 * @param definitionsFile - The file the admin chose.
	 */
	function requestPlan(definitionsFile: File) {
		setPlan(null)
		setOutcome(null)
		setConfirmedRemovals([])
		setErrorMessage('')
		applyMutation.reset()
		planMutation.mutate(definitionsFile, {
			onSuccess: (fileAndPlan) => {
				setErrorMessage('')
				setFileText(fileAndPlan.fileText)
				setPlan(fileAndPlan.plan)
			},
			onError: (cause) => setErrorMessage(cause.message),
		})
	}

	/**
	 * Records that the admin agreed to lose a change, or changed their mind.
	 * @param change - The change they answered for.
	 * @param isConfirmed - Whether they agreed to lose it.
	 */
	function updateConfirmedRemovals(change: PlanChange, isConfirmed: boolean) {
		const removal = definitionKeyOf(change)
		setConfirmedRemovals((currentRemovals) =>
			isConfirmed
				? [...currentRemovals, removal]
				: currentRemovals.filter((confirmedRemoval) => !isSameRemoval(confirmedRemoval, removal)),
		)
	}

	/**
	 * Opens the dialog afresh, or as it was left while an import applied, or closes it.
	 * @param isOpening - Whether the dialog is opening.
	 */
	function openOrCloseDialog(isOpening: boolean) {
		if (!isOpening) {
			setWasClosedWhileApplying(applyMutation.isPending)
		} else if (!wasClosedWhileApplying) {
			planMutation.reset()
			applyMutation.reset()
			setPlan(null)
			setOutcome(null)
			setErrorMessage('')
		}
		setIsOpen(isOpening)
	}
	return {
		isOpen,
		plan,
		confirmedRemovals,
		outcome,
		errorMessage,
		isApplying: applyMutation.isPending,
		hasApplyFailed: applyMutation.isError,
		openDialog: () => openOrCloseDialog(true),
		openOrCloseDialog,
		requestPlan,
		updateConfirmedRemovals,
		applyPlan: () => applyMutation.mutate({ fileText, confirmedRemovals }),
	}
}

/**
 * Renders the dialog reading a definitions file and showing what it would change.
 * @param props - The import the dialog shows.
 * @returns The dialog.
 */
export function ImportDefinitionsDialog({ definitionsImport }: {
	definitionsImport: ReturnType<typeof useDefinitionsImport>
}) {
	const { plan, outcome, errorMessage, isApplying, openOrCloseDialog } = definitionsImport
	return (
		<Dialog.Root open={definitionsImport.isOpen} onOpenChange={openOrCloseDialog}>
			<Dialog.Popup>
				<Dialog.Header>
					<Dialog.Title>{__('Import definitions', 'gophenberg')}</Dialog.Title>
					<Dialog.CloseIconButton />
				</Dialog.Header>
				<Dialog.Content>
					<Stack direction="column" gap="md">
						<label htmlFor="definitions-file">{__('Definitions file', 'gophenberg')}</label>
						<input
							id="definitions-file"
							type="file"
							accept=".json,application/json"
							disabled={isApplying}
							onChange={(event) => {
								const definitionsFile = chosenDefinitions(event.target.files)
								event.target.value = ''
								if (definitionsFile !== null) {
									definitionsImport.requestPlan(definitionsFile)
								}
							}}
						/>
						{errorMessage !== '' && <ErrorNotice>{errorMessage}</ErrorNotice>}
						{definitionsImport.hasApplyFailed && (
							<Text variant="body-sm">
								{__(
									'The site may already hold part of this file. Import it again to see what is left.',
									'gophenberg',
								)}
							</Text>
						)}
						{plan !== null && (
							<PlanView
								plan={plan}
								confirmedRemovals={definitionsImport.confirmedRemovals}
								onConfirmationChange={definitionsImport.updateConfirmedRemovals}
							/>
						)}
						{outcome !== null && <OutcomeView outcome={outcome} />}
					</Stack>
				</Dialog.Content>
				<Dialog.Footer>
					<Button variant="outline" tone="neutral" onClick={() => openOrCloseDialog(false)}>
						{__('Close', 'gophenberg')}
					</Button>
					{plan !== null && (
						<Button loading={isApplying} onClick={definitionsImport.applyPlan}>
							{__('Apply', 'gophenberg')}
						</Button>
					)}
				</Dialog.Footer>
			</Dialog.Popup>
		</Dialog.Root>
	)
}
