// SPDX-License-Identifier: Apache-2.0

import { Notice, speak } from '@gophenberg/frontend-sdk'
import { __ } from '@wordpress/i18n'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useState } from 'react'

import { fetchAutosave } from './api'
import type { Autosave, PostDetail } from './api'
import { changedFieldValues } from './fieldValues'
import { writesSettled } from './postWrites'

/**
 * Reports whether the post already holds the kept words.
 * @param kept - The autosave the server holds.
 * @param stored - The post as the server last reported it.
 * @returns Whether the words match.
 */
function holdsKeptWords(kept: Autosave, stored: PostDetail): boolean {
	return (
		kept.title === stored.title &&
		kept.content === stored.content &&
		kept.excerpt === stored.excerpt &&
		Object.keys(changedFieldValues(kept.fields, stored.fields)).length === 0
	)
}

/**
 * Returns the autosave worth offering over a stored post, one stamped with the post's own moment counting as current.
 * @param kept - The autosave the server holds, or nothing.
 * @param stored - The post as the server last reported it.
 * @returns The autosave to offer, or nothing.
 */
function offerable(kept: Autosave | null | undefined, stored: PostDetail): Autosave | null {
	if (kept === null || kept === undefined || holdsKeptWords(kept, stored)) {
		return null
	}
	const current = kept.savedAt === stored.updatedAt || Date.parse(kept.savedAt) > Date.parse(stored.updatedAt)
	return current ? kept : null
}

/**
 * Renders the offer to take back words the browser kept.
 * @param props - The post being edited and the handler taking the words.
 * @returns The offer, or nothing when there is none worth making.
 */
export function RestoreBanner({
	postId,
	stored,
	onRestore,
}: {
	postId: string
	stored: PostDetail
	onRestore: (kept: Autosave) => void
}) {
	const [taken, setTaken] = useState(false)
	const opening = useId()
	const client = useQueryClient()
	const kept = useQuery({
		queryKey: ['post-autosave', postId, opening],
		queryFn: () => writesSettled(client, postId).then(() => fetchAutosave(postId)),
		staleTime: 'static',
		gcTime: 0,
	})
	const offer = taken ? null : offerable(kept.data, stored)
	const message = __('The browser kept an unsaved version of this post.', 'gophenberg')
	useEffect(() => {
		if (offer !== null) {
			speak(message, 'polite')
		}
	}, [offer, message])
	if (offer === null) {
		return null
	}
	return (
		<Notice.Root intent="warning">
			<Notice.Description>{message}</Notice.Description>
			<Notice.Actions>
				<Notice.ActionButton
					onClick={() => {
						setTaken(true)
						onRestore(offer)
					}}
				>
					{__('Restore', 'gophenberg')}
				</Notice.ActionButton>
			</Notice.Actions>
		</Notice.Root>
	)
}
