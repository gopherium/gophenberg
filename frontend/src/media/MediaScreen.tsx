// SPDX-License-Identifier: Apache-2.0

import { DropZone, media as mediaIcon, upload as uploadIcon } from '@gophenberg/frontend-sdk'
import { DataViews } from '@gophenberg/frontend-sdk/dataviews'
import type { Field, View } from '@gophenberg/frontend-sdk/dataviews'
import {
	ErrorNotice,
	FileButton,
	ListEmpty,
	ListNoResults,
	Page,
	bulkNotes,
	focusInDialog,
	focusedTrigger,
	offeredSize,
	offeredView,
	paginationOf,
	runEach,
	sizedView,
	useFocusBack,
	useListRun,
	useToaster,
	viewNarrows,
} from '@gopherium/godmin'
import type { BulkFailure, ListRun, OfferedView, Trigger } from '@gopherium/godmin'
import { openOnTap, useListView } from '@gopherium/godmin/router'
import type { ListView } from '@gopherium/godmin/router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { __, _x, sprintf } from '@wordpress/i18n'
import { useMemo, useRef, useState } from 'react'
import type { RefObject } from 'react'

import type { ListSettings } from '../settings/api'
import { useListSettings } from '../settings/useListSettings'
import './media.css'
import { useMayChange, useMediaActions, useMediaTools, useRefreshMedia, viewFile } from './actions'
import { listMedia, mediaQueryKey, uploadMedia } from './api'
import type { MediaItem, MediaPage, MediaQuery } from './api'
import { MEDIA_SORT, MEDIA_VIEW_GUARD, libraryFields, mediaListing } from './fields'
import { OpenMediaDialog } from './MediaModals'
import type { MediaDialogState } from './MediaModals'
import { refusedLines, uploadWords } from './uploadWords'

/** The width a card of the grid opens at, the one DataViews draws by default. */
const PREVIEW_SIZE = 230

/** The items the library holds before its first page arrives. */
const NO_ITEMS: MediaItem[] = []

/** How many uploads run at once, how many files they were given and the files they could not store between them. */
interface UploadBatch {
	uploadCount: number
	fileCount: number
	failures: BulkFailure<File>[]
}

/**
 * Returns the batch once another upload joins it, a new one when no upload was running.
 * @param batch - The batch before the upload starts.
 * @param files - The files the upload was given.
 * @returns The batch counting the upload and its files.
 */
function batchWithUpload(batch: UploadBatch, files: File[]): UploadBatch {
	if (batch.uploadCount === 0) {
		return { uploadCount: 1, fileCount: files.length, failures: [] }
	}
	return { ...batch, uploadCount: batch.uploadCount + 1, fileCount: batch.fileCount + files.length }
}

/**
 * Returns the batch once one of its uploads ended.
 * @param batch - The batch before the upload ended.
 * @param failures - The files the upload could not store.
 * @returns The batch holding one upload less and every failure so far.
 */
function batchAfterUpload(batch: UploadBatch, failures: BulkFailure<File>[]): UploadBatch {
	return { ...batch, uploadCount: batch.uploadCount - 1, failures: [...batch.failures, ...failures] }
}

/**
 * Returns the notice a finished batch reads as.
 * @param batch - The batch whose last upload ended.
 * @returns The notice naming the files not stored, none when every file was stored.
 */
function batchNotice(batch: UploadBatch): string | undefined {
	return batch.failures.length === 0 ? undefined : refusedLines(batch.failures, batch.fileCount)
}

/**
 * Holds the uploads to the library: a request per file, a toast per upload, one notice per batch running together.
 * @param list - What the list does around a reload.
 * @param listRef - The list focused once a file landed.
 * @returns Whether an upload runs, the notice of the last uploads, and the handler taking the files.
 */
