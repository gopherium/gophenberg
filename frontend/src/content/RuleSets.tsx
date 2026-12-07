// SPDX-License-Identifier: Apache-2.0

import { Button, InputControl, SelectControl, Stack, Text } from '@gophenberg/frontend-sdk'
import { RowControls } from '@gopherium/godmin'
import { formatNumber } from '@gopherium/gottext'
import { __, sprintf } from '@wordpress/i18n'
import { useLayoutEffect, useRef, useState } from 'react'

import { needsValue } from './conditions'
import { chosenOf } from './select'
import type { Choice } from './select'

/** One rule a set holds: the source it reads, its condition, and the value it compares against. */
interface Rule {
	source: string
	operator: string
	value: string
}

/** One source a rule may read, under its name, with the conditions it offers and the values it takes. */
export interface SourceChoices extends Choice {
	/** The conditions the source offers, as the server names them. */
	operators: string[]
	/** The values offered to pick. */
	values: Choice[]
	/** The input type a value is written in while no value is offered to pick, none for a source always picked from. */
	typed?: string
}

/** What the rule sets editor shows and edits. */
interface RuleSetsProps {
	draft: Rule[][]
	sources: SourceChoices[]
	/** The words shown while no rule set stands. */
	empty: string
	readOnly: boolean
	onDraft: (next: Rule[][]) => void
}

/** Where a rule sits: the place of its set and its place in that set. */
interface RulePosition {
	ruleSetIndex: number
	ruleIndex: number
}

/** What each rule set and each rule draws from, beside the editor's own props. */
interface RuleSetsPropsWithFocus extends RuleSetsProps {
	/** Returns the ref registering an element under its key. */
	refFor: (key: string) => (element: HTMLElement | null) => void
	/** Moves the focus to the key given once the next draft shows, while the element given holds the focus. */
	moveFocus: (key: string, fromElement: Element | undefined) => void
	/** Takes away the rule at the position given. */
	onRemove: (rulePosition: RulePosition) => void
}

/** The choices a rule reads while its source is not among those offered. */
const NO_CHOICES: SourceChoices = { value: '', label: '', operators: [], values: [] }

/** The key the button adding a rule set is registered under. */
const ADD_KEY = 'add'

/**
 * Returns the key a rule set, or one rule in it, is registered under.
 * @param ruleSetIndex - The set's place.
 * @param ruleIndex - The rule's place in the set, none for the set itself.
 * @returns The key.
 */
function focusKey(ruleSetIndex: number, ruleIndex?: number): string {
	return ruleIndex === undefined ? `${ruleSetIndex}` : `${ruleSetIndex}:${ruleIndex}`
}

/**
 * Returns the key of what takes the focus once a rule goes.
 * @param ruleSets - The rule sets held before the rule goes.
 * @param rulePosition - Where the rule sat.
 * @returns The rule taking its place or the one before it, else the set taking its emptied set's place or the one
 *   before it, else the button adding a rule set.
 */
function keyToFocusAfterRemoval(ruleSets: Rule[][], rulePosition: RulePosition): string {
	const remainingRuleCount = ruleSets[rulePosition.ruleSetIndex].length - 1
	if (remainingRuleCount > 0) {
		return focusKey(rulePosition.ruleSetIndex, Math.min(rulePosition.ruleIndex, remainingRuleCount - 1))
	}
	const remainingSetCount = ruleSets.length - 1
	return remainingSetCount > 0 ? focusKey(Math.min(rulePosition.ruleSetIndex, remainingSetCount - 1)) : ADD_KEY
}

/**
 * Returns what registers each rule set, each rule and the button adding a set, and moves the focus as they come and go.
 * @returns The call returning the ref that registers an element under a key, the call returning the element a key
 *   holds, and the call moving the focus to a key once the next draft shows while a given element holds the focus.
 */
function useRuleFocus() {
	const elementsByKey = useRef(new Map<string, HTMLElement>())
	const keyToFocus = useRef<string | null>(null)
	useLayoutEffect(() => {
		const targetKey = keyToFocus.current
		keyToFocus.current = null
		if (targetKey !== null) {
			elementsByKey.current.get(targetKey)?.focus()
		}
	})
	const [focus] = useState(() => ({
		refFor: (key: string) => (element: HTMLElement | null) => {
			if (element === null) {
				elementsByKey.current.delete(key)
			} else {
				elementsByKey.current.set(key, element)
			}
		},
		elementFor: (key: string) => elementsByKey.current.get(key),
		moveFocus: (key: string, fromElement: Element | undefined) => {
			if (fromElement?.contains(document.activeElement) === true) {
				keyToFocus.current = key
			}
		},
	}))
	return focus
}

/**
 * Returns the phrase a rule operator is offered under.
 * @param operator - The operator as the server names it.
 * @returns The phrase to show, the operator itself when the admin has no name for it.
 */
