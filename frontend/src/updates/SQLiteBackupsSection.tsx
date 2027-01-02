// SPDX-License-Identifier: Apache-2.0

import { DELETE_BACKUPS, Stack, can, useSession } from '@gophenberg/frontend-sdk'
import { ErrorNotice, LoadingScreen, SectionTitle } from '@gopherium/godmin'
import { listDate } from '@gopherium/godmin/dates'
import type { UseQueryResult } from '@tanstack/react-query'
import { __, _x, sprintf } from '@wordpress/i18n'
import { ButtonLink } from '@wordpress/ui'
import { useId, useRef, useState } from 'react'
import type { RefObject } from 'react'

import { fileSize } from '../media/format'
import type { ScheduledBackupFailure, SQLiteBackupCount } from './api'
import { DeleteBackupButton, DeleteBackupConfirm } from './DeleteBackupButton'
import { ScheduledBackupFailureLine } from './ScheduledBackupFailureLine'
import { sqliteBackupPath, useSQLiteBackupFiles } from './sqliteBackupFiles'
import type { SQLiteBackupFile } from './sqliteBackupFiles'
import { SQLiteBackupsLine } from './SQLiteBackupsLine'

/**
 * Reports whether a SQLite site holds any backup, an update or scheduled one or one database:backup took.
 * @param sqliteBackups - The SQLite backups the overview counts, null on a PostgreSQL site.
 * @returns Whether the backups folder holds a backup.
 */
function hasSQLiteBackups(sqliteBackups: SQLiteBackupCount | null): sqliteBackups is SQLiteBackupCount {
	return (
		sqliteBackups !== null &&
		(sqliteBackups.newest_update_or_scheduled_at !== null || sqliteBackups.newest_manual_at !== null)
	)
}

/**
 * Renders the Backups section of a SQLite site: its heading, the count, a failed scheduled backup and the table.
 * @param props - The SQLite backups the overview counts, null on a PostgreSQL site, and the failure, null for none.
 * @returns The section element, or null while the backups folder holds no backup and no scheduled backup failed.
 */
export function SQLiteBackupsSection({ sqliteBackups, scheduledBackupFailure }: {
	sqliteBackups: SQLiteBackupCount | null
	scheduledBackupFailure: ScheduledBackupFailure | null
}) {
	const backupFilesQuery = useSQLiteBackupFiles(sqliteBackups)
	const sectionTitleId = useId()
	const hasBackups = hasSQLiteBackups(sqliteBackups)
	if (!hasBackups && scheduledBackupFailure === null) {
		return null
	}
	return (
		<Stack direction="column" gap="md">
			<SectionTitle id={sectionTitleId} tabIndex={-1}>
				{__('Backups', 'gophenberg')}
			</SectionTitle>
			{hasBackups && <SQLiteBackupsLine sqliteBackups={sqliteBackups} />}
			<ScheduledBackupFailureLine scheduledBackupFailure={scheduledBackupFailure} hasBackups={hasBackups} />
			{backupFilesQuery !== undefined && (
				<SQLiteBackupList backupFilesQuery={backupFilesQuery} hasBackups={hasBackups} sectionTitleId={sectionTitleId} />
			)}
		</Stack>
	)
}

/**
 * Renders the backup files of a SQLite site in whichever state their list is in, and the confirm deleting one.
 * @param props - The query of the backup files, whether any is kept, and the id of the title the focus falls back to.
 * @returns The table, the error notice or the loading screen while a backup is kept, and the confirm while it is open.
 */
