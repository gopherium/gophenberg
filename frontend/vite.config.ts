// SPDX-License-Identifier: Apache-2.0

import { godminDedupe, godminSingleCopy, godminStylesheetFirst } from '@gopherium/godmin/vite'
import react from '@vitejs/plugin-react'
import dsTokenFallbacks from '@wordpress/theme-build-tools/vite-plugins/vite-ds-token-fallbacks'
import { defineConfig, searchForWorkspaceRoot } from 'vite'
import { defaultExclude } from 'vitest/config'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import { licenseTexts } from './scripts/licenseTexts.ts'
import { adminBasepath } from './src/basepath.js'

const backend = process.env.GOPHENBERG_API || 'http://localhost:8081'

/** Every test file the admin, the sdk and the plugins hold. */
const testFiles = [
	'src/**/*.test.{ts,tsx}',
	'../sdk/frontend/test/*.test.{ts,tsx}',
	'../plugins/*/frontend/test/*.test.{ts,tsx}',
]

/** The test files that replace a module or leave module state behind, each needing its own worker. */
const moduleStateFiles = [
	'src/test/plugin-wiring.test.tsx',
	'src/test/drilldown.test.tsx',
	'src/test/errors.test.ts',
	'src/test/role-navigation.test.tsx',
	'src/test/route-preload.test.tsx',
	'../sdk/frontend/test/canvas-stylesheets.test.ts',
]

// The workers @wordpress/upload-media reaches for, stubbed out until the media cycle ships.
const mediaWorkerStubs = {
	'@wordpress/vips/worker': fileURLToPath(new URL('./stubs/vips-worker.ts', import.meta.url)),
	'@wordpress/video-conversion/worker': fileURLToPath(
		new URL('./stubs/video-conversion-worker.ts', import.meta.url),
	),
}

/** The folder this config sits in. */
const frontendDir = fileURLToPath(new URL('.', import.meta.url))

/** The package store every dependency resolves into, with any symlink followed. */
const packageStore = realpathSync(fileURLToPath(new URL('../node_modules', import.meta.url)))

/** The frontend SDK sources beside this config. */
const sdkSources = fileURLToPath(new URL('../sdk/frontend', import.meta.url))

/** The license texts of packages that ship none, in files called after the package. */
const licenseTextsFolder = fileURLToPath(new URL('./licenses', import.meta.url))

export default defineConfig({
	base: adminBasepath + '/',
	plugins: [
		react(),
		dsTokenFallbacks(),
		godminSingleCopy(),
		godminStylesheetFirst(),
		licenseTexts(licenseTextsFolder),
	],
	resolve: {
		alias: mediaWorkerStubs,
		dedupe: [
			...godminDedupe,
			'@gopherium/gottext',
			'@tanstack/react-query',
			'@tanstack/react-router',
			'@wordpress/i18n',
		],
	},
	server: {
		port: 5174,
		proxy: {
			'/api': backend,
			'/media': backend,
		},
		fs: { allow: [searchForWorkspaceRoot(frontendDir), packageStore] },
	},
	test: {
		root: frontendDir,
		alias: { '@gophenberg/frontend-sdk': sdkSources },
		environment: 'jsdom',
		env: { TZ: 'UTC' },
		css: { include: [/index\.css$/, /src\/content\/editor\.css$/, /src\/media\/media\.css$/] },
		hookTimeout: 120000,
		server: { deps: { inline: [/@wordpress\//, /@gopherium\//] } },
		setupFiles: ['./src/test/setup.ts'],
		projects: [
			{
				extends: true,
				test: {
					name: 'shared',
					isolate: false,
					include: testFiles,
					exclude: [...defaultExclude, ...moduleStateFiles],
				},
			},
			{
				extends: true,
				test: { name: 'isolated', include: moduleStateFiles },
			},
		],
		coverage: {
			include: [
				'src/**',
				'scripts/**/*.ts',
				'**/sdk/frontend/**/*.{ts,tsx}',
				'**/plugins/*/frontend/**/*.{ts,tsx}',
			],
			exclude: [
				'src/main.tsx',
				'scripts/write-pot.ts',
				'scripts/write-catalogs.ts',
				'scripts/sync-translations.ts',
				'scripts/push-translations.ts',
				'scripts/retire-translations.ts',
				'scripts/mutate-changed.ts',
				'**/sdk/frontend/scripts/build-site-assets.ts',
				'**/*.d.ts',
				'**/test/**',
				'**/node_modules/**',
			],
			allowExternal: true,
			reporter: ['text', 'lcov'],
			thresholds: {
				statements: 100,
				branches: 100,
				functions: 100,
				lines: 100,
			},
		},
	},
})