export function operatorLabel(operator: string): string {
	const labels = new Map<string, string>([
		['==', __('is', 'gophenberg')],
		['!=', __('is not', 'gophenberg')],
		['<', __('is below', 'gophenberg')],
		['>', __('is above', 'gophenberg')],
		['contains', __('holds', 'gophenberg')],
		['empty', __('is empty', 'gophenberg')],
		['not_empty', __('holds anything', 'gophenberg')],
	])
	return labels.get(operator) ?? operator
}

/**
 * Returns the choice standing for a stored value.
 * @param choices - The choices the select holds.
 * @param value - The value stored.
 * @returns The matching choice, or the raw value when nothing matches.
 */
function choiceForValue(choices: Choice[], value: string): Choice {
	return choices.find((choice) => choice.value === value) ?? { label: value, value }
}

/**
 * Returns the rule a new row starts as, read from the first source offered.
 * @param sources - The sources a rule may read.
 * @returns The rule to add, or nothing when no source can carry one.
 */
function blankRule(sources: SourceChoices[]): Rule | null {
	const [first] = sources
	if (first === undefined) {
		return null
	}
	const [operator] = first.operators
	const value = first.values[0]?.value ?? (first.typed === undefined ? undefined : '')
	if (operator === undefined || value === undefined) {
		return null
	}
	return { source: first.value, operator, value }
}

/**
 * Returns the rule sets with one rule replaced.
 * @param ruleSets - The rule sets held.
 * @param rulePosition - Where the rule sits.
 * @param rule - The rule to store there.
 * @returns The rule sets to hold.
 */
function withRule(ruleSets: Rule[][], rulePosition: RulePosition, rule: Rule): Rule[][] {
	return ruleSets.map((set, index) =>
		index === rulePosition.ruleSetIndex
			? set.map((currentRule, ruleIndex) => (ruleIndex === rulePosition.ruleIndex ? rule : currentRule))
			: set,
	)
}

/**
 * Returns the rule sets with one rule gone, dropping a set the rule emptied.
 * @param ruleSets - The rule sets held.
 * @param rulePosition - Where the rule sits.
 * @returns The rule sets to hold.
 */
function withoutRule(ruleSets: Rule[][], rulePosition: RulePosition): Rule[][] {
	return ruleSets
		.map((set, index) =>
			index === rulePosition.ruleSetIndex ? set.filter((_, ruleIndex) => ruleIndex !== rulePosition.ruleIndex) : set,
		)
		.filter((set) => set.length > 0)
}

/**
 * Renders the rule sets, any one of which is enough, and the control adding another.
 * @param props - The rule sets held, the sources a rule may read, the words shown while none stands, whether they are
 * read only, and what to call with an edit.
 * @returns The editor element.
 */
export function RuleSets(props: RuleSetsProps) {
	const newRule = blankRule(props.sources)
	const focus = useRuleFocus()
	const ruleSetProps: RuleSetsPropsWithFocus = {
		...props,
		refFor: focus.refFor,
		moveFocus: focus.moveFocus,
		onRemove: (rulePosition) => {
			focus.moveFocus(
				keyToFocusAfterRemoval(props.draft, rulePosition),
				focus.elementFor(focusKey(rulePosition.ruleSetIndex, rulePosition.ruleIndex)),
			)
			props.onDraft(withoutRule(props.draft, rulePosition))
		},
	}
	return (
		<Stack direction="column" gap="md">
			{props.draft.length === 0 && <Text>{props.empty}</Text>}
			{props.draft.map((set, ruleSetIndex) => (
				<RuleSet key={ruleSetIndex} set={set} ruleSetIndex={ruleSetIndex} {...ruleSetProps} />
			))}
			<div>
				<Button
					ref={focus.refFor(ADD_KEY)}
					variant="outline"
					disabled={newRule === null || props.readOnly}
					onClick={
						newRule === null
							? undefined
							: (event) => {
									focus.moveFocus(focusKey(props.draft.length), event.currentTarget)
									props.onDraft([...props.draft, [newRule]])
								}
					}
				>
					{__('Add rule set', 'gophenberg')}
				</Button>
			</div>
		</Stack>
	)
}

/**
 * Renders one set of rules an item has to meet all of, named above them.
 * @param props - The set, where it sits, the rule sets held, the sources, and what to do.
 * @returns The set element.
 */
function RuleSet(props: RuleSetsPropsWithFocus & { set: Rule[]; ruleSetIndex: number }) {
	const newRule = blankRule(props.sources)
	const ruleSetLabel = sprintf(__('Rule set %(number)s', 'gophenberg'), { number: formatNumber(props.ruleSetIndex + 1) })
	return (
		<Stack
			ref={props.refFor(focusKey(props.ruleSetIndex))}
			direction="column"
			gap="sm"
			role="group"
			aria-label={ruleSetLabel}
			tabIndex={-1}
			className="godmin-rows__row"
		>
			<Text variant="body-sm">{ruleSetLabel}</Text>
			{props.set.map((rule, ruleIndex) => (
				<RuleRow key={ruleIndex} rule={rule} ruleIndex={ruleIndex} {...props} />
			))}
			<div>
				<Button
					variant="outline"
					size="compact"
					disabled={newRule === null || props.readOnly}
					onClick={
						newRule === null
							? undefined
							: (event) => {
									props.moveFocus(focusKey(props.ruleSetIndex, props.set.length), event.currentTarget)
									props.onDraft(props.draft.map((set, index) => (index === props.ruleSetIndex ? [...set, newRule] : set)))
								}
					}
				>
					{__('Add condition', 'gophenberg')}
				</Button>
			</div>
		</Stack>
	)
}

