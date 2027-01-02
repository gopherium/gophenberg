// SPDX-License-Identifier: Apache-2.0

import { can } from '@gophenberg/frontend-sdk'
import { Frame } from '@gopherium/godmin'
import { Navigation, useCanvas, useFrameLocation, useShownPath } from '@gopherium/godmin/router'
import { useSession } from '@gopherium/react-auth'
import { AccountMenuItems } from '@gopherium/react-auth/wpds/account'
import { Link, Outlet } from '@tanstack/react-router'
import type { ReactNode } from 'react'

import { useContentNav, useDefaultType } from './content/nav'
import { coreNav } from './menu/coreNav'
import { plugins } from './plugins'
import { useUpdatesMenuItem } from './updates/nav'
import { UpdateNag } from './updates/UpdateNag'

/**
 * Returns the link to the list the root lands on, where Back on a sub menu goes.
 * @returns The default type's list once the types answer, else the root, which waits on them or reports them.
 */
function useHome() {
	const { key } = useDefaultType()
	return key === undefined ? <Link to="/" /> : <Link to="/content/$typeKey" params={{ typeKey: key }} />
}

/**
 * Renders the admin layout framing the given screen, or the active route when none is given.
 * @param props - The screen to frame in place of the active route.
 * @returns The layout element.
 */
export function Layout({ children }: { children?: ReactNode }) {
	const session = useSession().data
	return (
		<Frame.Root location={useFrameLocation()} shownPath={useShownPath()} appName="Gophenberg">
			<Frame.Bar account={session ? { name: session.name, menu: <AccountMenuItems /> } : undefined} />
			<Frame.Sidebar>
				<Navigation
					items={[useUpdatesMenuItem(), ...useContentNav(), ...coreNav, ...plugins.flatMap((plugin) => plugin.nav)]}
					home={useHome()}
					can={(capability) => can(session, capability)}
				/>
			</Frame.Sidebar>
			<Frame.Canvas canvas={useCanvas()} notices={<UpdateNag />}>
				{children ?? <Outlet />}
			</Frame.Canvas>
		</Frame.Root>
	)
}
