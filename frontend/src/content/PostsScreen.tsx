// SPDX-License-Identifier: Apache-2.0

import { Button, CHANGE_OTHERS_WORK, Menu, can, post, trash } from '@gophenberg/frontend-sdk'
import type { Session } from '@gophenberg/frontend-sdk'
import { DataViews } from '@gophenberg/frontend-sdk/dataviews'
import type { Action, Field, View } from '@gophenberg/frontend-sdk/dataviews'
import { __, sprintf } from '@wordpress/i18n'
import {
	ErrorNotice,
	ListEmpty,
	ListNoResults,
	LoadingScreen,
	Page,
	offeredSize,
	offeredView,
	paginationOf,
	sizedView,
	useFocusBack,
	useListRun,
	useToaster,
	viewNarrows,
} from '@gopherium/godmin'
import type { OfferedView } from '@gopherium/godmin'
import { openOnTap, useListView } from '@gopherium/godmin/router'
import type { ListView } from '@gopherium/godmin/router'
import { useSession } from '@gopherium/react-auth'
import { useQuery } from '@tanstack/react-query'
import type { QueryKey, UseQueryResult } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'

import { MoreOptionsMenu } from '../MoreOptionsMenu'
import type { ListSettings } from '../settings/api'
import { useListSettings } from '../settings/useListSettings'
import { OpenPostDialog, usePostActions, usePostTools } from './actions'
import type { PostDialogState } from './actions'
import { listPosts } from './api'
import type { Post, PostPage, PostQuery } from './api'
import { EmptyTrashConfirm, useTrashEmptying } from './EmptyTrash'
import { useShareListRun } from './listOnShow'
import {
	OPENING_SORT,
	PHONE_COLUMNS,
	POST_VIEW_GUARD,
	TABLE_LAYOUT,
	levelOf,
	openingColumns,
	postFields,
	postNarrowing,
} from './fields'
import { typesQueryKey } from './nav'
import { StatusTabs } from './StatusTabs'
import { addLabelOf, pluralOf, typeText } from './typeText'
import { listTypes } from './types'
import type { ContentType } from './types'
import { useAddNew } from './useAddNew'
import { useContentType } from './useContentType'

/** The rows a list holds before its first page arrives. */
const NO_POSTS: Post[] = []

/** The statuses the All tab asks for: every one but the trash and the posts nobody saved yet. */
const ALL_TAB_STATUSES = 'draft,pending,private,scheduled,published'

/**
 * Reports whether the list offers to empty the trash.
 * @param status - The status the list shows.
 * @param page - The page the list shows, absent until it arrives.
 * @param trashTotal - How many items the trash of the type holds, 0 until the count arrives.
 * @param session - The signed in account, or nothing.
 * @returns Whether the empty trash control shows, which takes a page showing rows, as WordPress offers it, and a
 *   count for its confirm to name.
 */
function offersEmptyTrash(
	status: string,
	page: PostPage | undefined,
	trashTotal: number,
	session: Session | null | undefined,
): boolean {
	return status === 'trash' && (page?.items.length ?? 0) > 0 && trashTotal > 0 && can(session, CHANGE_OTHERS_WORK)
}

/**
 * Reports whether a query read the list of the given type and status.
 * @param queryKey - The key of the query, absent before any query ran.
 * @param typeKey - The key of the type the list shows.
 * @param status - The status the list shows.
 * @returns Whether the query read that same list.
 */
function readsList(queryKey: QueryKey | undefined, typeKey: string, status: string): boolean {
	return queryKey?.[1] === typeKey && queryKey[2] === status
}

/**
 * Reads the page of posts a request asks for once the type registry answered.
 * @param typeKey - The key of the type the list shows.
 * @param status - The status the list shows.
 * @param listingRequest - The search, sort, page and filters to ask for.
 * @returns The page query, whether the list waits for the registry and whether the registry holds the type.
 */
function usePostPage(typeKey: string, status: string, listingRequest: PostQuery) {
	const typesQuery = useQuery({ queryKey: typesQueryKey, queryFn: listTypes })
	const postsRequest = { ...listingRequest, type: typeKey, status: status === '' ? ALL_TAB_STATUSES : status }
	const postsQuery = useQuery({
		queryKey: ['posts', typeKey, status, postsRequest],
		queryFn: () => listPosts(postsRequest),
		enabled: typesQuery.isFetched,
		placeholderData: (previousData, previousQuery) => (
			readsList(previousQuery?.queryKey, typeKey, status) ? previousData : undefined
		),
	})
	return {
		postsQuery,
		isRegistryPending: !typesQuery.isFetched,
		isTypeRegistered: typesQuery.data?.some((registeredType) => registeredType.key === typeKey) === true,
	}
}

