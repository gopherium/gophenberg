// SPDX-License-Identifier: Apache-2.0

import { expect, test } from 'vitest'

import { pointersOf } from '../content/PointersList'

const NEWS = { id: '019fb000-0000-7000-8000-0000000000a1', title: 'News', type: 'category' }

test('reads the items a backlinks field holds', () => {
	expect(pointersOf([NEWS])).toEqual([NEWS])
})

test('reads nothing when the field holds no list at all', () => {
	expect(pointersOf(undefined)).toEqual([])
	expect(pointersOf('a')).toEqual([])
})

test('leaves out an entry carrying no identity of its own', () => {
	expect(pointersOf([NEWS, 'a', null, {}, { id: NEWS.id }])).toEqual([NEWS])
})

test('names an item by its id when it carries no title', () => {
	expect(pointersOf([{ id: NEWS.id, type: 'category' }])).toEqual([
		{ id: NEWS.id, title: NEWS.id, type: 'category' },
	])
})
