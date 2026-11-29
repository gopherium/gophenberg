// SPDX-License-Identifier: Apache-2.0

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useState, useSyncExternalStore } from 'react'

import { fetchListSettings } from './api'
import type { ListSettings } from './api'

/** The query naming the settings every list follows. */
const listSettingsQueryKey = ['list-settings'] as const

/** The name of the meta element the server writes the write limit into. */
const writeLimitMetaName = 'gophenberg-dialog-write-timeout'

/**
 * Reads the write limit the server wrote into this page.
 * @returns The limit in whole milliseconds, or nothing when the page carries none it can use.
 */
function writeLimitInPage(): number | null {
	const limit = Number(document.querySelector(`meta[name="${writeLimitMetaName}"]`)?.getAttribute('content'))
	if (!Number.isSafeInteger(limit) || limit <= 0) {
		return null
	}
	return limit
}

/**
 * Loads the settings every list follows.
 * @returns The list settings query, whose data is the settings.
 */
export function useListSettings() {
	return useQuery({
		queryKey: listSettingsQueryKey,
		queryFn: fetchListSettings,
		staleTime: 'static',
		retry: false,
		retryOnMount: false,
	})
}

/**
 * Returns the time limit a busy write gets, the one written into the page, else the one the loaded settings serve.
 * @returns The time limit in milliseconds, Infinity while neither the page nor the loaded settings carry one.
 */
export function useWriteTimeout(): number {
	const client = useQueryClient()
	const [pageLimit] = useState(writeLimitInPage)
	const subscribe = useCallback((onCacheChange: () => void) => client.getQueryCache().subscribe(onCacheChange), [client])
	const settingsLimit = useSyncExternalStore(
		subscribe,
		() => client.getQueryData<ListSettings>(listSettingsQueryKey)?.dialog_write_timeout_milliseconds ?? Infinity,
	)
	return pageLimit ?? settingsLimit
}