/**
 * Reads how many items the trash of a type holds, whatever narrows the list, under the posts family a run refreshes.
 * @param typeKey - The key of the type the list shows.
 * @param status - The status the list shows, the count read only in the trash.
 * @returns The count, 0 until it arrives.
 */
function useTrashTotal(typeKey: string, status: string): number {
	const trashTotalQuery = useQuery({
		queryKey: ['posts', typeKey, 'trash', 'total'],
		queryFn: () => listPosts({ type: typeKey, status: 'trash', perPage: 1 }),
		enabled: status === 'trash',
		select: (page) => page.total,
	})
	return trashTotalQuery.data ?? 0
}

/**
 * Returns the listing request a view stands for.
 * @param view - The view the list shows.
 * @param settings - The list settings, absent when they could not be read.
 * @returns The request, leaving the page size to the server while the settings name none.
 */
function listingOf(view: OfferedView<View>, settings: ListSettings | undefined): PostQuery {
	return {
		search: view.search,
		...sizedView(view, settings?.list_page_sizes),
		orderBy: view.sort?.field,
		order: view.sort?.direction,
		orderHierarchy: view.showLevels,
		...postNarrowing(view.filters),
	}
}

/**
 * Reports whether a list keeps the order it opens in, the only order a nesting type draws its levels in.
 * @param view - The view the address and the reader hold.
 * @returns Whether the view sorts as the list opens.
 */
function opensSorted(view: View): boolean {
	return view.sort?.field === OPENING_SORT.field && view.sort.direction === OPENING_SORT.direction
}

/**
 * Holds the view of a type's list in the address, sized by the settings once they are known, and reads its page.
 * @param contentType - The type the list shows.
 * @param status - The status the list shows.
 * @returns The list view, the columns, the view the columns can draw, the settings, the page query, whether the list
 *   waits for the type registry and whether the registry holds the type.
 */
function usePostList(contentType: ContentType, status: string) {
	const settings = useListSettings().data
	const columns = useMemo(() => postFields(contentType), [contentType])
	const list = useListView<View>({
		fields: openingColumns(columns),
		phoneFields: PHONE_COLUMNS,
		titleField: 'title',
		descriptionField: 'excerpt',
		sort: { ...OPENING_SORT },
		perPage: settings?.list_page_size,
		layoutSettings: { table: TABLE_LAYOUT },
	})
	const drawableView = offeredView(list.view, columns, POST_VIEW_GUARD)
	const view = {
		...drawableView,
		perPage: offeredSize(drawableView.perPage, settings?.list_page_sizes, settings?.list_page_size),
		showLevels: contentType.hierarchical && opensSorted(drawableView),
	}
	return { list, columns, view, settings, ...usePostPage(contentType.key, status, listingOf(view, settings)) }
}

/**
 * Returns the columns a status shows, its own status column only on All, since every other tab holds one status.
 * @param columns - The columns the list offers.
 * @param status - The status the list shows.
 * @returns The columns DataViews draws.
 */
function columnsOn(columns: Field<Post>[], status: string): Field<Post>[] {
	return status === '' ? columns : columns.filter((column) => column.id !== 'status')
}

/**
 * Returns the sentence shown under the title of a list.
 * @param contentType - The type the list shows.
 * @returns The type's own description, or a sentence of the admin's when it holds none.
 */
function subtitleOf(contentType: ContentType): string {
	if (contentType.description.trim() === '') {
		return __('Manage the items of this content type.', 'gophenberg')
	}
	return typeText(contentType, 'description', contentType.description)
}

/**
 * Returns the rows, the paging, the page sizes and the levels DataViews draws the page of a list with.
 * @param contentType - The type the list shows.
 * @param page - The page the server served, absent until it arrives.
 * @param settings - The list settings, absent when they could not be read.
 * @returns The props of the page.
 */
