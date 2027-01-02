// SPDX-License-Identifier: Apache-2.0

import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { build } from 'vite'
import { expect, onTestFinished, test } from 'vitest'

import { licenseTexts } from '../../scripts/licenseTexts.ts'

/** The files of a project or of a package, by their path. */
type Files = Record<string, string>

/** The line above and below the names of the files that hold a license text. */
const SEPARATOR = `${'='.repeat(80)}\n`

/**
 * Returns the files of an installed package, in version 1.0.0 and with an entry that exports its name.
 * @param name - The name of the package.
 * @param files - The files to add, by their path in the package. They replace the manifest or the entry of that path.
 * @returns The files, by their path in the project.
 */
function packageFiles(name: string, files: Files): Files {
	const defaultFiles = {
		'package.json': JSON.stringify({ name, version: '1.0.0', main: 'index.js', sideEffects: ['*.css'] }),
		'index.js': `export const name = '${name}'\n`,
	}
	return Object.fromEntries(
		Object.entries({ ...defaultFiles, ...files }).map(([path, content]) => [`node_modules/${name}/${path}`, content]),
	)
}

/**
 * Returns a script that prints the name every module exports.
 * @param specifiers - The modules to import.
 * @returns The script.
 */
function scriptUsing(...specifiers: string[]): string {
	return [
		...specifiers.map((specifier, index) => `import { name as name${index} } from '${specifier}'`),
		`console.log(${specifiers.map((_specifier, index) => `name${index}`).join(', ')})\n`,
	].join('\n')
}

/**
 * Builds a project from main.js and returns the page of license texts the build holds.
 * @param files - The files of the project, by their path.
 * @returns The page.
 */
async function builtPage(files: Files): Promise<string> {
	const root = mkdtempSync(join(tmpdir(), 'gophenberg-licenses-'))
	onTestFinished(() => rmSync(root, { recursive: true }))
	for (const [path, content] of Object.entries(files)) {
		mkdirSync(dirname(join(root, path)), { recursive: true })
		writeFileSync(join(root, path), content)
	}
	const { output } = (await build({
		root,
		configFile: false,
		logLevel: 'silent',
		build: { write: false, rolldownOptions: { input: join(root, 'main.js') } },
		plugins: [licenseTexts(join(root, 'licenses'))],
	})) as unknown as { output: { fileName: string, source: string }[] }
	return output.find(({ fileName }) => fileName === 'licenses.txt')!.source
}

/**
 * Returns each text of a page by the lines above it, without those of the bundler.
 * @param page - The page of license texts.
 * @returns The texts.
 */
function textsOf(page: string): Files {
	const parts = page.split(SEPARATOR).slice(1)
	return Object.fromEntries(
		parts
			.flatMap((part, index) => (index % 2 === 0 ? [[part.trimEnd(), parts[index + 1].trim()]] : []))
			.filter(([lines]) => !/^(rolldown|vite) /.test(lines)),
	)
}

test('writes the license texts of the packages whose code or styles are in the build', async () => {
	const imports = ["import './own.css'", "import 'styled/style.css'", "import('lazy/style.css')", "import 'dropped'"]
	const page = await builtPage({
		'main.js': [...imports, scriptUsing('used')].join('\n'),
		'own.css': "@import '@scope/imported/tokens.css';\nbody { color: red }\n",
		...packageFiles('used', { LICENSE: 'The license of used.\n', NOTICE: 'The notice of used.\n' }),
		...packageFiles('styled', { 'style.css': 'p { color: green }\n', 'licence.txt': 'The license of styled.\n' }),
		...packageFiles('lazy', { 'style.css': 'i { color: green }\n', COPYING: 'The license of lazy.\n' }),
		...packageFiles('@scope/imported', { 'tokens.css': 'a { color: blue }\n', LICENSE: 'The license of imported.\n' }),
		...packageFiles('dropped', { LICENSE: 'The license of dropped.\n' }),
	})

	expect(textsOf(page)).toEqual({
		'@scope/imported 1.0.0, LICENSE': 'The license of imported.',
		'lazy 1.0.0, COPYING': 'The license of lazy.',
		'styled 1.0.0, licence.txt': 'The license of styled.',
		'used 1.0.0, LICENSE': 'The license of used.',
		'used 1.0.0, NOTICE': 'The notice of used.',
	})
})

