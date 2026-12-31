// SPDX-License-Identifier: Apache-2.0

import { Notice, speak } from '@gophenberg/frontend-sdk'
import { parse } from '@gophenberg/frontend-sdk/editor'
import { __ } from '@wordpress/i18n'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useMemo, useState } from 'react'

import { fetchAutosave } from './api'
import type { Autosave, PostDetail } from './api'
import { contentOfBlocks } from './blockContent'
import { changedFieldValues } from './fieldValues'
import { writesSettled } from './postWrites'

/**
 * Returns stored content the way the editor writes it.
 * @param storedContent - The content as the server holds it.
 * @returns The content the editor would save when nothing changed.
 */
function editorContentOf(storedContent: string): string {
	return contentOfBlocks(parse(storedContent))
}

/**
 * Reports whether the post already stores every value of an autosave.
 * @param autosave - The autosave the server holds.
 * @param post - The post as the server last reported it.
 * @returns Whether restoring the autosave would change nothing.
 */
function isAutosaveStoredInPost(autosave: Autosave, post: PostDetail): boolean {
	return (
		autosave.title === post.title &&
		autosave.excerpt === post.excerpt &&
		Object.keys(changedFieldValues(autosave.fields, post.fields)).length === 0 &&
		editorContentOf(autosave.content) === editorContentOf(post.content)
	)
}

/**
 * Returns the autosave worth offering over a stored post, one stamped with the post's own moment counting as current.
 * @param autosave - The autosave the server holds, or nothing.
 * @param post - The post as the server last reported it.
 * @returns The autosave to offer, or nothing.
 */
function autosaveToOffer(autosave: Autosave | null | undefined, post: PostDetail): Autosave | null {
	if (autosave === null || autosave === undefined) {
		return null
	}
	const isCurrent = autosave.savedAt === post.updatedAt || Date.parse(autosave.savedAt) > Date.parse(post.updatedAt)
	return isCurrent && !isAutosaveStoredInPost(autosave, post) ? autosave : null
}

/**
 * Renders the offer to take back words the browser kept.
 * @param props - The post being edited and the handler taking the words.
 * @returns The offer, or nothing when there is none worth making.
 */
export function RestoreBanner({
	postId,
	storedPost,
	onRestore,
}: {
	postId: string
	storedPost: PostDetail
	onRestore: (autosave: Autosave) => void
}) {
	const [isRestored, setIsRestored] = useState(false)
	const bannerId = useId()
	const client = useQueryClient()
	const autosaveQuery = useQuery({
		queryKey: ['post-autosave', postId, bannerId],
		queryFn: () => writesSettled(client, postId).then(() => fetchAutosave(postId)),
		staleTime: 'static',
		gcTime: 0,
	})
	const newerAutosave = useMemo(() => autosaveToOffer(autosaveQuery.data, storedPost), [autosaveQuery.data, storedPost])
	const offeredAutosave = isRestored ? null : newerAutosave
	const message = __('The browser kept an unsaved version of this post.', 'gophenberg')
	useEffect(() => {
		if (offeredAutosave !== null) {
			speak(message, 'polite')
		}
	}, [offeredAutosave, message])
	if (offeredAutosave === null) {
		return null
	}
	return (
		<Notice.Root intent="warning">
			<Notice.Description>{message}</Notice.Description>
			<Notice.Actions>
				<Notice.ActionButton
					onClick={() => {
						setIsRestored(true)
						onRestore(offeredAutosave)
					}}
				>
					{__('Restore', 'gophenberg')}
				</Notice.ActionButton>
			</Notice.Actions>
		</Notice.Root>
	)
}
