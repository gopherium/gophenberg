// SPDX-License-Identifier: Apache-2.0

import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { __ } from '@wordpress/i18n'

import { AUTO_DRAFT, createPost } from './api'
import { seededValues } from './fieldDefaults'
import type { ContentType } from './types'

/**
 * Returns the mutation creating an auto-draft of a type on the defaults its fields name, then opening it in the editor.
 * @param contentType - The type to create an auto-draft of.
 * @returns The mutation, its failure read as the server's reason or as the draft that could not be created.
 */
export function useAddNew(contentType: ContentType) {
	const navigate = useNavigate()
	return useMutation({
		mutationFn: () =>
			createPost(
				contentType.key,
				{ title: '', fields: seededValues(contentType.fields), status: AUTO_DRAFT },
				__('The draft could not be created.', 'gophenberg'),
			),
		onSuccess: (post) =>
			navigate({ to: '/content/$typeKey/$postId/edit', params: { typeKey: contentType.key, postId: post.id } }),
	})
}