test('writes the license texts of the packages that only a font, a picture or a worker comes from', async () => {
	const largeFile = 'x'.repeat(5000)
	const page = await builtPage({
		'main.js': [
			"import './own.css'",
			"console.log(new URL('picture/large.png', import.meta.url).href)",
			"new Worker(new URL('./worker.js', import.meta.url))",
		].join('\n'),
		'own.css': [
			"@font-face { font-family: Large; src: url('font/large.woff2') }",
			"p { background: url('sprite/icons.svg#plus') }\n",
		].join('\n'),
		'worker.js': scriptUsing('inworker'),
		...packageFiles('font', { 'large.woff2': largeFile, LICENSE: 'The license of font.\n' }),
		...packageFiles('sprite', { 'icons.svg': largeFile, LICENSE: 'The license of sprite.\n' }),
		...packageFiles('picture', { 'large.png': largeFile, LICENSE: 'The license of picture.\n' }),
		...packageFiles('inworker', { LICENSE: 'The license of inworker.\n' }),
	})

	expect(textsOf(page)).toEqual({
		'font 1.0.0, LICENSE': 'The license of font.',
		'inworker 1.0.0, LICENSE': 'The license of inworker.',
		'picture 1.0.0, LICENSE': 'The license of picture.',
		'sprite 1.0.0, LICENSE': 'The license of sprite.',
	})
})

test('writes the license texts of the packages whose small fonts and pictures Vite puts into the code', async () => {
	const page = await builtPage({
		'main.js': [
			"import './own.css'",
			"console.log(new URL('picture/small.png', import.meta.url).href)",
			"new Worker(new URL('./worker.js', import.meta.url))",
		].join('\n'),
		'own.css': "@font-face { font-family: Small; src: url('font/small.woff2') }\n",
		'worker.js': "console.log(new URL('workerpicture/small.png', import.meta.url).href)\n",
		...packageFiles('font', { 'small.woff2': 'x', LICENSE: 'The license of font.\n' }),
		...packageFiles('picture', { 'small.png': 'x', LICENSE: 'The license of picture.\n' }),
		...packageFiles('workerpicture', { 'small.png': 'x', LICENSE: 'The license of workerpicture.\n' }),
	})

	expect(textsOf(page)).toEqual({
		'font 1.0.0, LICENSE': 'The license of font.',
		'picture 1.0.0, LICENSE': 'The license of picture.',
		'workerpicture 1.0.0, LICENSE': 'The license of workerpicture.',
	})
})

test('writes the copyright notices of a package file, with the comments right beside them', async () => {
	const script = [
		'/* A comment without a notice. */',
		"export const name = 'https://example.com/copyright'",
		'// Copied from another project.',
		'\t// Copyright (c) 2021 Maria Perez',
		'',
		'\t/* Permission is hereby granted, free of charge. */',
		'export const version = 1',
		'/* © 2022 Maria Perez */\r\n',
	]
	const page = await builtPage({
		'main.js': scriptUsing('library'),
		...packageFiles('library', { LICENSE: 'The license of library.\n', 'index.js': script.join('\n') }),
	})

	const permission = '\t/* Permission is hereby granted, free of charge. */'
	expect(textsOf(page)).toEqual({
		'library 1.0.0, LICENSE': 'The license of library.',
		'library 1.0.0, index.js': [
			'// Copied from another project.\n\t// Copyright (c) 2021 Maria Perez',
			permission,
			'/* © 2022 Maria Perez */',
		].join('\n\n'),
	})
})

test('looks for copyright notices in the scripts and styles of packages, and in no other file', async () => {
	const notice = '/* Copyright (c) 2021 Maria Perez */'
	const page = await builtPage({
		'main.js': [
			notice,
			"import styles from 'library/styles/print.css?inline'",
			"import picture from 'library/picture.svg'",
			'console.log(styles, picture)',
			scriptUsing('library', 'library/part.mjs', 'library/view.tsx', 'library/data.json'),
		].join('\n'),
		...packageFiles('library', {
			LICENSE: 'The license of library.\n',
			'data.json': JSON.stringify({ name: notice }),
			'part.mjs': `${notice}\nexport const name = 'part'\n`,
			'picture.svg': `<svg xmlns="http://www.w3.org/2000/svg"><text>${notice}</text></svg>\n`,
			'styles/print.css': `${notice}\np { color: green }\n`,
			'view.tsx': `${notice}\nexport const name: string = 'view'\n`,
		}),
	})

	const names = ['library 1.0.0, part.mjs', 'library 1.0.0, styles/print.css', 'library 1.0.0, view.tsx']
	expect(textsOf(page)).toEqual({
		'library 1.0.0, LICENSE': 'The license of library.',
		[names.join('\n')]: notice,
	})
})

test('writes a text that several packages share once, below all their names', async () => {
	const page = await builtPage({
		'main.js': scriptUsing('same-b', 'same-a', 'different'),
		...packageFiles('same-b', { LICENSE: 'The same words.\n\nOver two lines.\n' }),
		...packageFiles('same-a', { 'LICENSE.md': 'The same words.\r\n\r\nOver two lines.\r\n\r\n' }),
		...packageFiles('different', { LICENSE: '  Other words, with a space before them' }),
	})

	const introduction =
		'The license texts of the npm packages in the admin of this program, and the copyright notices in their files.\n\n'
	const differentHeading = `${SEPARATOR}different 1.0.0, LICENSE\n${SEPARATOR}\n`
	const sharedHeading = `${SEPARATOR}same-a 1.0.0, LICENSE.md\nsame-b 1.0.0, LICENSE\n${SEPARATOR}\n`
	expect(
		page.startsWith(`${introduction}${differentHeading}  Other words, with a space before them\n\n${SEPARATOR}`),
	).toBe(true)
	expect(page).toContain(`\n\n${sharedHeading}The same words.\n\nOver two lines.\n\n${SEPARATOR}`)
	expect(page).toMatch(/\S\n$/)
})

