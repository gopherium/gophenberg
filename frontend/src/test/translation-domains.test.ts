// SPDX-License-Identifier: Apache-2.0

import ts from 'typescript'
import { expect, test } from 'vitest'

const arities = new Map<string, number>([['__', 2], ['_x', 3], ['_n', 4], ['_nx', 5]])
const sources = import.meta.glob(['../**/*.{ts,tsx}', '!../test/**', '!../**/*.test.{ts,tsx}'],
	{ eager: true, query: '?raw', import: 'default' }) as Record<string, string>

/**
 * Normalizes a path to a rooted forward-slash virtual filename.
 * @param name - Raw glob key or compiler path.
 * @returns Normalized virtual filename.
 */
const normalizePath = (name: string): string => `/${name.replace(/\\/g, '/').replace(/^(\.\.?\/|\/)+/, '')}`

/**
 * Builds one read-only TypeScript program over virtual raw sources.
 * @param raw - Map of glob paths to source text.
 * @returns Program configured for lexical type checking.
 */
function buildProgram(raw: Record<string, string>): ts.Program {
	const files = new Map(Object.entries(raw).map(([path, text]) => [normalizePath(path), text]))
	const options: ts.CompilerOptions = { jsx: ts.JsxEmit.Preserve, moduleDetection: ts.ModuleDetectionKind.Force,
		noLib: true, noResolve: true, strictNullChecks: true, target: ts.ScriptTarget.Latest, types: [] }
	const host = Object.assign<ts.CompilerHost, Partial<ts.CompilerHost>>(ts.createCompilerHost(options, true), {
		getCurrentDirectory: () => '/', useCaseSensitiveFileNames: () => true, getCanonicalFileName: normalizePath,
		fileExists: (name) => files.has(normalizePath(name)), readFile: (name) => files.get(normalizePath(name)),
		directoryExists: () => false, getDirectories: () => [], writeFile: () => undefined,
		getSourceFile: (name, ver) => files.has(normalizePath(name))
			? ts.createSourceFile(name, files.get(normalizePath(name)) ?? '', ver, true) : undefined,
	})
	return ts.createProgram([...files.keys()], options, host)
}

/**
 * Reports whether a translation call has wrong arity or a non-gophenberg domain.
 * @param call - Translation call expression.
 * @param arity - Expected argument count for the helper.
 * @param checker - Type checker for lexical binding resolution.
 * @returns True when the domain is missing, dynamic, or wrong.
 */
function isBadDomain(call: ts.CallExpression, arity: number, checker: ts.TypeChecker): boolean {
	const domain = call.arguments[arity - 1]
	if (call.arguments.length !== arity || !domain || call.arguments.some(ts.isSpreadElement)) return true
	const type = checker.getTypeAtLocation(domain)
	return !type.isStringLiteral() || type.value !== 'gophenberg'
}

test('every translation call uses the gophenberg text domain', () => {
	const program = buildProgram(sources)
	const checker = program.getTypeChecker()
	const bad: string[] = []
	let checked = 0
	for (const file of program.getSourceFiles()) {
		/**
		 * Visits syntax nodes and records invalid translation calls.
		 * @param node - Current syntax node.
		 */
		const visit = (node: ts.Node): void => {
			ts.forEachChild(node, visit)
			if (!ts.isCallExpression(node) || !ts.isIdentifier(node.expression)) return
			const arity = arities.get(node.expression.text)
			if (arity === undefined) return
			checked += 1
			if (!isBadDomain(node, arity, checker)) return
			const { line } = file.getLineAndCharacterOfPosition(node.getStart(file))
			bad.push(`${file.fileName.slice(1)}:${line + 1} ${node.expression.text}`)
		}
		visit(file)
	}
	expect(checked).toBeGreaterThan(0)
	expect(bad).toEqual([])
})
