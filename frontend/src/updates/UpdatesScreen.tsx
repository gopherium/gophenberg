// SPDX-License-Identifier: Apache-2.0

import { Stack, Text } from '@gophenberg/frontend-sdk'
import { ErrorNotice, LoadingScreen, Page } from '@gopherium/godmin'
import { __, sprintf } from '@wordpress/i18n'

import { CheckLines } from './CheckLines'
import { BackupsLine, CoreOffer } from './CoreOffer'
import { SQLiteBackupsSection } from './SQLiteBackupsSection'
import { useUpdatesScreen } from './useUpdatesScreen'
import type { UpdatesScreenState } from './useUpdatesScreen'

/**
 * Returns what the screen shows under its title: the checks, the policy, the offer and the backups.
 * @param state - The screen's state.
 * @returns The body element.
 */
function updatesBody(state: UpdatesScreenState) {
	const { overview } = state
	if (state.unread) {
		return (
			<ErrorNotice>
				{__('The updates could not be read, so nothing can be updated here yet.', 'gophenberg')}
			</ErrorNotice>
		)
	}
	if (overview === undefined) {
		return <LoadingScreen label={__('Loading the updates.', 'gophenberg')} />
	}
	return (
		<Stack direction="column" gap="lg">
			<CheckLines overview={overview} />
			<Text render={<p />}>
				{__('This site will not receive automatic updates for new versions of Gophenberg.', 'gophenberg')}
			</Text>
			<CoreOffer overview={overview} view={state.view} onStart={state.start} onDismiss={state.dismiss} />
			<BackupsLine backups={overview.backups} />
			<SQLiteBackupsSection
				sqliteBackups={overview.sqlite_backups}
				scheduledBackupFailure={overview.scheduled_backup_failure}
			/>
		</Stack>
	)
}

/**
 * Renders the Updates screen, where an update_core holder checks for and installs a new version of Gophenberg.
 * @returns The page element.
 */
export function UpdatesScreen() {
	const state = useUpdatesScreen()
	const runningVersion = state.overview?.running
	return (
		<Page
			title={__('Gophenberg Updates', 'gophenberg')}
			subtitle={
				runningVersion === undefined
					? undefined
					: sprintf(__('Current version: %(version)s', 'gophenberg'), { version: runningVersion })
			}
		>
			{updatesBody(state)}
		</Page>
	)
}
