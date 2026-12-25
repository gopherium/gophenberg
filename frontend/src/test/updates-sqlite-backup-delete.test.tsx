// SPDX-License-Identifier: Apache-2.0

import { DOWNLOAD_BACKUPS, UPDATE_CORE } from '@gophenberg/frontend-sdk'
import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { buttonClasses } from '@gopherium/godmin/testing'
import type { User } from '@gopherium/react-auth'
import { defaultUser } from '@gopherium/react-auth/testing'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { beforeAll, expect, onTestFinished, test, vi } from 'vitest'

import { AdminHost } from '../AdminHost'
import { catalogFor } from '../i18n/catalog'
import { gate } from './gate'
import { adminUser, renderAt, renderWithRouterAt } from './render'
import { siteSettings } from './siteSettings'
import { findToast, waitBusy } from './typeFixtures'
import {
	backupFileList,
	serveBackupFiles,
	serveUpdates,
	shortOfSpaceFailure,
	sqliteOverviewWithFailedScheduledBackupAndNoBackup,
	sqliteUpToDate,
} from './updatesOverview'

/** The backup the confirm tests delete, the update backup on the last row of backupFileList. */
const updateKindBackup = backupFileList[2]

/** The overview of the SQLite site once its update backup is gone, counting one update or scheduled backup fewer. */
const sqliteWithoutUpdateBackup = {
	...sqliteUpToDate,
	sqlite_backups: { ...sqliteUpToDate.sqlite_backups, update_and_scheduled_count: 2 },
}

/** The overview of the SQLite site while its backups folder holds its update backup alone. */
const sqliteWithUpdateKindBackupAlone = {
	...sqliteUpToDate,
	sqlite_backups: {
		update_and_scheduled_count: 1,
		limit: 3,
		newest_update_or_scheduled_at: updateKindBackup.taken_at,
		manual_count: 0,
		newest_manual_at: null,
	},
}

/** The overview of the SQLite site once its backups folder holds no backup. */
const sqliteWithoutBackups = {
	...sqliteWithUpdateKindBackupAlone,
	sqlite_backups: {
		...sqliteWithUpdateKindBackupAlone.sqlite_backups,
		update_and_scheduled_count: 0,
		newest_update_or_scheduled_at: null,
	},
}

/** The sentence counting the update and scheduled backups that sqliteWithoutUpdateBackup answers. */
const UPDATE_AND_SCHEDULED_SENTENCE_AFTER_DELETE =
	'Update and scheduled backups kept: 2 of 3, the newest on 06/12/2026 at 03:15.'

/** The words the admin gives the code internal, which a failed unlink answers. */
const INTERNAL_WORDS =
	'Something went wrong inside Gophenberg. Try again in a moment, and tell whoever looks after your site if it keeps '
	+ 'happening.'

/** The words the admin gives the code sqlite_backup_not_found, which a delete of a backup already gone answers. */
const NOT_FOUND_WORDS = 'This backup is no longer on the server, so there is nothing to delete.'

/** WordPress's words for a dialog write the server never answered within the time limit. */
const TIME_OUT_WORDS = 'Could not get a valid response from the server.'

/** A dialog time limit in milliseconds, far longer than an answered delete and far shorter than a test. */
const SHORT_LIMIT = 500

/** The words of the delete in each language the admin ships, as the fuzzy drafts and the reused messages write them. */
const TRANSLATED_DELETE_WORDS = {
	'es-ES': {
		deleteName: (backupName: string) => `Borrar «${backupName}»`,
		deleteLabel: 'Borrar',
		title: (backupName: string) => `¿Borrar «${backupName}» del servidor?`,
		description:
			'La copia de seguridad se borrará del servidor permanentemente. '
			+ 'La copia que hayas descargado se queda donde la guardaste. Esta acción no se puede deshacer.',
		buttons: ['Cancelar', 'Borrar permanentemente'],
		notFoundToast:
			'No se ha podido borrar la copia de seguridad. '
			+ 'Esta copia de seguridad ya no está en el servidor, así que no hay nada que borrar.',
		deleteToast: 'Copia de seguridad borrada permanentemente.',
	},
	'fr-FR': {
		deleteName: (backupName: string) => `Supprimer « ${backupName} »`,
		deleteLabel: 'Supprimer',
		title: (backupName: string) => `Supprimer « ${backupName} » du serveur ?`,
		description:
			'La sauvegarde est supprimée définitivement du serveur. '
			+ "La copie que vous avez téléchargée reste là où vous l'avez enregistrée. Cette action est irréversible.",
		buttons: ['Annuler', 'Supprimer définitivement'],
		notFoundToast:
			'Impossible de supprimer la sauvegarde. '
			+ "Cette sauvegarde n'est plus sur le serveur, il n'y a donc rien à supprimer.",
		deleteToast: 'Sauvegarde supprimée définitivement.',
	},
}

