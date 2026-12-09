// SPDX-License-Identifier: Apache-2.0

import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test } from 'vitest'

import { resolvedVersions } from '@gopherium/gottext/build'

import { repositoryRoot } from '../../scripts/config.ts'

const ROOT = repositoryRoot()

/** The dependencies a workspace package's manifest lists. */
interface ManifestDependencies {
	dependencies?: Record<string, string>
	devDependencies?: Record<string, string>
}

/**
 * Returns the directories one pattern of pnpm-workspace.yaml names, its star matched against one folder level.
 * @param pattern - The pattern, a star standing for one folder name.
 * @returns The directories holding a package.json, relative to the repository root.
 */
function directoriesOf(pattern: string): string[] {
	const [prefix, suffix] = pattern.split('*')
	const candidates =
		suffix === undefined ? [pattern] : readdirSync(join(ROOT, prefix)).map((folder) => `${prefix}${folder}${suffix}`)
	return candidates.filter((directory) => existsSync(join(ROOT, directory, 'package.json')))
}

/**
 * Returns the directories of every package the workspace holds, in the order pnpm-workspace.yaml lists them.
 * @returns The directories, relative to the repository root.
 */
function workspacePackageDirectories(): string[] {
	const lines = readFileSync(join(ROOT, 'pnpm-workspace.yaml'), 'utf8').split('\n')
	const patternLines = lines.slice(lines.indexOf('packages:') + 1)
	const listEnd = patternLines.findIndex((line) => !line.startsWith('  - '))
	return patternLines.slice(0, listEnd).flatMap((line) => directoriesOf(line.slice(4)))
}

/**
 * Returns every dependency a workspace package lists, its development ones included.
 * @param directory - The package directory, relative to the repository root.
 * @returns The version ranges, by package name.
 */
function dependenciesOf(directory: string): Record<string, string> {
	const manifest = JSON.parse(readFileSync(join(ROOT, directory, 'package.json'), 'utf8')) as ManifestDependencies
	return { ...manifest.dependencies, ...manifest.devDependencies }
}

/**
 * Returns the directories of the workspace packages that install Vitest.
 * @returns The directories, relative to the repository root.
 */
function vitestPackageDirectories(): string[] {
	return workspacePackageDirectories().filter((directory) => dependenciesOf(directory).vitest !== undefined)
}

test('finds every workspace package that installs Vitest', () => {
	expect(vitestPackageDirectories()).toEqual(['frontend', 'sdk/astro', 'sdk/frontend', 'test/theme'])
})

test('lists jsdom in every workspace package that installs Vitest', () => {
	const directoriesWithoutJsdom = vitestPackageDirectories().filter(
		(directory) => dependenciesOf(directory).jsdom === undefined,
	)

	expect(directoriesWithoutJsdom).toEqual([])
})

test('lists one jsdom range in every package that installs Vitest, so an update moves them together', () => {
	const jsdomRanges = new Set(vitestPackageDirectories().map((directory) => dependenciesOf(directory).jsdom))

	expect(jsdomRanges.size).toBe(1)
})

test('resolves one copy of jsdom', () => {
	expect(resolvedVersions(readFileSync(join(ROOT, 'pnpm-lock.yaml'), 'utf8'), 'jsdom')).toHaveLength(1)
})