/**
 * Renders one rule as the source, condition and value it reads, ending in the trash that takes it away.
 * @param props - The rule, where it sits, the rule sets held, the sources, and what to do.
 * @returns The row element.
 */
function RuleRow(props: RuleSetsPropsWithFocus & { rule: Rule; ruleSetIndex: number; ruleIndex: number }) {
	const { rule } = props
	const rulePosition = { ruleSetIndex: props.ruleSetIndex, ruleIndex: props.ruleIndex }
	const labelNumbers = { number: formatNumber(props.ruleIndex + 1), set: formatNumber(props.ruleSetIndex + 1) }
	const sourceChoices = props.sources.find((source) => source.value === rule.source) ?? NO_CHOICES
	const sources = props.sources.map((source) => ({ value: source.value, label: source.label }))
	const operators = sourceChoices.operators.map((operator) => ({ value: operator, label: operatorLabel(operator) }))

	/**
	 * Stores the rule as one of its controls changed it.
	 * @param ruleChange - The part of the rule that changed.
	 */
	function editRule(ruleChange: Partial<Rule>) {
		props.onDraft(withRule(props.draft, rulePosition, { ...rule, ...ruleChange }))
	}

	/**
	 * Stores the rule under the source picked, starting its condition and value afresh.
	 * @param sourceValue - The value of the source picked.
	 */
	function changeSource(sourceValue: string) {
		const ruleForSource = blankRule(props.sources.filter((source) => source.value === sourceValue))
		if (ruleForSource !== null) {
			props.onDraft(withRule(props.draft, rulePosition, ruleForSource))
		}
	}

	return (
		<div
			ref={props.refFor(focusKey(props.ruleSetIndex, props.ruleIndex))}
			role="group"
			aria-label={sprintf(__('Rule %(number)s of set %(set)s', 'gophenberg'), labelNumbers)}
			tabIndex={-1}
			className="godmin-rows__row"
		>
			<div className="godmin-rows__line">
				<div className="godmin-rows__inputs">
					<div className="godmin-form__row">
						<SelectControl
							label={__('Source', 'gophenberg')}
							items={sources}
							value={choiceForValue(sources, rule.source)}
							readOnly={props.readOnly}
							onValueChange={(item) => changeSource(chosenOf(item, sources, choiceForValue(sources, rule.source)).value)}
						/>
						<SelectControl
							label={__('Condition', 'gophenberg')}
							items={operators}
							value={choiceForValue(operators, rule.operator)}
							readOnly={props.readOnly}
							onValueChange={(item) =>
								editRule({ operator: chosenOf(item, operators, choiceForValue(operators, rule.operator)).value })
							}
						/>
						{needsValue(rule.operator) && (
							<RuleValue
								sourceChoices={sourceChoices}
								value={rule.value}
								readOnly={props.readOnly}
								onValue={(value) => editRule({ value })}
							/>
						)}
					</div>
				</div>
				<RowControls
					movable={false}
					removable={!props.readOnly}
					labels={{ remove: sprintf(__('Remove rule %(number)s of set %(set)s', 'gophenberg'), labelNumbers) }}
					onRemove={() => props.onRemove(rulePosition)}
				/>
			</div>
		</div>
	)
}

/** What the value control of a rule shows and edits. */
interface ValueProps {
	/** The choices of the source the rule reads. */
	sourceChoices: SourceChoices
	value: string
	readOnly: boolean
	onValue: (value: string) => void
}

/**
 * Renders the value a rule compares against, picked from the values its source offers or written in.
 * @param props - The choices of the rule's source, the value stored, whether it is read only, and what to call with a
 * new value.
 * @returns The value control, a box while the source offers no value to pick and takes a written one.
 */
function RuleValue(props: ValueProps) {
	const { sourceChoices } = props
	if (sourceChoices.values.length === 0 && sourceChoices.typed !== undefined) {
		return (
			<InputControl
				label={__('Value', 'gophenberg')}
				type={sourceChoices.typed}
				autoComplete="off"
				value={props.value}
				readOnly={props.readOnly}
				onValueChange={props.onValue}
			/>
		)
	}
	const valueChoice = choiceForValue(sourceChoices.values, props.value)
	return (
		<SelectControl
			label={__('Value', 'gophenberg')}
			items={sourceChoices.values}
			value={valueChoice}
			readOnly={props.readOnly}
			onValueChange={(item) => props.onValue(chosenOf(item, sourceChoices.values, valueChoice).value)}
		/>
	)
}
