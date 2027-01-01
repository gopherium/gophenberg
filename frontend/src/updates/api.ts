// SPDX-License-Identifier: Apache-2.0

import { UPDATE_CORE, can, useSession } from '@gophenberg/frontend-sdk'
import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'

import { errorText } from '../i18n/errors'

const failureSchema = z.object({
	at: z.string(),
	from: z.string(),
	to: z.string(),
	step: z.string(),
	code: z.string().optional(),
	error: z.string(),
})

const jobSchema = z.object({
	step: z.string(),
	from: z.string(),
	to: z.string(),
	failure: failureSchema.nullable(),
})

const offerSchema = z.object({
	version: z.string(),
	notes: z.string(),
	postgresql: z.number(),
	long_jump: z.boolean(),
	needs_postgresql: z.boolean(),
})

const resultSchema = z.object({
	checked_at: z.string().nullable(),
	offer: offerSchema.nullable(),
	failed_at: z.string().nullable(),
	error: z.string(),
})

const backupsSchema = z.object({
	kept: z.number(),
	limit: z.number(),
	newest: z.string().nullable(),
})

const sqliteBackupCountSchema = z.object({
	update_and_scheduled_count: z.number(),
	limit: z.number(),
	newest_update_or_scheduled_at: z.string().nullable(),
	manual_count: z.number(),
	newest_manual_at: z.string().nullable(),
})

const scheduledBackupFailureSchema = z.object({
	failed_at: z.string(),
	error: z.string(),
})

const overviewSchema = resultSchema.extend({
	running: z.string(),
	running_postgresql: z.number().optional(),
	can_update: z.boolean(),
	cannot_update: z.string().optional(),
	updating: z.boolean().default(false),
	refused: z.array(z.string()),
	job: jobSchema.nullable(),
	backups: backupsSchema,
	sqlite_backups: sqliteBackupCountSchema.nullable().default(null),
	scheduled_backup_failure: scheduledBackupFailureSchema.nullable().default(null),
	next_check: z.string().nullable(),
})

const errorSchema = z.object({
	error: z.string(),
	code: z.string().optional(),
	meta: z.record(z.string(), z.unknown()).optional(),
})

/** What GET /api/updates answers: checks, running version, install, backups, a failed one, last update, if one runs. */
export type UpdatesOverview = z.infer<typeof overviewSchema>

/** The update a check found for this site. */
export type UpdateOffer = z.infer<typeof offerSchema>

/** The last update the install names, with the failure of the last one that stopped before its switch. */
export type UpdateJob = z.infer<typeof jobSchema>

/** What POST /api/updates/check answers: the last good check and the failure of any check since it. */
export type CheckResult = z.infer<typeof resultSchema>

/** How many PostgreSQL dumps the install root keeps, how many it may keep, and when the newest was taken. */
export type BackupCount = z.infer<typeof backupsSchema>

/** How many update and scheduled backups a SQLite site keeps of its limit, and how many database:backup took. */
export type SQLiteBackupCount = z.infer<typeof sqliteBackupCountSchema>

/** When the last scheduled backup of a SQLite site failed, and the error its run gave. */
export type ScheduledBackupFailure = z.infer<typeof scheduledBackupFailureSchema>

/** What an administrator asks of the start of an update: the version to update to, and whether to retry it. */
export interface UpdateStart {
	version: string
	retry: boolean
}

/** The key the overview of the updates is cached under, which the menu, the nag and the Updates screen share. */
export const updatesQueryKey = ['updates']

/**
 * Returns the overview of the updates, raising when it cannot be read.
 * @returns The overview the server answers.
 */
export async function fetchUpdates(): Promise<UpdatesOverview> {
	const response = await fetch('/api/updates')
	if (!response.ok) {
		throw new Error(`loading the updates failed with status ${response.status}`)
	}
	return overviewSchema.parse(await response.json())
}

/**
 * Checks the update site now, raising with the reason the server gave when it refuses.
 * @returns What the check found.
 */
export async function checkForUpdates(): Promise<CheckResult> {
	const response = await fetch('/api/updates/check', { method: 'POST' })
	if (!response.ok) {
		throw await errorFrom(response)
	}
	return resultSchema.parse(await response.json())
}

/**
 * Starts the update an administrator asked for, raising with the reason the server gave when it refuses.
 * @param asked - The version to update to and whether to retry it.
 * @returns The overview the server answers once the update started.
 */
export async function startUpdate(asked: UpdateStart): Promise<UpdatesOverview> {
	const response = await fetch('/api/updates/apply', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(asked),
	})
	if (!response.ok) {
		throw await errorFrom(response)
	}
	return overviewSchema.parse(await response.json())
}

/**
 * Returns the error a rejected request carries, in the reader's language.
 * @param response - The answer the server gave.
 * @returns The error to raise.
 */
export async function errorFrom(response: Response): Promise<Error> {
	const parseResult = errorSchema.safeParse(await response.json().catch(() => null))
	return new Error(parseResult.success ? errorText(parseResult.data) : errorText({ error: '' }))
}

/**
 * Returns the overview of the updates to a session carrying update_core, asking and showing nothing to any other.
 * @returns The overview, or undefined before it arrives and for a session without update_core.
 */
export function useUpdates(): UpdatesOverview | undefined {
	const holds = can(useSession().data, UPDATE_CORE)
	const { data } = useQuery({ queryKey: updatesQueryKey, queryFn: fetchUpdates, enabled: holds })
	return holds ? data : undefined
}

/**
 * Returns the update that waits: the one on offer, unless this site refused its version.
 * @param overview - The overview of the updates, or nothing before it arrives.
 * @returns The offer, or undefined when none waits.
 */
export function waitingOffer(overview: UpdatesOverview | undefined): UpdateOffer | undefined {
	if (!overview?.offer || overview.refused.includes(overview.offer.version)) {
		return undefined
	}
	return overview.offer
}