function useUpload(list: ListRun, listRef: RefObject<HTMLDivElement | null>) {
	const toaster = useToaster()
	const refresh = useRefreshMedia()
	const batchRef = useRef<UploadBatch>({ uploadCount: 0, fileCount: 0, failures: [] })
	const [isUploading, setIsUploading] = useState(false)
	const [notice, setNotice] = useState<string>()
	const finish = (failures: BulkFailure<File>[]) => {
		batchRef.current = batchAfterUpload(batchRef.current, failures)
		if (batchRef.current.uploadCount === 0) {
			setIsUploading(false)
			setNotice(batchNotice(batchRef.current))
		}
	}
	const upload = async (files: File[]) => {
		batchRef.current = batchWithUpload(batchRef.current, files)
		setIsUploading(true)
		setNotice(undefined)
		const outcome = await runEach(files, uploadMedia)
		const toast = bulkNotes(files, outcome, uploadWords()).toast
		if (toast !== undefined) {
			toaster.show(toast)
		}
		finish(outcome.failures)
		if (outcome.done === 0) {
			return
		}
		if (!focusInDialog()) {
			listRef.current?.focus()
		}
		const endReload = list.onRefresh()
		await refresh().then(endReload, endReload)
	}
	return { isUploading, notice, upload: (files: File[]) => void upload(files) }
}

/**
 * Returns the words of the header button adding files to the library.
 * @returns The button's words in the reader's language.
 */
function addLabel(): string {
	return __('Add Media File', 'gophenberg')
}

/**
 * Renders what the library shows when it holds no item.
 * @param props - Whether a search or a filter narrowed the library, whether an upload runs and what takes the files.
 * @returns The empty state, offering the add button when nothing narrowed the library.
 */
function MediaEmpty({ isListNarrowed, isUploading, upload }: {
	isListNarrowed: boolean
	isUploading: boolean
	upload: (files: File[]) => void
}) {
	if (isListNarrowed) {
		return <ListNoResults />
	}
	return (
		<ListEmpty
			icon={mediaIcon}
			title={__('No media items yet', 'gophenberg')}
			actions={
				<FileButton
					multiple
					variant="solid"
					tone="brand"
					size="default"
					icon={uploadIcon}
					loading={isUploading}
					inputLabel={addLabel()}
					onChoose={upload}
				>
					{addLabel()}
				</FileButton>
			}
		/>
	)
}

/**
 * Returns the listing request a view of the library stands for.
 * @param view - The view the list shows.
 * @param settings - The list settings, absent when they could not be read.
 * @returns The request, leaving the page size to the server while the settings name none.
 */
function listingOf(view: OfferedView<View>, settings: ListSettings | undefined): MediaQuery {
	return { ...mediaListing(view), ...sizedView(view, settings?.list_page_sizes) }
}

/**
 * Holds the view of the library in the address, sized by the settings once they are known, and reads its page.
 * @returns The list view, the fields, the view the fields can draw, the settings and the page query.
 */
function useMediaList() {
	const settings = useListSettings().data
	const fields = useMemo(() => libraryFields(), [])
	const list = useListView<View>({
		fields: ['author'],
		phoneFields: ['author'],
		titleField: 'title',
		mediaField: 'thumbnail',
		sort: { ...MEDIA_SORT },
		perPage: settings?.list_page_size,
		layouts: { wide: 'grid', phone: 'list' },
		layoutSettings: { grid: { layout: { previewSize: PREVIEW_SIZE } } },
	})
	const drawableView = offeredView(list.view, fields, MEDIA_VIEW_GUARD)
	const view = {
		...drawableView,
		perPage: offeredSize(drawableView.perPage, settings?.list_page_sizes, settings?.list_page_size),
	}
	const listingRequest = listingOf(view, settings)
	const libraryQuery = useQuery({
		queryKey: [...mediaQueryKey, 'library', listingRequest],
		queryFn: () => listMedia(listingRequest),
		placeholderData: keepPreviousData,
	})
	return { list, fields, view, settings, libraryQuery }
}

/**
 * Returns the rows, the paging and the page sizes DataViews draws the page of the library with.
 * @param page - The page the server served, absent until it arrives.
 * @param settings - The list settings, absent when they could not be read.
 * @returns The props of the page.
 */
function pageProps(page: MediaPage | undefined, settings: ListSettings | undefined) {
	return {
		data: page?.items ?? NO_ITEMS,
		paginationInfo: paginationOf(page === undefined ? undefined : { total: page.total, limit: page.perPage }),
		config: { perPageSizes: settings?.list_page_sizes ?? [] },
	}
}

/**
 * Returns the handler opening Edit on a file a tap landed on, for a file the session may change, and the file itself
 * in a new tab otherwise, as View does.
 * @param page - The page the list shows, which holds every row a tap can land on.
 * @param mayChange - Whether the session may change a file.
 * @param onEdit - Opens Edit on a file.
 * @returns The handler, given the id of the file tapped.
 */