test('names a package once that is installed inside two others', async () => {
	const parentFiles = {
		'index.js': "import { name as inner } from 'inner'\nexport const name = ['a package around', inner]\n",
		LICENSE: 'The license of both parents.\n',
		...packageFiles('inner', { LICENSE: 'The license of inner.\n' }),
	}
	const page = await builtPage({
		'main.js': scriptUsing('parent-a', 'parent-b'),
		...packageFiles('parent-a', parentFiles),
		...packageFiles('parent-b', parentFiles),
	})

	expect(textsOf(page)).toEqual({
		'inner 1.0.0, LICENSE': 'The license of inner.',
		'parent-a 1.0.0, LICENSE\nparent-b 1.0.0, LICENSE': 'The license of both parents.',
	})
})

test('takes every file with a license word in its name', async () => {
	const licenseNames = [
		'COPYRIGHT', 'Copying.LESSER', 'CopyrightNotice.txt', 'LICENCE-MIT', 'LICENSE', 'LICENSE.BSD', 'NOTICE.txt',
		'PATENTS', 'THIRD-PARTY-LICENSE', 'UNLICENSE', 'license.html',
	]
	const otherNames = ['README.md', 'copying/inner.txt']
	const files = Object.fromEntries([...licenseNames, ...otherNames].map((name) => [name, `This is ${name}.\n`]))

	const page = await builtPage({ 'main.js': scriptUsing('library'), ...packageFiles('library', files) })

	expect(textsOf(page)).toEqual(
		Object.fromEntries(licenseNames.map((name) => [`library 1.0.0, ${name}`, `This is ${name}.`])),
	)
})

test('stops the build and names every package without a license text', async () => {
	const filesAboutParts = {
		NOTICE: 'A notice.\n',
		'THIRD-PARTY-LICENSE': 'The license of a part.\n',
		'licensed-parts.txt': 'The names of the parts.\n',
	}
	const page = builtPage({
		'main.js': scriptUsing('licensed', 'unlicensed', '@scope/onlyparts', 'blankfile', 'blanktext'),
		...packageFiles('licensed', { LICENSE: 'A license.\n' }),
		...packageFiles('unlicensed', {}),
		...packageFiles('@scope/onlyparts', filesAboutParts),
		...packageFiles('blankfile', { LICENSE: '\n' }),
		...packageFiles('blanktext', {}),
		'licenses/blanktext.txt': '\n',
	})

	await expect(page).rejects.toThrow(
		'no license text in @scope/onlyparts 1.0.0, blankfile 1.0.0, blanktext 1.0.0, unlicensed 1.0.0. ',
	)
	await expect(page).rejects.toThrow(/Write it into \S+\/licenses\/<package>\.txt/)
})

test('takes the text added for a package that ships none', async () => {
	const page = await builtPage({
		'main.js': scriptUsing('unlicensed', '@scope/onlyparts', 'licensed'),
		...packageFiles('unlicensed', {}),
		...packageFiles('@scope/onlyparts', { NOTICE: 'A notice.\n' }),
		...packageFiles('licensed', { LICENSE: 'The license it ships.\n' }),
		'licenses/unlicensed.txt': 'The license added for unlicensed.\n',
		'licenses/@scope/onlyparts.txt': 'The license added for onlyparts.\n',
		'licenses/licensed.txt': 'The license added before it shipped one.\n',
	})

	expect(textsOf(page)).toEqual({
		'@scope/onlyparts 1.0.0': 'The license added for onlyparts.',
		'@scope/onlyparts 1.0.0, NOTICE': 'A notice.',
		'licensed 1.0.0, LICENSE': 'The license it ships.',
		'unlicensed 1.0.0': 'The license added for unlicensed.',
	})
})

test('names the bundler, which puts code of its own into every build', async () => {
	const page = await builtPage({ 'main.js': 'console.log(1)\n' })

	expect(page).toMatch(/\nrolldown \d+\.\d+\.\d+, LICENSE\n=/)
	expect(page).toMatch(/\nrolldown \d+\.\d+\.\d+, THIRD-PARTY-LICENSE\n=/)
	expect(page).toMatch(/\nvite \d+\.\d+\.\d+, LICENSE\.md\n=/)
})

test('works in a build only', () => {
	expect(licenseTexts('licenses').apply).toBe('build')
})