beforeAll(async () => {
	await import('../updates/UpdatesScreen')
}, 120000)

/**
 * Renders the Updates screen of the SQLite site that sqliteUpToDate counts, its folder holding backupFileList.
 * @param user - The signed in account, an administrator unless a test names another.
 */
function renderSQLiteUpdates(user: User = adminUser) {
	serveBackupFiles(backupFileList)
	serveUpdates(sqliteUpToDate)
	renderAt('/update-core', user)
}

/**
 * Opens the Updates screen of the SQLite site that sqliteUpToDate counts, its folder holding backupFileList.
 * @returns The rows of the backups table once they show, the header row left out.
 */
async function openBackupRows(): Promise<HTMLElement[]> {
	renderSQLiteUpdates()
	const table = await screen.findByRole('region', { name: 'Backups' })
	return within(table).getAllByRole('row').slice(1)
}

/**
 * Answers every request to the address of one backup with a status and a body, as the server answers its DELETE, and
 * records each request it answers.
 * @param status - The status to answer.
 * @param body - The JSON body to answer, none for a 204.
 * @param answerGate - The gate each answer waits on, open unless a test holds it.
 * @returns The method and the path of each request so far.
 */
function serveBackupDelete(status = 204, body?: object, answerGate = Promise.resolve()): string[] {
	const backupRequests: string[] = []
	server.use(
		http.all('/api/sqlite-backups/:name', async ({ request }) => {
			backupRequests.push(`${request.method} ${new URL(request.url).pathname}`)
			await answerGate
			return body === undefined ? new HttpResponse(null, { status }) : HttpResponse.json(body, { status })
		}),
	)
	return backupRequests
}

