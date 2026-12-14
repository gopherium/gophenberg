// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useRef } from 'react'
import { expect, test } from 'vitest'

import { SaveFailedNotice } from '../SaveFailedNotice'

const LOCKED = 'content: the field group is locked'

/** What the form under the notice takes in a test. */
interface FormWithSaveFailedNoticeProps {
	/** The words of the failed save, none while no save failed. */
	failureMessage: string | undefined
	/** The text the title box starts with. */
	title: string
	/** The titles the form sent, each once the browser let it go. */
	sentTitles: string[]
}

/**
 * Renders the notice over a form with one box it needs filled, its Save changes button outside it as in a page header.
 * @param props - The words of the failed save, the title the box starts with, and the titles sent so far.
 * @returns The notice, the form and its Save changes button.
 */
function FormWithSaveFailedNotice(props: FormWithSaveFailedNoticeProps) {
	const saveButtonRef = useRef<HTMLButtonElement>(null)
	return (
		<>
			<SaveFailedNotice failureMessage={props.failureMessage} saveButtonRef={saveButtonRef} />
			<form
				id="details"
				onSubmit={(event) => {
					event.preventDefault()
					props.sentTitles.push((event.currentTarget.elements.namedItem('title') as HTMLInputElement).value)
				}}
			>
				<input
					aria-label="Title"
					name="title"
					required
					defaultValue={props.title}
					onInvalid={(event) => event.currentTarget.focus()}
				/>
			</form>
			<button ref={saveButtonRef} type="submit" form="details">
				Save changes
			</button>
		</>
	)
}

/**
 * Returns the notice list the notice renders.
 * @param container - The element the test rendered into.
 * @returns The list.
 */
function noticeListIn(container: HTMLElement): HTMLElement {
	return container.querySelector('[data-wp-ui-notice-list]') as HTMLElement
}

test('keeps an empty notice list on the page, taking no room, while no save failed', () => {
	const { container } = render(
		<FormWithSaveFailedNotice failureMessage={undefined} title="Article details" sentTitles={[]} />,
	)

	expect(noticeListIn(container).style.display).toBe('contents')
	expect(screen.queryByText('Your changes couldn’t be saved.')).toBeNull()
	expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull()
})

test('shows the title, the server words and Try again once a save failed, the list taking its box', () => {
	const { container } = render(
		<FormWithSaveFailedNotice failureMessage={LOCKED} title="Article details" sentTitles={[]} />,
	)

	const notice = screen.getByText('Your changes couldn’t be saved.').parentElement as HTMLElement
	expect(within(notice).getByText(LOCKED)).toBeInTheDocument()
	expect(within(notice).getByRole('button', { name: 'Try again' })).toBeInTheDocument()
	expect(noticeListIn(container).style.display).toBe('')
})

test('speaks the failed save once in the polite region of its list', async () => {
	const { container, rerender } = render(
		<FormWithSaveFailedNotice failureMessage={undefined} title="Article details" sentTitles={[]} />,
	)

	rerender(<FormWithSaveFailedNotice failureMessage={LOCKED} title="Article details" sentTitles={[]} />)

	const list = noticeListIn(container)
	await waitFor(() =>
		expect(within(list).getByRole('status')).toHaveTextContent(`Your changes couldn’t be saved. ${LOCKED}`),
	)
	expect(within(list).getByRole('alert')).toBeEmptyDOMElement()
})

test('sends the form of Save changes again from Try again and moves the focus to Save changes', async () => {
	const sentTitles: string[] = []
	render(<FormWithSaveFailedNotice failureMessage={LOCKED} title="Article details" sentTitles={sentTitles} />)

	await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

	expect(sentTitles).toEqual(['Article details'])
	expect(screen.getByRole('button', { name: 'Save changes' })).toHaveFocus()
})

test('leaves the focus on the box whose check failed when Try again sends the form again', async () => {
	const sentTitles: string[] = []
	render(<FormWithSaveFailedNotice failureMessage={LOCKED} title="" sentTitles={sentTitles} />)

	await userEvent.click(screen.getByRole('button', { name: 'Try again' }))

	expect(sentTitles).toEqual([])
	expect(screen.getByRole('textbox', { name: 'Title' })).toHaveFocus()
})

test('moves the focus to Save changes when a click on Try again focuses no button, as on macOS', () => {
	const sentTitles: string[] = []
	render(<FormWithSaveFailedNotice failureMessage={LOCKED} title="Article details" sentTitles={sentTitles} />)
	expect(document.body).toHaveFocus()

	fireEvent.click(screen.getByRole('button', { name: 'Try again' }))

	expect(sentTitles).toEqual(['Article details'])
	expect(screen.getByRole('button', { name: 'Save changes' })).toHaveFocus()
})

test('leaves the focus on the box whose check failed when a click on Try again focuses no button', () => {
	const sentTitles: string[] = []
	render(<FormWithSaveFailedNotice failureMessage={LOCKED} title="" sentTitles={sentTitles} />)
	expect(document.body).toHaveFocus()

	fireEvent.click(screen.getByRole('button', { name: 'Try again' }))

	expect(sentTitles).toEqual([])
	expect(screen.getByRole('textbox', { name: 'Title' })).toHaveFocus()
})
