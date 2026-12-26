// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { expect, test } from 'vitest'

import { MEDIA_CATEGORIES, toInserterItem } from '../media/inserterCategories'

const HARBOR = {
	id: 7,
	type: 'image',
	file: '2026/08/harbor.jpg',
	title: 'Harbor at dawn',
	alt_text: 'Boats at sunrise',
	caption: 'Before the market opens',
	mime_type: 'image/jpeg',
	width: 1600,
	height: 1000,
	filesize: 254000,
	sizes: {
		medium: {
			file: '2026/08/harbor-300x188.jpg',
			width: 300,
			height: 188,
			mime_type: 'image/jpeg',
			filesize: 20000,
		},
	},
	updated_at: '2026-08-10T10:00:00Z',
}

test('offers the kinds under the names WordPress groups as its media library', () => {
	expect(MEDIA_CATEGORIES.map((category) => [category.name, category.mediaType])).toEqual([
		['images', 'image'],
		['videos', 'video'],
		['audio', 'audio'],
		['files', 'file'],
	])
	for (const category of MEDIA_CATEGORIES) {
		expect(category.labels.name).not.toBe('')
	}
})

test('asks the library for the kind, page and page size the inserter wants', async () => {
	let requestedURL = ''
	server.use(
		http.get('/api/media', ({ request }) => {
			requestedURL = request.url
			return HttpResponse.json({ items: [HARBOR], total: 31, per_page: 30 })
		}),
	)

	const mediaPage = await MEDIA_CATEGORIES[0].fetch({ per_page: 30, page: 2, search: 'harbor' })

	const params = new URL(requestedURL).searchParams
	expect(params.get('mime')).toBe('image/')
	expect(params.get('search')).toBe('harbor')
	expect(params.get('page')).toBe('2')
	expect(params.get('per_page')).toBe('30')
	expect(mediaPage).toEqual({
		mediaItems: [expect.objectContaining({ id: 7, title: 'Harbor at dawn' })],
		totalItems: 31,
		totalPages: 2,
	})
})

test('asks the first page when the inserter names none', async () => {
	let requestedURL = ''
	server.use(
		http.get('/api/media', ({ request }) => {
			requestedURL = request.url
			return HttpResponse.json({ items: [], total: 0, per_page: 10 })
		}),
	)

	await MEDIA_CATEGORIES[1].fetch({})

	const params = new URL(requestedURL).searchParams
	expect(params.get('mime')).toBe('video/')
	expect(params.get('search')).toBeNull()
	expect(params.get('per_page')).toBeNull()
})

test('asks for the documents and texts of the library as files', async () => {
	let requestedURL = ''
	server.use(
		http.get('/api/media', ({ request }) => {
			requestedURL = request.url
			return HttpResponse.json({ items: [], total: 0, per_page: 10 })
		}),
	)

	await MEDIA_CATEGORIES[3].fetch({})

	expect(new URL(requestedURL).searchParams.get('mime')).toBe('application/,text/')
})

test('shapes a stored item the way the inserter reads it', () => {
	const shaped = toInserterItem({
		id: 7,
		type: 'image',
		file: '2026/08/harbor.jpg',
		title: 'Harbor at dawn',
		altText: 'Boats at sunrise',
		caption: 'Before the market opens',
		description: '',
		mimeType: 'image/jpeg',
		width: 1600,
		height: 1000,
		filesize: 254000,
		sizes: {
			medium: {
				file: '2026/08/harbor-300x188.jpg',
				width: 300,
				height: 188,
				mimeType: 'image/jpeg',
				filesize: 20000,
			},
		},
		authorId: '',
		authorName: '',
		authorAvatar: '',
		createdAt: '',
		updatedAt: '',
	})

	expect(shaped).toEqual({
		id: 7,
		url: '/media/2026/08/harbor.jpg',
		alt: 'Boats at sunrise',
		caption: 'Before the market opens',
		title: 'Harbor at dawn',
		previewUrl: '/media/2026/08/harbor-300x188.jpg',
	})
})

test('places the scaled display copy of an oversized picture', () => {
	const shaped = toInserterItem({
		id: 9,
		type: 'image',
		file: '2026/08/cliff.jpg',
		title: 'Cliff',
		altText: '',
		caption: '',
		description: '',
		mimeType: 'image/jpeg',
		width: 3000,
		height: 2000,
		filesize: 900000,
		sizes: {
			full: {
				file: '2026/08/cliff-scaled.jpg',
				width: 2560,
				height: 1707,
				mimeType: 'image/jpeg',
				filesize: 400000,
			},
		},
		authorId: '',
		authorName: '',
		authorAvatar: '',
		createdAt: '',
		updatedAt: '',
	})

	expect(shaped.url).toBe('/media/2026/08/cliff-scaled.jpg')
})

test('previews a stored item that carries no sub-sizes from its own file', () => {
	const shaped = toInserterItem({
		id: 8,
		type: 'video',
		file: '2026/08/launch.mp4',
		title: 'Launch',
		altText: '',
		caption: '',
		description: '',
		mimeType: 'video/mp4',
		width: 0,
		height: 0,
		filesize: 900,
		sizes: {},
		authorId: '',
		authorName: '',
		authorAvatar: '',
		createdAt: '',
		updatedAt: '',
	})

	expect(shaped.previewUrl).toBe('/media/2026/08/launch.mp4')
})
