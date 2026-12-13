// SPDX-License-Identifier: Apache-2.0

import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test } from 'vitest'

import { pinnedVersions, resolvedVersions } from '@gopherium/gottext/build'

import { PINNING, repositoryRoot } from '../../scripts/config.ts'

const ROOT = repositoryRoot()

/** The peers godmin 0.35.0 added, which each package pinning godmin also pins. */
const PEERS_PINNED_BESIDE_GODMIN = ['@wordpress/compose', '@wordpress/is-shallow-equal']

/** The peer each package that pins @wordpress/date must also pin. */
const PEER_PINNED_BESIDE_WORDPRESS_DATE = 'moment'

/** Checks every package pins a dependency and its peer, the peer at the one version the lockfile resolves. */
function expectPeerPinnedBeside(dependency: string, peer: string): void {
	const lockfilePeerVersions = resolvedVersions(readFileSync(join(ROOT, 'pnpm-lock.yaml'), 'utf8'), peer)

	expect(lockfilePeerVersions).toHaveLength(1)
	expect(pinnedVersions(ROOT, PINNING, dependency)).toHaveLength(PINNING.length)
	expect(pinnedVersions(ROOT, PINNING, peer)).toEqual(PINNING.map(() => lockfilePeerVersions[0]))
}

test(
	'pins moment beside @wordpress/date in the admin and the plugin sdk, at the one version the lockfile resolves',
	() => {
		expectPeerPinnedBeside('@wordpress/date', PEER_PINNED_BESIDE_WORDPRESS_DATE)
	},
)

test.each(PEERS_PINNED_BESIDE_GODMIN)(
	'pins %s beside godmin in the admin and the plugin sdk, at the one version the lockfile resolves',
	(peer) => {
		expectPeerPinnedBeside('@gopherium/godmin', peer)
	},
)
