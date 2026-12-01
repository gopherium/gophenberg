// SPDX-License-Identifier: Apache-2.0

import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { expect, test } from 'vitest'

import { repositoryRoot } from '../../scripts/config.ts'
import { keyOfLabel } from '../content/types'

/** One letter the fixture spells in ASCII. */
interface LetterFoldRow {
	letter: string
	ascii: string
}

/** The letters internal/content/testdata/letterfolds.json spells in ASCII for the server and the admin alike. */
const FIXTURE = JSON.parse(
	readFileSync(join(repositoryRoot(), 'internal', 'content', 'testdata', 'letterfolds.json'), 'utf8'),
) as { folds: LetterFoldRow[] }

test('pins at least one letter', () => {
	expect(FIXTURE.folds.length).toBeGreaterThan(0)
})

test.each(FIXTURE.folds)('reduces the letter $letter to the key $ascii', ({ letter, ascii }) => {
	expect(keyOfLabel(letter)).toBe(ascii)
})
