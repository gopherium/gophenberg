// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { rememberLocale } from '@gopherium/gottext'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, onTestFinished, test, vi } from 'vitest'

import { groupsQueryKey } from '../content/groups'
import { DEFAULT_LOCALE } from '../i18n/catalog'
import { findVisibleAlert, listenAt } from './announcements'
import { gate } from './gate'
import {
	DETAILS,
	EXTRAS,
	FEATURES,
	fieldRow,
	fieldsOf,
	HERO,
	listing,
	NO_FIELDS,
	NO_FIELDS_SENTENCE,
	openField,
	openFields,
	partOf,
	READING_TIME,
	serveFieldGroups,
	SUBTITLE,
	toggleOf,
} from './groupFieldsFixtures'
import { renderAt } from './render'
import { saveChangesButton } from './settingsPage'
import { declarations } from './stylesheet'
import { cellBoxes } from './tableCells'

const ORDER_REJECTED = { error: 'content: the order has to name every field', code: 'field_order' }

/** A text field labelled Name, standing inside a container. */
const NAME_INSIDE = { ...SUBTITLE, key: 'name', label: 'Name' }

/** A text field labelled Role, standing inside a container. */
const ROLE_INSIDE = { ...SUBTITLE, key: 'role', label: 'Role' }

serveFieldGroups()

/**
 * Returns a repeater labelled Team holding the given fields.
 * @param fields - The fields the repeater holds, in order.
 * @returns The repeater as the listing answers it.
 */
function teamHolding(fields: unknown[]) {
	return { ...SUBTITLE, key: 'team', label: 'Team', kind: 'repeater', fields }
}

/**
 * Returns the Kind cell of a field's own row.
 * @param row - The field's own row.
 * @returns The cell.
 */
function kindCell(row: HTMLElement) {
	return (row as HTMLTableRowElement).cells[1]
}

/**
 * Reports whether one row of the fields table stands above another.
 * @param row - The row expected higher.
 * @param other - The row expected lower.
 * @returns Whether the row comes first.
 */
function standsAbove(row: HTMLElement, other: HTMLElement) {
	return Boolean(row.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING)
}

/**
 * Serves the groups from a list a test may change, counting each read.
 * @returns The reads so far and the groups the next read answers with.
 */
function countedReads() {
	const groupReads: { count: number; groups: unknown[] } = { count: 0, groups: [DETAILS, EXTRAS] }
	server.use(
		http.get('/api/groups', () => {
			groupReads.count += 1
			return HttpResponse.json({ items: groupReads.groups })
		}),
	)
	return groupReads
}

/**
 * Counts the orders of the group's fields the page sends, at the moment each leaves.
 * @returns A reader of how many left so far.
 */
function countOrdersSent(): () => number {
	const fetchSpy = vi.spyOn(globalThis, 'fetch')
	onTestFinished(() => fetchSpy.mockRestore())
	return () =>
		fetchSpy.mock.calls.filter(([url, init]) => url === '/api/groups/3/fields/order' && init?.method === 'PUT').length
}

/**
 * Returns the Label cell of a field's own row.
 * @param row - The field's own row.
 * @returns The cell.
 */
function labelCell(row: HTMLElement) {
	return (row as HTMLTableRowElement).cells[0]
}

/**
 * Returns what an open field shows beside one of its facts.
 * @param part - The row holding the open part.
 * @param name - The name of the fact.
 * @returns The element holding the fact's value.
 */
function factOf(part: HTMLElement, name: string) {
	return within(part).getByText(name, { exact: true }).nextElementSibling as HTMLElement
}

test('lists the fields the group holds under their kind', async () => {
	renderAt('/field-groups')

	const dialog = await openFields()

	const text = await fieldRow(dialog, 'Subtitle')
	const number = await fieldRow(dialog, 'Reading time')
	expect(within(text).getByText('Text')).toBeInTheDocument()
	expect(within(number).getByText('Number')).toBeInTheDocument()
})

test('lists the fields in a table named Fields under Label, Kind and API name, one row group per field', async () => {
	renderAt('/field-groups')

	const main = await openFields()

	const fields = fieldsOf(main)
	expect(fields).toHaveClass('godmin-table-scroll')
	expect(fields).toHaveAttribute('tabindex', '0')
	const headers = within(fields).getAllByRole('columnheader')
	expect(headers.map((header) => header.textContent)).toEqual(['Label', 'Kind', 'API name', 'Actions'])
	expect(headers[3]).toHaveClass('godmin-table__actions')
	expect(within(fields).getAllByRole('rowgroup')).toHaveLength(3)
})

test('shows the key a field stores its values under as code', async () => {
	renderAt('/field-groups')

	const main = await openFields()

	const row = await fieldRow(main, 'Reading time')
	expect(within(row).getByText('reading-time').tagName).toBe('CODE')
})

test('names a field stored as text checked as an email by the Email it was picked as', async () => {
	const storedAsEmail = { ...SUBTITLE, key: 'contact', label: 'Contact', settings: { variant: 'email' } }
	listing([{ ...DETAILS, fields: [storedAsEmail] }, EXTRAS])
	renderAt('/field-groups')

	const main = await openFields()

	const row = await fieldRow(main, 'Contact')
	expect(within(row).getByText('Email')).toBeInTheDocument()
	expect(within(row).queryByText('Text')).not.toBeInTheDocument()
})

