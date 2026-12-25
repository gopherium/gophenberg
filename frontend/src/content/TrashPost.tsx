// SPDX-License-Identifier: Apache-2.0

import { Button } from '@gophenberg/frontend-sdk/editor'
import { useToaster } from '@gopherium/godmin'
import { __, sprintf } from '@wordpress/i18n'
import { useNavigate, useRouter } from '@tanstack/react-router'
import { useState } from 'react'

import { useRefresh } from './actions'
import { restorePost, trashPost } from './api'
import { useListOnShow } from './listOnShow'

/**
 * Renders the control autosaving the unsaved words, then moving the post to the trash at once, its toast offering Undo.
 * @param props - The post to trash, the title in the editor and what autosaves its unsaved words at once.
 * @returns The trash control, busy while the trash runs.
 */
export function TrashPost(
	{ postId, title, autosaveNow }: { postId: string, title: string, autosaveNow: () => Promise<() => void> },
) {
	const navigate = useNavigate()
	const router = useRouter()
	const refresh = useRefresh()
	const toaster = useToaster()
	const listOnShow = useListOnShow()
	const [isTrashing, setIsTrashing] = useState(false)
	const postName = title === '' ? __('(no title)', 'gophenberg') : title
	const restore = () => {
		const list = listOnShow()
		const settleRun = list?.onStart()
		void restorePost(postId).then(
			async () => {
				toaster.show(sprintf(__('"%s" has been restored.', 'gophenberg'), postName))
				settleRun?.(true)
				const endReload = list?.onRefresh()
				await refresh([postId]).finally(endReload)
			},
			(failure: Error) => {
				toaster.show(failure.message)
				settleRun?.(false)
			},
		)
	}
	const throwAutosaveError = () => {
		const message = __('"%s" was not moved to the trash, because its changes could not be saved.', 'gophenberg')
		throw new Error(sprintf(message, postName))
	}
	const moveToTrash = () => {
		setIsTrashing(true)
		const editorPath = router.latestLocation.pathname
		void autosaveNow().then((markTrashed) => trashPost(postId).then(markTrashed), throwAutosaveError).then(
			async () => {
				if (router.latestLocation.pathname === editorPath) {
					await navigate({ to: '/content/$typeKey' })
				}
				await refresh([postId])
				toaster.show(sprintf(__('"%s" moved to the trash.', 'gophenberg'), postName), {
					label: __('Undo', 'gophenberg'),
					onAct: restore,
				})
			},
			(failure: Error) => {
				setIsTrashing(false)
				toaster.show(failure.message)
			},
		)
	}
	return (
		<Button
			__next40pxDefaultSize
			className="gophenberg-editor__trash"
			isDestructive
			variant="secondary"
			isBusy={isTrashing}
			aria-disabled={isTrashing}
			onClick={isTrashing ? undefined : moveToTrash}
		>
			{__('Move to trash', 'gophenberg')}
		</Button>
	)
}
