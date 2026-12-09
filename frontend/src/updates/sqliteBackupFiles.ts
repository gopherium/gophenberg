// SPDX-License-Identifier: Apache-2.0

import { DOWNLOAD_BACKUPS, can, useSession } from '@gophenberg/frontend-sdk'
import { keepPreviousData, notifyManager, useQuery } from '@tanstack/react-query'
import type { QueryClient, UseQueryResult } from '@tanstack/react-query'
import { z } from 'zod'

import { errorFrom, updatesQueryKey } from './api'
import type { SQLiteBackupCount } from './api'

/** The schema of one backup file the list names. */
const sqliteBackupFileSchema = z.object({
	name: z.string(),
	taken_at: z.string(),
	filesize: z.number(),
})

/** The schema of what GET /api/sqlite-backups answers. */
const sqliteBackupListSchema = z.object({
	backups: z.array(sqliteBackupFileSchema),
})

/** One backup file of a SQLite site: its name, when it was taken and its size in bytes. */
export type SQLiteBackupFile = z.infer<typeof sqliteBackupFileSchema>

/** The start of every key the backup files are cached under. */
const sqliteBackupFilesQueryPrefix = ['sqlite-backups']

/**
 * Returns the key the backup files are cached under, so a new count of the overview reads the list again.
 * @param sqliteBackups - The SQLite backups the overview counts, null on a PostgreSQL site.
 * @returns The query key.
 */
function sqliteBackupFilesQueryKey(sqliteBackups: SQLiteBackupCount | null): unknown[] {
	return [...sqliteBackupFilesQueryPrefix, sqliteBackups]
}

/**
 * Returns the address of one backup, which its link downloads and its Delete button deletes.
 * @param name - The name of the backup file.
 * @returns The address, the name escaped.
 */
export function sqliteBackupPath(name: string): string {
	return `/api/sqlite-backups/${encodeURIComponent(name)}`
}

/**
 * Deletes one backup from the server for good, raising with the reason the server gave when it rejects the delete.
 * @param name - The name of the backup file.
 * @param signal - The signal that stops the request once the admin's time limit runs out.
 */
export async function deleteSQLiteBackup(name: string, signal: AbortSignal): Promise<void> {
	const response = await fetch(sqliteBackupPath(name), { method: 'DELETE', signal })
	if (!response.ok) {
		throw await errorFrom(response)
	}
}

/**
 * Reads the backup list again, then the overview of the updates, so the rows and the counts follow a delete.
 * @param client - The query client the screen reads through.
 * @returns A promise that ends once both were read again and the screen was handed what was read.
 */
export async function refreshSQLiteBackups(client: QueryClient): Promise<void> {
	await client.invalidateQueries({ queryKey: sqliteBackupFilesQueryPrefix })
	await client.invalidateQueries({ queryKey: updatesQueryKey })
	await new Promise<void>((resolve) => notifyManager.schedule(resolve))
}

/**
 * Returns the backup files of a SQLite site, the newest first, raising when they cannot be read.
 * @returns The backup files the server lists.
 */
async function fetchSQLiteBackupFiles(): Promise<SQLiteBackupFile[]> {
	const response = await fetch('/api/sqlite-backups')
	if (!response.ok) {
		throw new Error(`loading the backups failed with status ${response.status}`)
	}
	return sqliteBackupListSchema.parse(await response.json()).backups
}

/**
 * Returns the backup files of a SQLite site to a session carrying download_backups, asking nothing for any other.
 * @param sqliteBackups - The SQLite backups the overview counts, null on a PostgreSQL site.
 * @returns The query of the backup files, or undefined when the screen asks nothing.
 */
export function useSQLiteBackupFiles(
	sqliteBackups: SQLiteBackupCount | null,
): UseQueryResult<SQLiteBackupFile[]> | undefined {
	const canDownloadBackups = can(useSession().data, DOWNLOAD_BACKUPS)
	const shouldAskForBackups = canDownloadBackups && sqliteBackups !== null
	const backupFiles = useQuery({
		queryKey: sqliteBackupFilesQueryKey(sqliteBackups),
		queryFn: fetchSQLiteBackupFiles,
		enabled: shouldAskForBackups,
		placeholderData: keepPreviousData,
	})
	return shouldAskForBackups ? backupFiles : undefined
}
