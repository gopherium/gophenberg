// SPDX-License-Identifier: Apache-2.0

import { ValidatedInputControl } from '@gophenberg/frontend-sdk'
import type { RejectedField } from '@gopherium/godmin'
import type { ComponentProps } from 'react'

/** What a field the form needs filled takes beside the props of the WPDS field. */
type RequiredFieldProps = Omit<
	ComponentProps<typeof ValidatedInputControl>,
	'value' | 'required' | 'customValidity' | 'ref'
> & {
	/** The value the field holds. */
	value: string
	/** The server's rejection of the value the field holds, if any, and the ref that ties it to the field. */
	rejectedField?: RejectedField
	/** The words the field shows under it while it holds no value or only spaces. */
	missingValueMessage: string
}

/**
 * Renders a field the form needs filled, its message under it once the reader leaves it or sends the form.
 * @param props - The value, the server's rejection of it, the words for a missing value and the field's own props.
 * @returns The field.
 */
export function RequiredField({ rejectedField, missingValueMessage, ...fieldProps }: RequiredFieldProps) {
	const missingValueValidity =
		fieldProps.value.trim() === '' ? { type: 'invalid' as const, message: missingValueMessage } : undefined
	return (
		<ValidatedInputControl
			{...fieldProps}
			ref={rejectedField?.ref}
			required
			customValidity={rejectedField?.validity ?? missingValueValidity}
		/>
	)
}
