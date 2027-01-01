// SPDX-License-Identifier: Apache-2.0

import { serialize, serializeAndClean } from '@gophenberg/frontend-sdk/editor'
import type { Block } from '@gophenberg/frontend-sdk/editor'

/**
 * Returns the content a post stores for its blocks, one untouched paragraph as nothing and a broken block as it was.
 * @param blocks - The blocks of the post.
 * @returns The content.
 */
export function contentOfBlocks(blocks: Block[]): string {
	return blocks.every((block) => block.isValid) ? serializeAndClean(blocks) : serialize(blocks)
}
