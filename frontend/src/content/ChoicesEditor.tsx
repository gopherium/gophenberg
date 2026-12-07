// SPDX-License-Identifier: Apache-2.0

import { Fieldset, InputControl } from '@gophenberg/frontend-sdk'
import { RepeatRows } from '@gopherium/godmin'
import { formatNumber } from '@gopherium/gottext'
import { __, sprintf } from '@wordpress/i18n'
import { useState } from 'react'

import type { ChoicePair } from './types'

/**
 * Reports whether two lists hold the same value and label at each place.
 * @param shownPairs - The list the editor shows.
 * @param draftPairs - The pairs the field's draft holds.
 * @returns Whether both hold the same pairs.
 */
function arePairListsEqual(shownPairs: ChoicePair[], draftPairs: ChoicePair[]): boolean {
	return (
		shownPairs.length === draftPairs.length &&
		shownPairs.every((pair, index) => pair.value === draftPairs[index].value && pair.label === draftPairs[index].label)
	)
}

/**
 * Returns the rows the editor shows, the very list it last showed or handed on while the draft's pairs match it.
 * @param draftPairs - The pairs the field's draft holds.
 * @returns The pairs the editor shows and the setter that records a list the editor hands on.
 */
function useShownPairs(draftPairs: ChoicePair[]) {
	const [lastShownPairs, setLastShownPairs] = useState(draftPairs)
	const areLastShownPairsCurrent = arePairListsEqual(lastShownPairs, draftPairs)
	if (!areLastShownPairsCurrent) {
		setLastShownPairs(draftPairs)
	}
	return { shownPairs: areLastShownPairsCurrent ? lastShownPairs : draftPairs, setShownPairs: setLastShownPairs }
}

/**
 * Renders the rows editing the value and label pairs a choice field offers.
 * @param props - The pairs held, whether they are read only, and what to call with an edit.
 * @returns The editor element.
 */
export function ChoicesEditor(props: {
	pairs: ChoicePair[]
	readOnly: boolean
	onChange: (pairs: ChoicePair[]) => void
}) {
	const { readOnly } = props
	const { shownPairs, setShownPairs } = useShownPairs(props.pairs)
	const readOnlyRowCount = readOnly ? shownPairs.length : undefined
	return (
		<Fieldset.Root>
			<Fieldset.Legend>{__('Choices', 'gophenberg')}</Fieldset.Legend>
			<RepeatRows
				rows={shownPairs}
				onChange={(editedPairs) => {
					if (!readOnly) {
						setShownPairs(editedPairs)
						props.onChange(editedPairs)
					}
				}}
				blank={(): ChoicePair => ({ value: '', label: '' })}
				renderRow={(pair, update) => (
					<div className="godmin-form__row">
						<InputControl
							className="godmin-form__grow"
							label={__('Value', 'gophenberg')}
							autoComplete="off"
							value={pair.value}
							readOnly={readOnly}
							onValueChange={(value) => update({ ...pair, value })}
						/>
						<InputControl
							label={__('Label', 'gophenberg')}
							autoComplete="off"
							value={pair.label}
							readOnly={readOnly}
							onValueChange={(label) => update({ ...pair, label })}
						/>
					</div>
				)}
				rowLabel={(index) => sprintf(__('Choice %(number)s', 'gophenberg'), { number: formatNumber(index + 1) })}
				labels={{
					add: __('Add choice', 'gophenberg'),
					empty: __('No choices yet.', 'gophenberg'),
					moveUp: __('Move choice up', 'gophenberg'),
					moveDown: __('Move choice down', 'gophenberg'),
					remove: __('Remove choice', 'gophenberg'),
				}}
				min={readOnlyRowCount}
				max={readOnlyRowCount}
			/>
		</Fieldset.Root>
	)
}
