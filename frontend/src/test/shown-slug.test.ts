// SPDX-License-Identifier: Apache-2.0

import { expect, test } from 'vitest'

import { shownSlug } from '../content/shownSlug'

const TITLE = 'Summer Opening Hours'

test.each([
	{ slug: 'untitled', condition: 'the slug of no title' },
	{ slug: 'untitled-12', condition: 'a numbered one' },
	{ slug: 'untitled-2-2', condition: 'one numbered under two parents' },
	{ slug: 'untitled-019fb0000000700080000000000000ff', condition: 'one carrying an id' },
	{ slug: 'untitled-2-trashed-a1b2c3d4', condition: 'one the trash marked' },
])('shows the slug of the title for $condition', ({ slug }) => {
	expect(shownSlug({ slug, title: TITLE, status: 'draft', publishedAt: null })).toBe('summer-opening-hours')
})

test.each([
	{ slug: 'hours', condition: 'an author chose' },
	{ slug: 'untitled-poems', condition: 'starting like that of no title' },
	{ slug: 'still-untitled', condition: 'ending like that of no title' },
])('keeps a slug $condition', ({ slug }) => {
	expect(shownSlug({ slug, title: TITLE, status: 'draft', publishedAt: null })).toBe(slug)
})

test('shows every word of a long title in another alphabet', () => {
	const words = ['я'.repeat(20), 'ю'.repeat(20)]
	const title = words.join(' - ')

	expect(shownSlug({ slug: 'untitled', title, status: 'draft', publishedAt: null })).toBe(words.join('-'))
})

test('keeps the slug a post was published under', () => {
	const publishedAt = '2026-08-01T10:00:00Z'

	expect(shownSlug({ slug: 'untitled', title: TITLE, status: 'published', publishedAt })).toBe('untitled')
})

test('keeps the slug a post was made private under', () => {
	expect(shownSlug({ slug: 'untitled', title: TITLE, status: 'private', publishedAt: null })).toBe('untitled')
})

test.each(['', '???'])('keeps the slug while the title %j gives none', (title) => {
	expect(shownSlug({ slug: 'untitled-2', title, status: 'draft', publishedAt: null })).toBe('untitled-2')
})
