// SPDX-License-Identifier: Apache-2.0

import { AdminRoot } from '@gopherium/godmin'
import type { ReactNode } from 'react'

import { useWriteTimeout } from './settings/useListSettings'

/**
 * Hosts the admin, giving a busy dialog's write the limit written into the page, else the one the settings serve.
 * @param props - The tree to host.
 * @returns The host element.
 */
export function AdminHost({ children }: { children: ReactNode }) {
	return <AdminRoot writeTimeout={useWriteTimeout()}>{children}</AdminRoot>
}
