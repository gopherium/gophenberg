// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test'

test('floats a raised message over the screen rather than in its flow', async ({ page }) => {
	await page.goto('/admin/content/post')
	await page.getByRole('button', { name: 'Add Post', exact: true }).click()
	await expect(page.getByRole('textbox', { name: 'Title' })).toBeVisible()
	await page.getByRole('textbox', { name: 'Title' }).fill('A post the toast spec wrote')

	await page.getByRole('button', { name: 'Save draft' }).click()

	const toast = page.locator('#root').getByText('Draft saved.')
	await expect(toast).toBeVisible()
	const region = await toast.evaluate((element) => {
		const toastRegion = element.closest('.godmin-toasts') as HTMLElement
		return {
			position: getComputedStyle(toastRegion).position,
			isWithinViewport: toastRegion.getBoundingClientRect().bottom <= window.innerHeight,
		}
	})
	expect(region.position).toBe('fixed')
	expect(region.isWithinViewport).toBe(true)
})

test('holds a raised message wide enough to read it', async ({ page }) => {
	await page.goto('/admin/content/post')
	await page.getByRole('button', { name: 'Add Post', exact: true }).click()
	await expect(page.getByRole('textbox', { name: 'Title' })).toBeVisible()
	await page.getByRole('textbox', { name: 'Title' }).fill('A post the toast width spec wrote')

	await page.getByRole('button', { name: 'Save draft' }).click()

	const toast = page.locator('#root').getByText('Draft saved.')
	await expect(toast).toBeVisible()
	const toastSizes = await toast.evaluate((element) => {
		const inset = (target: HTMLElement): number => {
			const style = getComputedStyle(target)
			return ['padding-top', 'padding-bottom', 'border-top-width', 'border-bottom-width'].reduce(
				(total, side) => total + Number.parseFloat(style.getPropertyValue(side)),
				0,
			)
		}
		const toastRegion = element.closest('.godmin-toasts') as HTMLElement
		const box = element.closest('.godmin-toast') as HTMLElement
		const widestChildWidth = [...toastRegion.querySelectorAll('*')].reduce(
			(maxWidth, child) => Math.max(maxWidth, child.getBoundingClientRect().width),
			0,
		)
		return {
			region: toastRegion.getBoundingClientRect().width,
			widestChildWidth,
			textHeight: box.getBoundingClientRect().height - inset(box),
			lineHeight: Number.parseFloat(getComputedStyle(box).lineHeight),
		}
	})

	expect(toastSizes.region).toBeGreaterThanOrEqual(toastSizes.widestChildWidth)
	expect(toastSizes.lineHeight).toBeGreaterThan(0)
	expect(toastSizes.textHeight).toBeLessThan(toastSizes.lineHeight * 2)
})
