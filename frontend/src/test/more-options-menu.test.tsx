// SPDX-License-Identifier: Apache-2.0

import { IconButton, Menu, moreHorizontal } from '@gophenberg/frontend-sdk'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'

import { MoreOptionsMenu } from '../MoreOptionsMenu'
import { findMoreOptionsButton, openMoreOptions } from './moreOptions'

const ARCHIVE_ITEM = (
	<Menu.Item>
		<Menu.ItemLabel>Archive</Menu.ItemLabel>
	</Menu.Item>
)

test('draws More options as a compact grey icon button named by its tooltip words', async () => {
	render(<IconButton variant="minimal" tone="neutral" size="compact" icon={moreHorizontal} label="Expected" />)
	render(<MoreOptionsMenu>{ARCHIVE_ITEM}</MoreOptionsMenu>)

	const moreOptionsButton = await findMoreOptionsButton()

	const expectedButton = screen.getByRole('button', { name: 'Expected' })
	expect([...moreOptionsButton.classList]).toEqual([...expectedButton.classList])
	expect(moreOptionsButton.innerHTML).toBe(expectedButton.innerHTML)
})

test('opens the items it was given', async () => {
	render(<MoreOptionsMenu>{ARCHIVE_ITEM}</MoreOptionsMenu>)

	const menu = await openMoreOptions()

	expect(menu).toHaveTextContent('Archive')
})

test('shows a spinner and opens no menu while one of its actions runs', async () => {
	render(<MoreOptionsMenu isBusy>{ARCHIVE_ITEM}</MoreOptionsMenu>)
	const moreOptionsButton = await findMoreOptionsButton()
	expect(moreOptionsButton.className).toMatch(/__is-loading\b/)
	expect(moreOptionsButton).toHaveAttribute('aria-disabled', 'true')

	await userEvent.click(moreOptionsButton)

	await expect(screen.findByRole('menu', {}, { timeout: 100 })).rejects.toThrow()
})
