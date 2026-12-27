// SPDX-License-Identifier: Apache-2.0

import { ConfirmDialog, useToaster } from '@gopherium/godmin'
import type { ListRun } from '@gopherium/godmin'
import { formatNumber } from '@gopherium/gottext'
import { __, _n, sprintf } from '@wordpress/i18n'
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { irreversible } from '../lists/itemWords'
import { useRefresh } from './actions'
import { emptyTrash } from './api'
import type { Emptied, Post } from './api'

/**
 * Returns the toast counting the items emptying the trash deleted for good and the items left there.
 * @param emptied - How many items went and how many stayed.
 * @returns The toast, empty when no item went and none stayed.
 */
function emptiedToast({ deleted, kept }: Emptied): string {
	const said: string[] = []
	if (deleted > 0) {
		const went = _n('%s item permanently deleted.', '%s items permanently deleted.', deleted, 'gophenberg')
		said.push(sprintf(went, formatNumber(deleted)))
	}
	if (kept > 0) {
		const stayed = _n('%s item stays in the trash.', '%s items stay in the trash.', kept, 'gophenberg')
		said.push(sprintf(stayed, formatNumber(kept)))
	}
	return said.join(' ')
}

/**
 * Returns the warning counting the items emptying the trash deletes for good.
 * @param count - How many items the trash holds.
 * @returns The warning.
 */
function warningOf(count: number): string {
	const warning = _n(
		'The %(count)s item in the trash is deleted for good.',
		'The %(count)s items in the trash are deleted for good.',
		count,
		'gophenberg',
	)
	return sprintf(warning, { count: formatNumber(count) })
}

/**
 * Returns the handler emptying the trash of a type, reporting how it went in a toast and settling the run on the list.
 * @param typeKey - The key of the type whose trash to empty.
 * @param list - What the list does around the run.
 * @param setIsEmptying - Marks the trash of the type as emptying or no longer so.
 * @returns The handler.
 */
function useEmptyTrash(
	typeKey: string,
	list: ListRun,
	setIsEmptying: (isEmptying: boolean) => void,
): () => Promise<void> {
	const client = useQueryClient()
	const refresh = useRefresh()
	const toaster = useToaster()
	return async () => {
		setIsEmptying(true)
		const settle = list.onStart()
		let emptied: Emptied
		try {
			emptied = await emptyTrash(typeKey)
		} catch (failure) {
			setIsEmptying(false)
			toaster.show((failure as Error).message)
			settle(false)
			return
		}
		client.removeQueries({
			queryKey: ['post'],
			predicate: (query) => (query.state.data as Post | undefined)?.type === typeKey,
		})
		setIsEmptying(false)
		const toast = emptiedToast(emptied)
		if (toast !== '') {
			toaster.show(toast)
		}
		settle(emptied.deleted > 0)
		const endReload = emptied.deleted > 0 ? list.onRefresh() : undefined
		await refresh().finally(endReload)
	}
}

/**
 * Holds the question whether to empty the trash of a type, and the types whose trash empties.
 * @param typeKey - The key of the type the list shows.
 * @param isOffered - Whether the list offers to empty the trash.
 * @param list - What the list does around the run.
 * @returns Whether the confirm is open and the trash empties, beside what opens, closes and confirms.
 */
export function useTrashEmptying(typeKey: string, isOffered: boolean, list: ListRun) {
	const [typeKeyOfConfirm, setTypeKeyOfConfirm] = useState<string>()
	const [emptyingTypeKeys, setEmptyingTypeKeys] = useState<string[]>([])
	const emptyTrashOfType = useEmptyTrash(typeKey, list, (isEmptying) =>
		setEmptyingTypeKeys((typeKeys) => isEmptying ? [...typeKeys, typeKey] : typeKeys.filter((key) => key !== typeKey)),
	)
	const isConfirmOpen = isOffered && typeKeyOfConfirm === typeKey
	if (typeKeyOfConfirm !== undefined && !isConfirmOpen) {
		setTypeKeyOfConfirm(undefined)
	}
	return {
		isConfirmOpen,
		isEmptying: emptyingTypeKeys.includes(typeKey),
		openConfirm: () => setTypeKeyOfConfirm(typeKey),
		closeConfirm: () => setTypeKeyOfConfirm(undefined),
		emptyTrash: () => {
			void emptyTrashOfType()
		},
	}
}

/**
 * Renders the red confirm removing every trashed item of a type for good.
 * @param props - How many items the trash holds, what empties it and what closes the confirm.
 * @returns The confirm.
 */
export function EmptyTrashConfirm(props: { count: number, onConfirm: () => void, onClose: () => void }) {
	return (
		<ConfirmDialog
			intent="irreversible"
			title={__('Empty the trash?', 'gophenberg')}
			description={`${warningOf(props.count)} ${irreversible()}`}
			confirmLabel={__('Empty trash', 'gophenberg')}
			cancelLabel={__('Cancel', 'gophenberg')}
			onConfirm={props.onConfirm}
			onClose={props.onClose}
		/>
	)
}
