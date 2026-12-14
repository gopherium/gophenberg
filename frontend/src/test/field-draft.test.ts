// SPDX-License-Identifier: Apache-2.0

import { expect, test } from 'vitest'

import {
	changedFieldParts,
	changedPaths,
	draftsAfterSave,
	fieldDraftOf,
	fieldEditOf,
	holdsDraft,
	isAtOrUnder,
	rebasedField,
	settingPart,
} from '../content/fieldDraft'
import type { FieldDraft, FieldDrafts } from '../content/fieldDraft'
import type { ContentField } from '../content/types'

const READ_STAMP = '2026-08-01T10:00:00Z'

const NEWER_STAMP = '2026-08-02T09:30:00Z'

const LATER_STAMP = '2026-08-02T09:31:00Z'

const WITH_PHONE = [[{ source: 'phone', operator: '!=', value: '' }]]

const WITHOUT_PHONE = [[{ source: 'phone', operator: '==', value: '' }]]

const WITH_TEAM = [[{ source: 'team', operator: '!=', value: '' }]]

const EMAIL: ContentField = {
	key: 'email',
	label: 'Email',
	kind: 'text',
	relatesTo: '',
	many: false,
	required: false,
	settings: {
		variant: 'email',
		conditions: WITH_PHONE,
		instructions: 'Where replies go.',
		placeholder: 'maria.perez@example.com',
	},
	fields: [],
	updatedAt: READ_STAMP,
}

const PADDED_SETTINGS_FIELD: ContentField = {
	...EMAIL,
	key: 'note',
	label: 'Note',
	settings: { default: ' padded ', placeholder: '', instructions: 'Minutes.\n' },
}

const EMPTY_CHOICES_FIELD: ContentField = {
	...EMAIL,
	key: 'style',
	label: 'Style',
	kind: 'choice',
	settings: { choices: [], instructions: 'Pick one.\n' },
}

const PHONE: ContentField = { ...EMAIL, key: 'phone', label: 'Phone', settings: {} }

const ROLE: ContentField = { ...EMAIL, key: 'role', label: 'Role', settings: {} }

const TEAM: ContentField = { ...EMAIL, key: 'team', label: 'Team', kind: 'repeater', settings: {}, fields: [ROLE] }

/**
 * Returns the draft with a setting control holding new text.
 * @param draft - The draft held.
 * @param name - The key of the setting.
 * @param written - The text the control holds.
 * @returns The draft holding the text.
 */
function typing(draft: FieldDraft, name: string, written: string): FieldDraft {
	return { ...draft, typed: { ...draft.typed, [name]: written } }
}

/**
 * Returns the draft holding a setting no control types in.
 * @param draft - The draft held.
 * @param name - The key of the setting.
 * @param value - The value the setting holds.
 * @returns The draft holding the setting.
 */
function holding(draft: FieldDraft, name: string, value: unknown): FieldDraft {
	return { ...draft, settings: { ...draft.settings, [name]: value } }
}

/**
 * Returns the email field as saved elsewhere with some settings changed.
 * @param settings - The settings the save changed.
 * @returns The field as saved, with a newer stamp.
 */
function savedWith(settings: Record<string, unknown>): ContentField {
	return { ...EMAIL, settings: { ...EMAIL.settings, ...settings }, updatedAt: NEWER_STAMP }
}

test('sends the field back as it was read, the settings no control shows among them', () => {
	expect(fieldEditOf(fieldDraftOf(EMAIL))).toEqual({ label: 'Email', required: false, settings: EMAIL.settings })
})

test('sends the variant and the conditions unchanged beside an edited label, required flag and placeholder', () => {
	const edited = { ...fieldDraftOf(EMAIL), label: 'Work email', required: true }
	const draft = typing(edited, 'placeholder', 'team@example.com')

	expect(fieldEditOf(draft)).toEqual({
		label: 'Work email',
		required: true,
		settings: {
			variant: 'email',
			conditions: WITH_PHONE,
			instructions: 'Where replies go.',
			placeholder: 'team@example.com',
		},
	})
})

const EMPTIED = [
	{ held: 'nothing', written: '' },
	{ held: 'only spaces', written: '   ' },
]

test.each(EMPTIED)('leaves out the key of a setting whose control holds $held', (asked) => {
	const sent = fieldEditOf(typing(fieldDraftOf(EMAIL), 'placeholder', asked.written))

	expect(sent.settings).toEqual({ variant: 'email', conditions: WITH_PHONE, instructions: 'Where replies go.' })
})

