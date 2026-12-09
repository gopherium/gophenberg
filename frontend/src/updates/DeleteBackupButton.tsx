// SPDX-License-Identifier: Apache-2.0

import { Button } from '@gophenberg/frontend-sdk'
import { ConfirmDialog, useToaster } from '@gopherium/godmin'
import { useQueryClient } from '@tanstack/react-query'
import { __, sprintf } from '@wordpress/i18n'

import { unlessTimedOut } from '../dialogAnswer'
import { irreversible } from '../lists/itemWords'
import { deleteSQLiteBackup, refreshSQLiteBackups } from './sqliteBackupFiles'
import type { SQLiteBackupFile } from './sqliteBackupFiles'

/**
 * Renders the button of one backup that opens the confirm deleting it.
 * @param props - The backup file and what opens the confirm for it.
 * @returns The button element, named for the backup.
 */
export function DeleteBackupButton({ file, onDeleteClick }: {
	file: SQLiteBackupFile
	onDeleteClick: (file: SQLiteBackupFile) => void
}) {
	return (
		<Button
			variant="outline"
			size="compact"
			aria-label={sprintf(__('Delete "%(name)s"', 'gophenberg'), { name: file.name })}
			onClick={() => onDeleteClick(file)}
		>
			{__('Delete', 'gophenberg')}
		</Button>
	)
}

/**
 * Renders the red confirm that deletes one backup from the server for good.
 * @param props - The backup file and what takes the confirm away.
 * @returns The confirm, busy until the delete ends and the list and the counts were read again.
 */
export function DeleteBackupConfirm({ file, onClose }: {
	file: SQLiteBackupFile
	onClose: () => void
}) {
	const client = useQueryClient()
	const toaster = useToaster()

	/**
	 * Deletes the backup, reads the list and the overview again, then says the backup was deleted.
	 * @param signal - The signal that stops the request once the admin's time limit runs out.
	 */
	async function deleteAndRefresh(signal: AbortSignal) {
		await deleteSQLiteBackup(file.name, signal)
		await refreshSQLiteBackups(client)
		toaster.show(__('Backup permanently deleted.', 'gophenberg'))
	}

	/**
	 * Reads the list and the overview again, then says why the delete failed, in the reader's words for the answer.
	 * @param cause - What the delete failed with.
	 */
	async function reportDeleteFailure(cause: unknown) {
		await refreshSQLiteBackups(client)
		toaster.show(sprintf(__('Could not delete the backup. %s', 'gophenberg'), (cause as Error).message))
	}

	const deleteWarning = __(
		'The backup leaves the server for good. A copy you downloaded stays where you saved it.',
		'gophenberg',
	)
	return (
		<ConfirmDialog
			intent="irreversible"
			title={sprintf(__('Delete "%(name)s" from the server?', 'gophenberg'), { name: file.name })}
			description={`${deleteWarning} ${irreversible()}`}
			confirmLabel={__('Delete permanently', 'gophenberg')}
			cancelLabel={__('Cancel', 'gophenberg')}
			onConfirm={(signal) =>
				deleteAndRefresh(signal).catch((cause: unknown) =>
					unlessTimedOut(signal, cause, () => reportDeleteFailure(cause)),
				)
			}
			onClose={onClose}
		/>
	)
}
