// SPDX-License-Identifier: Apache-2.0

import { Link, Text } from '@gophenberg/frontend-sdk'
import { formatNumber } from '@gopherium/gottext'
import { createInterpolateElement } from '@wordpress/element'
import { __, _n, sprintf } from '@wordpress/i18n'
import { Fragment } from 'react'
import type { ReactElement } from 'react'

import type { SQLiteBackupCount } from './api'
import { sqliteBackupAdvice } from './links'
import { dateAndTime } from './words'

/**
 * Returns the sentence counting the update and scheduled backups against their limit, or nothing while none is kept.
 * @param sqliteBackups - The SQLite backups the server counts.
 * @returns The sentence, or null.
 */
function updateAndScheduledSentence(sqliteBackups: SQLiteBackupCount): string | null {
	if (sqliteBackups.newest_update_or_scheduled_at === null) {
		return null
	}
	return sprintf(
		_n(
			'Update and scheduled backups kept: %(count)s of %(limit)s, taken on %(date)s at %(time)s.',
			'Update and scheduled backups kept: %(count)s of %(limit)s, the newest on %(date)s at %(time)s.',
			sqliteBackups.update_and_scheduled_count,
			'gophenberg',
		),
		{
			count: formatNumber(sqliteBackups.update_and_scheduled_count),
			limit: formatNumber(sqliteBackups.limit),
			...dateAndTime(sqliteBackups.newest_update_or_scheduled_at),
		},
	)
}

/**
 * Returns the sentence counting the backups database:backup took, the command in code, or nothing while it took none.
 * @param sqliteBackups - The SQLite backups the server counts.
 * @returns The sentence element, or null.
 */
function manualSentence(sqliteBackups: SQLiteBackupCount): ReactElement | null {
	if (sqliteBackups.newest_manual_at === null) {
		return null
	}
	const sentence = sprintf(
		_n(
			'Backups taken with <code>database:backup</code>: %(count)s, taken on %(date)s at %(time)s. ' +
				'It stays out of the count of update and scheduled backups, and nothing deletes it.',
			'Backups taken with <code>database:backup</code>: %(count)s, the newest on %(date)s at %(time)s. ' +
				'They stay out of the count of update and scheduled backups, and nothing deletes them.',
			sqliteBackups.manual_count,
			'gophenberg',
		),
		{ count: formatNumber(sqliteBackups.manual_count), ...dateAndTime(sqliteBackups.newest_manual_at) } as never,
	)
	return createInterpolateElement(sentence, { code: <code /> })
}

/**
 * Returns the sentence saying to move each backup off the server, its advice linked to the docs on backups of the file.
 * @returns The sentence element.
 */
function offServerSentence(): ReactElement {
	const sentence = __(
		'A copy on the server is a convenience, not a backup, so <docs>move each backup off the server</docs>, ' +
			'then delete it there.',
		'gophenberg',
	)
	return createInterpolateElement(sentence, { docs: <Link href={sqliteBackupAdvice} /> })
}

/**
 * Renders the SQLite backups a site keeps, the manual ones apart, and the advice to move them off the server.
 * @param props - The SQLite backups the server counts, null on a PostgreSQL site.
 * @returns The line element, or null while the site keeps no SQLite backup.
 */
export function SQLiteBackupsLine({ sqliteBackups }: { sqliteBackups: SQLiteBackupCount | null }) {
	if (sqliteBackups === null) {
		return null
	}
	const backupCountSentences = [updateAndScheduledSentence(sqliteBackups), manualSentence(sqliteBackups)].filter(
		(sentence) => sentence !== null,
	)
	if (backupCountSentences.length === 0) {
		return null
	}
	return (
		<Text render={<p />}>
			{backupCountSentences.map((sentence, index) => (
				<Fragment key={index}>
					{sentence}{' '}
				</Fragment>
			))}
			{offServerSentence()}
		</Text>
	)
}