test('sends the settings exactly as read beside an edited label, required flag, list flag or conditions', () => {
	const draft = fieldDraftOf(PADDED_SETTINGS_FIELD)
	const settingsAsRead = PADDED_SETTINGS_FIELD.settings

	expect(fieldEditOf({ ...draft, label: 'Side note' }).settings).toEqual(settingsAsRead)
	expect(fieldEditOf({ ...draft, required: true }).settings).toEqual(settingsAsRead)
	expect(fieldEditOf(holding(draft, 'listed', true)).settings).toEqual({ ...settingsAsRead, listed: true })
	expect(fieldEditOf(holding(draft, 'conditions', WITH_PHONE)).settings).toEqual({
		...settingsAsRead,
		conditions: WITH_PHONE,
	})
	expect(fieldEditOf(typing(draft, 'maxlength', '80')).settings).toEqual({ ...settingsAsRead, maxlength: 80 })
	expect(fieldEditOf(typing(draft, 'default', ' fresh ')).settings).toEqual({ ...settingsAsRead, default: 'fresh' })
})

test('leaves out the choices of a field once its last choice is removed', () => {
	const styleField = { ...EMPTY_CHOICES_FIELD, settings: { choices: [{ value: 'bold', label: 'Bold' }] } }

	expect(fieldEditOf(holding(fieldDraftOf(styleField), 'choices', [])).settings).toEqual({})
})

test('sends an empty list of choices as read beside an edited label, required flag or list flag', () => {
	const draft = fieldDraftOf(EMPTY_CHOICES_FIELD)
	const settingsAsRead = EMPTY_CHOICES_FIELD.settings

	expect(fieldEditOf({ ...draft, label: 'Look' }).settings).toEqual(settingsAsRead)
	expect(fieldEditOf({ ...draft, required: true }).settings).toEqual(settingsAsRead)
	expect(fieldEditOf(holding(draft, 'listed', true)).settings).toEqual({ ...settingsAsRead, listed: true })
})

test('sends a number typed in a control as a number', () => {
	expect(fieldEditOf(typing(fieldDraftOf(EMAIL), 'maxlength', '80')).settings.maxlength).toBe(80)
})

test('leaves out a choice pair missing its label', () => {
	const style = { ...EMAIL, key: 'style', label: 'Style', kind: 'choice', settings: {} }
	const pairs = [
		{ value: 'bold', label: 'Bold' },
		{ value: 'plain', label: '' },
	]

	expect(fieldEditOf(holding(fieldDraftOf(style), 'choices', pairs)).settings).toEqual({
		choices: [{ value: 'bold', label: 'Bold' }],
	})
})

test('names no part of a draft that holds the field as it was read', () => {
	expect(changedFieldParts(fieldDraftOf(EMAIL))).toEqual([])
})

test('names no part of a field read with a setting its control shows empty', () => {
	const unset = { ...EMAIL, settings: { ...EMAIL.settings, maxlength: null } }

	expect(changedFieldParts(fieldDraftOf(unset))).toEqual([])
})

test('names only the parts a draft changed', () => {
	const draft = fieldDraftOf(EMAIL)
	const { conditions: _dropped, ...unconditioned } = EMAIL.settings

	expect(changedFieldParts({ ...draft, label: 'Work email' })).toEqual(['label'])
	expect(changedFieldParts({ ...draft, required: true })).toEqual(['required'])
	expect(changedFieldParts(typing(draft, 'placeholder', 'team@example.com'))).toEqual([settingPart('placeholder')])
	expect(changedFieldParts(holding(draft, 'listed', true))).toEqual([settingPart('listed')])
	expect(changedFieldParts(holding(draft, 'conditions', WITHOUT_PHONE))).toEqual([settingPart('conditions')])
	expect(changedFieldParts({ ...draft, settings: unconditioned })).toEqual([settingPart('conditions')])
})

test('names nothing once a change is undone', () => {
	const changed = typing({ ...fieldDraftOf(EMAIL), label: 'Work email' }, 'placeholder', '')
	const undone = typing({ ...changed, label: 'Email' }, 'placeholder', 'maria.perez@example.com')

	expect(changedFieldParts(undone)).toEqual([])
})

