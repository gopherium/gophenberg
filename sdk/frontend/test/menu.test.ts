// SPDX-License-Identifier: Apache-2.0

import * as wpds from '@wordpress/ui'
import { expect, test } from 'vitest'

import { Menu } from '../index'

test('hands plugins the menu WPDS opens from a button', () => {
	expect(Menu).toBe(wpds.Menu)
})
