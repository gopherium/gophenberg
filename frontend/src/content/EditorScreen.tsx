// SPDX-License-Identifier: Apache-2.0

import { LoadingScreen, Page, useToaster } from '@gopherium/godmin'
import { InputControl, Notice, sessionMayChange } from '@gophenberg/frontend-sdk'
import {
	BlockBreadcrumb,
	BlockCanvas,
	BlockEditorProvider,
	BlockList,
	BlockToolbar,
	CANVAS_STYLES,
	ListView,
	ShortcutProvider,
	SlotFillProvider,
	installApiFetchGuard,
	registerCuratedBlocks,
	registerMediaCategories,
	registerMediaLibrary,
	useBlockNotices,
} from '@gophenberg/frontend-sdk/editor'
import { useSession } from '@gopherium/react-auth'
import { __ } from '@wordpress/i18n'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Navigate, useParams } from '@tanstack/react-router'
import { useMemo, useRef } from 'react'

import './editor.css'

import { Layout } from '../Layout'
import { MEDIA_CATEGORIES } from '../media/inserterCategories'
import { MediaLibraryPicker } from '../media/MediaLibraryPicker'
import { PickerViewProvider } from '../media/pickerView'
import { fetchPost } from './api'
import type { PostDetail } from './api'
import { PostReadView } from './PostReadView'
import { writesSettled } from './postWrites'
import { CANVAS_ROOT, canvasClass, editorClass, editorSettings, sidebarClass } from './editorSetup'
import { EditorHeader } from './EditorHeader'
import { EditorSidebar } from './EditorSidebar'
import { RestoreBanner } from './RestoreBanner'
import { singularOf } from './typeText'
import { useAutosave } from './useAutosave'
import { useContentType } from './useContentType'
import { useEditorBreakpoints } from './useEditorBreakpoints'
import { useEditorBuffer } from './useEditorBuffer'
import { useEditorViews } from './useEditorViews'

registerCuratedBlocks()
installApiFetchGuard()
registerMediaLibrary(MediaLibraryPicker)
registerMediaCategories(MEDIA_CATEGORIES)

/**
 * Renders the post editor, at the address of the post's own type.
 * @returns The editor screen element, or the redirect to the post's own type.
 */
export function EditorScreen() {
	const { typeKey, postId } = useParams({ from: '/content/$typeKey/$postId/edit' })
	const session = useSession().data
	const client = useQueryClient()
	const postQuery = useQuery({
		queryKey: ['post', postId],
		queryFn: () => writesSettled(client, postId).then(() => fetchPost(postId)),
	})
	if (postQuery.isError && postQuery.data === undefined) {
		return (
			<Layout>
				<Page title={__('Content', 'gophenberg')}>
					<Notice.Root intent="error" role="alert">
						<Notice.Description>{__('Could not load that post.', 'gophenberg')}</Notice.Description>
					</Notice.Root>
				</Page>
			</Layout>
		)
	}
	if (postQuery.data === undefined) {
		return <LoadingScreen label={__('Loading the post.', 'gophenberg')} />
	}
	if (postQuery.data.type !== typeKey) {
		return <Navigate to="/content/$typeKey/$postId/edit" params={{ typeKey: postQuery.data.type, postId }} replace />
	}
	const mayChangePost = sessionMayChange(session, postQuery.data.authorId)
	if (!mayChangePost || postQuery.data.status === 'trash') {
		return (
			<Layout>
				<PostReadView key={postId} storedPost={postQuery.data} mayChangePost={mayChangePost} />
			</Layout>
		)
	}
	return <Editor key={postId} postId={postId} storedPost={postQuery.data} />
}

/**
 * Renders the editor over a post that has loaded.
 * @param props - The post to edit and its id.
 * @returns The editor element.
 */
function Editor({ postId, storedPost }: { postId: string, storedPost: PostDetail }) {
	const contentType = useContentType(storedPost.type)
	const buffer = useEditorBuffer(postId, storedPost, contentType.fields)
	const breakpoints = useEditorBreakpoints()
	const views = useEditorViews(breakpoints.isNarrow)
	const settingsButtonRef = useRef<HTMLButtonElement>(null)
	const settings = useMemo(() => editorSettings(breakpoints.isNarrow), [breakpoints.isNarrow])
	const toaster = useToaster()
	useBlockNotices(toaster.show)
	const autosaveNow = useAutosave(postId, buffer)
	const closeSettings = () => {
		const settingsButton = settingsButtonRef.current as HTMLButtonElement
		views.closeSidebar()
		settingsButton.focus()
	}
	return (
		<PickerViewProvider>
			<SlotFillProvider>
				<ShortcutProvider>
					<BlockEditorProvider
						value={buffer.blocks}
						onInput={buffer.onInput}
						onChange={buffer.onChange}
						settings={settings}
						useSubRegistry={false}
					>
						<div className={editorClass(breakpoints.isNarrow)}>
							<EditorHeader
								buffer={buffer}
								typeKey={storedPost.type}
								views={views}
								breakpoints={breakpoints}
								settingsButtonRef={settingsButtonRef}
							/>
							<div className="gophenberg-editor__main">
								{views.isListViewOpen ? (
									<div className="gophenberg-editor__outline">
										<ListView focusOnMount />
									</div>
								) : null}
								<div className="gophenberg-editor__content">
									<RestoreBanner
										postId={postId}
										storedPost={storedPost}
										onRestore={buffer.restore}
									/>
									{breakpoints.isNarrow ? <BlockToolbar hideDragHandle showPlaceholder /> : null}
									<div className="gophenberg-editor__title">
										<InputControl
											label={__('Title', 'gophenberg')}
											placeholder={__('Add title', 'gophenberg')}
											value={buffer.title}
											onValueChange={buffer.setTitle}
										/>
									</div>
									<div className={canvasClass(views.preview)}>
										<BlockCanvas height="100%" styles={CANVAS_STYLES}>
											<BlockList {...CANVAS_ROOT} />
										</BlockCanvas>
									</div>
								</div>
								<div className={sidebarClass(views.hasSidebarMoved)} id={views.sidebarId} hidden={!views.isSidebarOpen}>
									<EditorSidebar
										postId={postId}
										buffer={buffer}
										autosaveNow={autosaveNow}
										onClose={closeSettings}
									/>
								</div>
							</div>
							{breakpoints.isNarrow ? null : (
								<div className="gophenberg-editor__foot">
									<BlockBreadcrumb rootLabelText={singularOf(contentType)} />
								</div>
							)}
						</div>
					</BlockEditorProvider>
				</ShortcutProvider>
			</SlotFillProvider>
		</PickerViewProvider>
	)
}
