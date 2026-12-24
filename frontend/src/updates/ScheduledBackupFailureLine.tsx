// SPDX-License-Identifier: Apache-2.0

import { Stack, Text } from '@gophenberg/frontend-sdk'
import { __, sprintf } from '@wordpress/i18n'

import type { ScheduledBackupFailure } from './api'
import { dateAndTime } from './words'

/**
 * Returns the classes of a failed scheduled backup, one more while no backup is kept.
 * @param hasBackups - Whether the backups folder holds a backup.
 * @returns The class names.
 */
function backupFailureClass(hasBackups: boolean): string {
	const failureClass = 'gophenberg-updates__backup-failure'
	return hasBackups ? failureClass : `${failureClass} ${failureClass}--with-no-backup`
}

/**
 * Renders when the last scheduled backup of a SQLite site failed, when the notice goes, and the error its run gave.
 * @param props - The failed scheduled backup, null for none, and whether the backups folder holds a backup.
 * @returns The notice with the error in code under it, or null.
 */
export function ScheduledBackupFailureLine({ scheduledBackupFailure, hasBackups }: {
	scheduledBackupFailure: ScheduledBackupFailure | null
	hasBackups: boolean
}) {
	if (scheduledBackupFailure === null) {
		return null
	}
	return (
		<Stack direction="column" gap="xs" className={backupFailureClass(hasBackups)}>
			<Text render={<p />}>
				{sprintf(
					__(
						'Scheduled backup failed on %(date)s at %(time)s. ' +
							'This notice will disappear once the scheduled backup runs without an error.',
						'gophenberg',
					),
					dateAndTime(scheduledBackupFailure.failed_at) as never,
				)}
			</Text>
			<Text render={<p />}>
				<code>{scheduledBackupFailure.error}</code>
			</Text>
		</Stack>
	)
}
