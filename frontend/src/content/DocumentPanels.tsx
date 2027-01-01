// SPDX-License-Identifier: Apache-2.0

import { InputControl, SelectControl, Stack, TextareaControl } from '@gophenberg/frontend-sdk'
import { __, _x } from '@wordpress/i18n'
import { useMemo } from 'react'

import { FieldsPanel } from './FieldsPanel'
import { ParentPicker } from './ParentPicker'
import { TrashPost } from './TrashPost'
import { useContentType } from './useContentType'
import type { EditorBuffer } from './useEditorBuffer'

interface StatusItem {
	label: string
	value: string
}

/**
 * Returns the statuses an author can put a post into.
 * @returns The items the select offers.
 */
function settableStatuses(): StatusItem[] {
	return [
		{ label: _x('Draft', 'post status', 'gophenberg'), value: 'draft' },
		{ label: __('Pending', 'gophenberg'), value: 'pending' },
		{ label: __('Private', 'gophenberg'), value: 'private' },
	]
}

/**
 * Returns the label each status is shown under.
 * @returns The label of every status, keyed by the slug the server sends.
 */
function statusLabels(): Record<string, string> {
	return {
		draft: _x('Draft', 'post status', 'gophenberg'),
		pending: __('Pending', 'gophenberg'),
		private: __('Private', 'gophenberg'),
		published: _x('Published', 'post status', 'gophenberg'),
	}
}

/**
 * Returns the statuses the select offers and the item holding the current one.
 * @param status - The status the post holds.
 * @returns The items to offer and the selected item, which is one of them.
 */
function statusItems(status: string): { items: StatusItem[], selectedItem: StatusItem } {
	const settableItems = settableStatuses()
	const matchingItem = settableItems.find((item) => item.value === status)
	if (matchingItem !== undefined) {
		return { items: settableItems, selectedItem: matchingItem }
	}
	const currentItem = { label: statusLabels()[status] ?? status, value: status }
	return { items: [...settableItems, currentItem], selectedItem: currentItem }
}

/**
 * Returns the status a select change asks for.
 * @param item - The item the select reported, or nothing.
 * @param current - The status the post holds.
 * @returns The status to hold.
 */
export function chosenStatus(item: { value: string | null } | null, current: string): string {
	if (item === null || item.value === null) {
		return current
	}
	return item.value
}

/**
 * Renders the summary panels of the post being edited.
 * @param props - The post being edited, the buffer the panels drive and what autosaves its unsaved words at once.
 * @returns The panels element.
 */
export function DocumentPanels(
	{ postId, buffer, autosaveNow }: { postId: string, buffer: EditorBuffer, autosaveNow: () => Promise<() => void> },
) {
	const { items, selectedItem } = useMemo(() => statusItems(buffer.status), [buffer.status])
	const contentType = useContentType()
	return (
		<Stack direction="column" gap="lg">
			<Stack direction="column" gap="md">
				<SelectControl
					label={_x('Status', 'post', 'gophenberg')}
					items={items}
					value={selectedItem}
					onValueChange={(item) => buffer.setStatus(chosenStatus(item, buffer.status))}
				/>
				<InputControl label={__('Slug', 'gophenberg')} value={buffer.slug} onValueChange={buffer.setSlug} />
				{contentType.hierarchical && (
					<ParentPicker
						postId={postId}
						type={contentType.key}
						parentId={buffer.parentId}
						onChange={buffer.setParentId}
					/>
				)}
				<TextareaControl
					label={__('Excerpt', 'gophenberg')}
					value={buffer.excerpt}
					onValueChange={buffer.setExcerpt}
				/>
			</Stack>
			{!buffer.isAutoDraft && <TrashPost postId={postId} title={buffer.title} autosaveNow={autosaveNow} />}
			<FieldsPanel postId={postId} declaredFields={contentType.fields} buffer={buffer} />
		</Stack>
	)
}
