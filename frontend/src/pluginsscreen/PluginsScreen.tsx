// SPDX-License-Identifier: Apache-2.0

import { MANAGE_SETTINGS, can, plugins as pluginsIcon, useSession } from '@gophenberg/frontend-sdk'
import type { Action, View } from '@gophenberg/frontend-sdk/dataviews'
import { PageTab, PageTabs, offeredSize } from '@gopherium/godmin'
import { useListView } from '@gopherium/godmin/router'
import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { __ } from '@wordpress/i18n'
import { useMemo } from 'react'

import { tabSearch } from '../content/StatusTabs'
import { PluginsPage, pluginsListDefaults } from '../pluginspage'
import type { InstalledPlugin } from '../pluginspage'
import { useListSettings } from '../settings/useListSettings'
import { listPlugins, pluginsQueryKey } from './api'
import { pluginStatusSearch } from './nav'
import type { PluginTab } from './nav'
import { pluginsTabs, pluginsWords, translatedPlugin } from './words'

/** The plugins a list holds before the server answers. */
const NO_PLUGINS: InstalledPlugin[] = []

/**
 * Renders the tabs narrowing the Plugins list to one state, each a link to its own address.
 * @param props - The state the list shows, none for All.
 * @returns The tab navigation.
 */
function PluginsTabs({ current }: { current: PluginTab | undefined }) {
	const { label, tabs } = pluginsTabs()
	return (
		<PageTabs label={label}>
			{tabs.map((tab) => (
				<PageTab
					key={tab.label}
					current={tab.status === current}
					render={
						<Link
							to="."
							search={(held: Record<string, unknown>) => tabSearch(held, tab.status)}
							activeOptions={{ exact: true }}
						/>
					}
				>
					{tab.label}
				</PageTab>
			))}
		</PageTabs>
	)
}

/**
 * Reads the plugins the site holds, their names and descriptions in the reader's language.
 * @returns The plugins, none before the server answers, and whether the read runs or failed.
 */
function useInstalledPlugins() {
	const pluginsQuery = useQuery({ queryKey: pluginsQueryKey, queryFn: ({ signal }) => listPlugins(signal) })
	const plugins = useMemo(() => (pluginsQuery.data ?? NO_PLUGINS).map(translatedPlugin), [pluginsQuery.data])
	return { plugins, isLoading: pluginsQuery.isPending, hasReadFailed: pluginsQuery.isError }
}

/**
 * Reports whether a plugin has a settings page: one that declares a setting and is not inactive.
 * @param plugin - The plugin.
 * @returns Whether the page exists.
 */
function hasSettingsPage(plugin: InstalledPlugin): boolean {
	return plugin.has_settings && plugin.status !== 'inactive'
}

/**
 * Returns the row actions the reader may use: Settings, which opens the settings page of the plugin.
 * @returns The actions, none for a reader who may not change settings.
 */
function usePluginActions(): Action<InstalledPlugin>[] {
	const canManageSettings = can(useSession().data, MANAGE_SETTINGS)
	const navigate = useNavigate()
	return useMemo(() => {
		const settingsAction: Action<InstalledPlugin> = {
			id: 'settings',
			label: __('Settings', 'gophenberg'),
			isPrimary: true,
			isEligible: hasSettingsPage,
			callback: ([plugin]) => {
				void navigate({ to: '/plugins/$pluginId/settings', params: { pluginId: plugin.id } })
			},
		}
		return canManageSettings ? [settingsAction] : []
	}, [canManageSettings, navigate])
}

/**
 * Renders the Plugins screen, the plugins page over the view and the tab the address holds.
 * @returns The plugins screen element.
 */
export function PluginsScreen() {
	const status = useSearch({ strict: false, select: (search) => pluginStatusSearch(search).status })
	const listSettings = useListSettings().data
	const pageSizes = listSettings?.list_page_sizes
	const defaultPageSize = listSettings?.list_page_size
	const listView = useListView<View>(pluginsListDefaults({ perPage: defaultPageSize }))
	const view = { ...listView.view, perPage: offeredSize(listView.view.perPage, pageSizes, defaultPageSize) }
	const words = useMemo(() => pluginsWords(), [])
	const { plugins, isLoading, hasReadFailed } = useInstalledPlugins()
	const actions = usePluginActions()
	return (
		<PluginsPage
			list={{ ...listView, view }}
			plugins={plugins}
			loading={isLoading}
			failed={hasReadFailed}
			status={status}
			tabs={<PluginsTabs current={status} />}
			pageSizes={pageSizes}
			actions={actions}
			words={words}
			icon={pluginsIcon}
			headingLevel={2}
		/>
	)
}
