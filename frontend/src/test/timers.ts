// SPDX-License-Identifier: Apache-2.0

import { cleanup } from '@testing-library/react'
import { vi } from 'vitest'

/** The milliseconds between two rendering updates of jsdom, rounded up. */
const RENDERING_UPDATE_INTERVAL_MILLISECONDS = Math.ceil(1000 / 60)

/**
 * Restores the real timers, first unmounting the screens and running the rendering update jsdom left on the fake clock.
 */
export function restoreRealTimers() {
	if (vi.isFakeTimers()) {
		cleanup()
		vi.advanceTimersByTime(RENDERING_UPDATE_INTERVAL_MILLISECONDS)
	}
	vi.useRealTimers()
}
