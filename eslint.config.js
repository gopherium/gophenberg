import jsdoc from 'eslint-plugin-jsdoc'
import sonarjs from 'eslint-plugin-sonarjs'
import tsdoc from 'eslint-plugin-tsdoc'
import tseslint from 'typescript-eslint'

export default [
	{
		ignores: ['**/.astro/**', '**/.stryker-tmp/**', '**/coverage/**', '**/dist/**', '**/node_modules/**'],
	},
	{
		files: [
			'frontend/src/**/*.{ts,tsx}',
			'frontend/scripts/**/*.{ts,tsx}',
			'sdk/astro/**/*.{ts,tsx}',
			'sdk/frontend/**/*.{ts,tsx}',
			'plugins/*/frontend/**/*.{ts,tsx}',
		],
		ignores: ['frontend/src/plugins/index.ts', 'frontend/src/i18n/errorTemplates.ts'],
		languageOptions: {
			parser: tseslint.parser,
			parserOptions: { ecmaFeatures: { jsx: true } },
		},
		rules: {
			'max-len': ['error', { code: 120, tabWidth: 1, ignoreUrls: true }],
		},
	},
	{
		files: [
			'frontend/src/**/*.{ts,tsx}',
			'frontend/scripts/**/*.{ts,tsx}',
			'sdk/astro/**/*.{ts,tsx}',
			'sdk/frontend/**/*.{ts,tsx}',
			'plugins/*/frontend/**/*.{ts,tsx}',
		],
		ignores: [
			'**/*.test.{ts,tsx}',
			'frontend/src/test/**',
			'frontend/src/plugins/index.ts',
		],
		languageOptions: {
			parser: tseslint.parser,
			parserOptions: { ecmaFeatures: { jsx: true } },
		},
		plugins: { sonarjs },
		rules: {
			complexity: ['error', 10],
			'sonarjs/cognitive-complexity': ['error', 15],
		},
	},
	{
		files: [
			'frontend/src/**/*.{ts,tsx}',
			'frontend/scripts/**/*.{ts,tsx}',
			'sdk/astro/**/*.{ts,tsx}',
			'sdk/frontend/**/*.{ts,tsx}',
			'plugins/*/frontend/**/*.{ts,tsx}',
		],
		ignores: [
			'**/*.test.{ts,tsx}',
			'frontend/src/test/**',
			'frontend/src/main.tsx',
			'frontend/src/plugins/index.ts',
		],
		languageOptions: {
			parser: tseslint.parser,
			parserOptions: { ecmaFeatures: { jsx: true } },
		},
		settings: { jsdoc: { mode: 'typescript' } },
		plugins: { jsdoc, tsdoc },
		rules: {
			'tsdoc/syntax': 'error',
			'jsdoc/require-jsdoc': [
				'error',
				{
					require: { FunctionDeclaration: true, MethodDefinition: true },
					exemptEmptyConstructors: true,
				},
			],
			'jsdoc/require-param': [
				'error',
				{ checkDestructured: false, checkDestructuredRoots: false },
			],
			'jsdoc/require-param-description': 'error',
			'jsdoc/require-returns': 'error',
			'jsdoc/require-returns-description': 'error',
		},
	},
	{
		files: ['frontend/src/**/*.{ts,tsx}'],
		ignores: ['**/*.test.{ts,tsx}', 'frontend/src/test/**'],
		languageOptions: {
			parser: tseslint.parser,
			parserOptions: { ecmaFeatures: { jsx: true } },
		},
		rules: {
			'no-restricted-syntax': [
				'error',
				...[['__', 2], ['_x', 3], ['_n', 4], ['_nx', 5]].map(([functionName, argumentCount]) => ({
					selector: `CallExpression[callee.name='${functionName}']:not([arguments.length=${argumentCount}]`
						+ ":has(> :last-child:matches([value='gophenberg'], [name='DOMAIN'])))",
					message: `${functionName} takes ${argumentCount} arguments, the last one 'gophenberg'.`,
				})),
				{
					selector: "Program:not(:has(VariableDeclaration[kind='const'] > "
						+ "VariableDeclarator[id.name='DOMAIN'][init.value='gophenberg'])) "
						+ "CallExpression[callee.name=/^(__|_x|_n|_nx)$/] > Identifier.arguments[name='DOMAIN']",
					message: "DOMAIN must be a constant of this file, set to 'gophenberg'.",
				},
				{
					selector: "ImportDeclaration[source.value='@wordpress/i18n'] > ImportNamespaceSpecifier, "
						+ 'ImportSpecifier[imported.name=/^(__|_x|_n|_nx)$/]:not([local.name=/^(__|_x|_n|_nx)$/])',
					message: 'Import __, _x, _n and _nx by their own names, so ESLint and make pot find every call.',
				},
			],
		},
	},
]
