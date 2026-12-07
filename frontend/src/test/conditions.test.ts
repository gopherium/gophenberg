// SPDX-License-Identifier: Apache-2.0

import { expect, test } from 'vitest'

import {
	compare,
	conditionsOf,
	hiddenKeys,
	multipleOf,
	needsValue,
	operatorsFor,
	shownValues,
} from '../content/conditions'
import type { ConditionField, ConditionRule } from '../content/conditions'

/**
 * Returns a text field carrying the settings.
 * @param settings - The settings the field holds.
 * @returns The field to read.
 */
function textField(settings: Record<string, unknown>): ConditionField {
	return { key: 'note', kind: 'text', settings }
}

/**
 * Returns a text field shown when the rule is met.
 * @param key - The key the field is stored under.
 * @param rule - The rule that shows the field.
 * @returns The field to read.
 */
function textFieldShownWhen(key: string, rule: ConditionRule): ConditionField {
	return { key, kind: 'text', settings: { conditions: [[rule]] } }
}

test('names the operators that compare against a value', () => {
	expect(needsValue('==')).toBe(true)
	expect(needsValue('empty')).toBe(false)
	expect(needsValue('not_empty')).toBe(false)
})

test('reads no rules from a field that carries none', () => {
	expect(conditionsOf(textField({}))).toEqual([])
	expect(conditionsOf(textField({ conditions: 'not a list' }))).toEqual([])
})

test('reads a group it cannot understand as holding no rules', () => {
	expect(conditionsOf(textField({ conditions: ['not a group'] }))).toEqual([])
})

test('reads the parts a stored rule leaves out as empty', () => {
	const held = conditionsOf(textField({ conditions: [[{ source: 'on-sale' }]] }))

	expect(held).toEqual([[{ source: 'on-sale', operator: '', value: '' }]])
})

test('drops a rule naming nothing at all, and the group it empties', () => {
	expect(conditionsOf(textField({ conditions: [[null]] }))).toEqual([])
})

test('reads whether a choice field takes several values', () => {
	expect(multipleOf(textField({ multiple: true }))).toBe(true)
	expect(multipleOf(textField({}))).toBe(false)
})

test('compares nothing against a rule value that is not a number', () => {
	expect(compare('==', 10, ' ')).toBe(false)
	expect(compare('<', 10, ' ')).toBe(false)
	expect(compare('>', 10, 'ten')).toBe(false)
})

test('shows a field whose rules hold nothing once the empty groups go', () => {
	const fields: ConditionField[] = [textField({ conditions: [[]] })]

	expect([...hiddenKeys(fields, {})]).toEqual([])
})

test('hides a field whose rule names a sibling no rule may read', () => {
	const fields: ConditionField[] = [
		{ key: 'crew', kind: 'repeater', settings: {} },
		{ key: 'note', kind: 'text', settings: { conditions: [[{ source: 'crew', operator: 'not_empty', value: '' }]] } },
	]

	expect([...hiddenKeys(fields, { crew: [{}] })]).toEqual(['note'])
})

test('leaves a field alone when its rules read a sibling that holds', () => {
	const fields: ConditionField[] = [
		{ key: 'on-sale', kind: 'boolean', settings: {} },
		{ key: 'note', kind: 'text', settings: { conditions: [[{ source: 'on-sale', operator: '==', value: 'true' }]] } },
	]

	expect([...hiddenKeys(fields, { 'on-sale': true })]).toEqual([])
})

test('sends back no value for a field the server only ever reads', () => {
	const fields: ConditionField[] = [
		{ key: 'note', kind: 'text', settings: {} },
		{ key: 'linked-from', kind: 'backlinks', settings: {} },
	]

	const held = shownValues(fields, { note: 'Kept', 'linked-from': [{ id: '1' }] })

	expect(held).toEqual({ note: 'Kept' })
})

test('lets a rule read a link only for whether it is filled', () => {
	expect(operatorsFor('link', false)).toEqual(['empty', 'not_empty'])
})

test('reads a link pointing nowhere as empty whatever else it holds', () => {
	const fields: ConditionField[] = [
		{ key: 'source', kind: 'link', settings: {} },
		{ key: 'note', kind: 'text', settings: { conditions: [[{ source: 'source', operator: 'not_empty', value: '' }]] } },
	]

	expect([...hiddenKeys(fields, { source: { url: '', title: 'A page', new_tab: true } })]).toEqual(['note'])
	expect([...hiddenKeys(fields, { source: { url: '/about', title: '', new_tab: false } })]).toEqual([])
})

test('reads an object that is nearly a link as any other filled object', () => {
	for (const nearly of [
		{ url: 1, title: 'A', new_tab: false },
		{ url: '', title: 1, new_tab: false },
		{ url: '', title: 'A', new_tab: 'yes' },
		{ url: '', title: 'A', new_tab: false, rel: 'me' },
	]) {
		expect(compare('empty', nearly, '')).toBe(false)
	}
})

test('reads a field keyed constructor that holds nothing as empty', () => {
	const fields: ConditionField[] = [
		{ key: 'constructor', kind: 'text', settings: {} },
		textFieldShownWhen('when-empty', { source: 'constructor', operator: 'empty', value: '' }),
		textFieldShownWhen('when-filled', { source: 'constructor', operator: 'not_empty', value: '' }),
	]

	expect([...hiddenKeys(fields, {})]).toEqual(['when-filled'])
})

test('reads a boolean keyed constructor that holds nothing as false', () => {
	const fields: ConditionField[] = [
		{ key: 'constructor', kind: 'boolean', settings: {} },
		textFieldShownWhen('note', { source: 'constructor', operator: '==', value: 'false' }),
	]

	expect([...hiddenKeys(fields, {})]).toEqual([])
	expect([...hiddenKeys(fields, { constructor: null })]).toEqual([])
})

test('hides a field depending on a hidden field keyed constructor', () => {
	const fields: ConditionField[] = [
		{ key: 'on-sale', kind: 'boolean', settings: {} },
		textFieldShownWhen('constructor', { source: 'on-sale', operator: '==', value: 'true' }),
		textFieldShownWhen('note', { source: 'constructor', operator: 'not_empty', value: '' }),
	]

	expect([...hiddenKeys(fields, { constructor: 'Ada' })]).toEqual(['constructor', 'note'])
})
