// SPDX-License-Identifier: Apache-2.0

import { rememberLocale } from '@gopherium/gottext'
import { resetLocaleData, setLocaleData } from '@wordpress/i18n'
import { expect, onTestFinished, test } from 'vitest'

import { execFileSync } from 'node:child_process'
import { join } from 'node:path'

import { catalogFor, DEFAULT_LOCALE } from '../i18n/catalog'
import { codeTemplates, errorText } from '../i18n/errors'
import { DOMAIN } from '../i18n/start'
import { repositoryRoot } from '../../scripts/config.ts'

test('reads the message a code stands for', () => {
	const held = errorText({ error: 'content: type still holds content', code: 'type_in_use' })

	expect(held).not.toBe('content: type still holds content')
	expect(held).toMatch(/content/i)
})

test('puts the data an error carries into its message', () => {
	const held = errorText({
		error: 'content: unknown field: colour',
		code: 'field_unknown',
		meta: { field: 'colour' },
	})

	expect(held).toContain('colour')
})

test('separates allowed values in a validation message with a comma and a space', () => {
	const meta = { value: 'gallery', allowed: ['single', 'archive'] }
	const message = errorText({ error: 'content: invalid page kind', code: 'page_kind_unknown', meta })

	expect(message).toBe('There is no page kind called gallery. Pick one of these instead: single, archive.')
	expect(meta).toEqual({ value: 'gallery', allowed: ['single', 'archive'] })
})

test('names the rejected field kind and the allowed kinds', () => {
	const message = errorText({
		error: 'content: invalid field kind',
		code: 'field_kind_unknown',
		meta: { value: 'sonnet', allowed: ['text', 'number'] },
	})

	expect(message).toBe('There is no kind of field called sonnet. Pick one of these instead: text, number.')
})

test('names the rejected status and the allowed statuses', () => {
	const message = errorText({
		error: 'content: invalid status',
		code: 'status_unknown',
		meta: { value: 'archived', allowed: ['draft', 'published'] },
	})

	expect(message).toBe('There is no status called archived. Pick one of these instead: draft, published.')
})

test('shows an empty rejected value as two quotes', () => {
	const message = errorText({
		error: 'content: invalid page kind',
		code: 'page_kind_unknown',
		meta: { value: '', allowed: ['single', 'archive'] },
	})

	expect(message).toBe('There is no page kind called "". Pick one of these instead: single, archive.')
})

test('lists the formats a release reads in the language of the interface', async () => {
	setLocaleData(await catalogFor('es-ES'), DOMAIN)
	rememberLocale('es-ES')
	onTestFinished(() => {
		resetLocaleData({}, DOMAIN)
		rememberLocale(DEFAULT_LOCALE)
	})

	const message = errorText({
		error: 'definitions: the format is not one this release reads',
		code: 'definitions_format_unsupported',
		meta: { declared: '9.0.0', served: ['1.0.0', '2.0.0'] },
	})

	expect(message).toBe(
		'Este archivo está escrito en el formato 9.0.0, y esta versión lee 1.0.0 y 2.0.0. ' +
			'Actualiza el sitio del que viene el archivo, o este.',
	)
})

test('names the capability a refused request lacks', () => {
	const held = errorText({
		error: 'capability missing',
		code: 'capability_missing',
		meta: { capability: 'manage_themes' },
	})

	expect(held).toBe('Your role does not allow manage_themes.')
})

test('asks a reader to wait after an update check run moments ago', () => {
	const held = errorText({ error: 'the last check is too recent, so try again later', code: 'check_too_soon' })

	expect(held).toBe('Gophenberg checked for updates moments ago. Try again later.')
})

test('points a reader at an address that holds nothing back to the link, never to a screen the admin lacks', () => {
	const held = errorText({ error: 'not found', code: 'route_not_found' })

	expect(held).toBe('There is nothing at this address. Check the link and try again.')
})

test('falls back to the server message for a code it does not know', () => {
	const held = errorText({ error: 'content: something new', code: 'a_code_from_the_future' })

	expect(held).toBe('content: something new')
})

test('falls back to the server message for a code named like a built in property', () => {
	const held = errorText({ error: 'content: something new', code: 'constructor' })

	expect(held).toBe('content: something new')
})

test('tells the reader a busy database saved nothing', () => {
	const held = errorText({ error: 'database busy', code: 'database_busy' })

	expect(held).toBe('The database was busy with another change, so nothing was saved. Try again.')
})

test('falls back to the server message when no code rides at all', () => {
	expect(errorText({ error: 'the server answered 500' })).toBe('the server answered 500')
})

test('answers something readable when the server said nothing', () => {
	expect(errorText({ error: '' })).not.toBe('')
})

test('leaves a placeholder alone when the data it names is absent', () => {
	const held = errorText({ error: 'content: unknown field: colour', code: 'field_unknown' })

	expect(held).toBe('content: unknown field: colour')
})

test('names the count a gallery bound refuses with', () => {
	const fewest = errorText({ error: '', code: 'field_items_min', meta: { field: 'Gallery', limit: 2 } })
	const most = errorText({ error: '', code: 'field_items_max', meta: { field: 'Gallery', limit: 4 } })

	expect(fewest).toContain('Gallery')
	expect(fewest).toContain('2')
	expect(most).toContain('4')
})

