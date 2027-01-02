// SPDX-License-Identifier: Apache-2.0

import {
	ACCESS_ADMIN,
	ACTIVATE_PLUGINS,
	CHANGE_OTHERS_WORK,
	DELETE_BACKUPS,
	DOWNLOAD_BACKUPS,
	MANAGE_SETTINGS,
	MANAGE_THEMES,
	MANAGE_TYPES,
	MANAGE_USERS,
	UPDATE_CORE,
} from '@gophenberg/frontend-sdk'
import { createAuthQueryClient } from '@gopherium/react-auth'
import type { User } from '@gopherium/react-auth'
import { defaultUser, seedSession } from '@gopherium/react-auth/testing'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider, createMemoryHistory } from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Fragment } from 'react'
import type { ReactNode } from 'react'

import { adminBasepath } from '../basepath'
import { createAppRouter } from '../router'
import { SiteFormatGate } from '../settings/SiteFormatGate'
import { AdminToaster } from '../toasts'

/** The capabilities the administrator carries. */
export const adminCapabilities = [
	ACCESS_ADMIN,
	MANAGE_USERS,
	MANAGE_THEMES,
	MANAGE_TYPES,
	MANAGE_SETTINGS,
	CHANGE_OTHERS_WORK,
	UPDATE_CORE,
	ACTIVATE_PLUGINS,
	DOWNLOAD_BACKUPS,
	DELETE_BACKUPS,
]

/** The account tests render as, an administrator unless a test names another role. */
export const adminUser: User = {
	...defaultUser,
	role: 'admin',
	capabilities: adminCapabilities,
	grantable: ['admin', 'editor', 'author', 'member'],
}

/** Opens the Account menu of the admin bar. */
export async function openAccountMenu() {
	await userEvent.click(await screen.findByRole('button', { name: 'Account' }))
}

/** Renders the application at an app-relative path with a seeded session. */
export function renderAt(
	path: string,
	user: User | null = adminUser,
) {
	return renderWithRouterAt(path, user).client
}

/**
 * Renders the admin at the path and returns the query client and the router behind it.
 * @param path - The address to render at.
 * @param user - The signed in user, none for a signed out admin.
 * @param Host - The component the admin renders inside, AdminHost for the dialog time limit the settings serve.
 * @param staleTime - How long a read counts as current unless its screen says so, 0 as in the running admin.
 * @returns The query client and the router.
 */
export function renderWithRouterAt(
	path: string,
	user: User | null = adminUser,
	Host: (props: { children: ReactNode }) => ReactNode = Fragment,
	staleTime = Infinity,
) {
	const client = createAuthQueryClient({
		queries: { retry: false, staleTime },
	})
	seedSession(client, user)
	const router = createAppRouter(
		createMemoryHistory({ initialEntries: [adminBasepath + path] }),
	)
	render(
		<QueryClientProvider client={client}>
			<Host>
				<AdminToaster>
					<SiteFormatGate loading={null}>
						<RouterProvider router={router} />
					</SiteFormatGate>
				</AdminToaster>
			</Host>
		</QueryClientProvider>,
	)
	return { client, router }
}
