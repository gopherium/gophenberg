// SPDX-License-Identifier: Apache-2.0

import { EDGE_BREAKPOINT, SHEET_BREAKPOINT, TITLE_BREAKPOINT, useMediaQuery } from '@gopherium/godmin'

export interface EditorBreakpoints {
	isNarrow: boolean
	showsSaveIcon: boolean
	shortensDocumentBar: boolean
	hidesDocumentBar: boolean
}

/**
 * Reads which of the WordPress editor breakpoints the window sits below.
 * @returns Whether the editor is narrow, shows its save control as an icon, shortens its document bar or hides it.
 */
export function useEditorBreakpoints(): EditorBreakpoints {
	return {
		isNarrow: useMediaQuery(`(max-width: ${EDGE_BREAKPOINT - 1}px)`),
		showsSaveIcon: useMediaQuery(`(max-width: ${SHEET_BREAKPOINT - 1}px)`),
		shortensDocumentBar: useMediaQuery(`(max-width: ${SHEET_BREAKPOINT}px)`),
		hidesDocumentBar: useMediaQuery(`(max-width: ${TITLE_BREAKPOINT - 1}px)`),
	}
}
