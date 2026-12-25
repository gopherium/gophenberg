// SPDX-License-Identifier: Apache-2.0

import { UPDATE_CORE } from '@gophenberg/frontend-sdk'
import { defaultUser } from '@gopherium/react-auth/testing'
import { screen, waitFor } from '@testing-library/react'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeAll, expect, onTestFinished, test } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import { renderAt } from './render'
import { declarations } from './stylesheet'
import {
	backupFileList,
	serveBackupFiles,
	serveUpdates,
	shortOfSpaceFailure,
	sqliteOverviewWithFailedScheduledBackup,
	sqliteOverviewWithFailedScheduledBackupAndNoBackup,
	sqliteUpToDate,
} from './updatesOverview'

/** The notice naming when the scheduled backup of shortOfSpaceFailure failed, and when the notice goes. */
const FAILURE_NOTICE =
	'Scheduled backup failed on 07/12/2026 at 03:15. ' +
	'This notice will disappear once the scheduled backup runs without an error.'

/** The words that open the notice in English. */
const NOTICE_OPENING = /Scheduled backup failed/

/** The heading and the notice in each language the admin ships, as the fuzzy drafts write them. */
const TRANSLATED_FAILURE_WORDS = {
	'es-ES': {
		heading: 'Copias de seguridad',
		notice:
			'La copia de seguridad programada falló el 07/12/2026 a las 03:15. ' +
			'Este aviso desaparecerá cuando la copia de seguridad programada se ejecute sin errores.',
	},
	'fr-FR': {
		heading: 'Sauvegardes',
		notice:
			'La sauvegarde programmée a échoué le 07/12/2026 à 03:15. ' +
			"Cette notification disparaîtra dès que la sauvegarde programmée s'exécutera sans erreur.",
	},
}

beforeAll(async () => {
	await import('../updates/UpdatesScreen')
}, 120000)

/**
 * Opens the Updates screen on a site answering the given overview, its backups folder holding the given files.
 * @param overview - What GET /api/updates answers.
 * @param backups - The backup files GET /api/sqlite-backups answers.
 */
async function openUpdates(overview: object, backups: object[] = backupFileList) {
	serveBackupFiles(backups)
	serveUpdates(overview)
	renderAt('/update-core')
	await screen.findByRole('heading', { level: 2, name: 'Gophenberg Updates' })
}

test('says when the scheduled backup failed and that the notice goes once it runs without an error', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackup)

	const notice = await screen.findByText(FAILURE_NOTICE)

	expect(notice.tagName).toBe('P')
	expect(notice).toBeVisible()
})

test('puts the error the server gave in code, in a paragraph of its own under the notice', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackup)

	const errorElement = await screen.findByText(shortOfSpaceFailure.error)
	const errorParagraph = errorElement.parentElement

	expect(errorElement.tagName).toBe('CODE')
	expect(errorParagraph?.tagName).toBe('P')
	expect(errorParagraph?.textContent).toBe(shortOfSpaceFailure.error)
	expect(errorParagraph?.previousElementSibling).toBe(screen.getByText(FAILURE_NOTICE))
})

