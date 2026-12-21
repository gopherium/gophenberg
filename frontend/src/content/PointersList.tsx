// SPDX-License-Identifier: Apache-2.0

import { Stack, Text } from '@gophenberg/frontend-sdk'
import { formatNumber } from '@gopherium/gottext'
import { Link } from '@tanstack/react-router'
import { __, sprintf } from '@wordpress/i18n'

import { FieldLabel } from './FieldLabel'
import type { ContentField } from './types'

/** One item pointing at the one being edited. */
export interface Pointer {
	id: string
	title: string
	type: string
}

/**
 * Returns the pointing item a value holds, or nothing when the value is not one.
 * @param entry - One entry the field holds.
 * @returns The pointer, or undefined.
 */
function pointerOf(entry: unknown): Pointer | undefined {
	if (typeof entry !== 'object' || entry === null) {
		return undefined
	}
	const record = entry as Record<string, unknown>
	if (typeof record.id !== 'string' || typeof record.type !== 'string') {
		return undefined
	}
	return { id: record.id, title: typeof record.title === 'string' ? record.title : record.id, type: record.type }
}

/**
 * Returns the items a backlinks field holds under its key.
 * @param value - The value the item holds.
 * @returns The pointers, none for anything else.
 */
export function pointersOf(value: unknown): Pointer[] {
	if (!Array.isArray(value)) {
		return []
	}
	return value.map(pointerOf).filter((pointer): pointer is Pointer => pointer !== undefined)
}

/**
 * Renders the items pointing at the one being edited, each linking to its own editor.
 * @param props - The field reading them, the pointers held, and how many point in all.
 * @returns The list element.
 */
export function PointersList(props: { field: ContentField; pointers: Pointer[]; total: number }) {
	return (
		<Stack direction="column" gap="xs">
			<FieldLabel field={props.field} />
			{props.pointers.length === 0 ? (
				<Text variant="body-sm">{__('Nothing points here yet.', 'gophenberg')}</Text>
			) : (
				<ul className="gophenberg-editor__pointers" aria-label={props.field.label}>
					{props.pointers.map((pointer) => (
						<li key={pointer.id}>
							<Link
								to="/content/$typeKey/$postId/edit"
								params={{ typeKey: pointer.type, postId: pointer.id }}
							>
								{pointer.title}
							</Link>
						</li>
					))}
				</ul>
			)}
			{props.total > props.pointers.length && (
				<Text variant="body-sm">
					{sprintf(__('Showing %(count)s of %(total)s.', 'gophenberg'), {
						count: formatNumber(props.pointers.length),
						total: formatNumber(props.total),
					})}
				</Text>
			)}
		</Stack>
	)
}
