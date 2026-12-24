# Changelog

All notable changes to `@gophenberg/astro` are documented in this
file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the
package follows [Semantic Versioning](https://semver.org/). While at
0.x, minor releases may contain breaking changes.

Releases are tagged `astro@X.Y.Z` and publish to npm from CI. The
npm-style tag stays invisible to the Go toolchain, unlike a
`sdk/astro/vX.Y.Z` tag naming the directory as a module. Versions
through 0.8.0 shipped in step with Gophenberg under its `vX.Y.Z` tags.

## [Unreleased]

### Added

- The kit injects a 500 page, which renders the theme's optional `ServerError` layout or a plain page inside `Base`.

### Changed

- A direct request for `/500` shows the 404 page, even when an item is stored there.
- A theme's own `src/pages/500.astro` now collides with the kit's 500 page. Write a `ServerError` layout instead.
- The build stops when a theme's Astro config sets `trailingSlash` to `'always'`. Use `'ignore'`, the default, or `'never'`.

### Fixed

- A page that fails no longer reads the content API again to render the 500 page.
- A page whose frontmatter throws shows the 500 page, no longer the 404 page.
- The 404 page the kit falls back to carries the title `Not found`.

## [0.16.0] - 2026-11-06

### Changed

- A theme built on 0.16.0 needs Gophenberg 0.20.0 or newer.
- `MediaRendition` is now `MediaSubSize`, the type of one image sub-size a media field serves.
- `ProfileConfig` types a split image service, with a `build` and a `runtime` entrypoint.
- The kit parses blocks with `@wordpress/block-serialization-default-parser` 6.0.0.

### Fixed

- The build error names both image services when a theme splits its image service between build and runtime.

## [0.15.1] - 2026-10-13

### Changed

- A theme built on 0.15.1 needs Gophenberg 0.18.2 or newer.
- The kit parses blocks with `@wordpress/block-serialization-default-parser` 5.57.0.

### Fixed

- The content route finds addresses holding accented or non-Latin letters.

## [0.15.0] - 2026-09-10

### Added

- `linkValue` and `linkFields` read the address a link field points at.
- `pointingItems` and `pointingFields` read the items pointing at one through a relation.

### Fixed

- `relatedItems` no longer reads an item pointing this way as one a relation points at.

## [0.14.0] - 2026-09-06

### Added

- `heldLayouts` reads the rows a flexible content field holds, each naming its layout.

## [0.13.0] - 2026-09-06

### Added

- `ContentTypeField` carries the `fields` a section or a repeater holds.

## [0.12.0] - 2026-09-05

### Added

- `listPosts` narrows a listing to the items holding a value, named as `fields`.
- A live collection narrows by the same `fields`.

### Changed

- `listPosts` asks for a page size only when the caller names one, so the size the site chose applies.

## [0.11.0] - 2026-09-01

### Added

- `heldSection` reads the values a section holds under its key.
- `heldRows` reads the rows a repeater holds, leaving out what is not one.
- `heldValue` reads the value a path of keys and row numbers addresses.

## [0.10.0] - 2026-08-30

### Added

- A content type's fields carry the settings the operator set on them.
- `mediaFields` and `mediaItems` read the library files a media field names.
- `mediaUrl` addresses a library file from a theme serving its own origin.
- `MediaValue` and `MediaRendition` type what a media field serves.

## [0.9.0] - 2026-08-25

### Changed

- The kit is versioned on its own line, released on `astro@X.Y.Z` tags,
  no longer in step with Gophenberg.
