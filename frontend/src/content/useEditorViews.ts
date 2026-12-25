// SPDX-License-Identifier: Apache-2.0

import { useCallback, useId, useState } from 'react'

import type { PreviewWidth } from './editorSetup'

export interface EditorViews {
	isListViewOpen: boolean
	toggleListView: () => void
	preview: PreviewWidth
	setPreview: (width: PreviewWidth) => void
	isSidebarOpen: boolean
	hasSidebarMoved: boolean
	toggleSidebar: () => void
	closeSidebar: () => void
	sidebarId: string
}

/** Whether the sidebar shows, reopens once the window widens, was last set on a narrow window, and moved since load. */
interface SidebarState {
	isOpen: boolean
	reopensOnWidening: boolean
	isWindowNarrow: boolean
	hasMoved: boolean
}

/**
 * Returns the sidebar once the window crosses the editor breakpoint, closed on narrowing and reopened on widening.
 * @param state - The sidebar before the crossing.
 * @param isNarrow - Whether the window is now below the breakpoint.
 * @returns The sidebar after the crossing.
 */
function sidebarAfterCrossing(state: SidebarState, isNarrow: boolean): SidebarState {
	if (isNarrow) {
		return { isOpen: false, reopensOnWidening: state.isOpen, isWindowNarrow: isNarrow, hasMoved: true }
	}
	return {
		isOpen: state.isOpen || state.reopensOnWidening,
		reopensOnWidening: false,
		isWindowNarrow: isNarrow,
		hasMoved: true,
	}
}

/**
 * Holds the views the editor chrome offers over the post being edited.
 * @param isNarrow - Whether the window is below the editor breakpoint.
 * @returns The state of the list view, of the preview width and of the settings sidebar.
 */
export function useEditorViews(isNarrow: boolean): EditorViews {
	const [isListViewOpen, setIsListViewOpen] = useState(false)
	const [preview, setPreview] = useState<PreviewWidth>('desktop')
	const [sidebar, setSidebar] = useState<SidebarState>({
		isOpen: !isNarrow,
		reopensOnWidening: false,
		isWindowNarrow: isNarrow,
		hasMoved: false,
	})
	const sidebarId = useId()
	if (sidebar.isWindowNarrow !== isNarrow) {
		setSidebar(sidebarAfterCrossing(sidebar, isNarrow))
	}
	const toggleListView = useCallback(() => setIsListViewOpen((isOpen) => !isOpen), [])
	const toggleSidebar = useCallback(
		() => setSidebar((state) => ({ ...state, isOpen: !state.isOpen, hasMoved: true })),
		[],
	)
	const closeSidebar = useCallback(() => setSidebar((state) => ({ ...state, isOpen: false, hasMoved: true })), [])
	return {
		isListViewOpen,
		toggleListView,
		preview,
		setPreview,
		isSidebarOpen: sidebar.isOpen,
		hasSidebarMoved: sidebar.hasMoved,
		toggleSidebar,
		closeSidebar,
		sidebarId,
	}
}