test('shows the failure under the count of the backups and above their table', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackup)

	const table = await screen.findByRole('region', { name: 'Backups' })
	const countParagraph = screen.getByText(/^Update and scheduled backups kept: 3 of 3/)
	const notice = screen.getByText(FAILURE_NOTICE)

	expect(countParagraph.compareDocumentPosition(notice) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(notice.compareDocumentPosition(table) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test('shows the Backups heading and the failure alone while the backups folder holds no backup', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackupAndNoBackup, [])

	const notice = await screen.findByText(FAILURE_NOTICE)
	const heading = screen.getByRole('heading', { level: 3, name: 'Backups' })

	expect(heading.compareDocumentPosition(notice) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(screen.getByText(shortOfSpaceFailure.error)).toBeVisible()
	expect(screen.queryByText(/backups kept|A copy on the server/)).toBeNull()
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
	expect(screen.queryByText('Loading the backups.')).toBeNull()
})

test('tints the failure with the caution colour while a backup is kept', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackup)

	const notice = await screen.findByText(FAILURE_NOTICE)

	expect(notice.parentElement).toHaveClass('gophenberg-updates__backup-failure')
	expect(notice.parentElement).not.toHaveClass('gophenberg-updates__backup-failure--with-no-backup')
	expect(declarations('.gophenberg-updates__backup-failure')).toMatchObject({
		padding: expect.stringMatching(/^var\(--wpds-dimension-padding-md[,)].* var\(--wpds-dimension-padding-lg[,)]/),
		'border-radius': expect.stringMatching(/^var\(--wpds-border-radius-lg[,)]/),
		'background-color': expect.stringMatching(/^var\(--wpds-color-background-surface-caution-weak[,)]/),
	})
})

test('breaks a path too long for one line of the failure, so a phone shows the whole error', () => {
	expect(declarations('.gophenberg-updates__backup-failure')).toMatchObject({ 'overflow-wrap': 'anywhere' })
})

test('tints the failure with the warning colour while no backup is kept', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackupAndNoBackup, [])

	const notice = await screen.findByText(FAILURE_NOTICE)

	expect(notice.parentElement).toHaveClass(
		'gophenberg-updates__backup-failure',
		'gophenberg-updates__backup-failure--with-no-backup',
	)
	expect(declarations('.gophenberg-updates__backup-failure--with-no-backup')).toEqual({
		'background-color': expect.stringMatching(/^var\(--wpds-color-background-surface-warning-weak[,)]/),
	})
})

test('says nothing of a failure once the scheduled backup ran without an error', async () => {
	await openUpdates(sqliteUpToDate)

	expect(await screen.findByRole('region', { name: 'Backups' })).toBeVisible()
	expect(screen.queryByText(NOTICE_OPENING)).toBeNull()
})

test('reads an overview with no scheduled_backup_failure, as an older server answers it, as no failure', async () => {
	const { scheduled_backup_failure: _scheduledBackupFailure, ...overviewOfOlderServer } = sqliteUpToDate
	await openUpdates(overviewOfOlderServer)

	expect(await screen.findByRole('region', { name: 'Backups' })).toBeVisible()
	expect(screen.queryByText(NOTICE_OPENING)).toBeNull()
})

test.each(['es-ES', 'fr-FR'] as const)(
	'names the failure in %s with no English left but the error the server gave',
	async (locale) => {
		setLocaleData(await catalogFor(locale), 'gophenberg')
		onTestFinished(() => resetLocaleData({}, 'gophenberg'))
		const { heading: translatedHeading, notice: translatedNotice } = TRANSLATED_FAILURE_WORDS[locale]
		serveBackupFiles([])
		serveUpdates(sqliteOverviewWithFailedScheduledBackupAndNoBackup)
		renderAt('/update-core')

		const heading = await screen.findByRole('heading', { level: 3, name: translatedHeading })

		expect(heading.parentElement?.textContent).toBe(translatedHeading + translatedNotice + shortOfSpaceFailure.error)
	},
)

test('shows a role carrying update_core alone the failure and no table', async () => {
	serveUpdates(sqliteOverviewWithFailedScheduledBackup)
	const client = renderAt('/update-core', { ...defaultUser, role: 'maintainer', capabilities: [UPDATE_CORE] })

	expect(await screen.findByText(FAILURE_NOTICE)).toBeVisible()
	expect(screen.getByText(shortOfSpaceFailure.error)).toBeVisible()
	await waitFor(() => expect(client.isFetching()).toBe(0))
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
})

test('leaves the failure out of every live region, so a page load stays quiet', async () => {
	await openUpdates(sqliteOverviewWithFailedScheduledBackup)

	const notice = await screen.findByText(FAILURE_NOTICE)

	expect(notice.closest('[role="alert"], [role="status"], [aria-live]')).toBeNull()
})
