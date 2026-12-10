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
 * Waits for a piece of work until it ends or the signal aborts, whichever comes first, without failing on the abort.
 * @param work - The work to wait for.
 * @param signal - The signal that ends the wait.
 * @returns A promise that ends once the work ended or the signal aborted.
 */
function waitForWorkOrAbort(work: Promise<void>, signal: AbortSignal): Promise<void> {
	return new Promise<void>((resolve) => {
		const endWait = () => {
			signal.removeEventListener('abort', endWait)
			resolve()
		}
		signal.addEventListener('abort', endWait, { once: true })
		void work.then(endWait)
	})
}

/**
 * Renders the red confirm that deletes one backup from the server for good.
 * @param props - The backup file and what takes the confirm away.
 * @returns The confirm, busy until the delete ends and the list and counts were read again or the time limit ran out.
 */
export function DeleteBackupConfirm({ file, onClose }: {
	file: SQLiteBackupFile
	onClose: () => void
}) {
	const client = useQueryClient()
	const toaster = useToaster()

	/**
	 * Deletes the backup, waits for the list and the overview to be read again until the time limit, then says it is gone.
	 * @param signal - The signal that stops the request, and the wait for the reads, once the time limit runs out.
	 */
	async function deleteAndRefresh(signal: AbortSignal) {
		await deleteSQLiteBackup(file.name, signal)
		await waitForWorkOrAbort(refreshSQLiteBackups(client), signal)
		toaster.show(__('Backup permanently deleted.', 'gophenberg'))
	}

	/**
	 * Waits for the list and the overview to be read again until the time limit, then says why the delete failed.
	 * @param backupsRefresh - The read of the list and the overview, already started.
	 * @param signal - The signal that ends the wait for the reads once the time limit runs out.
	 * @param cause - What the delete failed with.
	 */
	async function reportDeleteFailure(backupsRefresh: Promise<void>, signal: AbortSignal, cause: unknown) {
		await waitForWorkOrAbort(backupsRefresh, signal)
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
				deleteAndRefresh(signal).catch((cause: unknown) => {
					const backupsRefresh = refreshSQLiteBackups(client)
					return unlessTimedOut(signal, cause, () => reportDeleteFailure(backupsRefresh, signal, cause))
				})
			}
			onClose={onClose}
		/>
	)
}
