// SPDX-License-Identifier: Apache-2.0

import { __ } from '@wordpress/i18n'
import { z } from 'zod'

import { errorText } from '../i18n/errors'

/** The path the site's content definitions download from. */
export const definitionsDownloadPath = '/api/definitions'

/** The path a definitions file is planned against the site at. */
const definitionsPlanPath = '/api/definitions/plan'

/** The path a definitions file is performed against the site at. */
const definitionsApplyPath = '/api/definitions/apply'

const changeSchema = z.object({
	action: z.string(),
	subject: z.string(),
	key: z.string(),
	group: z.string().optional(),
	label: z.string(),
	reason: z.string().optional(),
})

const warningSchema = z.object({ code: z.string(), key: z.string() })

const planSchema = z.object({
	changes: z.array(changeSchema),
	warnings: z.array(warningSchema),
})

const errorSchema = z.object({
	error: z.string(),
	code: z.string().optional(),
	meta: z.record(z.string(), z.unknown()).optional(),
})

/**
 * Sends a definitions write and returns the answer the server accepted.
 * @param url - The address of the write.
 * @param init - The method and body of the write.
 * @returns The answer, or throws why the server rejected the write, or that the definitions could not be reached.
 */
async function sendDefinitionsWrite(url: string, init: RequestInit): Promise<Response> {
	const response = await fetch(url, init).catch(() => null)
	if (response === null) {
		throw new Error(__('The definitions could not be reached.', 'gophenberg'))
	}
	if (!response.ok) {
		const errorBody = errorSchema.safeParse(await response.json().catch(() => null)).data
		throw new Error(errorText(errorBody ?? { error: '' }))
	}
	return response
}

/** One definition an import would add, carry over, or take away, naming the group a moved field comes from. */
export interface PlanChange {
	action: string
	subject: string
	key: string
	group?: string
	label: string
	reason?: string
	from?: string
}

/** One change an import would make beyond the definitions themselves. */
export interface PlanWarning {
	code: string
	key: string
}

/** What an import would change about the site's definitions. */
export interface DefinitionsPlan {
	changes: PlanChange[]
	warnings: PlanWarning[]
}

/** The path the definitions standing apart from the plugins are listed at. */
const definitionsDriftPath = '/api/definitions/drift'

/** The path the site takes a plugin's definition over at. */
const definitionsAdoptPath = '/api/definitions/adopt'

/** The key the drift is cached under. */
export const driftQueryKey = ['definitions-drift']

const driftDefinitionSchema = z.object({
	subject: z.string(),
	key: z.string(),
	origin: z.string(),
	label: z.string(),
})

const driftSchema = z.object({
	orphans: z.array(driftDefinitionSchema),
	collisions: z.array(driftDefinitionSchema),
	nesting_kept: z.array(driftDefinitionSchema),
})

/** One definition standing apart from what the plugins declare. */
export interface DriftDefinition {
	subject: string
	key: string
	origin: string
	label: string
}

/** What the site holds that no plugin declares, what a plugin wants that the site holds, and what its content keeps. */
export interface Drift {
	orphans: DriftDefinition[]
	collisions: DriftDefinition[]
	nesting_kept: DriftDefinition[]
}

/**
 * Returns the definitions standing apart from what the plugins declared at the last start.
 * @returns The orphans, the collisions and the types the site's content keeps nesting.
 */
export async function readDrift(): Promise<Drift> {
	const response = await fetch(definitionsDriftPath)
	if (!response.ok) {
		throw new Error(`reading the definitions drift failed with status ${response.status}`)
	}
	return driftSchema.parse(await response.json())
}

/**
 * Takes a plugin's definition over as the site's own.
 * @param definition - The definition to take over.
 */
export async function adoptDefinition(definition: DriftDefinition): Promise<void> {
	await sendDefinitionsWrite(definitionsAdoptPath, {
		method: 'POST',
		headers: { 'content-type': 'application/json' },
		body: JSON.stringify({ subject: definition.subject, key: definition.key }),
	})
}

/** One definition named by its subject, its key and, for a field, the group it sits in. */
export interface DefinitionKey {
	subject: string
	key: string
	group?: string
}

/** What an import did and what it left standing. */
export interface ImportOutcome {
	applied: PlanChange[]
	skipped: PlanChange[]
}

const outcomeSchema = z.object({
	applied: z.array(changeSchema),
	skipped: z.array(changeSchema),
})

/**
 * Performs a definitions file against the site, taking away only what the confirmations name.
 * @param fileText - The definitions file exactly as it was written.
 * @param confirmedRemovals - The changes the admin agreed to have taken away.
 * @returns What the import did.
 */
export async function applyDefinitions(fileText: string, confirmedRemovals: DefinitionKey[]): Promise<ImportOutcome> {
	const body = { ...(JSON.parse(fileText) as object), confirm: confirmedRemovals }
	const response = await sendDefinitionsWrite(definitionsApplyPath, {
		method: 'POST',
		headers: { 'content-type': 'application/json' },
		body: JSON.stringify(body),
	})
	return outcomeSchema.parse(await response.json())
}

/**
 * Returns the definitions file as the import sends it, or the text as written when it is not JSON.
 * @param file - The definitions file exactly as it was written.
 * @returns The text a plan of the file reads.
 */
function asImported(file: string): string {
	try {
		return JSON.stringify(JSON.parse(file))
	} catch {
		return file
	}
}

/**
 * Reports what a definitions file would change about the site, changing nothing.
 * @param fileText - The definitions file exactly as it was written.
 * @returns The plan the server answered.
 */
export async function planDefinitions(fileText: string): Promise<DefinitionsPlan> {
	const response = await sendDefinitionsWrite(definitionsPlanPath, {
		method: 'POST',
		headers: { 'content-type': 'application/json' },
		body: asImported(fileText),
	})
	return planSchema.parse(await response.json())
}
