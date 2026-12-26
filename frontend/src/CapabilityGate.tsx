// SPDX-License-Identifier: Apache-2.0

import { useSession } from '@gopherium/react-auth'
import { Navigate, Outlet, useMatches } from '@tanstack/react-router'

import { can } from '@gophenberg/frontend-sdk'

/**
 * Renders the nested screen for a session with every capability the route declares, or sends the reader home.
 * @returns The nested screen, or the redirect home for a missing capability or a route that declares none.
 */
export function CapabilityGate() {
	const session = useSession().data
	const requiredCapabilities = useMatches().flatMap((match) => match.staticData.capability ?? [])
	const hasEveryCapability = requiredCapabilities.every((capability) => can(session, capability))
	if (requiredCapabilities.length === 0 || !hasEveryCapability) {
		return <Navigate to="/" replace ignoreBlocker />
	}
	return <Outlet />
}