function pageProps(contentType: ContentType, page: PostPage | undefined, settings: ListSettings | undefined) {
	return {
		data: page?.items ?? NO_POSTS,
		paginationInfo: paginationOf(page === undefined ? undefined : { total: page.total, limit: page.perPage }),
		config: { perPageSizes: settings?.list_page_sizes ?? [] },
		getItemLevel: contentType.hierarchical ? levelOf(contentType) : undefined,
	}
}

/**
 * Returns the words an empty tab shows, read fresh so the loaded catalogue answers.
 * @returns The title of each tab other than All and Trash, keyed by its status.
 */
function emptyTabTitles(): Record<string, string> {
	return {
		published: __('No published items', 'gophenberg'),
		draft: __('No drafts', 'gophenberg'),
		pending: __('No pending items', 'gophenberg'),
		private: __('No private items', 'gophenberg'),
	}
}

/**
 * Renders what a list shows when it holds no item.
 * @param props - The view and the status the list shows, and its add button, if any.
 * @returns The empty state: no results for a search or a filter, the words of a tab, else the add button.
 */
function PostsEmpty({ view, status, addButton }: { view: OfferedView<View>, status: string, addButton: ReactNode }) {
	if (viewNarrows(view)) {
		return <ListNoResults />
	}
	if (status === 'trash') {
		return <ListEmpty icon={trash} title={__('Trash is empty', 'gophenberg')} />
	}
	if (status !== '') {
		return <ListEmpty icon={post} title={emptyTabTitles()[status]} />
	}
	return <ListEmpty icon={post} title={__('No items yet', 'gophenberg')} actions={addButton} />
}

/**
 * Renders the rows of a type's list, or the failure of their read.
 * @param props - The type and status shown, the page query, the add button of an empty list, the list view, the view
 *   the columns draw, the columns, the settings, the row actions and whether a write reloads the list.
 * @returns The list, or the failure notice.
 */
function PostsTable(props: {
	contentType: ContentType
	status: string
	postsQuery: UseQueryResult<PostPage>
	addButton: ReactNode
	list: ListView<View>
	view: OfferedView<View>
	columns: Field<Post>[]
	settings: ListSettings | undefined
	actions: Action<Post>[]
	isRefreshing: boolean
}) {
	const navigate = useNavigate()
	const { contentType, postsQuery, list } = props
	if (postsQuery.isError) {
		return <ErrorNotice>{__('Items could not be loaded.', 'gophenberg')}</ErrorNotice>
	}
	return (
		<DataViews
			key={contentType.key}
			{...pageProps(contentType, postsQuery.data, props.settings)}
			empty={<PostsEmpty view={props.view} status={props.status} addButton={props.addButton} />}
			fields={columnsOn(props.columns, props.status)}
			actions={props.actions}
			view={props.view}
			onChangeView={list.onChangeView}
			defaultLayouts={list.defaultLayouts}
			selection={list.selection}
			onChangeSelection={openOnTap(list, (postId) => {
				void navigate({ to: '/content/$typeKey/$postId/edit', params: { typeKey: contentType.key, postId } })
			})}
			renderItemLink={({ item, ...link }) => (
				<Link to="/content/$typeKey/$postId/edit" params={{ typeKey: item.type, postId: item.id }} {...link} />
			)}
			isLoading={postsQuery.isPending || postsQuery.isPlaceholderData || props.isRefreshing}
			getItemId={(post) => post.id}
			searchLabel={sprintf(__('Search %(type)s…', 'gophenberg'), { type: pluralOf(contentType).toLowerCase() })}
		/>
	)
}

/**
 * Renders the add button of a list, its failure shown in a toast like the failure of any write.
 * @param props - The type the list shows, the mutation creating an auto-draft of it, shared by both add buttons, and
 *   the button size, compact when absent, as a page header button.
 * @returns The add button.
 */
function AddNewButton({ contentType, createAutoDraftMutation, size = 'compact' }: {
	contentType: ContentType
	createAutoDraftMutation: ReturnType<typeof useAddNew>
	size?: 'compact' | 'default'
}) {
	const toaster = useToaster()
	return (
		<Button
			variant="solid"
			size={size}
			loading={createAutoDraftMutation.isPending}
			onClick={() => createAutoDraftMutation.mutate(undefined, { onError: (failure) => toaster.show(failure.message) })}
		>
			{addLabelOf(contentType)}
		</Button>
	)
}

