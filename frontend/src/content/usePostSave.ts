// SPDX-License-Identifier: Apache-2.0

import { useQueryClient } from '@tanstack/react-query'
import { useRef } from 'react'

import { savePost } from './api'
import type { Autosave, PostChanges, SaveOutcome } from './api'
import { changedFieldValues } from './fieldValues'
import { holdWrite, writesSettled } from './postWrites'

/**
 * Returns what saves the changes of an editor, and what takes the newest autosave it wrote to the post itself.
 * @param postId - The post being edited.
 * @param version - The version of the post the editor holds.
 * @param savedFields - The field values of that version.
 * @param shownFields - The field values the editor shows.
 * @returns Both functions.
 */
export function usePostSave(
	postId: string,
	version: string,
	savedFields: Record<string, unknown>,
	shownFields: Record<string, unknown>,
) {
	const client = useQueryClient()
	const lastAutosaveRef = useRef<Autosave | null>(null)
	/**
	 * Saves the changes, once more when nothing but the editor's own autosave changed the post since its version.
	 * @param changes - The changes to save.
	 * @returns What the server answered last.
	 */
	async function storeChanges(changes: PostChanges): Promise<SaveOutcome> {
		const earlierWrites = writesSettled(client, postId)
		const outcome = await savePost(postId, changes, version)
		if (outcome.kind !== 'conflict') {
			return outcome
		}
		await earlierWrites
		const autosave = lastAutosaveRef.current
		if (autosave?.savedAt !== outcome.current.updatedAt) {
			return outcome
		}
		const autosavedFields = { ...savedFields, ...autosave.fields }
		const changesSinceAutosave = { ...changes, fields: changedFieldValues(shownFields, autosavedFields) }
		return savePost(postId, changesSinceAutosave, autosave.savedAt)
	}
	return {
		saveChanges: (changes: PostChanges) => holdWrite(client, postId, storeChanges(changes)),
		setLastAutosave: (autosave: Autosave) => {
			lastAutosaveRef.current = autosave
		},
	}
}
