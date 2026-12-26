// SPDX-License-Identifier: Apache-2.0

/**
 * Returns a signal that fires once a time limit passes, none for no limit.
 * @param limit - The time limit in milliseconds, Infinity for none.
 * @returns The signal, or undefined.
 */
export function timeLimitSignal(limit: number): AbortSignal | undefined {
	return Number.isFinite(limit) ? AbortSignal.timeout(limit) : undefined
}
