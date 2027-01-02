// SPDX-License-Identifier: Apache-2.0

import { useQueryClient } from '@tanstack/react-query'
import type { QueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { Dispatch, SetStateAction } from 'react'

import { AUTO_DRAFT, autosavePost } from './api'
import type { Autosave, AutosaveBuffer, AutosaveOutcome, PostDetail } from './api'
import { heldWrites, holdWrite, writesSettled } from './postWrites'

const AUTOSAVE_INTERVAL = 60000

const AUTOSAVE_TARGET_POST = 'post'

/** The editing buffer an autosave sends, with what it needs to follow the server. */
type AutosaveableBuffer = AutosaveBuffer & {
	isAutoDraft: boolean
	shownFields: Record<string, unknown>
	isDirty: boolean
	isSaving: boolean
	isSaveInFlight: boolean
	version: string
	adoptAutosave: (autosave: Autosave) => void
}

/**
 * Autosaves the editing buffer while it holds unsaved words, and as the editor closes.
 * @param postId - The post being edited.
 * @param buffer - The words held, and whether they are unsaved.
 * @returns What autosaves the unsaved words at once, failing when rejected, answering with what marks the post trashed.
 */
export function useAutosave(postId: string, buffer: AutosaveableBuffer): () => Promise<() => void> {
	const client = useQueryClient()
	const bufferRef = useRef(buffer)
	const isTrashedRef = useRef(false)
	const isAutosavingBeforeTrashRef = useRef(false)
	const isClosedRef = useRef(false)
	const commitWaitersRef = useRef<(() => void)[]>([])
	const [, rerender] = useState(0)
	useEffect(() => {
		bufferRef.current = buffer
		release(commitWaitersRef.current)
	})
	useEffect(() => {
		isClosedRef.current = false
		const commitWaiters = commitWaitersRef.current
		/**
		 * Autosaves the buffer when it holds unsaved words and no save stops it.
		 * @param keepalive - Whether the request should outlive the page.
		 */
		function autosave(keepalive: boolean) {
			const latestBuffer = bufferRef.current
			if (isAutosaveDue(latestBuffer, keepalive)) {
				const autosaveRequest = autosavePost(postId, wordsOf(latestBuffer), latestBuffer.version, keepalive)
				applyAutosaveWhenAnswered(client, postId, latestBuffer, autosaveRequest)
			}
		}
		const timer = setInterval(() => autosave(false), AUTOSAVE_INTERVAL)
		const flush = () => autosave(true)
		window.addEventListener('beforeunload', flush)
		return () => {
			isClosedRef.current = true
			clearInterval(timer)
			window.removeEventListener('beforeunload', flush)
			release(commitWaiters)
			if (!(isTrashedRef.current || isAutosavingBeforeTrashRef.current)) {
				autosaveAtClose(client, postId, bufferRef.current, false)
			}
		}
	}, [client, postId])
	return useCallback(async () => {
		isAutosavingBeforeTrashRef.current = true
		const nextBuffer = () =>
			nextCommit(isClosedRef.current, commitWaitersRef.current, rerender).then(() => bufferRef.current)
		const flush = () => autosaveAtUnload(client, postId, bufferRef.current, isClosedRef.current)
		window.addEventListener('beforeunload', flush)
		try {
			await writesSettled(client, postId)
			await autosaveUntilUnchanged(client, postId, nextBuffer)
		} catch (failure) {
			if (isClosedRef.current) {
				autosaveAtClose(client, postId, bufferRef.current, shownAgain(client, postId))
			}
			throw failure
		} finally {
			isAutosavingBeforeTrashRef.current = false
			window.removeEventListener('beforeunload', flush)
		}
		return () => {
			isTrashedRef.current = true
		}
	}, [client, postId])
}

/**
 * Reports whether an autosave of a buffer is due, one with unsaved words and no save that stops it.
 * @param buffer - The buffer.
 * @param isPageClosing - Whether the page closes, when a save stops it only while its request is in flight.
 * @returns Whether it is.
 */
function isAutosaveDue(buffer: AutosaveableBuffer, isPageClosing: boolean): boolean {
	const isStoppedBySave = isPageClosing ? buffer.isSaveInFlight : buffer.isSaving
	return buffer.isDirty && !isStoppedBySave
}

/**
 * Lets go of everything waiting for the editor's next commit.
 * @param waiting - The waiters, emptied as each is called.
 */
function release(waiting: (() => void)[]): void {
	for (const resume of waiting.splice(0)) {
		resume()
	}
}

/**
 * Waits for the editor's next commit while it is open, and not at all once it has closed.
 * @param closed - Whether the editor has closed.
 * @param waiting - The waiters the next commit lets go of.
 * @param rerender - Asks the editor for another render.
 * @returns A promise settling once the commit lands.
 */
function nextCommit(
	closed: boolean,
	waiting: (() => void)[],
	rerender: Dispatch<SetStateAction<number>>,
): Promise<void> {
	if (closed) {
		return Promise.resolve()
	}
	return new Promise<void>((resume) => {
		waiting.push(resume)
		rerender((renders) => renders + 1)
	})
}

/**
 * Autosaves the unsaved words of the buffer, again each time they changed while the last autosave ran.
 * @param client - The query client caching the post.
 * @param postId - The post the words belong to.
 * @param nextBuffer - Waits for the editor's next commit and returns the buffer it holds.
 * @param sentWords - The words the last autosave sent, nothing before the first.
 */
async function autosaveUntilUnchanged(
	client: QueryClient,
	postId: string,
	nextBuffer: () => Promise<AutosaveableBuffer>,
	sentWords?: AutosaveBuffer,
): Promise<void> {
	const buffer = await nextBuffer()
	const words = wordsOf(buffer)
	if (!buffer.isDirty || isAlreadySent(sentWords, words)) {
		return
	}
	const autosaveRequest = autosavePost(postId, words, buffer.version)
	await holdWrite(client, postId, autosaveRequest.then((outcome) => applyAutosave(client, postId, buffer, outcome)))
	await autosaveUntilUnchanged(client, postId, nextBuffer, words)
}

/**
 * Tells whether the last autosave sent the words of the buffer, the shown fields compared by reference.
 * @param sentWords - The words the last autosave sent, nothing before the first.
 * @param words - The words of the buffer.
 * @returns Whether the last autosave sent them.
 */
function isAlreadySent(sentWords: AutosaveBuffer | undefined, words: AutosaveBuffer): boolean {
	return sentWords !== undefined &&
		sentWords.title === words.title &&
		sentWords.content === words.content &&
		sentWords.excerpt === words.excerpt &&
		sentWords.fields === words.fields
}

/**
 * Returns the words an autosave sends of a buffer.
 * @param buffer - The buffer.
 * @returns The words.
 */
function wordsOf(buffer: AutosaveableBuffer): AutosaveBuffer {
	return { title: buffer.title, content: buffer.content, excerpt: buffer.excerpt, fields: buffer.shownFields }
}

/**
 * Autosaves the unsaved words a closed editor left as the page unloads, and nothing while the editor is open.
 * @param client - The query client caching the post.
 * @param postId - The post the words belong to.
 * @param buffer - The buffer as the editor last committed it.
 * @param isClosed - Whether the editor has closed.
 */
function autosaveAtUnload(client: QueryClient, postId: string, buffer: AutosaveableBuffer, isClosed: boolean): void {
	if (isClosed && buffer.isDirty) {
		const autosaveRequest = autosavePost(postId, wordsOf(buffer), buffer.version, true)
		applyAutosaveWhenAnswered(client, postId, buffer, autosaveRequest)
	}
}

/**
 * Applies an autosave in flight to the buffer and the cache once the server answers, holding later writes until then.
 * @param client - The query client caching the post.
 * @param postId - The post the words belong to.
 * @param buffer - The buffer the words came from.
 * @param autosaveRequest - The autosave in flight.
 */
function applyAutosaveWhenAnswered(
	client: QueryClient,
	postId: string,
	buffer: AutosaveableBuffer,
	autosaveRequest: Promise<AutosaveOutcome>,
): void {
	const appliedAutosave = autosaveRequest.then((outcome) => applyAutosave(client, postId, buffer, outcome))
	void holdWrite(client, postId, appliedAutosave).catch(() => {})
}

/**
 * Tells whether an editor shows the post again from its cached copy.
 * @param client - The query client caching the post.
 * @param postId - The post.
 * @returns Whether an editor shows it.
 */
function shownAgain(client: QueryClient, postId: string): boolean {
	return client.getQueriesData({ queryKey: ['post', postId], exact: true, type: 'active' }).length > 0
}

/**
 * Autosaves a buffer with unsaved words as the editor closes and drops its cached post, unless an editor shows it.
 * @param client - The query client caching the post.
 * @param postId - The post being left.
 * @param buffer - The buffer as the editor closes.
 * @param isShownAgain - Whether an editor shows the post again, which keeps the cached post it uses.
 */
function autosaveAtClose(client: QueryClient, postId: string, buffer: AutosaveableBuffer, isShownAgain: boolean): void {
	if (!buffer.isDirty) {
		return
	}
	const words = wordsOf(buffer)
	const version = buffer.version
	/**
	 * Sends the words the editor closed with.
	 * @param keepalive - Whether the request should outlive the page.
	 * @returns Where the words landed.
	 */
	const sendWords = (keepalive: boolean) => autosavePost(postId, words, version, keepalive)
	const earlierWrites = heldWrites(client, postId)
	const autosaveRequest = earlierWrites === undefined ? sendWords(false) : sendAfterWrites(earlierWrites, sendWords)
	applyAutosaveWhenAnswered(client, postId, buffer, autosaveRequest)
	if (!isShownAgain) {
		void client.resetQueries({ queryKey: ['post', postId], exact: true })
	}
}

/**
 * Sends the words of an autosave once the writes before it answer, or at once if the page unloads first.
 * @param earlierWrites - The writes to wait for.
 * @param sendWords - Sends the words, asking the request to outlive the page or not.
 * @returns The autosave, sent once.
 */
function sendAfterWrites(
	earlierWrites: Promise<unknown>,
	sendWords: (keepalive: boolean) => Promise<AutosaveOutcome>,
): Promise<AutosaveOutcome> {
	let unloadRequest: Promise<AutosaveOutcome> | undefined
	const flush = () => {
		if (unloadRequest !== undefined) {
			return
		}
		const request = sendWords(true)
		unloadRequest = request
		request.catch(() => {
			unloadRequest = undefined
		})
	}
	window.addEventListener('beforeunload', flush)
	return earlierWrites.then(() => {
		window.removeEventListener('beforeunload', flush)
		return unloadRequest === undefined ? sendWords(false) : unloadRequest.catch(() => sendWords(false))
	})
}

/**
 * Tells whether an autosave wrote new words to the post itself.
 * @param buffer - The buffer the words came from.
 * @param outcome - Where the words landed and when the server saved them.
 * @returns Whether the post has changed since the version of the buffer.
 */
function hasChangedPost(buffer: AutosaveableBuffer, outcome: AutosaveOutcome): boolean {
	return outcome.target === AUTOSAVE_TARGET_POST && outcome.savedAt !== buffer.version
}

/**
 * Returns the cached post with what an autosave changed in the post itself.
 * @param cachedPost - The post before the autosave.
 * @param buffer - The buffer the words came from.
 * @param outcome - Where the words landed, what the server holds there and the status the post has now.
 * @returns The post, its words unchanged when the autosave wrote none to it.
 */
function postAfterAutosave(
	cachedPost: PostDetail,
	buffer: AutosaveableBuffer,
	outcome: AutosaveOutcome,
): PostDetail {
	const status = (cachedPost.status === AUTO_DRAFT && outcome.status) || cachedPost.status
	if (!hasChangedPost(buffer, outcome)) {
		return { ...cachedPost, status }
	}
	return {
		...cachedPost,
		status,
		title: outcome.title,
		content: outcome.content,
		excerpt: outcome.excerpt,
		fields: { ...cachedPost.fields, ...outcome.fields },
		updatedAt: outcome.savedAt,
	}
}

/**
 * Brings the buffer, the cached post and the lists in line with what an autosave changed in the post itself.
 * @param client - The query client caching the post.
 * @param postId - The post the words belong to.
 * @param buffer - The buffer the words came from.
 * @param outcome - Where the words landed, what the server holds there and the status the post has now.
 */
function applyAutosave(
	client: QueryClient,
	postId: string,
	buffer: AutosaveableBuffer,
	outcome: AutosaveOutcome,
): void {
	if (hasChangedPost(buffer, outcome)) {
		buffer.adoptAutosave(outcome)
	} else if (!buffer.isAutoDraft) {
		return
	}
	client.setQueryData<PostDetail>(
		['post', postId],
		(cachedPost) => cachedPost && postAfterAutosave(cachedPost, buffer, outcome),
	)
	void client.invalidateQueries({ queryKey: ['posts'] })
}
