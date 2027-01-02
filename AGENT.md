# Gophenberg

Gophenberg is an open-source plugin-first CMS. The backend is a Go service exposing a JSON API. The frontend is a React SPA admin consuming that API, with content edited in the Gutenberg block editor.

## Architecture

- **Plugin-first.** The core contains only the HTTP server, the plugin host, authentication, and the content domain (the type registry, content items, revisions). Every other feature is a plugin. Anything that can be a plugin must be a plugin.
- **Plugins live in one folder each.** A plugin is a directory under `plugins/` holding a `plugin.json` manifest, an ordinary Go package (compiled in), and an optional `frontend/` npm package for its React screens. The Go package exports `Register(sdk.Deps) (sdk.Plugin, error)`. The frontend package exports a `FrontendPlugin` object named `plugin`. `make generate` reads every manifest and regenerates the wiring files, and CI fails if they are stale. Each plugin gets a mounted route namespace under `/api/plugins/{name}/` (and `/{name}` in the SPA), may declare session-exempt public paths, and may keep tables of its own, which the site creates from the plugin's numbered SQL files on PostgreSQL and SQLite. A plugin may also offer commands, named `<plugin id>:<command>`, by implementing `sdk.CommandProvider`, and declare roles by implementing `sdk.RoleProvider`, where every new capability starts with the plugin's id and a dot. The command line registers plugins without starting them, so `Register` opens nothing and `Stop` works without `Start`. Plugins never import each other and reach the core only through the SDK.

```text
cmd/gophenberg/       main: only the generated plugin list and a main that hands it to internal/app
cmd/pluginwire/       generator: plugins/*/plugin.json -> wiring files
internal/app          the command line, config, db pool, auth wiring, what plugins are lent
internal/server       http.Handler, routes, middleware, theme reverse proxy
internal/content      content domain package
internal/postgres     data access (pgx + sqlc)
internal/sqlite       data access on a sqlite: address (dbkit/sqlite + sqlc), the opener and its settings
internal/contentbridge published content as the sdk ContentReader seam
internal/pluginsettings plugin.json settings from the environment, the saved value, then the default, as the sdk Settings seam and for the admin
internal/pluginmigrations versions each plugin's migration files and runs the new ones for the plugin host
internal/devsite      builds, runs and rebuilds a site with a plugin kept in a folder of its own, for gophenberg dev
internal/pluginstarter writes a new plugin for gophenberg plugin:create, a renamed copy of the working plugin in noticeboard/ below it
internal/cron         runs named jobs when due, under a lease, with no product words
internal/publichtml   sanitizer for stored block markup on public surfaces
internal/publicsite   built-in Go renderer for the public site
internal/themehost    theme artifact validation and the node process supervisor
plugins/feed          reference plugin: RSS feed
sdk/                  public plugin contract (Go), its own module, the only Gophenberg import allowed in a plugin
sdk/sdktest/          conformance kit (Go), its own module, which a plugin's tests may import too
sdk/frontend/         frontend plugin contract, UI facade, and test harness (@gophenberg/frontend-sdk)
sdk/astro/            theme kit (@gophenberg/astro): client, block walker, integration, routes
frontend/             React SPA host (Vite), plugins import UI only via @gophenberg/frontend-sdk
test/theme/           reference Astro theme, the e2e fixture and the starter source
```

The plugin lifecycle host and wiring generator come from
[gopherium/framework/pluginkit](https://github.com/gopherium/framework/tree/main/pluginkit).
The command line comes from
[gopherium/framework/gonsole](https://github.com/gopherium/framework/tree/main/gonsole), and its `account:*` commands
(`account:create-admin`, `account:grant-role` and the rest) from
[gonsole/auth](https://github.com/gopherium/framework/tree/main/gonsole/auth). Run `gophenberg` alone to list every
command and `gophenberg serve` to run the server.

- **The public site is two interchangeable renderers.** The root serves published content through the built-in Go renderer, or through an Astro theme when one is active. A theme is a prebuilt artifact (`theme.json`, `server/entry.mjs`, `client/`) validated by `internal/themehost`, run as a supervised node process bound to loopback, and reached through a reverse proxy that falls back to the Go renderer whenever the theme is not answering. The theme process receives exactly three environment variables and reads content over `/api/content/v1` like any other client. `/api`, `/admin`, `/media`, `/gophenberg`, and `/_gophenberg` are never proxied.

## Stack

- Backend: Go, `net/http` + chi v5, PostgreSQL (pgx/v5, sqlc, goose migrations), gouncer/authkit authentication
- SQLite: `dbkit/sqlite` over the pure Go `modernc.org/sqlite`, sqlc and goose migrations. `check`, `migrate`, `seed`, `serve`, `database:backup` and the account commands run on a `sqlite:` address, and `database:create-owner` and `update:apply` answer a named error. A new version backs the file up before it migrates it, into `backups/` of the data folder or install root, else into `site.db.backups/` beside `site.db`
- Frontend: React + TypeScript, Vite, TanStack Router + Query, `@wordpress/ui` + `@wordpress/theme` (WordPress Design System), `@wordpress/block-editor` (Gutenberg)
- Themes: Astro with the `@astrojs/node` standalone adapter, built to a self-contained artifact that runs without `node_modules`
- Testing: stdlib table-driven tests, httptest, dbkit `pgtest` and `sqlitetest` (backend), Vitest, Testing Library, MSW (frontend), Playwright (e2e)

## Contributing

1. Keep changes small and focused: one behavior per change.
2. Every change ships with tests, written before the implementation.
3. Every function carries a doc comment: Go in canonical form, TypeScript following tsdoc standard. Tests are the exception: a Go `Test`, `Benchmark` or `Fuzz` function and a TypeScript test callback carry none, because their name says what they verify. Helpers in test files still carry one. Lines wrap at 120 columns.
4. Run `make test` and `make lint` before submitting. The database tests need `make db-up` and the two `GOPHENBERG_TEST_` settings of `.env.example`, in the environment or `.env`. On a small or busy machine, `GOFLAGS=-p=1 make test` tests one package at a time. CI enforces both, plus the race detector. It rejects a change that breaks the SDK API. While the SDK is below 1.0, a maintainer can allow the break with the `sdk-break` label. `make cover` leaves `internal/sqlite` out, and `make cover-sqlite`, which needs no database server, covers it. `make cover` also leaves `cmd/gophenberg`, `internal/app` and `test/features` to `make cover-app`, which CI runs as a job of its own. `test/devsite` runs `gophenberg plugin:create` and `gophenberg dev` on real plugins when `GOPHENBERG_TEST_PROGRAM` holds the full path of a program `make build-release` built, which CI does in the job `release-store`.

## License

Apache-2.0 ([LICENSE](LICENSE)). Hand-written source files carry an `SPDX-License-Identifier: Apache-2.0` header. Built frontend bundles include GPL-2.0-or-later `@wordpress/*` packages and are conveyed under GPLv3 terms. See the [README](README.md).

Every release carries the license texts of its libraries. `cmd/licensetool` collects those of the Go libraries, and `frontend/scripts/licenseTexts.ts` those of the npm packages in the admin, with the copyright notices in their files. Both stop the build at a library without a license text. For an npm package that ships none, copy the text from its repository into `frontend/licenses/<package>.txt`, below a line that says where it is from. When the repository has none either, take the text of the license that its `package.json` names, and say so there.
