// SPDX-License-Identifier: Apache-2.0

import { Notice } from '@gophenberg/frontend-sdk'
import { __ } from '@wordpress/i18n'
import type { MouseEvent, RefObject } from 'react'

/** What the notice of a failed save takes. */
interface SaveFailedNoticeProps {
	/** The words naming why the last save failed, none while it did not fail. */
	failureMessage: string | undefined
	/** The Save changes button, whose form Try again sends and which takes the focus after it. */
	saveButtonRef: RefObject<HTMLButtonElement | null>
}

/**
 * Renders the notice list of a page that saves with Save changes, and in it the notice of a failed save with Try again.
 * @param props - The words of the failed save and the Save changes button.
 * @returns The list, empty and taking no room while no save failed.
 */
export function SaveFailedNotice({ failureMessage, saveButtonRef }: SaveFailedNoticeProps) {
	/**
	 * Sends the form again, its checks first, then moves the focus to Save changes while it sits on Try again or the body.
	 * @param event - The press on Try again.
	 */
	const retrySave = (event: MouseEvent<HTMLButtonElement>) => {
		const retryButton = event.currentTarget
		const { ownerDocument } = retryButton
		saveButtonRef.current?.form?.requestSubmit()
		if (ownerDocument.activeElement === retryButton || ownerDocument.activeElement === ownerDocument.body) {
			saveButtonRef.current?.focus()
		}
	}
	return (
		<Notice.List style={failureMessage === undefined ? { display: 'contents' } : undefined}>
			{failureMessage !== undefined && (
				<Notice.Root intent="error">
					<Notice.Title>{__('Your changes couldn’t be saved.', 'gophenberg')}</Notice.Title>
					<Notice.Description>{failureMessage}</Notice.Description>
					<Notice.Actions>
						<Notice.ActionButton onClick={retrySave}>{__('Try again', 'gophenberg')}</Notice.ActionButton>
					</Notice.Actions>
				</Notice.Root>
			)}
		</Notice.List>
	)
}
