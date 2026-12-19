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
	const files = new Map(Object.entries(raw).map(
		/**
		 * Maps a raw source entry to its normalized virtual filename and text.
		 * @param entry - Raw source path and text.
		 * @returns Normalized virtual filename and unchanged source text.
		 */
		([path, text]) => [normalizePath(path), text],
	))
	const options: ts.CompilerOptions = { jsx: ts.JsxEmit.Preserve, moduleDetection: ts.ModuleDetectionKind.Force,
		noLib: true, noResolve: true, strictNullChecks: true, target: ts.ScriptTarget.Latest, types: [] }
	const host = Object.assign<ts.CompilerHost, Partial<ts.CompilerHost>>(ts.createCompilerHost(options, true), {
		/**
		 * Returns the virtual root directory.
		 * @returns Root directory path.
		 */
		getCurrentDirectory: () => '/',
		/**
		 * Reports that virtual filenames are case-sensitive.
		 * @returns True for case-sensitive filename matching.
		 */
		useCaseSensitiveFileNames: () => true,
		getCanonicalFileName: normalizePath,
		/**
		 * Checks whether a virtual source file exists.
		 * @param name - Compiler path to look up.
		 * @returns True when the normalized path exists.
		 */
		fileExists: (name) => files.has(normalizePath(name)),
		/**
		 * Reads a virtual source file.
		 * @param name - Compiler path to read.
		 * @returns Source text, or undefined when absent.
		 */
		readFile: (name) => files.get(normalizePath(name)),
		/**
		 * Reports that the virtual host exposes no directories.
		 * @returns False for directory existence.
		 */
		directoryExists: () => false,
		/**
		 * Lists the virtual host's directories.
		 * @returns An empty directory list.
		 */
		getDirectories: () => [],
		/**
		 * Leaves the read-only virtual sources unchanged.
		 * @returns Undefined without writing output.
		 */
		writeFile: () => undefined,
		/**
		 * Parses a virtual source file for the compiler.
		 * @param name - Compiler path to parse.
		 * @param ver - Language version or source file creation options.
		 * @returns Parsed source file, or undefined when absent.
		 */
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

/**
 * Looks up a translation helper's arity only for the WordPress i18n module.
 * @param module - Import's module specifier.
 * @param name - Exported helper name.
 * @returns Expected argument count for a recognized translation helper.
 */
function importedArity(module: ts.Expression, name: string): number | undefined {
	if (!ts.isStringLiteral(module) || module.text !== '@wordpress/i18n') return
	return arities.get(name)
}

/**
 * Resolves a named translation import's exported helper name.
 * @param declaration - Named import specifier.
 * @returns Expected argument count for a recognized translation helper.
 */
function namedImportArity(declaration: ts.ImportSpecifier): number | undefined {
	return importedArity(declaration.parent.parent.parent.moduleSpecifier,
		(declaration.propertyName ?? declaration.name).text)
}

/**
 * Matches a callee to its named or namespace import binding.
 * @param expression - Called expression.
 * @param declaration - Callee's lexical declaration.
 * @returns Expected argument count when the callee matches a translation import.
 */
function importBindingArity(expression: ts.Expression, declaration: ts.Declaration): number | undefined {
	if (ts.isImportSpecifier(declaration) && ts.isIdentifier(expression)) {
		return namedImportArity(declaration)
	}
	if (ts.isNamespaceImport(declaration) && ts.isPropertyAccessExpression(expression)) {
		return importedArity(declaration.parent.parent.moduleSpecifier, expression.name.text)
	}
}

/**
 * Resolves a callee's lexical import binding and exported translation name.
 * @param expression - Called expression.
 * @param checker - Type checker for lexical binding resolution.
 * @returns Expected argument count when the callee imports a translation helper.
 */
function translationArity(expression: ts.Expression, checker: ts.TypeChecker): number | undefined {
	const target = ts.isPropertyAccessExpression(expression) ? expression.expression : expression
	const declaration = checker.getSymbolAtLocation(target)?.declarations?.[0]
	if (!declaration) return
	return importBindingArity(expression, declaration)
}

/**
 * Collects invalid translation calls and the number checked in virtual sources.
 * @param raw - Map of glob paths to source text.
 * @returns Invalid call locations and the number of translation calls checked.
 */
function checkDomains(raw: Record<string, string>): { bad: string[], checked: number } {
	const program = buildProgram(raw)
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
			if (!ts.isCallExpression(node)) return
			const arity = translationArity(node.expression, checker)
			if (arity === undefined) return
			checked += 1
			if (!isBadDomain(node, arity, checker)) return
			const { line } = file.getLineAndCharacterOfPosition(node.getStart(file))
			bad.push(`${file.fileName.slice(1)}:${line + 1} ${node.expression.getText(file)}`)
		}
		visit(file)
	}
	return { bad, checked }
}

test.each([
	['__', "'Hello'"],
	['_x', "'Hello', 'greeting'"],
	['_n', "'Item', 'Items', 2"],
	['_nx', "'Item', 'Items', 2, 'list'"],
])('checks imported aliases and namespace access for %s', (name, args) => {
	const { bad, checked } = checkDomains({ '../fixture.ts': `
		import { ${name} as translate } from '@wordpress/i18n'
		import * as i18n from '@wordpress/i18n'
		translate(${args})
		i18n.${name}(${args}, 'other')
		translate(${args}, 'gophenberg')
		i18n.${name}(${args}, 'gophenberg')
	` })
	expect(checked).toBe(4)
	expect(bad).toEqual(['fixture.ts:4 translate', `fixture.ts:5 i18n.${name}`])
})

test('ignores unrelated functions and shadowed imports', () => {
	const { bad, checked } = checkDomains({ '../fixture.ts': `
		import { __, __ as translate } from '@wordpress/i18n'
		import * as i18n from '@wordpress/i18n'
		import { _x } from './other'
		const _n = () => ''
		const local = { __: () => '' }
		const shadow = (__, translate, i18n) => {
			__('local'); translate('local'); i18n.__('local')
		}
		_x('local'); _n('local'); local.__('local')
		__('Hello', 'gophenberg')
	` })
	expect(checked).toBe(1)
	expect(bad).toEqual([])
})

test('preserves domain and arity checks for direct calls', () => {
	const { bad, checked } = checkDomains({ '../fixture.ts': `
		import { __ } from '@wordpress/i18n'
		const domain = 'gophenberg'
		let dynamic = 'gophenberg'
		__('Hello', domain)
		__('Hello')
		__('Hello', 'other')
		__('Hello', dynamic)
		__('Hello', 'gophenberg', 'extra')
		__(...['Hello', 'gophenberg'])
	` })
	expect(checked).toBe(6)
	expect(bad).toHaveLength(5)
})

test('every translation call uses the gophenberg text domain', () => {
	const { bad, checked } = checkDomains(sources)
	expect(checked).toBeGreaterThan(0)
	expect(bad).toEqual([])
})