test('keeps a setting only the draft changed and takes a setting only the saved version changed', () => {
	const draft = typing(fieldDraftOf(EMAIL), 'placeholder', 'team@example.com')
	const saved = savedWith({ instructions: 'Where the answers go.' })

	const moved = rebasedField(draft, saved)

	expect(moved.draft).toEqual(typing(fieldDraftOf(saved), 'placeholder', 'team@example.com'))
	expect(moved.lost).toEqual([])
	expect(changedFieldParts(moved.draft)).toEqual([settingPart('placeholder')])
})

test('takes the saved value of a setting both changed and names it', () => {
	const draft = typing(fieldDraftOf(EMAIL), 'placeholder', 'team@example.com')

	const moved = rebasedField(draft, savedWith({ placeholder: 'replies@example.com' }))

	expect(moved.draft.typed.placeholder).toBe('replies@example.com')
	expect(moved.lost).toEqual([settingPart('placeholder')])
})

test('names no setting both changed the same way', () => {
	const draft = typing(fieldDraftOf(EMAIL), 'placeholder', 'team@example.com')

	expect(rebasedField(draft, savedWith({ placeholder: 'team@example.com' })).lost).toEqual([])
})

test('keeps a required flag only the draft changed and takes the saved label of a label both changed', () => {
	const draft = { ...fieldDraftOf(EMAIL), label: 'Work email', required: true }

	const moved = rebasedField(draft, { ...EMAIL, label: 'Reply email', updatedAt: NEWER_STAMP })

	expect(moved.draft.label).toBe('Reply email')
	expect(moved.draft.required).toBe(true)
	expect(moved.lost).toEqual(['label'])
})

test('settles each setting no control types in on its own', () => {
	const draft = holding(fieldDraftOf(EMAIL), 'listed', true)
	const { conditions: _dropped, ...unconditioned } = EMAIL.settings
	const saved = { ...EMAIL, settings: unconditioned, updatedAt: NEWER_STAMP }

	const moved = rebasedField(draft, saved)

	expect(moved.draft.settings).toEqual({ ...unconditioned, listed: true })
	expect(moved.lost).toEqual([])
})

test('takes the saved conditions where both changed them and names them', () => {
	const draft = holding(fieldDraftOf(EMAIL), 'conditions', WITHOUT_PHONE)

	const moved = rebasedField(draft, savedWith({ conditions: WITH_TEAM }))

	expect(moved.draft.settings.conditions).toEqual(WITH_TEAM)
	expect(moved.lost).toEqual([settingPart('conditions')])
})

test(
	'drops the draft of a field the save stored while it still holds the edit the save sent, ' +
		'and keeps a label typed during the save as a draft standing on the field as stored',
	() => {
		const sentEmail = typing(fieldDraftOf(EMAIL), 'placeholder', 'team@example.com')
		const sentPhone = { ...fieldDraftOf(PHONE), label: 'Mobile' }
		const storedPhone = { ...PHONE, label: 'Mobile', updatedAt: NEWER_STAMP }
		const unsentRole = { ...fieldDraftOf(ROLE), required: true }

		const draftsToHold = draftsAfterSave(
			{ email: sentEmail, phone: { ...sentPhone, label: 'Mobile phone' }, 'team.role': unsentRole },
			{ email: sentEmail, phone: sentPhone },
			{ email: savedWith({ placeholder: 'team@example.com' }), phone: storedPhone },
		)

		expect(draftsToHold).toEqual({
			phone: { ...fieldDraftOf(storedPhone), label: 'Mobile phone' },
			'team.role': unsentRole,
		})
		expect(changedFieldParts(draftsToHold.phone)).toEqual(['label'])
	},
)

test('moves a draft the save never sent onto its field as stored, keeping the edit and taking the rest', () => {
	const labelTypedDuringSave = { ...fieldDraftOf(EMAIL), label: 'Reply address' }
	const storedEmail = savedWith({ instructions: 'Where answers go.' })

	const draftsToHold = draftsAfterSave({ email: labelTypedDuringSave }, {}, { email: storedEmail })

	expect(draftsToHold).toEqual({ email: { ...fieldDraftOf(storedEmail), label: 'Reply address' } })
})