test('writes a number an error carries in the site format', () => {
	const held = errorText({ error: '', code: 'per_page_invalid', meta: { value: '5000', max: 1000 } })

	expect(held).toContain('between 1 and 1.000 items, so 5000 is not')
})

test('writes a limit an error carries with every decimal it holds', () => {
	const held = errorText({ error: '', code: 'field_min', meta: { field: 'Rate', limit: 0.0001 } })

	expect(held).toContain('0,0001')
})

test('names the reason an update could not start', () => {
	const held = errorText({
		error: 'refused',
		code: 'update_refused',
		meta: { reason: 'Gophenberg 0.21.0 needs PostgreSQL 16 or newer' },
	})

	expect(held).toBe('Gophenberg cannot start this update: Gophenberg 0.21.0 needs PostgreSQL 16 or newer')
})

test('names a plugin the site does not hold', () => {
	const message = errorText({
		error: 'plugin unknown',
		code: 'plugin_unknown',
		meta: { plugin: 'drafts' },
	})

	expect(message).toBe('No plugin called drafts is part of this site. Go back to Plugins to see the ones it has.')
})

test('names the plugin paused by its settings and the reason they were rejected', () => {
	const reason = 'GOPHENBERG_PLUGIN_NOTES__PER_PAGE: must be a whole number, got "banana"'
	const message = errorText({
		error: 'plugin settings rejected',
		code: 'plugin_settings_rejected',
		meta: { plugin: 'notes', reason },
	})

	expect(message).toBe(`The notes plugin is paused, because its settings could not be read: ${reason}`)
})

test('names the plugin and the setting key it does not declare', () => {
	const message = errorText({
		error: 'plugin setting unknown',
		code: 'plugin_setting_unknown',
		meta: { plugin: 'notes', key: 'colour' },
	})

	expect(message).toBe('The notes plugin has no setting called colour. Reload the page and try again.')
})

test('names the setting key the server sets and the variable it sets it with', () => {
	const message = errorText({
		error: 'setting locked',
		code: 'setting_locked',
		meta: { key: 'title', env: 'GOPHENBERG_PLUGIN_NOTES__TITLE' },
	})

	expect(message).toBe(
		'Your server sets title with GOPHENBERG_PLUGIN_NOTES__TITLE, so it cannot be changed here. ' +
			'Ask whoever looks after your site to change it.',
	)
})

test('names the setting key whose value its type rejects', () => {
	const message = errorText({
		error: 'setting invalid',
		code: 'setting_invalid',
		meta: { key: 'per_page', reason: 'below_min', min: 1 },
	})

	expect(message).toBe('The value of per_page does not fit this setting. Check what it takes and save again.')
})

test('carries a message for every code the server can answer with', () => {
	const script = join(repositoryRoot(), 'frontend', 'scripts', 'emittedCodes.sh')
	const emitted = execFileSync('sh', [script], { cwd: repositoryRoot(), encoding: 'utf8' })
		.split('\n')
		.filter((held) => held !== '')
	const held = codeTemplates()

	expect(emitted.filter((code) => held[code] === undefined)).toEqual([])
})

test('names the type and the route word a hand over would give it', () => {
	const held = errorText({
		error: 'content: route word reserved: "Page" would answer under "page"',
		code: 'derived_route_word_reserved',
		meta: { type: 'post', name: 'Page', word: 'page' },
	})

	expect(held).toBe(
		'Page would move to /page, which Gophenberg keeps for itself. Change its plural name and try again.',
	)
})

test('asks for a different plural name when it gives a malformed route word', () => {
	const message = errorText({
		error: 'content: invalid route word: "3D Pages" would answer under "3d-pages"',
		code: 'derived_route_word_malformed',
		meta: { type: 'page', name: '3D Pages', word: '3d-pages' },
	})

	expect(message).toBe(
		'3D Pages (page) would use /3d-pages, but a route word starts with a letter and holds only a to z, ' +
			'numbers and hyphens. Change its plural name and try again.',
	)
})

test.each([
	{
		change: 'a different plural name when an import derives a taken route word',
		code: 'derived_route_word_taken',
		name: 'Recipes',
		advice: 'Change its plural name and try again.',
	},
	{
		change: 'a different route word when an import states a taken one',
		code: 'stated_route_word_taken',
		name: 'Chapters',
		advice: 'Pick a different route word.',
	},
])('asks for $change', ({ code, name, advice }) => {
	const held = errorText({
		error: `content: route word taken: "${name}" would answer under "recipes"`,
		code,
		meta: { type: 'chapter', name, word: 'recipes' },
	})

	expect(held).toBe(`${name} (chapter) would use /recipes, which another content type already uses. ${advice}`)
})

test('names the address no item can answer at', () => {
	const held = errorText({
		error: 'content: the address is reserved: "page/2"',
		code: 'address_reserved',
		meta: { path: 'page/2' },
	})

	expect(held).toContain('Gophenberg keeps /page/2 for itself or for another content type')
	expect(held).toContain('Give the item a different slug.')
})

test('names the type, its route word and the first item outside it', () => {
	const held = errorText({
		error: 'content: an address of the type sits outside its route word',
		code: 'address_outside_route_word',
		meta: { type: 'car', word: 'vehicles', items: 4, path: 'cars-sport/coupe' },
	})

	expect(held).toContain('car keeps the route word /vehicles while 4 of its items sit outside it')
	expect(held).toContain('such as /cars-sport/coupe, the ones in the trash included.')
})
