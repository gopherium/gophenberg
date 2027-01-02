// SPDX-License-Identifier: Apache-2.0

import { MANAGE_SETTINGS, SelectControl, Stack, Text, can } from '@gophenberg/frontend-sdk'
import { __, sprintf } from '@wordpress/i18n'
import { Page, useToaster } from '@gopherium/godmin'
import { useSession } from '@gopherium/react-auth'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'


import { chooseLocale, chooseSiteLocale, fetchLocale, fetchSiteLocale } from './api'
import { DEFAULT_LOCALE } from './catalog'

/** What the site default select offers when the site follows the reader's browser. */
const followBrowserOption = { label: __('Follow the browser', 'gophenberg'), value: '' }

/** The query naming the language the admin reads in. */
const localeQueryKey = ['locale']

/** The query naming the language the site chose for itself. */
const siteLocaleQueryKey = ['site-locale']

/**
 * Returns the options a language select offers.
 * @param supportedLocales - The languages the site answers in.
 * @returns The options to render.
 */
function optionsOf(supportedLocales: string[]): { label: string, value: string }[] {
	return supportedLocales.map((locale) => ({ label: locale, value: locale }))
}

/**
 * Renders the screen where a reader picks their language and an administrator
 * picks the one the site answers in.
 * @returns The language screen element.
 */
export function LanguageScreen() {
	const client = useQueryClient()
	const session = useSession().data
	const toaster = useToaster()
	const localeQuery = useQuery({ queryKey: localeQueryKey, queryFn: fetchLocale })
	const siteLocaleQuery = useQuery({ queryKey: siteLocaleQueryKey, queryFn: fetchSiteLocale })
	const supportedLocales = localeQuery.data?.supported ?? [DEFAULT_LOCALE]
	const readerLocaleMutation = useMutation({
		mutationFn: chooseLocale,
		onSuccess: () => client.invalidateQueries({ queryKey: localeQueryKey }),
		onError: (err: Error) =>
			toaster.show(sprintf(__('Could not save your language. %s', 'gophenberg'), err.message)),
	})
	const siteLocaleMutation = useMutation({
		mutationFn: chooseSiteLocale,
		onSuccess: () => client.invalidateQueries({ queryKey: siteLocaleQueryKey }),
		onError: (err: Error) =>
			toaster.show(sprintf(__('Could not save the site default. %s', 'gophenberg'), err.message)),
	})
	const options = optionsOf(supportedLocales)
	const readerLanguageOption =
		options.find((option) => option.value === localeQuery.data?.locale) ?? options[0]
	const siteOptions = [followBrowserOption, ...options]
	const siteLanguageOption =
		siteOptions.find((option) => option.value === siteLocaleQuery.data) ?? followBrowserOption
	return (
		<Page
			title={__('Language', 'gophenberg')}
			subtitle={__('Choose the language the admin reads in.', 'gophenberg')}
		>
			<Stack direction="column" gap="md">
				<SelectControl
					label={__('Your language', 'gophenberg')}
					items={options}
					value={readerLanguageOption}
					onValueChange={(item) => item?.value != null && readerLocaleMutation.mutate(item.value)}
				/>
				<Text variant="body-sm">
					{__('A reload shows the admin in the language you chose.', 'gophenberg')}
				</Text>
				{can(session, MANAGE_SETTINGS) && (
					<SelectControl
						label={__('The site default', 'gophenberg')}
						items={siteOptions}
						value={siteLanguageOption}
						placeholder={followBrowserOption.label}
						onValueChange={(item) => item?.value != null && siteLocaleMutation.mutate(item.value)}
					/>
				)}
			</Stack>
		</Page>
	)
}
