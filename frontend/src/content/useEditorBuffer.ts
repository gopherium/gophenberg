// SPDX-License-Identifier: Apache-2.0

import { useToaster } from '@gopherium/godmin'
import { parse, useStateWithHistory } from '@gophenberg/frontend-sdk/editor'
import type { Block } from '@gophenberg/frontend-sdk/editor'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { __ } from '@wordpress/i18n'
import { useMemo, useRef, useState } from 'react'

import { AUTO_DRAFT, savePost } from './api'
import type { Autosave, PostChanges, PostDetail, SaveOutcome } from './api'
import { contentOfBlocks } from './blockContent'
import { holdWrite, writesSettled } from './postWrites'
import type { ContentField } from './types'
import { shownValues } from './conditions'
import { changedFieldValues, sameFieldValues } from './fieldValues'
import { shownSlug } from './shownSlug'

export interface EditorBuffer {
	title: string
	blocks: Block[]
	content: string
	status: string
	savedStatus: string
	isAutoDraft: boolean
	slug: string
	parentId: string | null
	excerpt: string
	fields: Record<string, unknown>
	fieldTotals: Record<string, number>
	shownFields: Record<string, unknown>
	isDirty: boolean
	isSaving: boolean
	version: string
	hasUndo: boolean
	hasRedo: boolean
	setTitle: (title: string) => void
	setStatus: (status: string) => void
	setSlug: (slug: string) => void
	setParentId: (parentId: string | null) => void
	setExcerpt: (excerpt: string) => void
	setFields: (fields: Record<string, unknown>) => void
	restore: (valuesToRestore: {
		title: string
		content: string
		excerpt: string
		fields: Record<string, unknown>
	}) => void
	onInput: (blocks: Block[]) => void
	onChange: (blocks: Block[]) => void
	undo: () => void
	redo: () => void
	save: () => void
	publish: () => void
	adoptAutosave: (autosave: Autosave) => void
}

/** The values the panels beside the editor change. */
type PanelValues = Pick<EditorBuffer, 'status' | 'slug' | 'parentId' | 'excerpt' | 'fields'>

/** The panel values when a save starts, with the slug the author typed in place of the shown one. */
type PanelValuesAtStart = Omit<PanelValues, 'slug'> & { typedSlug: string | null }

/** The values a save stores. */
type PostValues = PanelValues & Pick<EditorBuffer, 'title' | 'content'>

/**
 * Returns the editing buffer held over a stored post.
 * @param postId - The post being edited.
 * @param post - The post as the server last reported it.
 * @param declaredFields - The fields the type declares, judging which values the rules show.
 * @returns The buffer and the handlers changing it.
 */
