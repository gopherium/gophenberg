// SPDX-License-Identifier: Apache-2.0

import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

/** A license text or a copyright notice, and the name of the file it is from. */
export type NamedText = [name: string, text: string]

/** An installed package, by its name and version, with its license texts. */
interface PackageLicense {
	label: string
	isLicensed: boolean
	texts: NamedText[]
}

/** The folder of the installed package that a file belongs to. */
const PACKAGE_FOLDER = /^.*\/node_modules\/(?:@[^/]+\/)?[^/]+\//

/** The path of a script or a stylesheet of an installed package. */
const PACKAGE_CODE = /\/node_modules\/.+\.(?:[cm]?[jt]sx?|css)$/

/** The file name of the license of a whole package. */
const OWN_LICENSE = /^(?:(?:un)?licen[cs]e|copying|copyright)(?:[-._].*)?$/i

/** The word in the name of every file about licenses, notices, copyright or patents. */
const LICENSE_WORD = /licen[cs]e|notice|copying|copyright|patents/i

/** Comments with nothing but space between them. */
const COMMENTS = /(?:\s*(?:\/\*[\s\S]*?\*\/|^[ \t]*\/\/.*))+/gm

/** The word or the sign in every copyright notice. */
const COPYRIGHT_WORD = /copyright|©/i

/**
 * Returns the text of a file, with the line ends of Unix and no space at its end.
 * @param file - The path of the file.
 * @returns The text.
 */
function textOf(file: string): string {
	return readFileSync(file, 'utf8').replaceAll('\r\n', '\n').trimEnd()
}

/**
 * Returns the name of a package, and its label, which is the name with the version behind it.
 * @param folder - The folder of the package.
 * @returns The name and the label.
 */
function packageName(folder: string): { name: string, label: string } {
	const { name, version } = JSON.parse(textOf(join(folder, 'package.json'))) as { name: string, version: string }
	return { name, label: `${name} ${version}` }
}

/**
 * Returns the names and texts of the license files in a package, without the blank ones.
 * @param folder - The folder of the package.
 * @returns The names and texts.
 */
function licenseFiles(folder: string): NamedText[] {
	return readdirSync(folder, { withFileTypes: true })
		.filter((entry) => entry.isFile() && LICENSE_WORD.test(entry.name))
		.map((entry): NamedText => [entry.name, textOf(join(folder, entry.name))])
		.filter(([, text]) => text !== '')
}

/**
 * Returns a package with its license texts, and with the one in the texts folder when it ships no license of its own.
 * @param folder - The folder of the package.
 * @param textsFolder - The folder with the texts of packages that ship none.
 * @returns The package.
 */
function packageLicense(folder: string, textsFolder: string): PackageLicense {
	const { name, label } = packageName(folder)
	const files = licenseFiles(folder)
	const texts = files.map(([file, text]): NamedText => [`${label}, ${file}`, text])
	if (files.some(([file]) => OWN_LICENSE.test(file))) {
		return { label, isLicensed: true, texts }
	}
	const addedFile = join(textsFolder, `${name}.txt`)
	const addedText = existsSync(addedFile) ? textOf(addedFile) : ''
	return { label, isLicensed: addedText !== '', texts: [[label, addedText], ...texts] }
}

/**
 * Returns the comments with a copyright notice in a script or a stylesheet of a package, as one text.
 * @param file - The path of the script or the stylesheet.
 * @returns The text, or nothing when the file holds no notice.
 */
function copyrightNotices(file: string): NamedText[] {
	const notices = (textOf(file).match(COMMENTS) ?? []).filter((comments) => COPYRIGHT_WORD.test(comments))
	if (notices.length === 0) {
		return []
	}
	const name = file.replace(PACKAGE_FOLDER, (folder) => `${packageName(folder).label}, `)
	return [[name, notices.map((notice) => notice.trim()).join('\n\n')]]
}

/**
 * Returns the license texts of the packages that files belong to, and the copyright notices in these files.
 * @param files - The paths of the files. Those outside of a package add nothing.
 * @param textsFolder - The folder with the texts of packages that ship none.
 * @returns The texts.
 * @throws When packages have no license text.
 */
export function packageTexts(files: string[], textsFolder: string): NamedText[] {
	const folders = new Set(files.flatMap((file) => PACKAGE_FOLDER.exec(file) ?? []))
	const packages = [...folders].map((folder) => packageLicense(folder, textsFolder))
	const unlicensedLabels = new Set(packages.filter(({ isLicensed }) => !isLicensed).map(({ label }) => label))
	if (unlicensedLabels.size > 0) {
		const labels = [...unlicensedLabels].sort().join(', ')
		throw new Error(`no license text in ${labels}. Write it into ${textsFolder}/<package>.txt`)
	}
	const notices = files.filter((file) => PACKAGE_CODE.test(file)).flatMap(copyrightNotices)
	return [...packages.flatMap(({ texts }) => texts), ...notices]
}