test('moves a draft onto its field as the group save stored it last, once that field carries a newer stamp', () => {
	const sentEmail = { ...fieldDraftOf(EMAIL), label: 'Reply address' }
	const savedEmail = { ...EMAIL, label: 'Reply address', updatedAt: NEWER_STAMP }
	const groupStoredEmail = {
		...savedEmail,
		settings: { ...EMAIL.settings, instructions: 'Answers.' },
		updatedAt: LATER_STAMP,
	}
	const labelTypedDuringSave = { ...sentEmail, label: 'Reply-to address' }

	const draftsToHold = draftsAfterSave(
		{ email: labelTypedDuringSave },
		{ email: sentEmail },
		{ email: savedEmail },
		{ email: groupStoredEmail },
	)

	expect(draftsToHold).toEqual({ email: { ...fieldDraftOf(groupStoredEmail), label: 'Reply-to address' } })
})

test('keeps a draft whose own save failed as it is, though the group save stored that field unchanged', () => {
	const failedEmail = { ...fieldDraftOf(EMAIL), label: 'Reply address' }

	const draftsToHold = draftsAfterSave({ email: failedEmail }, { email: failedEmail }, {}, { email: EMAIL })

	expect(draftsToHold).toEqual({ email: failedEmail })
})

test('keeps a draft whose own save failed as it is, though the group save stored that field with a newer stamp', () => {
	const failedEmail = { ...fieldDraftOf(EMAIL), label: 'Reply address' }
	const groupStoredEmail = { ...EMAIL, label: 'Contact email', updatedAt: LATER_STAMP }

	const draftsToHold = draftsAfterSave({ email: failedEmail }, { email: failedEmail }, {}, { email: groupStoredEmail })

	expect(draftsToHold).toEqual({ email: failedEmail })
})

test('keeps the conditions taken away during the save out of a draft standing on the field as stored', () => {
	const sentEmail = typing(fieldDraftOf(EMAIL), 'placeholder', 'team@example.com')
	const { conditions: _sentConditions, ...settingsWithoutConditions } = sentEmail.settings
	const storedEmail = savedWith({ placeholder: 'team@example.com' })
	const { conditions: _storedConditions, ...storedSettingsWithoutConditions } = storedEmail.settings

	const draftsToHold = draftsAfterSave(
		{ email: { ...sentEmail, settings: settingsWithoutConditions } },
		{ email: sentEmail },
		{ email: storedEmail },
	)

	expect(draftsToHold).toEqual({
		email: { ...fieldDraftOf(storedEmail), settings: storedSettingsWithoutConditions },
	})
	expect(changedFieldParts(draftsToHold.email)).toEqual([settingPart('conditions')])
})

test('lists the paths of the changed drafts in page order, leaving out a path no field stands at', () => {
	const drafts: FieldDrafts = {
		email: { ...fieldDraftOf(EMAIL), label: 'Work email' },
		phone: fieldDraftOf(PHONE),
		'team.role': { ...fieldDraftOf(ROLE), required: true },
		'team.lead': { ...fieldDraftOf(ROLE), label: 'Lead' },
	}

	expect(changedPaths([TEAM, PHONE, EMAIL], drafts)).toEqual(['team.role', 'email'])
})

test('reads no draft for a field keyed like a member every object inherits', () => {
	const constructorField: ContentField = { ...EMAIL, key: 'constructor', label: 'Constructor', settings: {} }
	const renamedDrafts: FieldDrafts = { constructor: { ...fieldDraftOf(constructorField), label: 'Builder' } }

	expect(changedPaths([constructorField, EMAIL], {})).toEqual([])
	expect(changedPaths([constructorField], renamedDrafts)).toEqual(['constructor'])
})

test('tells whether a field or a field inside it holds a changed draft', () => {
	const changed = ['team.role', 'email']

	expect(holdsDraft(changed, 'team')).toBe(true)
	expect(holdsDraft(changed, 'team.role')).toBe(true)
	expect(holdsDraft(changed, 'email')).toBe(true)
	expect(holdsDraft(changed, 'phone')).toBe(false)
	expect(holdsDraft(['teammate'], 'team')).toBe(false)
})

test('places a path at or under a field, never under a field whose key only starts the same', () => {
	expect(isAtOrUnder('team', 'team')).toBe(true)
	expect(isAtOrUnder('team.role', 'team')).toBe(true)
	expect(isAtOrUnder('teammate', 'team')).toBe(false)
	expect(isAtOrUnder('team', 'team.role')).toBe(false)
})