function openTapped(
	page: MediaPage | undefined,
	mayChange: (item: MediaItem) => boolean,
	onEdit: (item: MediaItem) => void,
) {
	return (id: string) => {
		const tapped = (page as MediaPage).items.find((item) => String(item.id) === id) as MediaItem
		if (mayChange(tapped)) {
			onEdit(tapped)
		} else {
			viewFile(tapped)
		}
	}
}

/**
 * Renders the items of the library, or the failure of their read.
 * @param props - The page query, the list view, the view the fields draw, the fields, the settings, whether the
 *   session may change a file, the handler opening a dialog on files, whether an upload runs, what takes the files and
 *   whether a write reloads the list.
 * @returns The list, or the failure notice.
 */
function MediaList(props: {
	libraryQuery: UseQueryResult<MediaPage>
	list: ListView<View>
	view: OfferedView<View>
	fields: Field<MediaItem>[]
	settings: ListSettings | undefined
	mayChange: (item: MediaItem) => boolean
	openDialog: (dialog: MediaDialogState) => void
	isUploading: boolean
	upload: (files: File[]) => void
	isRefreshing: boolean
}) {
	const actions = useMediaActions(props.mayChange, props.openDialog)
	const { libraryQuery, list, view } = props
	const openEditDialog = (item: MediaItem, trigger: Trigger) =>
		props.openDialog({ action: 'edit', item, trigger })
	if (libraryQuery.isError) {
		return <ErrorNotice>{__('The media library could not be loaded.', 'gophenberg')}</ErrorNotice>
	}
	return (
		<DataViews
			{...pageProps(libraryQuery.data, props.settings)}
			empty={<MediaEmpty isListNarrowed={viewNarrows(view)} isUploading={props.isUploading} upload={props.upload} />}
			fields={props.fields}
			actions={actions}
			view={view}
			onChangeView={list.onChangeView}
			defaultLayouts={list.defaultLayouts}
			selection={list.selection}
			onChangeSelection={openOnTap(
				list,
				openTapped(libraryQuery.data, props.mayChange, (item) => openEditDialog(item, 'row')),
			)}
			isItemClickable={props.mayChange}
			onClickItem={(item: MediaItem) => openEditDialog(item, focusedTrigger())}
			isLoading={libraryQuery.isPending || libraryQuery.isPlaceholderData || props.isRefreshing}
			getItemId={(item: MediaItem) => String(item.id)}
			searchLabel={sprintf(__('Search %(type)s…', 'gophenberg'), {
				type: _x('Media', 'admin section', 'gophenberg').toLowerCase(),
			})}
		/>
	)
}

/**
 * Renders the media library screen.
 * @returns The library screen element.
 */
export function MediaScreen() {
	const { list, fields, view, settings, libraryQuery } = useMediaList()
	const { run, listRef, isRefreshing } = useListRun('media', list.onChangeSelection)
	const tools = useMediaTools(run)
	const mayChange = useMayChange()
	const [dialog, setDialog] = useState<MediaDialogState>()
	const focusBack = useFocusBack(libraryQuery.isFetching, listRef)
	const { isUploading, notice, upload } = useUpload(run, listRef)
	const title = _x('Media', 'admin section', 'gophenberg')
	const uploadLabel = addLabel()
	return (
		<Page
			title={title}
			subtitle={__('Manage the images and files this site holds.', 'gophenberg')}
			actions={
				<FileButton
					multiple
					variant="solid"
					tone="brand"
					icon={uploadIcon}
					loading={isUploading}
					inputLabel={uploadLabel}
					onChoose={upload}
				>
					{uploadLabel}
				</FileButton>
			}
			isList
			listLabel={title}
			listRef={listRef}
		>
			{notice === undefined ? null : (
				<div className="gophenberg-media__notice">
					<ErrorNotice>{notice}</ErrorNotice>
				</div>
			)}
			<MediaList
				libraryQuery={libraryQuery}
				list={list}
				view={view}
				fields={fields}
				settings={settings}
				mayChange={mayChange}
				openDialog={setDialog}
				isUploading={isUploading}
				upload={upload}
				isRefreshing={isRefreshing}
			/>
			<DropZone className="godmin-list-overlay" label={__('Drop files to upload', 'gophenberg')} onFilesDrop={upload} />
			<OpenMediaDialog dialog={dialog} tools={tools} onClose={() => setDialog(undefined)} focusBack={focusBack} />
		</Page>
	)
}
