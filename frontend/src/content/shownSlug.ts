// SPDX-License-Identifier: Apache-2.0

import { cleanForSlug } from '@wordpress/url'

import type { Post } from './api'

/** Matches the slug of a post stored without a title, with the numbers, the id and the trash marks the server adds. */
const UNTITLED_SLUG_PATTERN = /^untitled(-\d+)*(-[0-9a-f]{32})?(-trashed-[a-z0-9]{8})*$/

/**
 * Returns the slug of a title.
 * @param title - The title of the post.
 * @returns The slug, empty when the title holds no slug characters.
 */
function slugOfTitle(title: string): string {
	return title.split(/\s/).map((word) => cleanForSlug(word)).filter((word) => word !== '').join('-')
}

/**
 * Returns the slug the admin shows, that of the title until a post stored without one is published or made private.
 * @param post - The slug, the title, the status and the publication date of the post.
 * @returns The slug to show.
 */
export function shownSlug({
	slug,
	title,
	status,
	publishedAt,
}: Pick<Post, 'slug' | 'title' | 'status' | 'publishedAt'>): string {
	const isFollowingTitle = publishedAt === null && status !== 'private' && UNTITLED_SLUG_PATTERN.test(slug)
	const titleSlug = isFollowingTitle ? slugOfTitle(title) : ''
	return titleSlug || slug
}
