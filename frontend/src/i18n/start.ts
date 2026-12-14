// SPDX-License-Identifier: Apache-2.0

import { DEFAULT_TEXT_DOMAIN, defaultDomainCatalogFor } from '@gopherium/godmin'
import { startDates } from '@gopherium/godmin/dates'
import { DOMAIN as REACT_AUTH_DOMAIN, catalogFor as reactAuthCatalogFor } from '@gopherium/react-auth'

import { startLocale as startGottextLocale } from '@gopherium/gottext'

import { fetchLocale } from './api'
import { DEFAULT_LOCALE, catalogFor, editorCatalogFor, type Catalog } from './catalog'

/** The text domain every Gophenberg owned string names. */
export const DOMAIN = 'gophenberg'

/** Where the catalogues a language reads come from. */
export interface Catalogs {
	gophenberg: (locale: string) => Promise<Catalog | undefined>
	editor: (locale: string) => Promise<Catalog | undefined>
	reactAuth: (locale: string) => Promise<Catalog | undefined>
	godmin: (locale: string) => Promise<Catalog | undefined>
}

/** The catalogues the admin reads in a browser. */
const browserCatalogs: Catalogs = {
	gophenberg: catalogFor,
	editor: editorCatalogFor,
	reactAuth: reactAuthCatalogFor,
	godmin: defaultDomainCatalogFor,
}

/**
 * Loads the catalogues the admin reads, hands the dates their words and clock, and returns the language it settled on.
 * @param catalogs - Where the catalogues come from, the browser's by default.
 * @returns The language the admin reads in.
 */
export async function startLocale(catalogs: Catalogs = browserCatalogs): Promise<string> {
	const locale = await startGottextLocale(
		async () => (await fetchLocale()).locale,
		[
			{ domain: DOMAIN, load: catalogs.gophenberg },
			{ load: catalogs.editor },
			{ domain: REACT_AUTH_DOMAIN, load: catalogs.reactAuth },
			{ domain: DEFAULT_TEXT_DOMAIN, load: catalogs.godmin },
		],
		{ defaultLocale: DEFAULT_LOCALE },
	)
	startDates(locale)
	return locale
}
