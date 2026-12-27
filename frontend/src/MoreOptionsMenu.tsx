// SPDX-License-Identifier: Apache-2.0

import { IconButton, Menu, moreHorizontal } from '@gophenberg/frontend-sdk'
import { __ } from '@wordpress/i18n'
import type { ReactNode } from 'react'

/**
 * Renders the More options menu of a page header, holding every action beside the main one.
 * @param props - The menu items and whether one of their actions runs, which turns the button off.
 * @returns The menu behind its button.
 */
export function MoreOptionsMenu({ isBusy = false, children }: { isBusy?: boolean, children: ReactNode }) {
	return (
		<Menu.Root>
			<Menu.Trigger
				disabled={isBusy}
				render={
					<IconButton
						variant="minimal"
						tone="neutral"
						size="compact"
						icon={moreHorizontal}
						label={__('More options', 'gophenberg')}
						loading={isBusy}
					/>
				}
			/>
			<Menu.Popup positioner={<Menu.Positioner align="end" />}>{children}</Menu.Popup>
		</Menu.Root>
	)
}
