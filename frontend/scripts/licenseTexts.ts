// SPDX-License-Identifier: Apache-2.0

import { createRequire } from 'node:module'
import { resolve } from 'node:path'
import type { Plugin, Rolldown } from 'vite'

import { packageTexts, type NamedText } from './packageTexts.ts'

/** The first line of the page. */
const INTRODUCTION =
	'The license texts of the npm packages in the admin of this program, and the copyright notices in their files.'

/** The line above and below the names of the files that hold a text. */
const SEPARATOR = '='.repeat(80)

/**
 * Returns the manifests of Vite and Rolldown, which put code of their own into every build.
 * @returns The paths of the two manifests.
 */
function bundlerManifests(): string[] {
	const viteManifest = createRequire(import.meta.url).resolve('vite/package.json')
	return [viteManifest, createRequire(viteManifest).resolve('rolldown/package.json')]
}

/**
 * Returns the paths of the files a bundle is made from.
 * @param bundle - The chunks and the assets of the bundle.
 * @param root - The folder that relative paths start at.
 * @returns The paths, without the query that tells Vite how to read a file.
 */
function sourceFiles(bundle: Rolldown.OutputBundle, root: string): string[] {
	return Object.values(bundle)
		.flatMap((output) => (output.type === 'chunk' ? output.moduleIds : output.originalFileNames))
		.map((path) => resolve(root, path.replace(/\?.*$/, '')))
}

/**
 * Returns a page with texts, each text once, below the names of its files.
 * @param texts - The texts, where those of the same name are equal.
 * @returns The page.
 */
function textsPage(texts: NamedText[]): string {
	const namesByText = new Map<string, string[]>()
	for (const [name, text] of [...new Map(texts)].sort(([a], [b]) => (a < b ? -1 : 1))) {
		namesByText.set(text, [...(namesByText.get(text) ?? []), name])
	}
	const sections = [...namesByText].map(([text, names]) => [SEPARATOR, ...names, SEPARATOR, '', text].join('\n'))
	return `${[INTRODUCTION, ...sections].join('\n\n')}\n`
}

/**
 * Returns a Vite plugin that writes licenses.txt, the license texts and copyright notices of npm packages in a build.
 * @param textsFolder - The folder with the texts of packages that ship none, in files called after the package.
 * @returns The plugin to add to the bundler configuration.
 */
export function licenseTexts(textsFolder: string): Plugin {
	const files = bundlerManifests()
	return {
		name: 'license-texts',
		apply: 'build',
		config: () => ({
			build: {
				assetsInlineLimit(file) {
					files.push(file)
					return undefined
				},
			},
			css: {
				postcss: {
					plugins: [
						{
							postcssPlugin: 'license-texts',
							OnceExit(_root, { result }) {
								files.push(...result.messages.filter(({ type }) => type === 'dependency').map(({ file }) => file))
							},
						},
					],
				},
			},
			worker: {
				plugins: () => [
					{
						name: 'license-texts',
						generateBundle(_options, bundle) {
							files.push(...sourceFiles(bundle, this.environment.config.root))
						},
					},
				],
			},
		}),
		generateBundle(_options, bundle) {
			files.push(...sourceFiles(bundle, this.environment.config.root))
			this.emitFile({
				type: 'asset',
				fileName: 'licenses.txt',
				source: textsPage(packageTexts(files, textsFolder)),
			})
		},
	}
}
