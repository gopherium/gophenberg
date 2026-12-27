// SPDX-License-Identifier: Apache-2.0

import { expect, test, vi } from 'vitest'

import { CANVAS_STYLES } from '../editor/styles'

vi.mock('@wordpress/components/build-style/style.css?inline', () => ({ default: 'components/style.css' }))
vi.mock('@wordpress/block-library/build-style/style.css?inline', () => ({ default: 'block-library/style.css' }))
vi.mock('@wordpress/block-editor/build-style/content.css?inline', () => ({ default: 'block-editor/content.css' }))
vi.mock('@wordpress/block-library/build-style/theme.css?inline', () => ({ default: 'block-library/theme.css' }))
vi.mock('@wordpress/block-library/build-style/editor.css?inline', () => ({ default: 'block-library/editor.css' }))

test('loads the WordPress stylesheets into the canvas in the order WordPress loads them, before our own', () => {
	const firstSheets = CANVAS_STYLES.slice(0, 5).map((entry) => entry.css)

	expect(firstSheets).toEqual([
		'components/style.css',
		'block-library/style.css',
		'block-editor/content.css',
		'block-library/theme.css',
		'block-library/editor.css',
	])
})
