// SPDX-License-Identifier: Apache-2.0

import { http, HttpResponse, server } from '@gophenberg/frontend-sdk/testing'
import { onTestFinished } from 'vitest'

/** The name of the meta element the server writes the write limit into. */
const WRITE_LIMIT_META_NAME = 'gophenberg-dialog-write-timeout'

/**
 * Writes the write limit into the page until the test ends, as the server does when it serves the admin.
 * @param content - The limit, in whole milliseconds, or a value the page cannot use.
 */
export function writeLimitIntoPage(content: string) {
	const meta = document.createElement('meta')
	meta.name = WRITE_LIMIT_META_NAME
	meta.content = content
	document.head.append(meta)
	onTestFinished(() => meta.remove())
}

/** Answers the site settings request as a busy database does. */
export function serveUnreadableSettings() {
	server.use(
		http.get('/api/settings', () =>
			HttpResponse.json({ error: 'database busy', code: 'database_busy' }, { status: 503 }),
		),
	)
}

/** The settings a server left at its defaults serves. */
export const siteSettings = {
	locale_default: '',
	content_per_page: 10,
	jpeg_quality: 82,
	list_page_sizes: [10, 20, 50, 100],
	list_page_size: 20,
	picker_page_size: 50,
	toast_milliseconds: 6000,
	toast_action_milliseconds: 10000,
	format_locale: 'es-ES',
	updates_progress_milliseconds: 2000,
	updates_restart_wait_milliseconds: 300000,
	show_avatars: true,
	default_role: 'member',
	dialog_write_timeout_milliseconds: 60000,
}
