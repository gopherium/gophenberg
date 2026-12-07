// SPDX-License-Identifier: Apache-2.0

import { Button, Notice, Stack } from '@gophenberg/frontend-sdk'
import { __, sprintf } from '@wordpress/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { adoptDefinition, driftQueryKey, readDrift } from './definitions'
import { groupsQueryKey } from './groups'
import { typesQueryKey } from './nav'
import type { DriftDefinition } from './definitions'

/**
 * Returns the sentence naming a definition whose plugin no longer declares it.
 * @param definition - The definition standing apart.
 * @returns The sentence to show.
 */
function orphanSentence(definition: DriftDefinition): string {
	return sprintf(
		__('%(name)s came from the %(plugin)s plugin, which no longer declares it.', 'gophenberg'),
		{ name: definition.label, plugin: definition.origin },
	)
}

/**
 * Returns the sentence naming a key a plugin wanted and the site keeps.
 * @param definition - The definition both want.
 * @returns The sentence to show.
 */
function collisionSentence(definition: DriftDefinition): string {
	return sprintf(
		__('The %(plugin)s plugin also declares %(name)s, and the site keeps the key.', 'gophenberg'),
		{ name: definition.label, plugin: definition.origin },
	)
}

/**
 * Returns the sentence naming a type a plugin declared flat that the site keeps nesting.
 * @param definition - The type whose nesting the site keeps.
 * @returns The sentence to show.
 */
function nestingKeptSentence(definition: DriftDefinition): string {
	return sprintf(
		__(
			'The %(plugin)s plugin declares %(name)s flat, and the site keeps it nesting while its items sit inside another.',
			'gophenberg',
		),
		{ name: definition.label, plugin: definition.origin },
	)
}

/**
 * Renders the notices for what stands apart from the plugins, and the control taking an orphan over.
 * @param props - The reporters of what an adoption did or why it was turned away.
 * @returns The notices, or nothing when every definition stands where it belongs.
 */
export function DriftNotices(props: { onDone: (message: string) => void; onRefused: (cause: unknown) => void }) {
	const client = useQueryClient()
	const driftQuery = useQuery({ queryKey: driftQueryKey, queryFn: readDrift })
	const adoptMutation = useMutation({
		mutationFn: adoptDefinition,
		onSuccess: async (_result, definition) => {
			props.onDone(sprintf(__('%(name)s belongs to the site now.', 'gophenberg'), { name: definition.label }))
			await client.invalidateQueries({ queryKey: driftQueryKey })
			await client.invalidateQueries({ queryKey: groupsQueryKey })
			await client.invalidateQueries({ queryKey: typesQueryKey })
		},
		onError: props.onRefused,
	})
	const drift = driftQuery.data
	if (drift === undefined) {
		return null
	}
	return (
		<>
			{drift.orphans.map((definition) => (
				<Notice.Root key={`orphan:${definition.subject}:${definition.key}`} intent="warning">
					<Notice.Description>
						<Stack direction="row" gap="sm" align="center">
							{orphanSentence(definition)}
							<Button
								variant="outline"
								loading={adoptMutation.isPending}
								onClick={() => adoptMutation.mutate(definition)}
							>
								{__('Adopt', 'gophenberg')}
							</Button>
						</Stack>
					</Notice.Description>
				</Notice.Root>
			))}
			{drift.collisions.map((definition) => (
				<Notice.Root key={`collision:${definition.subject}:${definition.key}`} intent="warning">
					<Notice.Description>{collisionSentence(definition)}</Notice.Description>
				</Notice.Root>
			))}
			{drift.nesting_kept.map((definition) => (
				<Notice.Root key={`nesting:${definition.subject}:${definition.key}`} intent="warning">
					<Notice.Description>{nestingKeptSentence(definition)}</Notice.Description>
				</Notice.Root>
			))}
		</>
	)
}