test('holds the label button, then Move and the badges outside it, and no other button in the Label cell', async () => {
	const emptyContainer = { ...SUBTITLE, key: 'team', label: 'Team', kind: 'repeater', fields: [] }
	listing([{ ...DETAILS, fields: [SUBTITLE, READING_TIME, emptyContainer] }, EXTRAS])
	renderAt('/field-groups')

	const main = await openFields()

	for (const label of ['Reading time', 'Team']) {
		const row = await fieldRow(main, label)
		const toggle = toggleOf(row, label)
		const move = within(labelCell(row)).getByRole('button', { name: `Move ${label} elsewhere` })
		expect(within(labelCell(row)).getAllByRole('button')).toEqual([toggle, move])
		expect(toggle).toHaveTextContent(new RegExp(`^${label}$`))
		expect(toggle).not.toContainElement(move)
	}
	const required = within(labelCell(await fieldRow(main, 'Reading time'))).getByText('Required')
	expect(toggleOf(await fieldRow(main, 'Reading time'), 'Reading time')).not.toContainElement(required)
})

test('puts the first line of each cell of a field in the cell box, Move and the badges under the box', async () => {
	const emptyContainer = { ...SUBTITLE, key: 'team', label: 'Team', kind: 'repeater', fields: [] }
	listing([{ ...DETAILS, fields: [SUBTITLE, READING_TIME, emptyContainer] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const row = await fieldRow(main, 'Reading time')

	const boxes = cellBoxes(row)
	expect(boxes).not.toContain(null)
	const [label, kind, key, actions] = boxes as HTMLElement[]
	expect(label).toContainElement(toggleOf(row, 'Reading time'))
	const move = within(labelCell(row)).getByRole('button', { name: 'Move Reading time elsewhere' })
	expect(label).not.toContainElement(move)
	expect(label).not.toContainElement(within(labelCell(row)).getByText('Required'))
	expect(kind).toContainElement(within(row).getByText('Number'))
	expect(key).toContainElement(within(row).getByText('reading-time'))
	expect(actions).toContainElement(within(row).getByRole('button', { name: 'Delete Reading time' }))
})

test('lets the label wrap and keeps Move and the badges under it on one line each', async () => {
	const emptyContainer = { ...SUBTITLE, key: 'team', label: 'Team', kind: 'repeater', fields: [] }
	listing([{ ...DETAILS, fields: [SUBTITLE, READING_TIME, emptyContainer] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const row = await fieldRow(main, 'Reading time')

	const lines = within(labelCell(row)).getByRole('button', { name: 'Move Reading time elsewhere' }).parentElement
	expect(lines).toHaveClass('gophenberg-fields__label')
	expect(lines).toContainElement(within(labelCell(row)).getByText('Required'))
	expect(lines).not.toContainElement(toggleOf(row, 'Reading time'))
	expect(declarations('.gophenberg-fields__label *')).toEqual({ 'white-space': 'nowrap' })
})

test('puts the first line of each cell of a sub field in the cell box and gives the open row no box', async () => {
	const role = { ...SUBTITLE, key: 'role', label: 'Role' }
	const team = { ...SUBTITLE, key: 'team', label: 'Team', kind: 'repeater', fields: [role] }
	listing([{ ...DETAILS, fields: [SUBTITLE, team] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const part = await openField(main, 'Team')

	const inside = await fieldRow(main, 'Role')
	const boxes = cellBoxes(inside)
	expect(boxes).not.toContain(null)
	const [label, kind, key, actions] = boxes as HTMLElement[]
	expect(label).toContainElement(toggleOf(inside, 'Role'))
	expect(kind).toContainElement(within(inside).getByText('Text'))
	expect(key).toContainElement(within(inside).getByText('role'))
	expect(actions).toContainElement(within(inside).getByRole('button', { name: 'Delete Role' }))
	expect(part).toContainElement(inside)
	expect(cellBoxes(part)).toEqual([null])
	const plain = partOf(await fieldRow(main, 'Subtitle'))
	expect(cellBoxes(plain)).toEqual([null])
	expect(plain.querySelector('.godmin-table__cell')).toBeNull()
})

test('lists the labels a closed container holds in one small line after its Kind box', async () => {
	listing([{ ...DETAILS, fields: [SUBTITLE, teamHolding([NAME_INSIDE, ROLE_INSIDE])] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const kind = kindCell(await fieldRow(main, 'Team'))

	const [box, line, ...more] = [...kind.children]
	expect(box).toHaveClass('godmin-table__cell')
	expect(box).toHaveTextContent(/^Repeater$/)
	expect(line).toBe(within(kind).getByText('Name, Role'))
	expect(line.className).toMatch(/__body-sm\b/)
	expect(more).toEqual([])
})

test('shows no line under the Kind of an empty container, nor of a field that holds no fields', async () => {
	listing([{ ...DETAILS, fields: [SUBTITLE, teamHolding([])] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	for (const label of ['Team', 'Subtitle']) {
		const kind = kindCell(await fieldRow(main, label))
		expect(kind.children).toHaveLength(1)
		expect(kind.firstElementChild).toHaveClass('godmin-table__cell')
	}
})

test('lists the layouts a closed flexible content field holds under its Kind', async () => {
	const gallery = { ...HERO, key: 'gallery', label: 'Gallery' }
	listing([{ ...DETAILS, fields: [SUBTITLE, { ...FEATURES, fields: [HERO, gallery] }] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const kind = kindCell(await fieldRow(main, 'Features'))

	expect(kind.firstElementChild).toHaveTextContent(/^Flexible content$/)
	expect(kind.lastElementChild).toBe(within(kind).getByText('Hero, Gallery'))
	expect(kind.lastElementChild?.className).toMatch(/__body-sm\b/)
})

test('hides the labels under the Kind of an open container, a closed one inside it listing its own', async () => {
	const phone = { ...SUBTITLE, key: 'phone', label: 'Phone' }
	const contact = { ...SUBTITLE, key: 'contact', label: 'Contact', kind: 'section', fields: [phone] }
	listing([{ ...DETAILS, fields: [SUBTITLE, teamHolding([NAME_INSIDE, contact])] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	await openField(main, 'Team')

	const team = await fieldRow(main, 'Team')
	expect(kindCell(team).children).toHaveLength(1)
	expect(within(kindCell(team)).queryByText('Name, Contact')).toBeNull()
	expect(within(kindCell(await fieldRow(main, 'Contact'))).getByText('Phone')).toBeInTheDocument()
	await userEvent.click(toggleOf(team, 'Team'))
	expect(within(kindCell(team)).getByText('Name, Contact')).toBeInTheDocument()
})

test.each([
	{ locale: 'es-ES', joined: 'Name y Role' },
	{ locale: 'fr-FR', joined: 'Name et Role' },
])('joins the labels under the Kind in the language the admin reads in, $locale', async (said) => {
	rememberLocale(said.locale)
	onTestFinished(() => rememberLocale(DEFAULT_LOCALE))
	listing([{ ...DETAILS, fields: [SUBTITLE, teamHolding([NAME_INSIDE, ROLE_INSIDE])] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const kind = kindCell(await fieldRow(main, 'Team'))

	expect(within(kind).getByText(said.joined)).toBeInTheDocument()
})

test('draws the label as a toggle with a chevron and the open part as one cell across the table', async () => {
	renderAt('/field-groups')
	const main = await openFields()

	const row = await fieldRow(main, 'Subtitle')

	const toggle = toggleOf(row, 'Subtitle')
	expect(toggle).toHaveClass('godmin-table__toggle')
	expect(toggle.querySelector('svg')).toHaveClass('godmin-table__toggle-icon')
	const part = partOf(row)
	expect(row.parentElement?.tagName).toBe('TBODY')
	expect(part.parentElement).toBe(row.parentElement)
	expect(part).toHaveClass('godmin-table__detail')
	expect(part).toHaveAttribute('hidden', 'until-found')
	const [cell] = (part as HTMLTableRowElement).cells
	expect(cell.colSpan).toBe(4)
	const motion = cell.firstElementChild as HTMLElement
	expect(motion).toHaveClass('godmin-table__detail-motion')
	const plain = motion.firstElementChild as HTMLElement
	expect(plain.className).toBe('')
	expect(plain.firstElementChild).toHaveClass('godmin-table__detail-body')
})

test('opens a field under its row from its label and closes it again, the label saying if it is open', async () => {
	renderAt('/field-groups')
	const main = await openFields()
	const toggle = toggleOf(await fieldRow(main, 'Subtitle'), 'Subtitle')
	expect(toggle).toHaveAttribute('aria-expanded', 'false')

	await userEvent.click(toggle)

	expect(toggle).toHaveAttribute('aria-expanded', 'true')
	expect(partOf(await fieldRow(main, 'Subtitle'))).not.toHaveAttribute('hidden')
	expect(toggleOf(await fieldRow(main, 'Reading time'), 'Reading time')).toHaveAttribute('aria-expanded', 'false')
	await userEvent.click(toggle)
	expect(toggle).toHaveAttribute('aria-expanded', 'false')
})

test('leaves the focus on the label as a field opens and closes from the keyboard', async () => {
	renderAt('/field-groups')
	const main = await openFields()
	const toggle = toggleOf(await fieldRow(main, 'Subtitle'), 'Subtitle')
	act(() => toggle.focus())

	await userEvent.keyboard('{Enter}')

	expect(toggle).toHaveAttribute('aria-expanded', 'true')
	expect(toggle).toHaveFocus()
	await userEvent.keyboard('{Enter}')
	expect(toggle).toHaveAttribute('aria-expanded', 'false')
	expect(toggle).toHaveFocus()
})

test('puts the focus back on the label once Close field closes the field', async () => {
	renderAt('/field-groups')
	const main = await openFields()
	const part = await openField(main, 'Subtitle')

	await userEvent.click(within(part).getByRole('button', { name: 'Close field' }))

	const toggle = toggleOf(await fieldRow(main, 'Subtitle'), 'Subtitle')
	expect(toggle).toHaveAttribute('aria-expanded', 'false')
	expect(toggle).toHaveFocus()
})

test('keeps a field open while the groups are read again', async () => {
	const summary = { ...SUBTITLE, key: 'summary', label: 'Summary' }
	const client = renderAt('/field-groups')
	const main = await openFields()
	await openField(main, 'Subtitle')

	listing([{ ...DETAILS, fields: [SUBTITLE, READING_TIME, summary] }, EXTRAS])
	await act(async () => {
		await client.invalidateQueries({ queryKey: groupsQueryKey })
	})

	expect(await fieldRow(main, 'Summary')).toBeInTheDocument()
	expect(toggleOf(await fieldRow(main, 'Subtitle'), 'Subtitle')).toHaveAttribute('aria-expanded', 'true')
})

test('shows what a field save stored though the groups could not be read again', async () => {
	const storedField = { ...SUBTITLE, label: 'Subtitle line', updated_at: '2026-08-02T09:00:00Z' }
	const sentBodies: unknown[] = []
	server.use(
		http.patch('/api/groups/3/fields/subtitle', async ({ request }) => {
			sentBodies.push(await request.json())
			server.use(http.get('/api/groups', () => new HttpResponse(null, { status: 500 })))
			return HttpResponse.json(storedField)
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()
	const part = await openField(main, 'Subtitle')
	await userEvent.type(within(part).getByRole('textbox', { name: 'Label' }), ' line')
	await userEvent.click(saveChangesButton())
	expect(await within(main).findByText('The field groups could not be loaded.')).toBeInTheDocument()

	const reopenedPart = await openField(main, 'Subtitle line')
	await userEvent.type(within(reopenedPart).getByRole('textbox', { name: 'Label' }), ' again')
	await userEvent.click(saveChangesButton())

	await waitFor(() => expect(sentBodies).toHaveLength(2))
	expect(sentBodies[1]).toEqual({
		label: 'Subtitle line again',
		required: false,
		settings: {},
		updated_at: storedField.updated_at,
	})
})

test('marks a closed field holding unsaved changes, and no other', async () => {
	renderAt('/field-groups')
	const main = await openFields()
	const part = await openField(main, 'Subtitle')

	await userEvent.type(within(part).getByRole('textbox', { name: 'Label' }), ' line')
	await userEvent.click(within(part).getByRole('button', { name: 'Close field' }))

	const row = await fieldRow(main, 'Subtitle')
	expect(within(labelCell(row)).getByText('Unsaved changes')).toBeInTheDocument()
	expect(toggleOf(row, 'Subtitle')).toHaveTextContent(/^Subtitle$/)
	expect(within(labelCell(await fieldRow(main, 'Reading time'))).queryByText('Unsaved changes')).toBeNull()
})

test('shows an open field in tabs, its API name and kind as text and a note on renaming under Label', async () => {
	renderAt('/field-groups')
	const main = await openFields()

	const part = await openField(main, 'Reading time')

	const tabs = within(part).getAllByRole('tab')
	expect(tabs.map((tab) => tab.textContent)).toEqual(['General', 'Validation', 'Presentation', 'Conditional logic'])
	expect(tabs[0]).toHaveAttribute('aria-selected', 'true')
	expect(within(part).getByRole('textbox', { name: 'Label' })).toHaveValue('Reading time')
	expect(within(part).getByRole('textbox', { name: 'Label' })).toHaveAccessibleDescription(
		'The name changes. Nothing stored under this field moves.',
	)
	expect(factOf(part, 'API name')).toHaveTextContent('reading-time')
	expect(within(factOf(part, 'API name')).getByText('reading-time').tagName).toBe('CODE')
	expect(factOf(part, 'Kind')).toHaveTextContent('Number')
})

test('names the API name and the kind of an open field the way its controls name theirs', async () => {
	renderAt('/field-groups')
	const main = await openFields()

	const part = await openField(main, 'Reading time')

	const controlLabel = within(part).getByText('Label', { exact: true, selector: 'label' })
	for (const factName of ['API name', 'Kind']) {
		expect(within(part).getByText(factName, { exact: true }).className, `the name of ${factName}`).toBe(
			controlLabel.className,
		)
	}
})

test('shows what a relation points at and how many it holds, the key of a type out of reach', async () => {
	const author = { ...SUBTITLE, key: 'author', label: 'Author', kind: 'relation', relates_to: 'post' }
	const editors = { ...author, key: 'editors', label: 'Editors', many: true, relates_to: 'gone' }
	listing([{ ...DETAILS, fields: [author, editors] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()

	const one = await openField(main, 'Author')
	const many = await openField(main, 'Editors')

	expect(factOf(one, 'Points at')).toHaveTextContent('Posts')
	expect(factOf(one, 'Holds')).toHaveTextContent('One target')
	expect(factOf(many, 'Points at')).toHaveTextContent('gone')
	expect(factOf(many, 'Holds')).toHaveTextContent('Many targets')
})

test('shows what a Linked from field reads, the keys of a source out of reach', async () => {
	const maker = { ...SUBTITLE, key: 'maker', label: 'Maker', kind: 'relation', relates_to: 'post' }
	const cars = { ...EXTRAS, id: 6, key: 'cars', title: 'Cars', position: 4, fields: [maker] }
	const linked = {
		...SUBTITLE,
		key: 'linked-from',
		label: 'Linked from',
		kind: 'backlinks',
		settings: { source_group: 'cars', source_field: ['maker'] },
	}
	const lost = { ...linked, key: 'lost', label: 'Lost', settings: { source_group: 'boats', source_field: ['skipper'] } }
	const throughContainer = { source_group: 'cars', source_field: ['crew', 'maker'] }
	const deep = { ...linked, key: 'deep', label: 'Deep', settings: throughContainer }
	listing([{ ...DETAILS, fields: [linked, lost, deep] }, cars])
	renderAt('/field-groups')
	const main = await openFields()

	const reading = await openField(main, 'Linked from')
	const gone = await openField(main, 'Lost')
	const inside = await openField(main, 'Deep')

	expect(factOf(reading, 'Reads from')).toHaveTextContent('Cars')
	expect(factOf(reading, 'Through')).toHaveTextContent('Maker')
	expect(factOf(gone, 'Reads from')).toHaveTextContent('boats')
	expect(factOf(gone, 'Through')).toHaveTextContent('skipper')
	expect(within(inside).queryByText('Reads from')).toBeNull()
	expect(factOf(inside, 'Through')).toHaveTextContent(
		'It reads a relation inside a container, and only an import can point it elsewhere.',
	)
})

test('marks the fields an item cannot be published without', async () => {
	renderAt('/field-groups')

	const dialog = await openFields()
	const [required] = within(await fieldRow(dialog, 'Reading time')).getAllByRole('cell')

	expect(within(required).getByText('Required')).toBeInTheDocument()
})

test('says so when a group holds no fields yet', async () => {
	renderAt('/field-groups')

	const dialog = await openFields('Extras')

	const fields = fieldsOf(dialog)
	expect(within(fields).getByRole('heading', { name: NO_FIELDS })).toBeInTheDocument()
	expect(within(fields).getByText(NO_FIELDS_SENTENCE)).toBeInTheDocument()
	expect(within(fields).queryByRole('table')).not.toBeInTheDocument()
	expect(within(fields).queryByRole('button')).not.toBeInTheDocument()
	expect(fields).toHaveAttribute('tabindex', '-1')
})

test('deletes a field from its trash once the red confirm warning about its values is accepted', async () => {
	let hit = false
	server.use(
		http.delete('/api/groups/3/fields/subtitle', () => {
			hit = true
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const dialog = await openFields()
	const row = await fieldRow(dialog, 'Subtitle')

	const trash = within(row).getByRole('button', { name: 'Delete Subtitle' })
	expect(trash.closest('td')).toHaveClass('godmin-table__actions')
	expect(within(row).queryByText('Delete')).not.toBeInTheDocument()
	await userEvent.click(trash)
	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Subtitle"?' })
	expect(warning).toHaveAccessibleDescription(
		'Every value stored under this field goes with it, in every item the group reaches and in the revisions '
			+ 'behind them. This action cannot be undone.',
	)
	const confirm = within(warning).getByRole('button', { name: 'Delete the field' })
	expect(confirm.className).toMatch(/irreversible/)
	await userEvent.click(confirm)

	await waitFor(() => expect(hit).toBe(true))
})

test('adds to the red confirm that the unsaved changes inside a field are lost with it', async () => {
	const role = { ...SUBTITLE, key: 'role', label: 'Role' }
	const team = { ...SUBTITLE, key: 'team', label: 'Team', kind: 'repeater', fields: [role] }
	listing([{ ...DETAILS, fields: [SUBTITLE, team] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()
	await openField(main, 'Team')
	const inside = await openField(main, 'Role')
	await userEvent.type(within(inside).getByRole('textbox', { name: 'Label' }), ' line')

	await userEvent.click(within(await fieldRow(main, 'Team')).getByRole('button', { name: 'Delete Team' }))

	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Team"?' })
	expect(warning).toHaveAccessibleDescription(
		'Every value stored under this field goes with it, in every item the group reaches and in the revisions '
			+ 'behind them. Unsaved changes inside Team are lost too. This action cannot be undone.',
	)
	await userEvent.click(within(warning).getByRole('button', { name: 'Cancel' }))
	await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Delete Subtitle' }))
	expect(await screen.findByRole('alertdialog', { name: 'Delete "Subtitle"?' })).toHaveAccessibleDescription(
		/^Every value stored under this field goes with it, .* behind them\. This action cannot be undone\.$/,
	)
})

test('drops the draft of a deleted field, so a field added later under its key starts with none', async () => {
	const summary = { ...SUBTITLE, key: 'summary', label: 'Summary' }
	server.use(
		http.delete('/api/groups/3/fields/summary', () => {
			listing([DETAILS, EXTRAS])
			return new HttpResponse(null, { status: 204 })
		}),
		http.post('/api/groups/3/fields', () => {
			listing([{ ...DETAILS, fields: [SUBTITLE, READING_TIME, summary] }, EXTRAS])
			return HttpResponse.json(summary, { status: 201 })
		}),
	)
	listing([{ ...DETAILS, fields: [SUBTITLE, READING_TIME, summary] }, EXTRAS])
	renderAt('/field-groups')
	const main = await openFields()
	const part = await openField(main, 'Summary')
	await userEvent.type(within(part).getByRole('textbox', { name: 'Label' }), ' line')
	await userEvent.click(within(await fieldRow(main, 'Summary')).getByRole('button', { name: 'Delete Summary' }))
	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Summary"?' })
	await userEvent.click(within(warning).getByRole('button', { name: 'Delete the field' }))
	await waitFor(() => expect(within(fieldsOf(main)).queryByText('Summary')).toBeNull())

	const labelInput = within(main).getAllByRole('textbox', { name: 'Label' }).at(-1) as HTMLElement
	await userEvent.type(labelInput, 'Summary')
	await userEvent.click(within(main).getByRole('button', { name: 'Add field' }))

	const row = await fieldRow(main, 'Summary')
	expect(within(labelCell(row)).queryByText('Unsaved changes')).toBeNull()
	expect(saveChangesButton()).toHaveAttribute('aria-disabled', 'true')
	expect(toggleOf(row, 'Summary')).toHaveAttribute('aria-expanded', 'false')
})

test.each([
	{ deleted: 'Subtitle', left: [READING_TIME], focused: 'Delete Reading time' },
	{ deleted: 'Reading time', left: [SUBTITLE], focused: 'Delete Subtitle' },
])('puts the focus on the trash of the field taking the place of $deleted once it is deleted', async (asked) => {
	server.use(
		http.delete('/api/groups/3/fields/:key', () => {
			listing([{ ...DETAILS, fields: asked.left }, EXTRAS])
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()

	await userEvent.click(within(main).getByRole('button', { name: `Delete ${asked.deleted}` }))
	const warning = await screen.findByRole('alertdialog', { name: `Delete "${asked.deleted}"?` })
	await userEvent.click(within(warning).getByRole('button', { name: 'Delete the field' }))

	await waitFor(() => expect(within(main).getByRole('button', { name: asked.focused })).toHaveFocus())
})

test('puts the focus on the Fields box once its last field is deleted', async () => {
	listing([{ ...DETAILS, fields: [SUBTITLE] }, EXTRAS])
	server.use(
		http.delete('/api/groups/3/fields/subtitle', () => {
			listing([{ ...DETAILS, fields: [] }, EXTRAS])
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()

	await userEvent.click(within(main).getByRole('button', { name: 'Delete Subtitle' }))
	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Subtitle"?' })
	await userEvent.click(within(warning).getByRole('button', { name: 'Delete the field' }))

	await waitFor(() => expect(fieldsOf(main)).toHaveFocus())
	expect(within(fieldsOf(main)).getByRole('heading', { name: NO_FIELDS })).toBeInTheDocument()
})

test('leaves the focus where the reader took it while a deleted field was on its way out', async () => {
	const reread = gate()
	server.use(
		http.delete('/api/groups/3/fields/subtitle', () => {
			server.use(
				http.get('/api/groups', async () => {
					await reread.held
					return HttpResponse.json({ items: [{ ...DETAILS, fields: [READING_TIME] }, EXTRAS] })
				}),
			)
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()
	await userEvent.click(within(main).getByRole('button', { name: 'Delete Subtitle' }))
	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Subtitle"?' })
	await userEvent.click(within(warning).getByRole('button', { name: 'Delete the field' }))
	await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
	const adding = within(main).getAllByRole('textbox', { name: 'Label' }).at(-1) as HTMLElement
	act(() => adding.focus())

	reread.release()

	await waitFor(() => expect(within(fieldsOf(main)).queryByText('Subtitle')).toBeNull())
	expect(adding).toHaveFocus()
})

test('stores a new order with no toast, then reads the groups again', async () => {
	const groupReads = countedReads()
	server.use(http.put('/api/groups/3/fields/order', () => HttpResponse.json({ items: [READING_TIME, SUBTITLE] })))
	renderAt('/field-groups')
	const main = await openFields()
	const readCountBefore = groupReads.count

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))

	await waitFor(() => expect(groupReads.count).toBeGreaterThan(readCountBefore))
	await act(async () => {})
	expect(document.querySelector('.godmin-toast')).toBeNull()
})

test('speaks that the fields order has been saved, politely, once the last order is stored', async () => {
	const firstOrderAnswer = gate()
	const secondOrderAnswer = gate()
	let orderRequestCount = 0
	server.use(
		http.put('/api/groups/3/fields/order', async () => {
			orderRequestCount += 1
			await (orderRequestCount === 1 ? firstOrderAnswer : secondOrderAnswer).held
			return HttpResponse.json({ items: [READING_TIME, SUBTITLE] })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()
	const politeMessages = listenAt('polite')

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))
	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle up' }))
	firstOrderAnswer.release()
	await waitFor(() => expect(orderRequestCount).toBe(2))
	expect(politeMessages()).toEqual([])
	secondOrderAnswer.release()

	await waitFor(() => expect(politeMessages()).toEqual(['The fields order has been saved.']))
})

test('stores the order a field is moved down into', async () => {
	let sent: unknown
	server.use(
		http.put('/api/groups/3/fields/order', async ({ request }) => {
			sent = await request.json()
			return HttpResponse.json({ items: [READING_TIME, SUBTITLE] })
		}),
	)
	renderAt('/field-groups')
	const dialog = await openFields()
	const down = within(await fieldRow(dialog, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' })

	expect(down.closest('td')).toHaveClass('godmin-table__actions')
	await userEvent.click(down)

	await waitFor(() => expect(sent).toEqual({ order: ['reading-time', 'subtitle'] }))
})

test('moves a field at once while the order it asks for is on its way', async () => {
	const answer = gate()
	const groupReads = countedReads()
	server.use(
		http.put('/api/groups/3/fields/order', async () => {
			await answer.held
			return HttpResponse.json({ items: [READING_TIME, SUBTITLE] })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()
	const readCountBefore = groupReads.count

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))

	expect(standsAbove(await fieldRow(main, 'Reading time'), await fieldRow(main, 'Subtitle'))).toBe(true)
	expect(groupReads.count).toBe(readCountBefore)
	answer.release()
	await waitFor(() => expect(groupReads.count).toBeGreaterThan(readCountBefore))
})

test('sends one order at a time and stores the newest once the order on its way is answered', async () => {
	const answer = gate()
	const groupReads = countedReads()
	const ordersSent = countOrdersSent()
	const sent: unknown[] = []
	server.use(
		http.put('/api/groups/3/fields/order', async ({ request }) => {
			sent.push(await request.json())
			await answer.held
			return HttpResponse.json({ items: [SUBTITLE, READING_TIME] })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()
	const readCountBefore = groupReads.count

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))
	await waitFor(() => expect(sent).toHaveLength(1))
	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle up' }))
	expect(ordersSent()).toBe(1)
	answer.release()

	await waitFor(() =>
		expect(sent).toEqual([{ order: ['reading-time', 'subtitle'] }, { order: ['subtitle', 'reading-time'] }]),
	)
	expect(ordersSent()).toBe(2)
	await waitFor(() => expect(groupReads.count).toBeGreaterThan(readCountBefore))
})

test('keeps the order a field was moved into while the groups are read again before it is answered', async () => {
	const answer = gate()
	const groupReads = countedReads()
	const summary = { ...SUBTITLE, key: 'summary', label: 'Summary' }
	server.use(
		http.put('/api/groups/3/fields/order', async () => {
			await answer.held
			return HttpResponse.json({ items: [READING_TIME, SUBTITLE, summary] })
		}),
	)
	const client = renderAt('/field-groups')
	const main = await openFields()
	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))

	groupReads.groups = [{ ...DETAILS, fields: [SUBTITLE, READING_TIME, summary] }, EXTRAS]
	await act(async () => {
		await client.invalidateQueries({ queryKey: groupsQueryKey })
	})
	const readCountBefore = groupReads.count

	expect(standsAbove(await fieldRow(main, 'Summary'), await fieldRow(main, 'Subtitle'))).toBe(false)
	expect(standsAbove(await fieldRow(main, 'Reading time'), await fieldRow(main, 'Subtitle'))).toBe(true)
	answer.release()
	await waitFor(() => expect(groupReads.count).toBeGreaterThan(readCountBefore))
})

test('puts a field back in its stored place when the order it asked for is rejected', async () => {
	server.use(http.put('/api/groups/3/fields/order', () => HttpResponse.json(ORDER_REJECTED, { status: 422 })))
	renderAt('/field-groups')
	const main = await openFields()

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))

	expect(await findVisibleAlert(main)).toHaveTextContent(/every field/)
	expect(standsAbove(await fieldRow(main, 'Subtitle'), await fieldRow(main, 'Reading time'))).toBe(true)
})

test('keeps the order the server holds and reads the groups again when an order gets no answer', async () => {
	const groupReads = countedReads()
	server.use(http.put('/api/groups/3/fields/order', () => HttpResponse.error()))
	renderAt('/field-groups')
	const main = await openFields()
	const readCountBefore = groupReads.count

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))

	expect(await findVisibleAlert(main)).toHaveTextContent('The field groups could not be reached.')
	expect(standsAbove(await fieldRow(main, 'Subtitle'), await fieldRow(main, 'Reading time'))).toBe(true)
	await waitFor(() => expect(groupReads.count).toBeGreaterThan(readCountBefore))
})

test('shows the order the first save stored and reads the groups again when a later order gets no answer', async () => {
	const answer = gate()
	const groupReads = countedReads()
	let orderRequestCount = 0
	server.use(
		http.put('/api/groups/3/fields/order', async () => {
			orderRequestCount += 1
			if (orderRequestCount > 1) {
				return HttpResponse.error()
			}
			await answer.held
			groupReads.groups = [{ ...DETAILS, fields: [READING_TIME, SUBTITLE] }, EXTRAS]
			return HttpResponse.json({ items: [READING_TIME, SUBTITLE] })
		}),
	)
	renderAt('/field-groups')
	const main = await openFields()
	const readCountBefore = groupReads.count

	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))
	await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle up' }))
	answer.release()

	expect(await findVisibleAlert(main)).toHaveTextContent('The field groups could not be reached.')
	expect(standsAbove(await fieldRow(main, 'Reading time'), await fieldRow(main, 'Subtitle'))).toBe(true)
	await waitFor(() => expect(groupReads.count).toBeGreaterThan(readCountBefore))
})

test(
	'shows the order the first one stored at once when a later order is rejected, before the groups are read again',
	async () => {
		const answer = gate()
		const groupsReadGate = gate()
		let orderRequestCount = 0
		let hasGroupsReadStartedAfterRejection = false
		server.use(
			http.get('/api/groups', async () => {
				if (orderRequestCount > 1) {
					hasGroupsReadStartedAfterRejection = true
					await groupsReadGate.held
				}
				const storedFields = orderRequestCount > 0 ? [READING_TIME, SUBTITLE] : [SUBTITLE, READING_TIME]
				return HttpResponse.json({ items: [{ ...DETAILS, fields: storedFields }, EXTRAS] })
			}),
			http.put('/api/groups/3/fields/order', async () => {
				orderRequestCount += 1
				if (orderRequestCount > 1) {
					return HttpResponse.json(ORDER_REJECTED, { status: 422 })
				}
				await answer.held
				return HttpResponse.json({ items: [READING_TIME, SUBTITLE] })
			}),
		)
		const client = renderAt('/field-groups')
		const main = await openFields()

		await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle down' }))
		await userEvent.click(within(await fieldRow(main, 'Subtitle')).getByRole('button', { name: 'Move Subtitle up' }))
		answer.release()

		expect(await findVisibleAlert(main)).toHaveTextContent(/every field/)
		await waitFor(() => expect(hasGroupsReadStartedAfterRejection).toBe(true))
		expect(standsAbove(await fieldRow(main, 'Reading time'), await fieldRow(main, 'Subtitle'))).toBe(true)
		const groupsUpdateCountBefore = client.getQueryState(groupsQueryKey)?.dataUpdateCount ?? 0
		groupsReadGate.release()
		await waitFor(() =>
			expect(client.getQueryState(groupsQueryKey)?.dataUpdateCount).toBeGreaterThan(groupsUpdateCountBefore),
		)
		expect(standsAbove(await fieldRow(main, 'Reading time'), await fieldRow(main, 'Subtitle'))).toBe(true)
	},
)

test('leaves the first field with no way up and the last with no way down', async () => {
	renderAt('/field-groups')

	const dialog = await openFields()

	expect(within(dialog).getByRole('button', { name: 'Move Subtitle up' })).toHaveAttribute(
		'aria-disabled',
		'true',
	)
	expect(within(dialog).getByRole('button', { name: 'Move Reading time down' })).toHaveAttribute(
		'aria-disabled',
		'true',
	)
})

test('closes the warning and reports why a delete was turned away', async () => {
	server.use(
		http.delete('/api/groups/3/fields/subtitle', () =>
			HttpResponse.json({ error: 'content: field not found', code: 'field_unknown' }, { status: 404 }),
		),
	)
	renderAt('/field-groups')
	const dialog = await openFields()

	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete Subtitle' }))
	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Subtitle"?' })
	await userEvent.click(within(warning).getByRole('button', { name: 'Delete the field' }))

	expect(await findVisibleAlert(dialog)).toHaveTextContent(/field/i)
})

test('keeps a field when the delete warning is dismissed', async () => {
	let hit = false
	server.use(
		http.delete('/api/groups/3/fields/subtitle', () => {
			hit = true
			return new HttpResponse(null, { status: 204 })
		}),
	)
	renderAt('/field-groups')
	const dialog = await openFields()

	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete Subtitle' }))
	const warning = await screen.findByRole('alertdialog', { name: 'Delete "Subtitle"?' })
	await userEvent.click(within(warning).getByRole('button', { name: 'Cancel' }))

	await waitFor(() =>
		expect(screen.queryByRole('alertdialog', { name: 'Delete "Subtitle"?' })).not.toBeInTheDocument(),
	)
	expect(hit).toBe(false)
})

test('stores the order a field is moved up into', async () => {
	let sent: unknown
	server.use(
		http.put('/api/groups/3/fields/order', async ({ request }) => {
			sent = await request.json()
			return HttpResponse.json({ items: [READING_TIME, SUBTITLE] })
		}),
	)
	renderAt('/field-groups')
	const dialog = await openFields()

	await userEvent.click(within(dialog).getByRole('button', { name: 'Move Reading time up' }))

	await waitFor(() => expect(sent).toEqual({ order: ['reading-time', 'subtitle'] }))
})

test('opens the fields on the page of the group with no dialog over them', async () => {
	renderAt('/field-groups')
	const dialog = await openFields()

	expect(await fieldRow(dialog, 'Subtitle')).toBeInTheDocument()
	expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('reports a refused reorder inside the dialog', async () => {
	server.use(http.put('/api/groups/3/fields/order', () => HttpResponse.json(ORDER_REJECTED, { status: 422 })))
	renderAt('/field-groups')
	const dialog = await openFields()

	await userEvent.click(within(dialog).getByRole('button', { name: 'Move Subtitle down' }))

	expect(await findVisibleAlert(dialog)).toHaveTextContent(/every field/)
})
