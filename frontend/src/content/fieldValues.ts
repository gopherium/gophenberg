// SPDX-License-Identifier: Apache-2.0

/** The values of a type's declared fields, keyed by field key. */
export type FieldValues = Record<string, unknown>

/**
 * Reports whether two sets of field values hold the same things.
 * @param values - The values one side holds.
 * @param otherValues - The values the other side holds.
 * @returns True when both sides declare the same keys and every key holds an equal value.
 */
export function sameFieldValues(values: FieldValues, otherValues: FieldValues): boolean {
	const keys = Object.keys(values)
	if (keys.length !== Object.keys(otherValues).length) {
		return false
	}
	return keys.every((key) => Object.hasOwn(otherValues, key) && sameValue(values[key], otherValues[key]))
}

/**
 * Returns the field values that differ from earlier ones.
 * @param values - The values to look at.
 * @param earlierValues - The values they are compared with.
 * @returns Only the keys whose value changed.
 */
export function changedFieldValues(values: FieldValues, earlierValues: FieldValues): FieldValues {
	return Object.fromEntries(
		Object.entries(values).filter(([key, value]) => !sameValue(value, earlierValues[key])),
	)
}

/**
 * Reports whether two field values stand for the same thing.
 * @param value - The value one side holds.
 * @param otherValue - The value the other side holds.
 * @returns True when the values match, comparing lists, sections and links by every value inside them.
 */
function sameValue(value: unknown, otherValue: unknown): boolean {
	if (isObject(value) && isObject(otherValue)) {
		return Array.isArray(value) === Array.isArray(otherValue) && sameFieldValues(value, otherValue)
	}
	return (value ?? null) === (otherValue ?? null)
}

/**
 * Reports whether a value is an object, as a list, a section and a link are.
 * @param value - The value to look at.
 * @returns Whether it is one.
 */
function isObject(value: unknown): value is FieldValues {
	return typeof value === 'object' && value !== null
}
