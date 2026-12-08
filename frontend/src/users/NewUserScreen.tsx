// SPDX-License-Identifier: Apache-2.0

import { Button, InputControl, Text, ValidatedInputControl } from '@gophenberg/frontend-sdk'
import { Page, PageBreadcrumb, PageBreadcrumbs, useRejectedField, useToaster } from '@gopherium/godmin'
import type { RejectedField } from '@gopherium/godmin'
import { useSession } from '@gopherium/react-auth'
import { ValidationError, fieldError, invite, usersQueryKey } from '@gopherium/react-auth/admin'
import type { Invitation, NewInvite } from '@gopherium/react-auth/admin'
import { usersMenuItem } from '@gopherium/react-auth/wpds'
import { RoleSelect, addUserErrorMessageOf } from '@gopherium/react-auth/wpds/users'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { __, _x, sprintf } from '@wordpress/i18n'
import { useEffect, useId, useRef, useState } from 'react'
import type { ComponentProps, ReactNode, RefObject } from 'react'

import { useListSettings } from '../settings/useListSettings'
import { accountErrorMessages } from './errorMessages'
import { roleLabels, startingRole } from './roles'

/** The fields of the form a server's rejection can stand under. */
type InviteField = 'email' | 'name'

/** What a field the form needs filled takes beside the props of the WPDS field. */
type RequiredFieldProps = Omit<
	ComponentProps<typeof ValidatedInputControl>,
	'value' | 'required' | 'customValidity' | 'ref'
> & {
	/** The value the field holds. */
	value: string
	/** The server's rejection of the value the field holds, if any, and the ref that ties it to the field. */
	rejectedField: RejectedField
	/** The words the field shows under it while it holds no value or only spaces. */
	missingValueMessage: string
}

/**
 * Renders a field the form needs filled, its message under it once the reader leaves it or sends the form.
 * @param props - The value, the server's rejection of it, the words for a missing value and the field's own props.
 * @returns The field.
 */
function RequiredField({ rejectedField: { ref, validity }, missingValueMessage, ...fieldProps }: RequiredFieldProps) {
	const missingValueValidity =
		fieldProps.value.trim() === '' ? { type: 'invalid' as const, message: missingValueMessage } : undefined
	return <ValidatedInputControl {...fieldProps} ref={ref} required customValidity={validity ?? missingValueValidity} />
}

/**
 * Returns the words a failed invitation reads as, the server's own only for a rejection it named no code for.
 * @param error - The mutation error.
 * @returns The words, empty when the failure has none worth showing.
 */
function invitationFailureMessage(error: unknown): string {
	const fieldRejection = fieldError(error)
	if (fieldRejection !== undefined) {
		return fieldRejection.message
	}
	const fallbackMessage = error instanceof ValidationError && error.code === undefined ? error.message : ''
	return addUserErrorMessageOf(error, accountErrorMessages(), fallbackMessage)
}

/**
 * Returns the name of the form field a failed invitation is about.
 * @param error - The mutation error.
 * @returns The field name, none when the failure is about no field the form holds.
 */
function rejectedFieldName(error: unknown): InviteField | undefined {
	const errorFieldName = fieldError(error)?.field
	return errorFieldName === 'email' || errorFieldName === 'name' ? errorFieldName : undefined
}

/**
 * Returns the toast of a failed invitation.
 * @param failureMessage - What the failure reads as, empty when it has no words worth showing.
 * @returns The toast, the words after the failure itself.
 */
function failureToast(failureMessage: string): string {
	return failureMessage === ''
		? __('Could not send the invitation.', 'gophenberg')
		: sprintf(__('Could not send the invitation. %s', 'gophenberg'), failureMessage)
}

/**
 * Returns the toast of an invitation that came back once the reader had left the form.
 * @param invitation - What the server answered.
 * @returns The toast, where to get an activation link when no mail server delivered it.
 */
function toastAfterLeavingPage(invitation: Invitation): string {
	return invitation.delivered
		? __('Invitation sent.', 'gophenberg')
		: __('No mail server is configured. Use Resend invitation in Users to get an activation link.', 'gophenberg')
}

/**
 * Returns whether the component calling it left the page, set once it unmounts.
 * @returns The ref, true once the component left.
 */
function useHasLeftPageRef(): RefObject<boolean> {
	const hasLeftPageRef = useRef(false)
	useEffect(() => {
		hasLeftPageRef.current = false
		return () => {
			hasLeftPageRef.current = true
		}
	}, [])
	return hasLeftPageRef
}

/** What the frame of Add User holds beside its content. */
interface AddUserPageProps {
	/** The buttons of the page header, absent while the page has nothing to send. */
	actions?: ReactNode
	/** What the page shows under its header. */
	children: ReactNode
}

/**
 * Renders the frame of Add User: the breadcrumb back to the list, the title, the line under it and the header actions.
 * @param props - The header actions and what the page shows under its header.
 * @returns The page element.
 */
