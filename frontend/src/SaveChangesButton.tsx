// SPDX-License-Identifier: Apache-2.0

import { Button } from '@gophenberg/frontend-sdk'
import { __ } from '@wordpress/i18n'
import type { RefObject } from 'react'

/** What the Save changes button of a page header takes. */
interface SaveChangesButtonProps {
	/** The ref the page reaches the button through. */
	buttonRef: RefObject<HTMLButtonElement | null>
	/** The id of the form the button sends. */
	formId: string
	/** Whether the page holds a change to save. */
	hasChanges: boolean
	/** Whether a save runs. */
	isSaving: boolean
}

/**
 * Renders the Save changes button of a page header, off while there is nothing to save or a save runs.
 * @param props - The button's ref, the form it sends, whether it holds a change and whether a save runs.
 * @returns The button.
 */
export function SaveChangesButton({ buttonRef, formId, hasChanges, isSaving }: SaveChangesButtonProps) {
	return (
		<Button
			ref={buttonRef}
			type="submit"
			form={formId}
			size="compact"
			disabled={!hasChanges || isSaving}
			loading={isSaving}
			loadingAnnouncement={__('Saving changes', 'gophenberg')}
		>
			{__('Save changes', 'gophenberg')}
		</Button>
	)
}
