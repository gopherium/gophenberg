// SPDX-License-Identifier: Apache-2.0

import { backup, sessionMayChange, trash } from '@gophenberg/frontend-sdk'
import type { Action } from '@gophenberg/frontend-sdk/dataviews'
import { ConfirmDialog, focusedTrigger, useBulkRun, useDialogRun } from '@gopherium/godmin'
import type { BulkRun, DialogRun, ListRun, Trigger } from '@gopherium/godmin'
import { useSession } from '@gopherium/react-auth'
import { __, _x } from '@wordpress/i18n'
import { useQueryClient } from '@tanstack/react-query'
import type { QueryClient } from '@tanstack/react-query'
import { useCallback, useMemo } from 'react'

import { deleteTitle, deleteWords } from '../lists/itemWords'
import { deleteDescription, postName, restoreWords, trashWords } from './actionWords'
import { deletePost, restorePost, trashPost } from './api'
import type { Post } from './api'
import { DuplicateDialog, RenamePostDialog } from './NameModals'
import { writesSettled } from './postWrites'
import type { ContentType } from './types'

/**
 * Returns the handler that reloads the listing and forgets the cached copy of each post moved or renamed.
 * @returns The reload handler, taking the ids of the posts that moved into or out of the trash or took a new name.
 */
export function useRefresh(): (moved?: string[]) => Promise<unknown> {
	const client = useQueryClient()
	return useCallback(
		(moved: string[] = []) =>
			Promise.all([
				client.invalidateQueries({ queryKey: ['posts'] }),
				...moved.map((id) => client.resetQueries({ queryKey: ['post', id], exact: true })),
			]),
		[client],
	)
}

/** What the actions and the dialogs of the posts list need from the screen around them. */
interface PostTools {
	/** Runs one call over posts, the list reloading once the last call ended. */
	run: BulkRun<Post>
	/** Runs the write of a row dialog and answers the dialog, the list reloading once the write ended. */
	write: DialogRun<Post>
	/** Takes the posts with the given ids off the ticked rows, keeping every other tick. */
	deselect: (ids: string[]) => void
	/** Holds the writes still in flight to each post. */
	client: QueryClient
}

/** A dialog the screen holds open on the picked posts. */
export interface PostDialogState {
	/** The action the dialog belongs to. */
	action: 'delete' | 'duplicate' | 'rename'
	/** The posts the dialog is open on. */
	items: Post[]
	/** The trigger the dialog opened from, which takes the focus back once the dialog is done. */
	trigger: Trigger
}

/**
 * Returns what the actions and the dialogs of the posts list need, the same for as long as the screen stays.
 * @param list - What the list does around a run.
 * @param deselect - Takes the posts with the given ids off the ticked rows.
 * @returns The tools, whose run and write reload the listing and forget each post they acted on.
 */
export function usePostTools(list: ListRun, deselect: (ids: string[]) => void): PostTools {
	const client = useQueryClient()
	const refresh = useRefresh()
	const refreshPosts = useCallback((posts: Post[]) => refresh(posts.map((post) => post.id)), [refresh])
	const run = useBulkRun(list, refreshPosts)
	const write = useDialogRun(list, refreshPosts)
	return useMemo(() => ({ run, write, deselect, client }), [run, write, deselect, client])
}

/** The row forms the screen holds open on one post, by the action they belong to. */
const ROW_FORMS = { duplicate: DuplicateDialog, rename: RenamePostDialog }

/**
 * Renders the dialog the screen holds open on the picked posts, none while no dialog is open.
 * @param props - The dialog, its posts and the trigger it opened from, what it needs from the screen, what takes it
 *   away and what puts a lost focus back on the trigger it opened from.
 * @returns The duplicate or the rename of one post, or the confirm deleting the posts for good, each busy until its
 *   write ends and giving the focus back to the trigger it opened from once it closed.
 */
export function OpenPostDialog({ dialog, tools, onClose, focusBack }: {
	dialog?: PostDialogState
	tools: PostTools
	onClose: () => void
	focusBack: (id: string, trigger: Trigger) => void
}) {
	if (dialog === undefined) {
		return null
	}
	const [post] = dialog.items
	const closeDialog = () => {
		onClose()
		focusBack(post.id, dialog.trigger)
	}
	if (dialog.action !== 'delete') {
		const Form = ROW_FORMS[dialog.action]
		return <Form key={`${dialog.action} ${post.id}`} post={post} write={tools.write} onClose={closeDialog} />
	}
	return (
		<ConfirmDialog
			intent="irreversible"
			title={deleteTitle(dialog.items, postName)}
			description={deleteDescription(dialog.items.length)}
			confirmLabel={__('Delete permanently', 'gophenberg')}
			cancelLabel={__('Cancel', 'gophenberg')}
			onConfirm={(signal) => tools.run(dialog.items, (item) => deletePost(item.id, signal), deleteWords(postName))}
			onClose={closeDialog}
		/>
	)
}

/**
 * Returns the actions offered on the rows of a trash view.
 * @param mayChangePost - Whether the session may change a post.
 * @param run - Runs one call over the picked posts.
 * @param typeKey - The key of the type the list shows.
 * @param openDialog - Opens the permanent delete on the picked posts in a confirm the screen holds.
 * @returns The restore first, a primary action DataViews also draws on the row, then the permanent delete.
 */
