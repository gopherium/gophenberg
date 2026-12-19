// SPDX-License-Identifier: Apache-2.0

import { UPDATE_CORE } from '@gophenberg/frontend-sdk'
import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { defaultUser } from '@gopherium/react-auth/testing'
import { render, screen, waitFor, within } from '@testing-library/react'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { ButtonLink } from '@wordpress/ui'
import type { ButtonLinkProps } from '@wordpress/ui'
import { beforeAll, expect, onTestFinished, test } from 'vitest'

import { catalogFor } from '../i18n/catalog'
import { updatesQueryKey } from '../updates/api'
import { gate } from './gate'
import { renderAt } from './render'
import { declarations } from './stylesheet'
import { cellBoxes } from './tableCells'
import { backupFileList, serveBackupFiles, serveUpdates, sqliteUpToDate, upToDate } from './updatesOverview'

/**
 * Returns the classes a design system button link draws at the given variant and size.
 * @param variant - The button link variant to sample.
 * @param size - The button link size to sample.
 * @returns The class names, in order.
 */
function buttonLinkClasses(variant: ButtonLinkProps['variant'], size: ButtonLinkProps['size']): string[] {
	const { container, unmount } = render(
		<ButtonLink variant={variant} size={size} href="/">
			probe
		</ButtonLink>,
	)
	const classes = [...(container.firstElementChild as Element).classList]
	unmount()
	return classes
}

/** The sentence counting the update and scheduled backups that sqliteUpToDate answers. */
const UPDATE_AND_SCHEDULED_SENTENCE = 'Update and scheduled backups kept: 3 of 3, the newest on 06/12/2026 at 03:15.'

/** The words of the Backups section in each language the admin ships, as the fuzzy drafts write them. */
const TRANSLATED_SCREEN_WORDS = {
	'es-ES': {
		heading: 'Copias de seguridad',
		loadingLabel: 'Cargando las copias de seguridad.',
		failureNotice: 'No se han podido leer las copias de seguridad.',
		downloadLabel: 'Descargar archivo',
		downloadName: (backupName: string) => `Descargar «${backupName}»`,
	},
	'fr-FR': {
		heading: 'Sauvegardes',
		loadingLabel: 'Chargement des sauvegardes.',
		failureNotice: "Les sauvegardes n'ont pas pu être lues.",
		downloadLabel: 'Télécharger le fichier',
		downloadName: (backupName: string) => `Télécharger « ${backupName} »`,
	},
}

/** A backup database:backup took after every backup of backupFileList. */
const newerManualBackup = {
	name: '0.20.0-20261207T101500Z-manual.sqlite',
	taken_at: '2026-12-07T10:15:00Z',
	filesize: 19400000,
}

/** The overview of a SQLite site whose backups folder holds no backup. */
const sqliteWithoutBackups = {
	...sqliteUpToDate,
	sqlite_backups: {
		update_and_scheduled_count: 0,
		limit: 3,
		newest_update_or_scheduled_at: null,
		manual_count: 0,
		newest_manual_at: null,
	},
}

beforeAll(async () => {
	await import('../updates/UpdatesScreen')
}, 120000)

/** Answers GET /api/sqlite-backups as a server that could not read its backups folder does. */
function serveBackupListFailure() {
	server.use(
		http.get('/api/sqlite-backups', () =>
			HttpResponse.json({ error: 'internal error', code: 'internal' }, { status: 500 }),
		),
	)
}

/**
 * Answers GET /api/sqlite-backups with backupFileList and counts each request it answers.
 * @returns The count of the requests so far.
 */
