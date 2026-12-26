// SPDX-License-Identifier: Apache-2.0

import { __, sprintf } from '@wordpress/i18n'

import { mediaSrc, uploadMedia } from './api'
import type { MediaItem } from './api'
import { displayFile } from './format'
import { fileReason } from './uploadWords'

// MAX_UPLOAD_BYTES mirrors the cap the server enforces on one upload.
export const MAX_UPLOAD_BYTES = 128 * 1024 * 1024

// ALLOWED_MIME_TYPES mirrors the upload types the server accepts, keyed by extension.
export const ALLOWED_MIME_TYPES: Record<string, string> = {
	'jpg|jpeg': 'image/jpeg',
	png: 'image/png',
	gif: 'image/gif',
	webp: 'image/webp',
	mp4: 'video/mp4',
	webm: 'video/webm',
	mp3: 'audio/mpeg',
	m4a: 'audio/mp4',
	wav: 'audio/wav',
	ogg: 'audio/ogg',
	flac: 'audio/flac',
	pdf: 'application/pdf',
	zip: 'application/zip',
}

/** The image sizes the editor offers, in the server's slugs. */
export const IMAGE_SIZES = [
	{
		slug: 'thumbnail',
		get name() {
			return __('Thumbnail', 'gophenberg')
		},
	},
	{
		slug: 'medium',
		get name() {
			return __('Medium', 'gophenberg')
		},
	},
	{
		slug: 'large',
		get name() {
			return __('Large', 'gophenberg')
		},
	},
	{
		slug: 'full',
		get name() {
			return __('Full Size', 'gophenberg')
		},
	},
]

export interface EditorAttachment {
	id?: number
	url: string
	alt?: string
	caption?: string
	title?: string
	link?: string
	type?: string
	mime_type?: string
	media_type?: string
	media_details?: {
		width: number
		height: number
		sizes: Record<string, { source_url: string, width: number, height: number }>
	}
}

export interface EditorMediaUploadArgs {
	filesList: File[] | FileList
	allowedTypes?: string[]
	additionalData?: Record<string, unknown>
	maxUploadFileSize?: number
	multiple?: boolean
	onFileChange?: (attachments: EditorAttachment[]) => void
	onError?: (message: string) => void
}

/**
 * Returns a stored media item in the shape blocks read.
 * @param item - The item the API answered.
 * @returns The attachment the block editor places.
 */
export function toAttachment(item: MediaItem): EditorAttachment {
	const sizes: Record<string, { source_url: string, width: number, height: number }> = {}
	for (const [slug, subSize] of Object.entries(item.sizes)) {
		sizes[slug] = {
			source_url: mediaSrc(subSize.file),
			width: subSize.width,
			height: subSize.height,
		}
	}
	return {
		id: item.id,
		url: mediaSrc(displayFile(item)),
		alt: item.altText,
		caption: item.caption,
		title: item.title,
		link: mediaSrc(displayFile(item)),
		type: item.mimeType.split('/')[0],
		mime_type: item.mimeType,
		media_type: item.type,
		media_details: { width: item.width, height: item.height, sizes },
	}
}

/**
 * Returns the words saying a block does not take a file.
 * @param file - The file the block was handed.
 * @returns The words.
 */
function notTakenWords(file: File): string {
	return sprintf(__('%(file)s is not a file this block accepts.', 'gophenberg'), { file: file.name })
}

/**
 * Returns why a file may not be uploaded, empty when it may.
 * @param file - The file the block was handed.
 * @param args - The rules the block passed along.
 * @returns The error to report, empty for an acceptable file.
 */
function errorOf(file: File, args: EditorMediaUploadArgs): string {
	if (!typeAllowed(file.type, args.allowedTypes)) {
		return notTakenWords(file)
	}
	if (args.maxUploadFileSize !== undefined && file.size > args.maxUploadFileSize) {
		return sprintf(__('%(file)s is larger than one upload may be.', 'gophenberg'), { file: file.name })
	}
	return ''
}

/**
 * Returns the family a block type written with a star stands for, any other entry as it is.
 * @param entry - A full type or a type family a block accepts.
 * @returns The entry without its trailing star.
 */
export function typeFamily(entry: string): string {
	return entry.endsWith('/*') ? entry.slice(0, -2) : entry
}

/**
 * Reports whether a content type satisfies one of the allowed entries.
 * @param mime - The content type of the file, empty when the browser has none.
 * @param allowed - Full types or type families a block accepts.
 * @returns Whether the file may land in the block.
 */
export function typeAllowed(mime: string, allowed: string[] = ['*']): boolean {
	if (mime === '' || allowed.includes('*')) {
		return true
	}
	return allowed.map(typeFamily).some((entry) =>
		entry.includes('/') ? entry === mime : mime.startsWith(`${entry}/`),
	)
}

/**
 * Uploads one file and returns the placed attachment.
 * @param file - The file to upload.
 * @param args - The rules and handlers the block passed along.
 * @returns The stored attachment, or null when the upload failed or the server stored a kind the block refuses.
 */
async function storedAttachment(
	file: File,
	args: EditorMediaUploadArgs,
): Promise<EditorAttachment | null> {
	try {
		const item = await uploadMedia(file)
		if (typeAllowed(item.mimeType, args.allowedTypes)) {
			return toAttachment(item)
		}
		args.onError?.(notTakenWords(file))
	} catch (failure) {
		args.onError?.(fileReason(file.name, (failure as Error).message))
	}
	return null
}

/**
 * Reports the attachments placed so far to the block.
 * @param slots - One slot per accepted file, null where an upload failed.
 * @param args - The handlers the block passed along.
 */
function report(slots: (EditorAttachment | null)[], args: EditorMediaUploadArgs) {
	args.onFileChange?.(slots.filter((slot): slot is EditorAttachment => slot !== null))
}

/**
 * Uploads the block editor's files, previewing each before it lands.
 * @param args - The files, rules and handlers the block editor passes.
 */
export async function editorMediaUpload(args: EditorMediaUploadArgs): Promise<void> {
	const files = Array.from(args.filesList)
	if (args.multiple === false && files.length > 1) {
		args.onError?.(__('Only one file may be placed here.', 'gophenberg'))
		return
	}
	const accepted: File[] = []
	for (const file of files) {
		const message = errorOf(file, args)
		if (message === '') {
			accepted.push(file)
		} else {
			args.onError?.(message)
		}
	}
	const slots: (EditorAttachment | null)[] = accepted.map((file) => ({
		url: URL.createObjectURL(file),
	}))
	report(slots, args)
	await Promise.all(
		accepted.map(async (file, index) => {
			const placed = await storedAttachment(file, args)
			URL.revokeObjectURL((slots[index] as EditorAttachment).url)
			slots[index] = placed
			report(slots, args)
		}),
	)
}