function SQLiteBackupList({ backupFilesQuery, hasBackups, sectionTitleId }: {
	backupFilesQuery: UseQueryResult<SQLiteBackupFile[]>
	hasBackups: boolean
	sectionTitleId: string
}) {
	const [backupToDelete, setBackupToDelete] = useState<SQLiteBackupFile | null>(null)
	const scrollBoxRef = useRef<HTMLDivElement>(null)

	/** Takes the confirm away, then focuses the table's box, or the section title with no table, if its row left. */
	function closeConfirm() {
		const isBackupListed = backupFilesQuery.data?.some((file) => file.name === backupToDelete?.name) === true
		setBackupToDelete(null)
		if (!isBackupListed || scrollBoxRef.current === null) {
			const focusTarget = scrollBoxRef.current ?? document.getElementById(sectionTitleId)
			focusTarget?.focus({ preventScroll: true })
		}
	}

	return (
		<>
			{hasBackups && (
				<SQLiteBackupTable
					backupFilesQuery={backupFilesQuery}
					scrollBoxRef={scrollBoxRef}
					onDeleteClick={setBackupToDelete}
				/>
			)}
			{backupToDelete !== null && <DeleteBackupConfirm file={backupToDelete} onClose={closeConfirm} />}
		</>
	)
}

/**
 * Renders the table of the backup files of a SQLite site, or the error notice or the loading screen in its place.
 * @param props - The query of the backup files, the ref of the table's box and what opens the confirm deleting one.
 * @returns The table element, the error notice when the list could not be read, or the loading screen.
 */
function SQLiteBackupTable({ backupFilesQuery, scrollBoxRef, onDeleteClick }: {
	backupFilesQuery: UseQueryResult<SQLiteBackupFile[]>
	scrollBoxRef: RefObject<HTMLDivElement | null>
	onDeleteClick: (file: SQLiteBackupFile) => void
}) {
	if (backupFilesQuery.isError) {
		return <ErrorNotice>{__('The backups could not be read.', 'gophenberg')}</ErrorNotice>
	}
	if (backupFilesQuery.data === undefined) {
		return <LoadingScreen label={__('Loading the backups.', 'gophenberg')} />
	}
	return (
		<div
			ref={scrollBoxRef}
			className="godmin-table-scroll"
			role="group"
			aria-label={__('Backups', 'gophenberg')}
			tabIndex={0}
		>
			<table className="godmin-table">
				<thead>
					<tr>
						<th scope="col">{__('File name', 'gophenberg')}</th>
						<th scope="col" className="gophenberg-updates__backup-date">
							{_x('Date', 'column', 'gophenberg')}
						</th>
						<th scope="col" className="gophenberg-updates__backup-size">
							{__('File size', 'gophenberg')}
						</th>
						<th scope="col" className="godmin-table__actions">
							{__('Actions', 'gophenberg')}
						</th>
					</tr>
				</thead>
				<tbody>
					{backupFilesQuery.data.map((file) => (
						<SQLiteBackupRow key={file.name} file={file} onDeleteClick={onDeleteClick} />
					))}
				</tbody>
			</table>
		</div>
	)
}

/**
 * Renders one backup file with when it was taken, its size, the link downloading it and the button deleting it.
 * @param props - The backup file and what opens the confirm deleting it.
 * @returns The table row element, its Delete button only for a session that may delete backups.
 */
function SQLiteBackupRow({ file, onDeleteClick }: {
	file: SQLiteBackupFile
	onDeleteClick: (file: SQLiteBackupFile) => void
}) {
	const canDeleteBackups = can(useSession().data, DELETE_BACKUPS)
	return (
		<tr>
			<td className="godmin-table__title">
				<div className="godmin-table__cell">{file.name}</div>
			</td>
			<td>
				<div className="godmin-table__cell gophenberg-updates__backup-date">{listDate(file.taken_at)}</div>
			</td>
			<td>
				<div className="godmin-table__cell gophenberg-updates__backup-size">{fileSize(file.filesize)}</div>
			</td>
			<td className="godmin-table__actions">
				<div className="godmin-table__cell">
					<Stack direction="row" gap="xs" justify="flex-end">
						<ButtonLink
							variant="outline"
							size="compact"
							aria-label={sprintf(__('Download "%(name)s"', 'gophenberg'), { name: file.name })}
							href={sqliteBackupPath(file.name)}
							download
						>
							{__('Download file', 'gophenberg')}
						</ButtonLink>
						{canDeleteBackups && <DeleteBackupButton file={file} onDeleteClick={onDeleteClick} />}
					</Stack>
				</div>
			</td>
		</tr>
	)
}