function countBackupListRequests(): { count: number } {
	const backupListRequests = { count: 0 }
	server.use(
		http.get('/api/sqlite-backups', () => {
			backupListRequests.count += 1
			return HttpResponse.json({ backups: backupFileList })
		}),
	)
	return backupListRequests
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
 * @returns The query client the screen renders with.
 */
async function openUpdates(overview: object) {
	serveUpdates(overview)
	const client = renderAt('/update-core')
	await screen.findByRole('heading', { level: 2, name: 'Gophenberg Updates' })
	return client
}

/**
 * Returns the text of each cell of a table row.
 * @param row - The table row.
 * @returns The text of its cells, in order.
 */
function cellTexts(row: HTMLElement): string[] {
	return [...(row as HTMLTableRowElement).cells].map((cell) => cell.textContent)
}

/**
 * Returns the rows of the backups table once it shows, its header row first.
 * @returns The rows.
 */
async function backupTableRows(): Promise<HTMLElement[]> {
	const table = await screen.findByRole('region', { name: 'Backups' })
	return within(table).getAllByRole('row')
}

test('lists the backups of a SQLite site, the newest first, with the date and size of each', async () => {
	serveBackupFiles(backupFileList)
	await openUpdates(sqliteUpToDate)

	const [headerRow, ...backupRows] = await backupTableRows()

	expect(cellTexts(headerRow)).toEqual(['File name', 'Date', 'File size', 'Actions'])
	expect(backupRows.map((row) => cellTexts(row).slice(0, 3))).toEqual([
		['0.20.0-20261206T101500Z-manual.sqlite', 'Dec 6, 2026 10:15 am', '18,4 MB'],
		['0.20.0-20261206T031500Z-scheduled-0123456789abcdef.sqlite', 'Dec 6, 2026 3:15 am', '18,2 MB'],
		['0.19.0-20261201T091500Z-update.sqlite', 'Dec 1, 2026 9:15 am', '17,9 MB'],
	])
	for (const row of backupRows) {
		expect((row as HTMLTableRowElement).cells[0]).toHaveClass('godmin-table__title')
	}
})

test('keeps the date and the file size of a backup on one line, and their headers too', async () => {
	serveBackupFiles(backupFileList)
	await openUpdates(sqliteUpToDate)

	const [headerRow, backupRow] = await backupTableRows()
	const [, dateBox, sizeBox] = cellBoxes(backupRow)

	expect(within(headerRow).getByRole('columnheader', { name: 'Date' })).toHaveClass('gophenberg-updates__backup-date')
	expect(dateBox).toHaveClass('gophenberg-updates__backup-date')
	expect(within(headerRow).getByRole('columnheader', { name: 'File size' })).toHaveClass(
		'gophenberg-updates__backup-size',
	)
	expect(sizeBox).toHaveClass('gophenberg-updates__backup-size')
	expect(declarations('.gophenberg-updates__backup-date,\n.gophenberg-updates__backup-size')).toEqual({
		'white-space': 'nowrap',
	})
})

test('says the backups are loading while their list is on its way', async () => {
	server.use(http.get('/api/sqlite-backups', () => new Promise(() => {})))
	await openUpdates(sqliteUpToDate)

	const status = await screen.findByText('Loading the backups.')

	expect(status.closest('.godmin-loading-screen')).not.toBeNull()
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
})

test('gives each backup a link that downloads it, named for its file', async () => {
	serveBackupFiles(backupFileList)
	await openUpdates(sqliteUpToDate)

	const [, ...backupRows] = await backupTableRows()

	expect(backupRows).toHaveLength(backupFileList.length)
	backupRows.forEach((row, index) => {
		const backupName = backupFileList[index].name
		const link = within(row).getByRole('link', { name: `Download "${backupName}"` })
		expect(link).toHaveTextContent('Download file')
		expect(link).toHaveAttribute('href', `/api/sqlite-backups/${backupName}`)
		expect(link).toHaveAttribute('download')
	})
})

test('draws each download link as an outline compact button', async () => {
	serveBackupFiles(backupFileList)
	await openUpdates(sqliteUpToDate)

	const [, ...backupRows] = await backupTableRows()

	for (const row of backupRows) {
		expect([...within(row).getByRole('link').classList]).toEqual(buttonLinkClasses('outline', 'compact'))
	}
})

test('gives each download link none of the attributes of a button', async () => {
	serveBackupFiles(backupFileList)
	await openUpdates(sqliteUpToDate)

	const [, ...backupRows] = await backupTableRows()

	for (const row of backupRows) {
		const link = within(row).getByRole('link')
		expect(link).not.toHaveAttribute('type')
		expect(link).not.toHaveAttribute('aria-disabled')
	}
})

test('heads the backups part Backups, with the paragraph and then the table under it', async () => {
	serveBackupFiles(backupFileList)
	await openUpdates(sqliteUpToDate)

	const table = await screen.findByRole('region', { name: 'Backups' })
	const heading = screen.getByRole('heading', { level: 3, name: 'Backups' })
	const statusHeading = screen.getByRole('heading', { level: 3, name: 'You have the latest version of Gophenberg.' })
	const countParagraph = await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE)

	expect(statusHeading.compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(heading.compareDocumentPosition(countParagraph) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
	expect(countParagraph.compareDocumentPosition(table) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test('shows no section while the backups folder holds none', async () => {
	await openUpdates(sqliteWithoutBackups)

	await screen.findByRole('heading', { level: 3, name: 'You have the latest version of Gophenberg.' })

	expect(screen.queryByRole('heading', { name: 'Backups' })).toBeNull()
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
	expect(screen.queryByText('Loading the backups.')).toBeNull()
})

test('says the backups could not be read and keeps the rest of the screen', async () => {
	serveBackupListFailure()
	await openUpdates(sqliteUpToDate)

	expect(await screen.findByText('The backups could not be read.')).toBeInTheDocument()
	expect(screen.getByRole('heading', { level: 3, name: 'You have the latest version of Gophenberg.' })).toBeVisible()
	expect(screen.getByRole('heading', { level: 3, name: 'Backups' })).toBeVisible()
	expect(await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE)).toBeVisible()
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
	expect(screen.queryByText('Loading the backups.')).toBeNull()
})

test('reads the list again when the overview counts another backup', async () => {
	serveBackupFiles(backupFileList)
	const client = await openUpdates(sqliteUpToDate)
	await screen.findByRole('link', { name: `Download "${backupFileList[0].name}"` })
	const newerListGate = gate()
	server.use(
		http.get('/api/sqlite-backups', async () => {
			await newerListGate.held
			return HttpResponse.json({ backups: [newerManualBackup, ...backupFileList] })
		}),
	)
	serveUpdates({
		...sqliteUpToDate,
		sqlite_backups: { ...sqliteUpToDate.sqlite_backups, manual_count: 3, newest_manual_at: newerManualBackup.taken_at },
	})

	await client.invalidateQueries({ queryKey: updatesQueryKey })
	await paragraphHolding('Backups taken with database:backup: 3, the newest on 07/12/2026 at 10:15.')

	expect(screen.getByRole('link', { name: `Download "${backupFileList[0].name}"` })).toBeVisible()
	expect(screen.queryByText('Loading the backups.')).toBeNull()
	newerListGate.release()
	expect(await screen.findByRole('link', { name: `Download "${newerManualBackup.name}"` })).toBeVisible()
})

test.each(['es-ES', 'fr-FR'] as const)('names the list and its links in %s', async (locale) => {
	setLocaleData(await catalogFor(locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	const words = TRANSLATED_SCREEN_WORDS[locale]
	const listGate = gate()
	server.use(
		http.get('/api/sqlite-backups', async () => {
			await listGate.held
			return HttpResponse.json({ backups: backupFileList })
		}),
	)
	serveUpdates(sqliteUpToDate)
	const client = renderAt('/update-core')

	expect(await screen.findByRole('heading', { level: 3, name: words.heading })).toBeVisible()
	expect(await screen.findByText(words.loadingLabel)).toBeInTheDocument()
	listGate.release()
	const link = await screen.findByRole('link', { name: words.downloadName(backupFileList[0].name) })
	expect(link).toHaveTextContent(words.downloadLabel)
	expect(screen.getByRole('region', { name: words.heading })).toBeVisible()

	serveBackupListFailure()
	serveUpdates({ ...sqliteUpToDate, sqlite_backups: { ...sqliteUpToDate.sqlite_backups, manual_count: 3 } })
	await client.invalidateQueries({ queryKey: updatesQueryKey })
	expect(await screen.findByText(words.failureNotice)).toBeVisible()
})

test(
	'shows a role carrying update_core alone the heading and the paragraph, no table, and asks nothing for it',
	async () => {
		const backupListRequests = countBackupListRequests()
		serveUpdates(sqliteUpToDate)
		const client = renderAt('/update-core', { ...defaultUser, role: 'maintainer', capabilities: [UPDATE_CORE] })

		expect(await screen.findByRole('heading', { level: 3, name: 'Backups' })).toBeVisible()
		expect(await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE)).toBeVisible()
		await waitFor(() => expect(client.isFetching()).toBe(0))
		expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
		expect(screen.queryByText('Loading the backups.')).toBeNull()
		expect(backupListRequests.count).toBe(0)
	},
)

test('asks nothing and shows no section on a PostgreSQL site', async () => {
	const backupListRequests = countBackupListRequests()
	const client = await openUpdates(upToDate)

	await paragraphHolding('Backups kept: 2 of 3, the newest on 21/10/2026 at 14:02.')
	await waitFor(() => expect(client.isFetching()).toBe(0))

	expect(screen.queryByRole('heading', { name: 'Backups' })).toBeNull()
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
	expect(backupListRequests.count).toBe(0)
})