function trashViewActions(
	mayChangePost: (post: Post) => boolean,
	run: BulkRun<Post>,
	typeKey: string,
	openDialog: (dialog: PostDialogState) => void,
): Action<Post>[] {
	return [
		{
			id: 'restore',
			label: _x('Restore', 'trash', 'gophenberg'),
			icon: backup,
			isPrimary: true,
			supportsBulk: true,
			isEligible: mayChangePost,
			callback: (items) => run(items, (post) => restorePost(post.id), restoreWords(typeKey)),
		},
		{
			id: 'delete',
			label: __('Permanently delete', 'gophenberg'),
			icon: trash,
			supportsBulk: true,
			isEligible: mayChangePost,
			callback: (items) => openDialog({ action: 'delete', items, trigger: focusedTrigger() }),
		},
	]
}

/**
 * Moves a post to the trash once every write still in flight to it has answered.
 * @param client - The query client holding the writes in flight.
 * @param post - The post to trash.
 * @returns The trashed post.
 */
async function trashAfterWrites(client: QueryClient, post: Post): Promise<Post> {
	await writesSettled(client, post.id)
	return trashPost(post.id)
}

/**
 * Returns the handler trashing the picked posts at once, its toast offering Undo, every post it moved left unticked.
 * @param tools - Runs one call over the picked posts, takes the posts it moved off the ticked rows and holds the writes
 *   still in flight to each post.
 * @param typeKey - The key of the type the list shows.
 * @returns The handler the trash action calls, each post trashed once the writes still in flight to it have answered.
 */
function trashHandler(tools: PostTools, typeKey: string): (posts: Post[]) => Promise<void> {
	const { run, deselect, client } = tools
	return async (posts) => {
		const trashedIds: string[] = []
		await run(posts, (post) => trashAfterWrites(client, post).then(() => trashedIds.push(post.id)), {
			...trashWords(),
			undo: (trashedPosts) => ({
				label: __('Undo', 'gophenberg'),
				onAct: () => void run(trashedPosts, (post) => restorePost(post.id), restoreWords(typeKey)),
			}),
		})
		deselect(trashedIds)
	}
}

/**
 * Returns the actions offered on the rows of a list outside the trash, the view first and the trash last.
 * @param mayChangePost - Whether the session may change a post.
 * @param tools - What the actions need from the screen.
 * @param typeKey - The key of the type the list shows.
 * @param isTypeServed - Whether the site serves the type the list shows.
 * @param openDialog - Opens the duplicate or the rename on a post in a dialog the screen holds.
 * @returns The view, a primary action DataViews also draws on the row, then the duplicate, offered on every post not
 *   in the trash since every role may create, then the rename and the trash, offered on a post the session may change
 *   that is not in the trash yet.
 */
function listActions(
	mayChangePost: (post: Post) => boolean,
	tools: PostTools,
	typeKey: string,
	isTypeServed: boolean,
	openDialog: (dialog: PostDialogState) => void,
): Action<Post>[] {
	const mayChangeOutsideTrash = (post: Post) => post.status !== 'trash' && mayChangePost(post)
	return [
		viewAction(isTypeServed),
		{
			id: 'duplicate',
			label: _x('Duplicate', 'action label', 'gophenberg'),
			isEligible: (post) => post.status !== 'trash',
			callback: (items) => openDialog({ action: 'duplicate', items, trigger: focusedTrigger() }),
		},
		{
			id: 'rename',
			label: __('Rename', 'gophenberg'),
			isEligible: mayChangeOutsideTrash,
			callback: (items) => openDialog({ action: 'rename', items, trigger: focusedTrigger() }),
		},
		{
			id: 'trash',
			label: _x('Trash', 'verb', 'gophenberg'),
			icon: trash,
			supportsBulk: true,
			isEligible: mayChangeOutsideTrash,
			callback: trashHandler(tools, typeKey),
		},
	]
}

/**
 * Returns the action opening the public address of an item in a new tab, a primary one click action.
 * @param isTypeServed - Whether the site serves the type the list shows.
 * @returns The view, offered on a published item of a served type, the only kind with a public address.
 */
function viewAction(isTypeServed: boolean): Action<Post> {
	return {
		id: 'view',
		label: _x('View', 'verb', 'gophenberg'),
		isPrimary: true,
		isEligible: (post) => isTypeServed && post.status === 'published',
		callback: ([post]) => {
			window.open(`/${post.path}`, '_blank')
		},
	}
}

/**
 * Returns the actions offered on each row of the posts list.
 * @param status - The status the list is filtered by, empty for every status.
 * @param contentType - The content type the list shows.
 * @param tools - What the actions need from the screen.
 * @param openDialog - Opens a dialog on the picked posts that the screen holds.
 * @returns The row actions.
 */
export function usePostActions(
	status: string,
	contentType: ContentType,
	tools: PostTools,
	openDialog: (dialog: PostDialogState) => void,
): Action<Post>[] {
	const session = useSession().data
	const { key: typeKey, active: isTypeServed } = contentType
	return useMemo(() => {
		const mayChangePost = (post: Post) => sessionMayChange(session, post.authorId)
		if (status === 'trash') {
			return trashViewActions(mayChangePost, tools.run, typeKey, openDialog)
		}
		return listActions(mayChangePost, tools, typeKey, isTypeServed, openDialog)
	}, [isTypeServed, typeKey, openDialog, session, status, tools])
}