/** Answers the list and the overview as the server does once the update backup is gone from the backups folder. */
function serveBackupsWithoutUpdateBackup() {
	serveBackupFiles(backupFileList.filter((file) => file.name !== updateKindBackup.name))
	serveUpdates(sqliteWithoutUpdateBackup)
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
 * Returns the Delete button of a backup.
 * @param backupName - The name of the backup.
 * @returns The button.
 */
function deleteButtonOf(backupName: string): HTMLElement {
	return screen.getByRole('button', { name: `Delete "${backupName}"` })
}

/** Waits until the confirm has left the page, hidden copies included, so the close it hands the table has run. */
async function waitForConfirmToLeave() {
	await waitFor(() => expect(screen.queryByRole('alertdialog', { hidden: true })).toBeNull())
}

/**
 * Clicks the Delete button of a backup the table shows and returns the confirm it opens.
 * @param backupName - The name of the backup to delete.
 * @returns The confirm dialog.
 */
async function openDeleteConfirm(backupName: string): Promise<HTMLElement> {
	await userEvent.click(deleteButtonOf(backupName))
	return screen.findByRole('alertdialog')
}

/**
 * Opens the confirm deleting the update backup inside the admin host, which stops its write at SHORT_LIMIT.
 * @returns The confirm dialog.
 */
async function openDeleteConfirmUnderShortLimit(): Promise<HTMLElement> {
	server.use(
		http.get('/api/settings', () =>
			HttpResponse.json({ ...siteSettings, dialog_write_timeout_milliseconds: SHORT_LIMIT }),
		),
	)
	serveBackupFiles(backupFileList)
	serveUpdates(sqliteUpToDate)
	renderWithRouterAt('/update-core', adminUser, AdminHost)
	await screen.findByRole('region', { name: 'Backups' })
	return openDeleteConfirm(updateKindBackup.name)
}

/** Answers the next read of the backup list with a 500, and the reads after it as the handlers before it do. */
function serveBackupListFailureOnce() {
	server.use(
		http.get(
			'/api/sqlite-backups',
			() => HttpResponse.json({ error: 'internal error', code: 'internal' }, { status: 500 }),
			{ once: true },
		),
	)
}

/** Takes every read of the backup list and answers none. */
function leaveBackupListUnanswered() {
	server.use(http.get('/api/sqlite-backups', () => new Promise<never>(() => {})))
}

test('gives each backup a Delete button named for its file', async () => {
	const backupRows = await openBackupRows()

	expect(backupRows).toHaveLength(backupFileList.length)
	backupRows.forEach((row, index) => {
		const deleteButton = within(row).getByRole('button', { name: `Delete "${backupFileList[index].name}"` })
		expect(deleteButton).toHaveTextContent('Delete')
		expect([...deleteButton.classList]).toEqual(buttonClasses('outline', 'compact'))
	})
})

test('asks before deleting, in a red confirm that names the backup, with the focus on Cancel', async () => {
	await openBackupRows()

	const dialog = await openDeleteConfirm(updateKindBackup.name)

	expect(dialog).toHaveAccessibleName(`Delete "${updateKindBackup.name}" from the server?`)
	expect(dialog).toHaveAccessibleDescription(
		'The backup leaves the server for good. A copy you downloaded stays where you saved it. '
			+ 'This action cannot be undone.',
	)
	const [cancelButton, confirmButton] = within(dialog).getAllByRole('button')
	expect([cancelButton.textContent, confirmButton.textContent]).toEqual(['Cancel', 'Delete permanently'])
	expect(confirmButton.className).toMatch(/irreversible/)
	await waitFor(() => expect(cancelButton).toHaveFocus())
})

test('keeps the row and sends nothing when the reader cancels, and gives the focus back to Delete', async () => {
	const backupRequests = serveBackupDelete()
	await openBackupRows()
	const dialog = await openDeleteConfirm(updateKindBackup.name)

	await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))

	await waitForConfirmToLeave()
	expect(deleteButtonOf(updateKindBackup.name)).toHaveFocus()
	expect(screen.getByText(updateKindBackup.name)).toBeVisible()
	expect(backupRequests).toEqual([])
})

test('gives the focus to the Backups heading when the reader cancels once the list could not be read', async () => {
	serveBackupFiles(backupFileList)
	serveUpdates(sqliteUpToDate)
	const client = renderAt('/update-core', adminUser)
	await screen.findByRole('region', { name: 'Backups' })
	const dialog = await openDeleteConfirm(updateKindBackup.name)
	serveBackupListFailureOnce()
	await client.invalidateQueries({ queryKey: ['sqlite-backups'] })
	expect(await screen.findByText('The backups could not be read.')).toBeInTheDocument()

	await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))

	await waitForConfirmToLeave()
	expect(screen.getByRole('heading', { name: 'Backups' })).toHaveFocus()
})

test(
	'sends DELETE for the backup, then the row goes, the counts follow and a notice says Backup permanently deleted.',
	async () => {
		const backupRequests = serveBackupDelete()
		await openBackupRows()
		const dialog = await openDeleteConfirm(updateKindBackup.name)
		serveBackupsWithoutUpdateBackup()

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		expect(await findToast('Backup permanently deleted.')).toBeInTheDocument()
		expect(backupRequests).toEqual([`DELETE /api/sqlite-backups/${updateKindBackup.name}`])
		expect(screen.queryByText(updateKindBackup.name)).toBeNull()
		expect(await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE_AFTER_DELETE)).toBeVisible()
		await waitFor(() => expect(screen.getByRole('region', { name: 'Backups' })).toHaveFocus())
	},
)