function AddUserPage({ actions, children }: AddUserPageProps) {
	return (
		<Page
			title={__('Add User', 'gophenberg')}
			subtitle={__('Create a brand new user and add them to this site.', 'gophenberg')}
			headingLevel={2}
			breadcrumbs={
				<PageBreadcrumbs label={__('Breadcrumbs', 'gophenberg')}>
					<PageBreadcrumb render={<Link to="/users" activeOptions={{ exact: true }} />}>
						{usersMenuItem.label}
					</PageBreadcrumb>
				</PageBreadcrumbs>
			}
			actions={actions}
		>
			{children}
		</Page>
	)
}

/**
 * Renders Add User around the invitation form, Send invitation in the page header.
 * @param props - What runs with the activation link when no mail server delivered the invitation.
 * @returns The page element.
 */
function InvitationForm({ onActivationLink }: { onActivationLink: (activationLink: string) => void }) {
	const queryClient = useQueryClient()
	const navigate = useNavigate()
	const toaster = useToaster()
	const hasLeftPageRef = useHasLeftPageRef()
	const grantableRoles = useSession().data?.grantable ?? []
	const defaultRole = useListSettings().data?.default_role
	const [email, setEmail] = useState('')
	const [name, setName] = useState('')
	const [pickedRole, setPickedRole] = useState<string>()
	const rejectedFields: Record<InviteField, RejectedField> = {
		email: useRejectedField(email),
		name: useRejectedField(name),
	}
	const role = pickedRole ?? startingRole(grantableRoles, defaultRole)
	const formId = useId()
	const invitationMutation = useMutation({
		mutationFn: (newInvite: NewInvite) =>
			invite({ ...newInvite, email: newInvite.email.trim(), name: newInvite.name.trim() }),
		onSuccess: async (invitation) => {
			await queryClient.invalidateQueries({ queryKey: usersQueryKey })
			if (hasLeftPageRef.current) {
				toaster.show(toastAfterLeavingPage(invitation))
				return
			}
			if (!invitation.delivered) {
				onActivationLink(invitation.activation_link)
				return
			}
			await navigate({ to: '/users' })
			toaster.show(__('Invitation sent.', 'gophenberg'))
		},
		onError: (error, sentInvite) => {
			const fieldName = rejectedFieldName(error)
			const failureMessage = invitationFailureMessage(error)
			if (fieldName === undefined || !rejectedFields[fieldName].reject(failureMessage, sentInvite[fieldName])) {
				toaster.show(failureToast(failureMessage))
			}
		},
	})
	return (
		<AddUserPage
			actions={
				<Button type="submit" form={formId} size="compact" loading={invitationMutation.isPending}>
					{__('Send invitation', 'gophenberg')}
				</Button>
			}
		>
			<form
				id={formId}
				className="godmin-form"
				onSubmit={(event) => {
					event.preventDefault()
					invitationMutation.mutate({ email, name, role })
				}}
			>
				<RequiredField
					label={__('Email', 'gophenberg')}
					type="email"
					autoComplete="off"
					value={email}
					onValueChange={setEmail}
					rejectedField={rejectedFields.email}
					missingValueMessage={__('Please enter an email address.', 'gophenberg')}
				/>
				<RequiredField
					label={_x('Name', 'person', 'gophenberg')}
					autoComplete="off"
					value={name}
					onValueChange={setName}
					rejectedField={rejectedFields.name}
					missingValueMessage={__('Please provide a name.', 'gophenberg')}
				/>
				<RoleSelect grantable={grantableRoles} value={role} onChange={setPickedRole} roleLabels={roleLabels()} />
			</form>
		</AddUserPage>
	)
}

/**
 * Renders the activation link to deliver by hand in place of the form, the focus on its field.
 * @param props - The link the invitation answered.
 * @returns The link and the way back to the list.
 */
function ActivationLink({ link }: { link: string }) {
	const navigate = useNavigate()
	const field = useRef<HTMLInputElement>(null)
	const words = useId()
	useEffect(() => {
		field.current?.focus()
	}, [])
	return (
		<div className="godmin-form">
			<Text id={words} role="status">
				{__('No mail server is configured. Deliver the activation link by hand.', 'gophenberg')}
			</Text>
			<InputControl
				ref={field}
				label={__('Activation link', 'gophenberg')}
				aria-describedby={words}
				readOnly
				value={link}
			/>
			<Button onClick={() => navigate({ to: '/users' })}>{__('Done', 'gophenberg')}</Button>
		</div>
	)
}

/**
 * Renders the account creation screen, the form giving way to the activation link when no mail server delivered it.
 * @returns The new user screen element.
 */
export function NewUserScreen() {
	const [activationLink, setActivationLink] = useState<string>()
	if (activationLink === undefined) {
		return <InvitationForm onActivationLink={setActivationLink} />
	}
	return (
		<AddUserPage>
			<ActivationLink link={activationLink} />
		</AddUserPage>
	)
}
