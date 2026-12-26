// SPDX-License-Identifier: Apache-2.0

import { expect, test } from 'vitest'

import { changedFieldValues, sameFieldValues } from '../content/fieldValues'

test('holds two sets of scalar values equal when every key matches', () => {
	expect(sameFieldValues({ color: 'red', doors: 4 }, { color: 'red', doors: 4 })).toBe(true)
	expect(sameFieldValues({ color: 'red' }, { color: 'blue' })).toBe(false)
})

test('parts two sets declaring different keys', () => {
	expect(sameFieldValues({ color: 'red' }, { color: 'red', doors: 4 })).toBe(false)
	expect(sameFieldValues({ color: 'red', doors: 4 }, { color: 'red' })).toBe(false)
})

test('holds two relation lists equal when they name the same targets in order', () => {
	expect(sameFieldValues({ categories: ['a', 'b'] }, { categories: ['a', 'b'] })).toBe(true)
	expect(sameFieldValues({ categories: ['a', 'b'] }, { categories: ['b', 'a'] })).toBe(false)
	expect(sameFieldValues({ categories: ['a'] }, { categories: ['a', 'b'] })).toBe(false)
})

test('parts a relation list from a value that is no list', () => {
	expect(sameFieldValues({ categories: ['a'] }, { categories: 'a' })).toBe(false)
	expect(sameFieldValues({ categories: 'a' }, { categories: ['a'] })).toBe(false)
})

test('matches sections and rows holding the same values', () => {
	expect(sameFieldValues({ hero: { heading: 'Welcome' } }, { hero: { heading: 'Welcome' } })).toBe(true)
	expect(sameFieldValues({ slides: [{ color: 'red' }] }, { slides: [{ color: 'red' }] })).toBe(true)
	expect(changedFieldValues({ hero: { heading: 'Welcome' } }, { hero: { heading: 'Welcome' } })).toEqual({})
})

test('tells sections and rows apart by any value inside them', () => {
	const slides = [{ color: 'red' }, { color: 'blue' }]

	expect(sameFieldValues({ hero: { heading: 'Goodbye' } }, { hero: { heading: 'Welcome' } })).toBe(false)
	expect(sameFieldValues({ slides }, { slides: [{ color: 'red' }, { color: 'green' }] })).toBe(false)
	expect(changedFieldValues({ hero: { heading: 'Goodbye' } }, { hero: { heading: 'Welcome' } })).toEqual({
		hero: { heading: 'Goodbye' },
	})
})

test('tells sections and rows apart when a cleared value sits under another key', () => {
	const rows = [{ banner: null }, { gallery: null }]
	const swappedRows = [{ gallery: null }, { banner: null }]

	expect(sameFieldValues({ hero: { caption: null } }, { hero: { heading: 'Welcome' } })).toBe(false)
	expect(sameFieldValues({ hero: { heading: 'Welcome' } }, { hero: { caption: null } })).toBe(false)
	expect(changedFieldValues({ hero: { caption: null } }, { hero: { heading: 'Welcome' } })).toEqual({
		hero: { caption: null },
	})
	expect(changedFieldValues({ rows: swappedRows }, { rows })).toEqual({ rows: swappedRows })
})

test('tells an empty list from an empty section', () => {
	expect(sameFieldValues({ slides: [] }, { slides: [] })).toBe(true)
	expect(sameFieldValues({ slides: [] }, { slides: {} })).toBe(false)
})

test('matches null with undefined and tells null apart from a missing key and from a section', () => {
	expect(sameFieldValues({ hero: null }, { hero: undefined })).toBe(true)
	expect(sameFieldValues({ hero: undefined }, { hero: null })).toBe(true)
	expect(sameFieldValues({ hero: null }, {})).toBe(false)
	expect(sameFieldValues({ hero: null }, { hero: { heading: 'Welcome' } })).toBe(false)
	expect(sameFieldValues({ hero: { heading: 'Welcome' } }, { hero: null })).toBe(false)
})

test('takes only the values that moved', () => {
	const settled = { color: 'red', doors: 4, categories: ['a'] }

	expect(changedFieldValues({ ...settled, color: 'blue' }, settled)).toEqual({ color: 'blue' })
	expect(changedFieldValues(settled, settled)).toEqual({})
	expect(changedFieldValues({ ...settled, categories: ['a'] }, settled)).toEqual({})
	expect(changedFieldValues({ ...settled, color: null }, settled)).toEqual({ color: null })
})
