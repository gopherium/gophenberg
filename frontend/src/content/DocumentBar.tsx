// SPDX-License-Identifier: Apache-2.0

import { Text } from '@gophenberg/frontend-sdk'
import { useQuery } from '@tanstack/react-query'
import { __ } from '@wordpress/i18n'

import { typesQueryKey } from './nav'
import { listTypes } from './types'
import { singularOf } from './typeText'
import { placeholderType } from './useContentType'

/**
 * Returns the name the editor knows a document by.
 * @param title - The title the post holds.
 * @returns The name to show.
 */
function documentName(title: string): string {
	return title === '' ? __('No title', 'gophenberg') : title
}

/**
 * Returns the name the bar gives a type.
 * @param typeKey - The key of the type the post holds.
 * @returns The registered singular name, the placeholder name while the registry loads, else the key.
 */
function useTypeName(typeKey: string): string {
	const typesQuery = useQuery({ queryKey: typesQueryKey, queryFn: listTypes })
	if (typesQuery.isPending) return singularOf(placeholderType(typeKey))
	const registeredType = typesQuery.data?.find((contentType) => contentType.key === typeKey)
	return registeredType === undefined ? typeKey : singularOf(registeredType)
}

/**
 * Renders the name and type of the post being edited.
 * @param props - The title the post holds, the key of its type and whether the type is left out to save room.
 * @returns The document bar.
 */
export function DocumentBar({ title, typeKey, hidesTypeName }: {
	title: string
	typeKey: string
	hidesTypeName: boolean
}) {
	const typeName = useTypeName(typeKey)
	return (
		<div className="gophenberg-editor__document">
			<Text data-testid="document-bar" className="gophenberg-editor__document-name">
				{documentName(title)}
				{hidesTypeName ? null : (
					<>
						{' '}
						<span aria-hidden="true">{'·'}</span> {typeName}
					</>
				)}
			</Text>
		</div>
	)
}
