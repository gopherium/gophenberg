// SPDX-License-Identifier: Apache-2.0

import { screen, within } from '@testing-library/react'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeAll, expect, onTestFinished, test } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import type { SQLiteBackupCount } from '../updates/api'
import { renderAt } from './render'
import { serveUpdates, sqlitePatchWaiting, sqliteUpToDate, upToDate } from './updatesOverview'

/** The sentence counting the update and scheduled backups that sqliteUpToDate answers. */
const UPDATE_AND_SCHEDULED_SENTENCE = 'Update and scheduled backups kept: 3 of 3, the newest on 06/12/2026 at 03:15.'

/** The sentence counting the backups database:backup took that sqliteUpToDate answers. */
const MANUAL_SENTENCE =
	'Backups taken with database:backup: 2, the newest on 06/12/2026 at 10:15. ' +
	'They stay out of the count of update and scheduled backups, and nothing deletes them.'

/** The sentence saying to move each backup off the server. */
const OFF_SERVER_SENTENCE =
	'A copy on the server is a convenience, not a backup, so move each backup off the server, then delete it there.'

/** The English words that open each sentence on SQLite backups. */
const ENGLISH_SENTENCE_OPENINGS = /Update and scheduled backups|Backups taken with|A copy on the server/

/** The part of the documentation on the backups of a SQLite file. */
const SQLITE_BACKUP_ADVICE = 'https://docs.gophenberg.org/self-hosting/configuration/#backups-of-the-file'

beforeAll(async () => {
	await import('../updates/UpdatesScreen')
}, 120000)

/**
 * Returns the paragraph of the screen that reads exactly the given words.
 * @param words - The whole text of the paragraph.
 * @returns The paragraph element.
 */
function paragraph(words: string): Promise<HTMLElement> {
	return screen.findByText((_content, element) => element?.tagName === 'P' && element.textContent === words)
}

/**
 * Returns the paragraph of the screen whose text holds the given words.
 * @param words - A part of the text of the paragraph.
 * @returns The paragraph element.
 */
function paragraphHolding(words: string): Promise<HTMLElement> {
	return screen.findByText((_content, element) => element?.tagName === 'P' && element.textContent.includes(words))
}

/**
 * Opens the Updates screen on a site answering the given overview.
 * @param overview - What GET /api/updates answers.
 */
async function openUpdates(overview: object) {
	serveUpdates(overview)
	renderAt('/update-core')
	await screen.findByRole('heading', { level: 2, name: 'Gophenberg Updates' })
}

/**
 * Returns the overview of a SQLite site whose backup count differs from the one sqliteUpToDate answers.
 * @param sqliteBackupOverrides - The fields of the SQLite backup count that differ.
 * @returns The overview.
 */
function sqliteOverviewCounting(sqliteBackupOverrides: Partial<SQLiteBackupCount>) {
	return { ...sqliteUpToDate, sqlite_backups: { ...sqliteUpToDate.sqlite_backups, ...sqliteBackupOverrides } }
}

test('counts the update and scheduled backups of a SQLite site against its own limit', async () => {
	await openUpdates(sqliteUpToDate)

	expect(await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE)).toBeInTheDocument()
})

test('names when the one update or scheduled backup kept was taken', async () => {
	await openUpdates(sqliteOverviewCounting({ update_and_scheduled_count: 1 }))

	expect(
		await paragraphHolding('Update and scheduled backups kept: 1 of 3, taken on 06/12/2026 at 03:15.'),
	).toBeInTheDocument()
})

test('counts the backups database:backup took apart, with the command in code', async () => {
	await openUpdates(sqliteUpToDate)

	const line = await paragraphHolding(MANUAL_SENTENCE)

	expect(line).toHaveTextContent(UPDATE_AND_SCHEDULED_SENTENCE)
	expect(within(line).getByText('database:backup').tagName).toBe('CODE')
})

test('names when the one backup database:backup took was taken', async () => {
	await openUpdates(sqliteOverviewCounting({ manual_count: 1 }))

	expect(
		await paragraphHolding(
			'Backups taken with database:backup: 1, taken on 06/12/2026 at 10:15. ' +
				'It stays out of the count of update and scheduled backups, and nothing deletes it.',
		),
	).toBeInTheDocument()
})

test('groups the thousands of each count and of the limit in the site format', async () => {
	await openUpdates(sqliteOverviewCounting({ update_and_scheduled_count: 1234, limit: 5678, manual_count: 9012 }))

	const line = await paragraphHolding('Update and scheduled backups kept: 1.234 of 5.678, the newest on')

	expect(line).toHaveTextContent('Backups taken with database:backup: 9.012, the newest on')
})

