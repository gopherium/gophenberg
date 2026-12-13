// SPDX-License-Identifier: Apache-2.0

import { Text } from '@gophenberg/frontend-sdk'
import { useQuery } from '@tanstack/react-query'
import { __ } from '@wordpress/i18n'

import { typesQueryKey } from './nav'
import { listTypes } from './types'
import { singularOf } from './typeText'

/**
 * Returns the name the editor knows a document by.
 * @param title - The title the post holds.
 * @returns The name to show.
 */
function documentName(title: string): string {
	return title === '' ? __('No title', 'gophenberg') : title
}

/**
 * Finds the registered content type matching a key.
 * @param registeredTypes - The content types loaded from the registry.
 * @param key - The type key carried by the post.
 * @returns The matching registry entry, or undefined when absent.
 */
function findRegisteredType(
	registeredTypes: ReadonlyArray<Awaited<ReturnType<typeof listTypes>>[number]> | undefined,
	key: string,
) {
	if (!registeredTypes) return undefined
	for (const registeredType of registeredTypes) {
		if (registeredType.key === key) return registeredType
	}
	return undefined
}

/**
 * Renders the name and type of the post being edited.
 * @param props - The title the post holds, its type and whether the type is left out to save room.
 * @returns The document bar.
 */
export function DocumentBar({ title, type, short }: { title: string, type: string, short: boolean }) {
	const types = useQuery({ queryKey: typesQueryKey, queryFn: listTypes })
	const listed = findRegisteredType(types.data, type)
	return (
		<div className="gophenberg-editor__document">
			<Text data-testid="document-bar" className="gophenberg-editor__document-name">
				{documentName(title)}
				{short ? null : (
					<>
						{' '}
						<span aria-hidden="true">{'·'}</span> {listed ? singularOf(listed) : type}
					</>
				)}
			</Text>
		</div>
	)
}
