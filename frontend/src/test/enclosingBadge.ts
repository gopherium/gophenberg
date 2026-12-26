// SPDX-License-Identifier: Apache-2.0

/**
 * Returns the badge that encloses the given label.
 * @param label - The element holding the badge's words.
 * @returns The badge element.
 */
export function enclosingBadge(label: HTMLElement): HTMLElement {
	return label.parentElement as HTMLElement
}
