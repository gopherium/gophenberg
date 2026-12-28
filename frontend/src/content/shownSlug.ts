// SPDX-License-Identifier: Apache-2.0

import { cleanForSlug } from '@wordpress/url'

import type { Post } from './api'

/** Matches the slug of a post stored without a title, with the numbers, the id and the trash marks the server adds. */
const UNTITLED_SLUG_PATTERN = /^untitled(-\d+)*(-[0-9a-f]{32})?(-trashed-[a-z0-9]{8})*$/

/**
 * Returns the slug of a title, each word cleaned on its own so that a long title of any alphabet keeps them all.
 * @param title - The title of the post.
 * @returns The slug, empty when the title holds no slug characters.
 */
function slugOfTitle(title: string): string {
	return title.split(/\s/).map((word) => cleanForSlug(word)).filter((word) => word !== '').join('-')
}

/**
 * Returns the slug the admin shows, that of the title while a post stored without a title is unpublished.
 * @param post - The slug, the title and the publication date of the post.
 * @returns The slug to show.
 */
export function shownSlug({ slug, title, publishedAt }: Pick<Post, 'slug' | 'title' | 'publishedAt'>): string {
	const titleSlug = publishedAt === null && UNTITLED_SLUG_PATTERN.test(slug) ? slugOfTitle(title) : ''
	return titleSlug || slug
}
