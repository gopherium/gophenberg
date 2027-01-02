// SPDX-License-Identifier: Apache-2.0

import { Card } from '@wordpress/ui'
import type { ReactNode } from 'react'

/**
 * Renders a card of a settings page, its title at the second level over the form it holds.
 * @param props - The title and the form.
 * @returns The card.
 */
export function SettingsCard(props: { title: string; children: ReactNode }) {
	return (
		<Card.Root>
			<Card.Header>
				<Card.Title render={<h2 />}>{props.title}</Card.Title>
			</Card.Header>
			<Card.Content>{props.children}</Card.Content>
		</Card.Root>
	)
}