/**
 * Returns the handler taking posts off the ticked rows of a list, every other tick kept.
 * @param list - The list view the screen holds.
 * @returns The handler, given the ids of the posts, the same for as long as the screen stays.
 */
function useDeselect(list: ListView<View>): (ids: string[]) => void {
	const selectedIds = useRef(list.selection)
	useLayoutEffect(() => {
		selectedIds.current = list.selection
	})
	const { onChangeSelection } = list
	return useCallback(
		(ids: string[]) => {
			selectedIds.current = selectedIds.current.filter((id) => !ids.includes(id))
			onChangeSelection(selectedIds.current)
		},
		[onChangeSelection],
	)
}

/**
 * Holds the dialog the screen keeps open on the picked posts, closed when the list moves to another type.
 * @param typeKey - The key of the type the list shows.
 * @returns The open dialog, none while no dialog is open, beside the setter that opens or closes one.
 */
function useRowDialog(typeKey: string) {
	const [dialog, setDialog] = useState<PostDialogState>()
	const [previousTypeKey, setPreviousTypeKey] = useState(typeKey)
	if (previousTypeKey !== typeKey) {
		setPreviousTypeKey(typeKey)
		setDialog(undefined)
	}
	return [dialog, setDialog] as const
}

/**
 * Renders the list screen of a content type.
 * @returns The list screen element.
 */
export function PostsScreen() {
	const contentType = useContentType()
	const tabStatus = useSearch({ strict: false, select: (search) => search.status })
	const status = tabStatus ?? ''
	const {
		list, columns, view, settings, postsQuery, isRegistryPending, isTypeRegistered,
	} = usePostList(contentType, status)
	const { run, listRef, isRefreshing } = useListRun(`${contentType.key} ${status}`, list.onChangeSelection)
	useShareListRun(run)
	const focusBack = useFocusBack(postsQuery.isFetching, listRef)
	const tools = usePostTools(run, useDeselect(list))
	const [dialog, setDialog] = useRowDialog(contentType.key)
	const actions = usePostActions(status, contentType, tools, setDialog)
	const trashTotal = useTrashTotal(contentType.key, status)
	const session = useSession().data
	const isEmptyTrashOffered = offersEmptyTrash(status, postsQuery.data, trashTotal, session)
	const trashEmptying = useTrashEmptying(contentType.key, isEmptyTrashOffered, run)
	const createAutoDraftMutation = useAddNew(contentType)
	return (
		<Page
			title={pluralOf(contentType)}
			subtitle={isRegistryPending ? undefined : subtitleOf(contentType)}
			actions={
				<>
					{isTypeRegistered ? (
						<AddNewButton contentType={contentType} createAutoDraftMutation={createAutoDraftMutation} />
					) : null}
					{isEmptyTrashOffered ? (
						<MoreOptionsMenu key={contentType.key} isBusy={trashEmptying.isEmptying}>
							<Menu.Item onClick={trashEmptying.openConfirm}>
								<Menu.ItemLabel>{__('Empty Trash', 'gophenberg')}</Menu.ItemLabel>
							</Menu.Item>
						</MoreOptionsMenu>
					) : null}
				</>
			}
			tabs={<StatusTabs current={tabStatus} />}
			isList
			listLabel={pluralOf(contentType)}
			listRef={listRef}
		>
			{isRegistryPending ? (
				<LoadingScreen label={__('Loading the screen.', 'gophenberg')} />
			) : (
				<>
					<PostsTable
						contentType={contentType}
						status={status}
						postsQuery={postsQuery}
						addButton={isTypeRegistered ? (
							<AddNewButton contentType={contentType} createAutoDraftMutation={createAutoDraftMutation} size="default" />
						) : null}
						list={list}
						view={view}
						columns={columns}
						settings={settings}
						actions={actions}
						isRefreshing={isRefreshing}
					/>
					<OpenPostDialog dialog={dialog} tools={tools} onClose={() => setDialog(undefined)} focusBack={focusBack} />
					{trashEmptying.isConfirmOpen ? (
						<EmptyTrashConfirm
							count={trashTotal}
							onConfirm={trashEmptying.emptyTrash}
							onClose={trashEmptying.closeConfirm}
						/>
					) : null}
				</>
			)}
		</Page>
	)
}