test('keeps the row and says why when the delete fails', async () => {
	serveBackupDelete(500, { error: 'internal error', code: 'internal' })
	await openBackupRows()
	const dialog = await openDeleteConfirm(updateKindBackup.name)

	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

	expect(await findToast(`Could not delete the backup. ${INTERNAL_WORDS}`)).toBeInTheDocument()
	await waitForConfirmToLeave()
	expect(screen.getByText(updateKindBackup.name)).toBeVisible()
	await waitFor(() => expect(deleteButtonOf(updateKindBackup.name)).toHaveFocus())
})

test(
	'says the backup is no longer on the server, drops its row and gives the focus to the table when it was already gone',
	async () => {
		serveBackupDelete(404, { error: 'backup not found', code: 'sqlite_backup_not_found' })
		await openBackupRows()
		const dialog = await openDeleteConfirm(updateKindBackup.name)
		serveBackupsWithoutUpdateBackup()

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		expect(await findToast(`Could not delete the backup. ${NOT_FOUND_WORDS}`)).toBeInTheDocument()
		expect(screen.queryByText(updateKindBackup.name)).toBeNull()
		await waitFor(() => expect(screen.getByRole('region', { name: 'Backups' })).toHaveFocus())
	},
)

test('says the last backup was deleted, takes the Backups section away and leaves the focus on the page', async () => {
	const backupRequests = serveBackupDelete()
	serveBackupFiles([updateKindBackup])
	serveUpdates(sqliteWithUpdateKindBackupAlone)
	renderAt('/update-core', adminUser)
	await screen.findByRole('region', { name: 'Backups' })
	const consoleErrorSpy = vi.spyOn(console, 'error')
	onTestFinished(() => consoleErrorSpy.mockRestore())
	const dialog = await openDeleteConfirm(updateKindBackup.name)
	serveBackupFiles([])
	serveUpdates(sqliteWithoutBackups)

	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

	expect(await findToast('Backup permanently deleted.')).toBeInTheDocument()
	expect(backupRequests).toEqual([`DELETE /api/sqlite-backups/${updateKindBackup.name}`])
	await waitForConfirmToLeave()
	expect(screen.queryByRole('heading', { name: 'Backups' })).toBeNull()
	expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
	expect(document.body).toHaveFocus()
	expect(consoleErrorSpy).not.toHaveBeenCalled()
})

test(
	'says the last backup was deleted, takes the table away and gives the focus to the heading a failure keeps',
	async () => {
		serveBackupDelete()
		serveBackupFiles([updateKindBackup])
		serveUpdates({ ...sqliteWithUpdateKindBackupAlone, scheduled_backup_failure: shortOfSpaceFailure })
		renderAt('/update-core', adminUser)
		await screen.findByRole('region', { name: 'Backups' })
		const dialog = await openDeleteConfirm(updateKindBackup.name)
		serveBackupFiles([])
		serveUpdates(sqliteOverviewWithFailedScheduledBackupAndNoBackup)

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		expect(await findToast('Backup permanently deleted.')).toBeInTheDocument()
		await waitForConfirmToLeave()
		expect(screen.queryByRole('region', { name: 'Backups' })).toBeNull()
		expect(screen.getByText(shortOfSpaceFailure.error)).toBeVisible()
		await waitFor(() => expect(screen.getByRole('heading', { level: 3, name: 'Backups' })).toHaveFocus())
	},
)

test('keeps the confirm busy with Cancel greyed while the delete runs, then closes it', async () => {
	const deleteGate = gate()
	serveBackupDelete(204, undefined, deleteGate.held)
	await openBackupRows()
	const dialog = await openDeleteConfirm(updateKindBackup.name)

	await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

	await waitBusy(dialog, 'Delete permanently')
	expect(within(dialog).getByRole('button', { name: 'Cancel' })).toHaveAttribute('aria-disabled', 'true')
	deleteGate.release()
	await waitForConfirmToLeave()
	expect(await findToast('Backup permanently deleted.')).toBeInTheDocument()
})

test(
	'says the backup was deleted and opens no confirm again when the list read after the delete fails once',
	async () => {
		serveBackupDelete()
		await openBackupRows()
		const dialog = await openDeleteConfirm(updateKindBackup.name)
		serveBackupsWithoutUpdateBackup()
		serveBackupListFailureOnce()

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		expect(await findToast('Backup permanently deleted.')).toBeInTheDocument()
		await waitForConfirmToLeave()
		await waitFor(() => expect(screen.queryByText(updateKindBackup.name)).toBeNull())
		expect(screen.queryByRole('alertdialog', { hidden: true })).toBeNull()
	},
)

