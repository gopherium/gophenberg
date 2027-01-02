---
title: Run a plugin
description: One command runs your plugin on a site of its own, on your own computer, and starts the site again each time you save.
---

`gophenberg dev` builds a Gophenberg site with your plugin and runs it
on your own computer. The site has demo posts and demo accounts, and
your plugin is active from the start. Save a file of the plugin, and a
few seconds later the site runs with the change.

You need Go and the `gophenberg` program. You need no clone of
Gophenberg, no Docker and no database server.

## 1. Get the program

Install Go from [go.dev/dl](https://go.dev/dl/) if you do not have it.
Then put the `gophenberg` program of the latest release on your
computer with one line.

On Linux, or on Windows with WSL:

```sh
curl -fsSL https://github.com/gopherium/gophenberg/releases/download/v%VERSION%/gophenberg_%VERSION%_linux_amd64.tar.gz | sudo tar -xzf - -C /usr/local/bin gophenberg
```

On Linux with an ARM processor:

```sh
curl -fsSL https://github.com/gopherium/gophenberg/releases/download/v%VERSION%/gophenberg_%VERSION%_linux_arm64.tar.gz | sudo tar -xzf - -C /usr/local/bin gophenberg
```

On a Mac with an Apple chip:

```sh
sudo mkdir -p /usr/local/bin
curl -fsSL https://github.com/gopherium/gophenberg/releases/download/v%VERSION%/gophenberg_%VERSION%_darwin_arm64.tar.gz | sudo tar -xzf - -C /usr/local/bin gophenberg
```

`gophenberg version` now prints `gophenberg %VERSION%`. The sites you
build have the version of the program, so to move to a newer
Gophenberg, take the line of its release from this page.

A release has no program for a Mac with an Intel chip, and none for
Windows without WSL. On WSL, keep the plugin on the Linux side, such
as in `~/hello`. In a folder below `/mnt/c`, each look at your files
takes seconds.

## 2. Make a plugin

A plugin you run this way is a Go module in a folder of its own. If you
have one already, go to its folder. If not, let the program write one:

```sh
gophenberg plugin:create hello
cd hello
```

`hello` is the id of the plugin. The address, the Go package and the
table of the plugin get their names from it.
[`plugin:create`](/self-hosting/commands/#plugincreate) says which ids
you can take, and how to pick another name.

The new plugin is a small notice board that works before you change a
line. Every visitor can read the notices, and administrators, editors
and authors write them. These are its files:

| File | What it holds |
| --- | --- |
| `plugin.json` | The id, the name, the settings and the databases the plugin runs on, see [the manifest](/extending/write-a-plugin/#1-the-manifest) |
| `plugin.go` | The code, which starts at `Register`, see [the package](/extending/write-a-plugin/#2-the-package) |
| `plugin_test.go` | The first tests, see [test a plugin](/extending/test-a-plugin/) |
| `migrations/shared` | The SQL that creates the table, see [keep data in a plugin's own tables](/extending/plugin-tables/) |
| `README.md` | How to try the plugin, and what to change before you publish it |
| `go.mod` and `go.sum` | What the Go module needs, which is [the SDK](/extending/the-plugin-sdk/) and [the test kit](/extending/test-a-plugin/#get-the-kit) |
| `LICENSE` | The text of Apache-2.0, the license of these files |
| `.gitignore` | What git leaves out of the repository, such as `.env` |

Change them into the plugin you want.

## 3. Run it

In the plugin's folder:

```sh
gophenberg dev
```

```text
Building a site with the plugin hello and Gophenberg %VERSION%. The first time takes a few minutes.
The site runs at http://localhost:8081
The admin runs at http://localhost:8081/admin/, open it in Chrome, Edge or Firefox
Sign in as admin@example.com with password1234. editor@example.com, author@example.com and member@example.com have the same password
The files of the site are in /home/maria/.gophenberg/dev/hello-3f9a1c2e
The plugin hello is active. Its routes start with http://localhost:8081/api/plugins/hello/
Save a file of the plugin and the site starts again with it. Press Ctrl+C to stop.
```

Open
[localhost:8081/api/plugins/hello/notices](http://localhost:8081/api/plugins/hello/notices)
and it says `[]`, since there is no notice yet. Write one as the
`README.md` of the plugin shows. Then change `json:"message"` to
`json:"text"` in the type `notice` of `plugin.go`, save, and load the
page again. Some seconds later the notice has a `text` in place of a
`message`.

A route that answers `no session` needs a login. In a browser, sign in
to the admin first. With `curl`, run the login line of the `README.md`
again. Only a route that never asks for the account, such as `/notices`,
can go into `PublicPaths` in `plugin.go`.

The first time, Go downloads the source of Gophenberg and builds all of
it. After that a start takes seconds and needs no network. The command
writes nothing into your plugin's folder.

Safari does not keep the login on a plain `http` address, so open the
admin in another browser.

## While it runs

The log of the site and what your plugin prints show in the same
terminal.

**A change that does not build** leaves the site as it was. The command
prints Go's error with the file and the line:

```text
# example.com/hello
plugin.go:106:2: undefined: fmt
building the site: exit status 1
The site still runs as it was. Save a file of the plugin to try again.
```

**A plugin the site pauses** does not end the site, but its routes
answer 404. The command names the step and the reason:

```text
The plugin hello is paused at the step register: pluginkit: hello register: the key is missing
```

[A plugin that fails at start](/self-hosting/configuration/#a-plugin-that-fails-at-start)
explains the steps.

**Settings.** A plugin lists the settings it reads in its
`plugin.json`, see [Settings](/extending/the-plugin-sdk/#settings).
Save their values on the plugin's page in the admin, or write their
variables into a file called `.env` beside `plugin.json`:

```text
GOPHENBERG_PLUGIN_HELLO__SHOWN_NOTICES=20
```

This is the variable of the setting `shown_notices` of the plugin
`hello`. The site ignores the variable of a setting the plugin does not
list. A variable set in the terminal wins over the file. Keep `.env` out
of your repository, as the `.gitignore` of a new plugin does.

Of the settings of Gophenberg, the command takes two kinds from the
file, [its own](/self-hosting/configuration/#the-settings-of-dev) and
those whose name starts with `GOPHENBERG_PLUGIN_`. So a
`GOPHENBERG_DATABASE_URL` there is never used. The command also leaves
out `PORT`, and builds with its own values of `CGO_ENABLED`, `GOWORK`,
`GO111MODULE`, `GOOS`, `GOARCH` and `GOTMPDIR`. Any other variable, such
as `GOFLAGS`, reaches the build and the site as it is.

**A migration file you still write.** A site runs each
[migration file](/extending/plugin-tables/) once, and pauses a plugin
whose file changed after it ran. While you write a new one, the command
helps. It copies the database before a file you added runs. When you
change that file, the log of the site names the pause, and then the
command puts the copy in place and starts the site again:

```text
The migration files changed after they ran, so the site goes back to the database from before that. The replaced one is kept as site-replaced-20260304-101530.250.db.
```

What you saved in the admin after the file ran is then only in the
replaced database, which stays in the folder of the site. Uploaded files
are not part of the copy, so an image you deleted since then stays gone.

This works for the files you added last, until you stop the command.
For any other file, undo the change or start with a new site. When you
delete the last file that ran, the database can keep what the file made.
The command then says what to do.

**What starts a build.** The command builds again when a file of the
plugin changes. It does not look at tests, at files whose name ends
with `~` or `.log`, or at the folders `node_modules`, `vendor` and
`testdata`. It also leaves out files and folders whose name starts with
a dot, except `.env`, and folders that are links. Go never packs a
folder behind a link into a module, so keep the code of the plugin in
folders of its own.

## The files of the site

The site lives in the folder the command prints, one for each plugin
folder. What you save in the admin is still there the next time. To
look into the database:

```sh
sqlite3 ~/.gophenberg/dev/hello-3f9a1c2e/site.db
```

`gophenberg dev -reset` deletes the content of the site and starts with
a new one. To remove a site for good, stop the command and delete its
folder. If you move the plugin to another folder, it gets a new site.
`go clean -cache` frees the space of Go's own build files.

`GOPHENBERG_DEV_DIR` keeps the sites somewhere else, see
[the settings of dev](/self-hosting/configuration/#the-settings-of-dev).

## Two plugins at once

Each plugin runs on a site of its own, and each site needs an address:

```sh
GOPHENBERG_ADDR=localhost:8082 gophenberg dev
```

Browsers keep one login for all sites on `localhost`. Open the second
admin in a private window, or signing in there signs you out of the
first.

## What it does not show

- **PostgreSQL.** The site runs on SQLite, and most servers run on
  PostgreSQL. Your files in `migrations/postgres` do not run here, and
  a query that works on SQLite can fail there. If `engines` in your
  `plugin.json` leaves out `sqlite`, the command stops.
- **Admin screens.** The command runs your Go package only, not the
  package named under `frontend`.
- **Your `replace` lines.** Go uses the ones of the program it builds,
  never those of a plugin, so the command leaves them out and says so.
- **Newer libraries.** When your plugin needs a newer version of a
  library than Gophenberg has, Go builds the whole site with the newer
  one. The command rejects only a newer SDK than its Gophenberg has, and
  names the version to take. If your tests use the test kit, take that
  from the same commit, see
  [Get the kit](/extending/test-a-plugin/#get-the-kit).

Your own tests still run with `go test`, see
[Test a plugin](/extending/test-a-plugin/).

## With your own copy of Gophenberg

To try a plugin on a Gophenberg you changed, or on one that has no
release yet, build the program in your clone. You need Node 26 and pnpm
for it:

```sh
pnpm install
make build-release
```

Then name the clone with `-core`, in the plugin's folder:

```sh
~/gophenberg/dist/linux_amd64/gophenberg dev -core ~/gophenberg
```

The site then has the SDK of the clone too. The folder below `dist` is
named after your system, such as `darwin_arm64`. The command stops when
the clone is too old for the program.

## If you know wp-env

| wp-env | Here |
| --- | --- |
| `wp scaffold plugin hello`, which is WP-CLI | `gophenberg plugin:create hello` |
| `wp-env start` | `gophenberg dev` |
| `wp-env stop` | `Ctrl+C` |
| `wp-env reset` | `gophenberg dev -reset` |
| `wp-env logs` | The log is in the same terminal |
| `wp-env destroy` | Stop the command and delete the folder it printed |
| `WP_ENV_PORT=8082` | `GOPHENBERG_ADDR=localhost:8082` |
| `WP_ENV_HOME` | `GOPHENBERG_DEV_DIR` |
| `"core"` in `.wp-env.json` | The version of the `gophenberg` program, or `-core` |
| The login `admin` with `password` | `admin@example.com` with `password1234` |