test('names only the backups database:backup took while no update or scheduled backup is kept', async () => {
	await openUpdates(sqliteOverviewCounting({ update_and_scheduled_count: 0, newest_update_or_scheduled_at: null }))

	expect(await paragraph(`${MANUAL_SENTENCE} ${OFF_SERVER_SENTENCE}`)).toBeInTheDocument()
})

test('shows the kept sentence alone while database:backup took none', async () => {
	await openUpdates(sqliteOverviewCounting({ manual_count: 0, newest_manual_at: null }))

	expect(await paragraph(`${UPDATE_AND_SCHEDULED_SENTENCE} ${OFF_SERVER_SENTENCE}`)).toBeInTheDocument()
})

test('draws the SQLite backups under the steps by hand while an update waits', async () => {
	await openUpdates(sqlitePatchWaiting)

	const stepsByHandLine = await paragraph(
		'Follow the steps on the Updating Gophenberg documentation page to update by hand.',
	)
	const sqliteBackupsLine = await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE)

	expect(stepsByHandLine.compareDocumentPosition(sqliteBackupsLine) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test('draws the SQLite backups under the dump count while the install root still keeps dumps', async () => {
	await openUpdates({ ...sqliteUpToDate, backups: upToDate.backups })

	const dumpCountLine = await paragraph('Backups kept: 2 of 3, the newest on 21/10/2026 at 14:02.')
	const sqliteBackupsLine = await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE)

	expect(dumpCountLine.compareDocumentPosition(sqliteBackupsLine) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test('says a copy on the server is no backup and links the backups of the file', async () => {
	await openUpdates(sqliteUpToDate)

	const line = await paragraph(`${UPDATE_AND_SCHEDULED_SENTENCE} ${MANUAL_SENTENCE} ${OFF_SERVER_SENTENCE}`)

	expect(within(line).getByRole('link', { name: 'move each backup off the server' })).toHaveAttribute(
		'href',
		SQLITE_BACKUP_ADVICE,
	)
})

test('says nothing of SQLite backups while a SQLite site keeps none', async () => {
	await openUpdates(
		sqliteOverviewCounting({
			update_and_scheduled_count: 0,
			newest_update_or_scheduled_at: null,
			manual_count: 0,
			newest_manual_at: null,
		}),
	)

	await screen.findByRole('heading', { level: 3, name: 'You have the latest version of Gophenberg.' })

	expect(screen.queryByText(ENGLISH_SENTENCE_OPENINGS)).toBeNull()
})

test(
	'reads an overview with no sqlite_backups, as an older server answers it, like one from a PostgreSQL site',
	async () => {
		const { sqlite_backups: _sqliteBackups, ...overviewWithoutSQLiteBackups } = upToDate
		await openUpdates(overviewWithoutSQLiteBackups)

		expect(await paragraph('Backups kept: 2 of 3, the newest on 21/10/2026 at 14:02.')).toBeInTheDocument()
		expect(screen.queryByText(ENGLISH_SENTENCE_OPENINGS)).toBeNull()
	},
)

test.each(['es-ES', 'fr-FR'])(
	'counts the SQLite backups with no English left and the command in code in %s',
	async (locale) => {
		setLocaleData(await catalogFor(locale), 'gophenberg')
		onTestFinished(() => resetLocaleData({}, 'gophenberg'))
		serveUpdates(sqliteUpToDate)
		renderAt('/update-core')

		const commandElement = await screen.findByText('database:backup')
		const line = commandElement.closest('p') as HTMLElement

		expect(commandElement.tagName).toBe('CODE')
		expect(line).toHaveTextContent(/3 \S+ 3, .+ 06\/12\/2026 .+ 03:15\. .+: 2, .+ 06\/12\/2026 .+ 10:15\./)
		expect(line).not.toHaveTextContent(ENGLISH_SENTENCE_OPENINGS)
		expect(within(line).getByRole('link')).toHaveAttribute('href', SQLITE_BACKUP_ADVICE)
	},
)

test('says nothing of SQLite backups on a PostgreSQL site', async () => {
	await openUpdates(upToDate)

	await paragraph('Backups kept: 2 of 3, the newest on 21/10/2026 at 14:02.')

	expect(screen.queryByText(ENGLISH_SENTENCE_OPENINGS)).toBeNull()
})