test(
	'shows the time-out words in the open confirm and reads the list and the counts again when the delete gets no answer',
	async () => {
		serveBackupDelete(204, undefined, gate().held)
		const dialog = await openDeleteConfirmUnderShortLimit()
		serveBackupsWithoutUpdateBackup()

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		expect(await within(dialog).findByText(TIME_OUT_WORDS)).toBeVisible()
		await waitFor(() => expect(screen.queryByText(updateKindBackup.name)).toBeNull())
		expect(await paragraphHolding(UPDATE_AND_SCHEDULED_SENTENCE_AFTER_DELETE)).toBeVisible()
		expect(within(screen.getByRole('alertdialog')).getByText(TIME_OUT_WORDS)).toBeVisible()
	},
)

test(
	'closes the confirm at the time limit and says the backup was deleted when the list read after it gets no answer',
	async () => {
		serveBackupDelete()
		const dialog = await openDeleteConfirmUnderShortLimit()
		leaveBackupListUnanswered()

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		await waitForConfirmToLeave()
		expect(await findToast('Backup permanently deleted.')).toBeInTheDocument()
		expect(screen.queryByText(TIME_OUT_WORDS)).toBeNull()
	},
)

test(
	'closes the confirm at the time limit and says why the delete failed when the list read after it gets no answer',
	async () => {
		serveBackupDelete(500, { error: 'internal error', code: 'internal' })
		const dialog = await openDeleteConfirmUnderShortLimit()
		leaveBackupListUnanswered()

		await userEvent.click(within(dialog).getByRole('button', { name: 'Delete permanently' }))

		expect(await findToast(`Could not delete the backup. ${INTERNAL_WORDS}`)).toBeInTheDocument()
		await waitForConfirmToLeave()
		expect(screen.queryByText(TIME_OUT_WORDS)).toBeNull()
	},
)

test.each(['es-ES', 'fr-FR'] as const)('names the delete and its confirm in %s', async (locale) => {
	setLocaleData(await catalogFor(locale), 'gophenberg')
	onTestFinished(() => resetLocaleData({}, 'gophenberg'))
	const words = TRANSLATED_DELETE_WORDS[locale]
	serveBackupDelete(404, { error: 'backup not found', code: 'sqlite_backup_not_found' })
	renderSQLiteUpdates()

	const deleteButton = await screen.findByRole('button', { name: words.deleteName(updateKindBackup.name) })
	expect(deleteButton).toHaveTextContent(words.deleteLabel)
	await userEvent.click(deleteButton)
	const dialog = await screen.findByRole('alertdialog')
	expect(dialog).toHaveAccessibleName(words.title(updateKindBackup.name))
	expect(dialog).toHaveAccessibleDescription(words.description)
	expect(within(dialog).getAllByRole('button').map((button) => button.textContent)).toEqual(words.buttons)
	await userEvent.click(within(dialog).getByRole('button', { name: words.buttons[1] }))
	expect(await findToast(words.notFoundToast)).toBeInTheDocument()

	serveBackupDelete()
	serveBackupsWithoutUpdateBackup()
	await waitForConfirmToLeave()
	await userEvent.click(screen.getByRole('button', { name: words.deleteName(updateKindBackup.name) }))
	const secondDialog = await screen.findByRole('alertdialog')
	await userEvent.click(within(secondDialog).getByRole('button', { name: words.buttons[1] }))
	expect(await findToast(words.deleteToast)).toBeInTheDocument()
})

test('shows no Delete button to a session carrying download_backups alone', async () => {
	renderSQLiteUpdates({ ...defaultUser, role: 'maintainer', capabilities: [UPDATE_CORE, DOWNLOAD_BACKUPS] })

	const table = await screen.findByRole('region', { name: 'Backups' })

	expect(within(table).getAllByRole('link')).toHaveLength(backupFileList.length)
	expect(within(table).queryAllByRole('button')).toEqual([])
})
