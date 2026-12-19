// SPDX-License-Identifier: Apache-2.0

import { useToaster } from '@gopherium/godmin'
import { parse, serialize, useStateWithHistory } from '@gophenberg/frontend-sdk/editor'
import type { Block } from '@gophenberg/frontend-sdk/editor'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { __ } from '@wordpress/i18n'
import { useMemo, useState } from 'react'

import { savePost } from './api'
import type { Autosave, PostChanges, PostDetail, SaveOutcome } from './api'
import { holdWrite } from './postWrites'
import type { ContentField } from './types'
import { shownValues } from './conditions'
import { changedFieldValues, sameFieldValues } from './fieldValues'

export interface EditorBuffer {
	title: string
	blocks: Block[]
	content: string
	status: string
	savedStatus: string
	slug: string
	parentId: string | null
	excerpt: string
	fields: Record<string, unknown>
	totals: Record<string, number>
	shown: Record<string, unknown>
	dirty: boolean
	saving: boolean
	version: string
	hasUndo: boolean
	hasRedo: boolean
	setTitle: (title: string) => void
	setStatus: (status: string) => void
	setSlug: (slug: string) => void
	setParentId: (parentId: string | null) => void
	setExcerpt: (excerpt: string) => void
	setFields: (fields: Record<string, unknown>) => void
	restore: (kept: { title: string, content: string, excerpt: string, fields: Record<string, unknown> }) => void
	onInput: (blocks: Block[]) => void
	onChange: (blocks: Block[]) => void
	undo: () => void
	redo: () => void
	save: () => void
	publish: () => void
	adoptParked: (parked: Autosave) => void
}

/**
 * Returns the editing buffer held over a stored post.
 * @param postId - The post being edited.
 * @param stored - The post as the server last reported it.
 * @param declared - The fields the type declares, judging which values the rules show.
 * @returns The buffer and the handlers changing it.
 */
export function useEditorBuffer(postId: string, stored: PostDetail, declared: ContentField[] = []): EditorBuffer {
	const client = useQueryClient()
	const toaster = useToaster()
	const [title, setTitle] = useState(stored.title)
	const [status, setStatus] = useState(stored.status)
	const [slug, setSlug] = useState(stored.slug)
	const [parentId, setParentId] = useState(stored.parentId)
	const [excerpt, setExcerpt] = useState(stored.excerpt)
	const [fields, setFields] = useState(stored.fields)
	const [totals, setTotals] = useState(stored.fieldTotals)
	const [version, setVersion] = useState(stored.updatedAt)
	const shown = useMemo(() => shownValues(declared, fields), [declared, fields])
	const [opening] = useState(() => parse(stored.content))
	const [saved, setSaved] = useState(() => ({
		title: stored.title,
		content: serialize(opening),
		slug: stored.slug,
		parentId: stored.parentId,
		excerpt: stored.excerpt,
		status: stored.status,
		fields: stored.fields,
	}))
	const history = useStateWithHistory<Block[]>(opening)
	const blocks = history.value as Block[]
	const content = useMemo(() => serialize(blocks), [blocks])
	const write = useMutation({
		mutationFn: (changes: PostChanges) => holdWrite(client, postId, savePost(postId, changes, version)),
		onSuccess: async (outcome, changes) => {
			toaster.show(reportOf(outcome, changes))
			if (outcome.kind === 'saved') {
				adopt(outcome.post, changes)
				client.setQueryData<PostDetail>(['post', postId], (cached) => cached && outcome.post)
				await client.invalidateQueries({ queryKey: ['posts'] })
			}
		},
		onError: () => toaster.show(__('Could not save that post.', 'gophenberg')),
	})
	/**
	 * Takes the post the server wrote as the new settled buffer.
	 * @param written - The post the server reported after the write.
	 * @param sent - The changes the write asked the server for.
	 */
	function adopt(written: PostDetail, sent: PostChanges) {
		setSaved({
			title: written.title,
			content: written.content,
			slug: written.slug,
			parentId: written.parentId,
			excerpt: written.excerpt,
			status: written.status,
			fields: written.fields,
		})
		// A field the author changed while the write was still running stays as they left
		// it, compared against what the write sent rather than the older baseline, so
		// clearing a field back to where it started is kept too. The slug always follows
		// the server, which may have moved it to keep it unique.
		if (excerpt === sent.excerpt) {
			setExcerpt(written.excerpt)
		}
		if (parentId === sent.parent_id) {
			setParentId(written.parentId)
		}
		if (status === sent.status) {
			setStatus(written.status)
		}
		setFields({ ...written.fields, ...changedFieldValues(fields, { ...saved.fields, ...sent.fields }) })
		setSlug(written.slug)
		setTotals(written.fieldTotals)
		setVersion(written.updatedAt)
	}
	return {
		title,
		blocks,
		content,
		status,
		savedStatus: saved.status,
		slug,
		parentId,
		excerpt,
		fields,
		totals,
		dirty:
			title !== saved.title ||
			content !== saved.content ||
			slug !== saved.slug ||
			parentId !== saved.parentId ||
			excerpt !== saved.excerpt ||
			status !== saved.status ||
			!sameFieldValues(fields, saved.fields),
		shown,
		saving: write.isPending,
		version,
		hasUndo: history.hasUndo,
		hasRedo: history.hasRedo,
		setTitle,
		setStatus,
		setSlug,
		setParentId,
		setExcerpt,
		setFields,
		restore: (kept: {
			title: string
			content: string
			excerpt: string
			fields: Record<string, unknown>
		}) => {
			setTitle(kept.title)
			setExcerpt(kept.excerpt)
			setFields({ ...fields, ...kept.fields })
			history.setValue(parse(kept.content), false)
		},
		onInput: (next: Block[]) => history.setValue(next, true),
		onChange: (next: Block[]) => history.setValue(next, false),
		undo: history.undo,
		redo: history.redo,
		save: () =>
			write.mutate({
				title,
				content,
				slug,
				excerpt,
				status,
				parent_id: parentId,
				fields: changedFieldValues(shown, saved.fields),
			}),
		publish: () =>
			write.mutate({
				title,
				content,
				slug,
				excerpt,
				status: 'published',
				parent_id: parentId,
				fields: changedFieldValues(shown, saved.fields),
			}),
		adoptParked: (parked: Autosave) => {
			setSaved((held) => ({
				...held,
				title: parked.title,
				content: parked.content,
				excerpt: parked.excerpt,
				fields: { ...held.fields, ...parked.fields },
			}))
			setVersion(parked.savedAt)
		},
	}
}

/**
 * Returns the message an outcome is announced with.
 * @param outcome - The outcome the server produced.
 * @param changes - The changes the write asked for.
 * @returns The message to announce.
 */
function reportOf(outcome: SaveOutcome, changes: PostChanges): string {
	if (outcome.kind === 'conflict') {
		return __('This post changed elsewhere. Reload before saving again.', 'gophenberg')
	}
	if (outcome.kind === 'rejected') {
		return outcome.message
	}
	return changes.status === 'published'
		? __('Post published.', 'gophenberg')
		: __('Draft saved.', 'gophenberg')
}
