// SPDX-License-Identifier: Apache-2.0

import type { Politeness } from '@gopherium/godmin/testing'
import { waitFor, within } from '@testing-library/react'
import { expect, onTestFinished } from 'vitest'

/**
 * Adds every message the given changes wrote into a live region, without the space a repeated message carries.
 * @param heard - The messages heard so far.
 * @param records - The changes the region went through.
 */
function keep(heard: string[], records: MutationRecord[]) {
	for (const record of records) {
		for (const node of record.addedNodes) {
			heard.push((node.textContent ?? '').trim())
		}
	}
}

/**
 * Listens to the live region of an urgency until the test ends.
 * @param politeness - The urgency to listen at.
 * @returns The reader of every message the region took so far, in order, held by this test alone.
 */
export function listenAt(politeness: Politeness): () => string[] {
	const heard: string[] = []
	const observer = new MutationObserver((records) => keep(heard, records))
	observer.observe(document.getElementById(`a11y-speak-${politeness}`) as HTMLElement, { childList: true })
	onTestFinished(() => observer.disconnect())
	return () => {
		keep(heard, observer.takeRecords())
		return heard
	}
}

/**
 * Returns whether an element is one of the hidden regions a WPDS notice list speaks its notices through.
 * @param element - The element.
 * @returns Whether the element is such a region.
 */
function isNoticeListRegion(element: HTMLElement): boolean {
	return element.matches('[data-wp-ui-notice-list] > [data-visually-hidden] > *')
}

/**
 * Returns the alerts a reader sees in a container, leaving out the hidden alert region of a WPDS notice list.
 * @param container - The element to look in.
 * @returns The alerts, in page order.
 */
export function visibleAlerts(container: HTMLElement): HTMLElement[] {
	return within(container)
		.queryAllByRole('alert')
		.filter((alert) => !isNoticeListRegion(alert))
}

/**
 * Returns the one alert a reader sees in a container, once it shows.
 * @param container - The element to look in.
 * @returns The alert.
 */
export function findVisibleAlert(container: HTMLElement): Promise<HTMLElement> {
	return waitFor(() => {
		const alerts = visibleAlerts(container)
		expect(alerts).toHaveLength(1)
		return alerts[0]
	})
}

/**
 * Returns the notice a failed save shows in the notice list of a page, once it names what failed.
 * @param container - The element to look in.
 * @param words - The words naming why the save failed.
 * @returns The notice.
 */
export async function findSaveFailedNotice(container: HTMLElement, words: string): Promise<HTMLElement> {
	const description = await within(container).findByText(words, { selector: '[data-wp-ui-notice-list] *' })
	return description.parentElement as HTMLElement
}
