// SPDX-License-Identifier: Apache-2.0

import { UnsavedChangesDialog } from '@gopherium/godmin/router'
import { __ } from '@wordpress/i18n'

/** What the question asked before a page with unsaved changes is left takes. */
interface DiscardChangesDialogProps {
	/** Whether the page holds a change not saved. */
	isDirty: boolean
	/** Whether a save runs, which a move away waits for. */
	isSaving: boolean
}

/**
 * Renders the question asked before a page that saves with Save changes is left with a change not saved.
 * @param props - Whether the page holds a change not saved and whether a save runs.
 * @returns The dialog, closed until a move away needs an answer.
 */
export function DiscardChangesDialog({ isDirty, isSaving }: DiscardChangesDialogProps) {
	return (
		<UnsavedChangesDialog
			isDirty={isDirty}
			isSaving={isSaving}
			title={__('Discard unsaved changes?', 'gophenberg')}
			description={__('If you leave, your changes will be lost.', 'gophenberg')}
			discardLabel={__('Discard changes', 'gophenberg')}
			keepLabel={__('Keep editing', 'gophenberg')}
		/>
	)
}
