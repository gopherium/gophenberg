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
	/** What Try again does in place of sending the form, none while the form has changes to send. */
	onRetryWithoutChanges?: (() => void) | undefined
}

/**
 * Renders the notice list of a page that saves with Save changes, and in it the notice of a failed save with Try again.
 * @param props - The words of the failed save, the Save changes button and what Try again does with nothing to send.
 * @returns The list, empty and taking no room while no save failed.
 */
export function SaveFailedNotice({ failureMessage, saveButtonRef, onRetryWithoutChanges }: SaveFailedNoticeProps) {
	/** Sends the form again, its checks first. */
	const submitForm = () => {
		saveButtonRef.current?.form?.requestSubmit()
	}
	/**
	 * Tries the save again, then moves the focus to Save changes while it sits on Try again or the body.
	 * @param event - The press on Try again.
	 */
	const retrySave = (event: MouseEvent<HTMLButtonElement>) => {
		const retryButton = event.currentTarget
		const { ownerDocument } = retryButton
		const retry = onRetryWithoutChanges ?? submitForm
		retry()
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
