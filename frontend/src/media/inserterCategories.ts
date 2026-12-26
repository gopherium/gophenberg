// SPDX-License-Identifier: Apache-2.0

import type {
	InserterMediaCategory,
	InserterMediaItem,
	InserterMediaRequest,
	InserterMediaResponse,
} from '@gophenberg/frontend-sdk/editor'
import { __ } from '@wordpress/i18n'

import { listMedia, mediaSrc } from './api'
import type { MediaItem } from './api'
import { bestSubSizeFile, displayFile } from './format'

// previewWidth is the width the inserter draws a media preview at.
const previewWidth = 300

/**
 * Returns a stored media item in the shape the inserter reads.
 * @param item - The item the library holds.
 * @returns The item the inserter previews and places.
 */
export function toInserterItem(item: MediaItem): InserterMediaItem {
	return {
		id: item.id,
		url: mediaSrc(displayFile(item)),
		alt: item.altText,
		caption: item.caption,
		title: item.title,
		previewUrl: mediaSrc(bestSubSizeFile(item, previewWidth)),
	}
}

/**
 * Returns the handler listing stored media of some content types for the inserter.
 * @param mimePrefixes - The content type prefixes the category offers.
 * @returns The fetch the inserter calls.
 */
function storedMediaFetcher(mimePrefixes: string[]) {
	return async (query: InserterMediaRequest): Promise<InserterMediaResponse> => {
		const mediaPage = await listMedia({
			mimes: mimePrefixes,
			search: query.search,
			page: query.page,
			perPage: query.per_page,
		})
		return {
			mediaItems: mediaPage.items.map(toInserterItem),
			totalItems: mediaPage.total,
			totalPages: Math.ceil(mediaPage.total / mediaPage.perPage),
		}
	}
}

export const MEDIA_CATEGORIES: InserterMediaCategory[] = [
	{
		name: 'images',
		labels: {
			get name() {
				return __('Images', 'gophenberg')
			},
			get search_items() {
				return __('Search images', 'gophenberg')
			},
		},
		mediaType: 'image',
		fetch: storedMediaFetcher(['image/']),
	},
	{
		name: 'videos',
		labels: {
			get name() {
				return __('Videos', 'gophenberg')
			},
			get search_items() {
				return __('Search videos', 'gophenberg')
			},
		},
		mediaType: 'video',
		fetch: storedMediaFetcher(['video/']),
	},
	{
		name: 'audio',
		labels: {
			get name() {
				return __('Audio', 'gophenberg')
			},
			get search_items() {
				return __('Search audio', 'gophenberg')
			},
		},
		mediaType: 'audio',
		fetch: storedMediaFetcher(['audio/']),
	},
	{
		name: 'files',
		labels: {
			get name() {
				return __('Files', 'gophenberg')
			},
			get search_items() {
				return __('Search files', 'gophenberg')
			},
		},
		mediaType: 'file',
		fetch: storedMediaFetcher(['application/', 'text/']),
	},
]
