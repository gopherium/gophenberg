// SPDX-License-Identifier: Apache-2.0

import { EDGE_BREAKPOINT, SHEET_BREAKPOINT, TITLE_BREAKPOINT } from '@gopherium/godmin'
import { setViewport } from '@gopherium/godmin/testing'
import { act, renderHook } from '@testing-library/react'
import { expect, onTestFinished, test, vi } from 'vitest'

import { useEditorBreakpoints } from '../content/useEditorBreakpoints'

/** What the hook reads at each width either side of a breakpoint. */
const BANDS = [
	{ width: 403, isNarrow: true, showsSaveIcon: true, shortensDocumentBar: true, hidesDocumentBar: true },
	{ width: 404, isNarrow: true, showsSaveIcon: true, shortensDocumentBar: true, hidesDocumentBar: false },
	{ width: 599, isNarrow: true, showsSaveIcon: true, shortensDocumentBar: true, hidesDocumentBar: false },
	{ width: 600, isNarrow: true, showsSaveIcon: false, shortensDocumentBar: true, hidesDocumentBar: false },
	{ width: 601, isNarrow: true, showsSaveIcon: false, shortensDocumentBar: false, hidesDocumentBar: false },
	{ width: 781, isNarrow: true, showsSaveIcon: false, shortensDocumentBar: false, hidesDocumentBar: false },
	{ width: 782, isNarrow: false, showsSaveIcon: false, shortensDocumentBar: false, hidesDocumentBar: false },
]

test('reads the window as a desktop by default', () => {
	const { result } = renderHook(() => useEditorBreakpoints())

	expect(result.current).toEqual({
		isNarrow: false,
		showsSaveIcon: false,
		shortensDocumentBar: false,
		hidesDocumentBar: false,
	})
})

test('reads the window as the narrowest phone when every query matches', () => {
	setViewport({ matches: true })

	const { result } = renderHook(() => useEditorBreakpoints())

	expect(result.current).toEqual({
		isNarrow: true,
		showsSaveIcon: true,
		shortensDocumentBar: true,
		hidesDocumentBar: true,
	})
})

test('asks the queries the godmin breakpoints build', () => {
	const matchMediaSpy = vi.spyOn(window, 'matchMedia')
	onTestFinished(() => matchMediaSpy.mockRestore())

	renderHook(() => useEditorBreakpoints())

	expect(new Set(matchMediaSpy.mock.calls.map(([query]) => query))).toEqual(
		new Set([
			`(max-width: ${EDGE_BREAKPOINT - 1}px)`,
			`(max-width: ${SHEET_BREAKPOINT - 1}px)`,
			`(max-width: ${SHEET_BREAKPOINT}px)`,
			`(max-width: ${TITLE_BREAKPOINT - 1}px)`,
		]),
	)
})

test.each(BANDS)('reads a window $width pixels wide', ({ width, ...flags }) => {
	setViewport({ width })

	const { result } = renderHook(() => useEditorBreakpoints())

	expect(result.current).toEqual(flags)
})

test('follows the window as it narrows past the editor breakpoint', () => {
	setViewport({ width: 1280 })
	const { result } = renderHook(() => useEditorBreakpoints())

	act(() => setViewport({ width: 390 }))

	expect(result.current.isNarrow).toBe(true)
})