export function useEditorBuffer(postId: string, post: PostDetail, declaredFields: ContentField[] = []): EditorBuffer {
	const client = useQueryClient()
	const toaster = useToaster()
	const isAutoDraft = post.status === AUTO_DRAFT
	const openingStatus = isAutoDraft ? 'draft' : post.status
	const [title, setTitle] = useState(post.title)
	const [status, setStatus] = useState(openingStatus)
	const [typedSlug, setTypedSlug] = useState<string | null>(null)
	const [parentId, setParentId] = useState(post.parentId)
	const [excerpt, setExcerpt] = useState(post.excerpt)
	const [fields, setFields] = useState(post.fields)
	const [fieldTotals, setFieldTotals] = useState(post.fieldTotals)
	const [version, setVersion] = useState(post.updatedAt)
	const lastAutosaveRef = useRef<Autosave | null>(null)
	const shownFields = useMemo(() => shownValues(declaredFields, fields), [declaredFields, fields])
	const [openingBlocks] = useState(() => parse(post.content))
	const [savedValues, setSavedValues] = useState(() => ({
		title: post.title,
		content: contentOfBlocks(openingBlocks),
		slug: post.slug,
		parentId: post.parentId,
		excerpt: post.excerpt,
		status: openingStatus,
		fields: post.fields,
		publishedAt: post.publishedAt,
	}))
	const slugToSave = typedSlug ?? savedValues.slug
	const history = useStateWithHistory<Block[]>(openingBlocks)
	const blocks = history.value as Block[]
	const content = useMemo(() => contentOfBlocks(blocks), [blocks])
	const saveMutation = useMutation({
		mutationFn: (changes: PostChanges) => holdWrite(client, postId, storeChanges(changes)),
		onMutate: (): PanelValuesAtStart => ({
			status,
			typedSlug,
			parentId,
			excerpt,
			fields: { ...savedValues.fields, ...shownFields },
		}),
		onSuccess: async (outcome, changes, valuesAtStart) => {
			toaster.show(reportOf(outcome, changes))
			if (outcome.kind === 'saved') {
				adoptSavedPost(outcome.post, valuesAtStart)
				client.setQueryData<PostDetail>(['post', postId], (cachedPost) => cachedPost && outcome.post)
				await client.invalidateQueries({ queryKey: ['posts'] })
			}
		},
		onError: () => toaster.show(__('Could not save that post.', 'gophenberg')),
	})
	/**
	 * Saves the changes, once more when nothing but the editor's own autosave changed the post since its version.
	 * @param changes - The changes to save.
	 * @returns What the server answered last.
	 */
	async function storeChanges(changes: PostChanges): Promise<SaveOutcome> {
		const earlierWrites = writesSettled(client, postId)
		const outcome = await savePost(postId, changes, version)
		if (outcome.kind !== 'conflict') {
			return outcome
		}
		await earlierWrites
		const autosave = lastAutosaveRef.current
		if (autosave?.savedAt !== outcome.current.updatedAt) {
			return outcome
		}
		const autosavedFields = { ...savedValues.fields, ...autosave.fields }
		const changesSinceAutosave = { ...changes, fields: changedFieldValues(shownFields, autosavedFields) }
		return savePost(postId, changesSinceAutosave, autosave.savedAt)
	}
	/**
	 * Takes the post the server wrote, except the shown panel values changed while the write ran.
	 * @param savedPost - The post the server reported after the write.
	 * @param valuesAtStart - The panel values when the write started, with the saved value of every hidden field.
	 */
	function adoptSavedPost(savedPost: PostDetail, valuesAtStart: PanelValuesAtStart) {
		setSavedValues({
			title: savedPost.title,
			content: savedPost.content,
			slug: savedPost.slug,
			parentId: savedPost.parentId,
			excerpt: savedPost.excerpt,
			status: savedPost.status,
			fields: savedPost.fields,
			publishedAt: savedPost.publishedAt,
		})
		setStatus((currentStatus) => valueAfterSave(currentStatus, valuesAtStart.status, savedPost.status))
		setTypedSlug((currentTypedSlug) => valueAfterSave(currentTypedSlug, valuesAtStart.typedSlug, null))
		setParentId((currentParentId) => valueAfterSave(currentParentId, valuesAtStart.parentId, savedPost.parentId))
		setExcerpt((currentExcerpt) => valueAfterSave(currentExcerpt, valuesAtStart.excerpt, savedPost.excerpt))
		setFields((currentFields) => ({
			...savedPost.fields,
			...changedFieldValues(shownValues(declaredFields, currentFields), valuesAtStart.fields),
		}))
		setFieldTotals(savedPost.fieldTotals)
		setVersion(savedPost.updatedAt)
	}
	return {
		title,
		blocks,
		content,
		status,
		savedStatus: savedValues.status,
		isAutoDraft,
		slug: typedSlug ?? shownSlug({ ...savedValues, title }),
		parentId,
		excerpt,
		fields,
		fieldTotals,
		isDirty: hasUnsavedChanges({ title, content, slug: slugToSave, parentId, excerpt, status, fields }, savedValues),
		shownFields,
		isSaving: saveMutation.isPending,
		version,
		hasUndo: history.hasUndo,
		hasRedo: history.hasRedo,
		setTitle,
		setStatus,
		setSlug: setTypedSlug,
		setParentId,
		setExcerpt,
		setFields,
		restore: (valuesToRestore: {
			title: string
			content: string
			excerpt: string
			fields: Record<string, unknown>
		}) => {
			setTitle(valuesToRestore.title)
			setExcerpt(valuesToRestore.excerpt)
			setFields({ ...fields, ...valuesToRestore.fields })
			history.setValue(parse(valuesToRestore.content), false)
		},
		onInput: (changedBlocks: Block[]) => history.setValue(changedBlocks, true),
		onChange: (changedBlocks: Block[]) => history.setValue(changedBlocks, false),
		undo: history.undo,
		redo: history.redo,
		save: () =>
			saveMutation.mutate({
				title,
				content,
				slug: slugToSave,
				excerpt,
				status,
				parent_id: parentId,
				fields: changedFieldValues(shownFields, savedValues.fields),
			}),
		publish: () =>
			saveMutation.mutate({
				title,
				content,
				slug: slugToSave,
				excerpt,
				status: 'published',
				parent_id: parentId,
				fields: changedFieldValues(shownFields, savedValues.fields),
			}),
		adoptAutosave: (autosave: Autosave) => {
			lastAutosaveRef.current = autosave
			setSavedValues((currentSavedValues) => ({
				...currentSavedValues,
				title: autosave.title,
				content: autosave.content,
				excerpt: autosave.excerpt,
				fields: { ...currentSavedValues.fields, ...autosave.fields },
			}))
			setVersion(autosave.savedAt)
		},
	}
}

/**
 * Reports whether the buffer holds a value that differs from the saved one.
 * @param currentValues - The values the buffer holds, hidden fields included.
 * @param savedValues - The values the server last saved.
 * @returns Whether any value differs.
 */
function hasUnsavedChanges(currentValues: PostValues, savedValues: PostValues): boolean {
	return (
		currentValues.title !== savedValues.title ||
		currentValues.content !== savedValues.content ||
		currentValues.slug !== savedValues.slug ||
		currentValues.parentId !== savedValues.parentId ||
		currentValues.excerpt !== savedValues.excerpt ||
		currentValues.status !== savedValues.status ||
		!sameFieldValues(currentValues.fields, savedValues.fields)
	)
}

/**
 * Returns the value a panel holds once a save answers.
 * @param currentValue - The value the panel holds when the answer lands.
 * @param valueAtStart - The value the save sent.
 * @param savedValue - The value to hold once it is saved.
 * @returns The saved value, or the current one when it changed while the save ran.
 */
function valueAfterSave<Value>(currentValue: Value, valueAtStart: Value, savedValue: Value): Value {
	return currentValue === valueAtStart ? savedValue : currentValue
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
