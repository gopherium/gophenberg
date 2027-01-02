// SPDX-License-Identifier: Apache-2.0

import { sessionQueryKey } from '@gopherium/react-auth'
import type { User } from '@gopherium/react-auth'
import { useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'

import { useWriteTimeout } from '../settings/useListSettings'
import { savePost } from './api'
import type { Autosave, PostChanges, PostDetail, SaveOutcome } from './api'
import { changedFieldValues } from './fieldValues'
import { holdWrite, writesSettled } from './postWrites'

/**
 * Reports whether a post is a draft of a user, the only post an autosave of theirs is written to.
 * @param post - The post as the server holds it.
 * @param userId - The user, nothing while signed out.
 * @returns Whether it is their draft.
 */
function isDraftOf(post: PostDetail, userId: string | undefined): boolean {
	return post.status === 'draft' && post.authorId === userId
}

/**
 * Returns what saves the changes of an editor, and what takes the newest autosave it wrote to the post itself.
 * @param postId - The post being edited.
 * @param version - The version of the post the editor holds.
 * @param savedFields - The field values of that version.
 * @param shownFields - The field values the editor shows.
 * @returns Both functions, and whether a save waits for the answer of an autosave.
 */
export function usePostSave(
	postId: string,
	version: string,
	savedFields: Record<string, unknown>,
	shownFields: Record<string, unknown>,
) {
	const client = useQueryClient()
	const writeTimeout = useWriteTimeout()
	const [isAwaitingAutosave, setIsAwaitingAutosave] = useState(false)
	const lastAutosaveRef = useRef<Autosave | null>(null)
	/**
	 * Saves the changes, once more when the newest version is the last autosave the editor got an answer for.
	 * @param changes - The changes to save.
	 * @returns What the server answered last.
	 */
	async function storeChanges(changes: PostChanges): Promise<SaveOutcome> {
		const earlierWrites = writesSettled(client, postId, writeTimeout)
		const outcome = await savePost(postId, changes, version)
		const userId = client.getQueryData<User | null>(sessionQueryKey)?.id
		if (outcome.kind !== 'conflict' || !isDraftOf(outcome.current, userId)) {
			return outcome
		}
		setIsAwaitingAutosave(true)
		await earlierWrites
		setIsAwaitingAutosave(false)
		const autosave = lastAutosaveRef.current
		if (autosave?.savedAt !== outcome.current.updatedAt) {
			return outcome
		}
		const autosavedFields = { ...savedFields, ...autosave.fields }
		const changesSinceAutosave = { ...changes, fields: changedFieldValues(shownFields, autosavedFields) }
		return savePost(postId, changesSinceAutosave, autosave.savedAt)
	}
	return {
		isAwaitingAutosave,
		saveChanges: (changes: PostChanges) => holdWrite(client, postId, storeChanges(changes)),
		setLastAutosave: (autosave: Autosave) => {
			lastAutosaveRef.current = autosave
		},
	}
}
