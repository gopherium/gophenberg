---
title: Keep data in a plugin's own tables
description: How a plugin ships numbered SQL files for its own tables, and how the site runs them on PostgreSQL and SQLite.
---

A plugin can keep its data in tables of its own. It ships SQL files
that create them, and the site runs those files for it. This page
shows how, with the example plugin
[`gophenberg-events`](https://github.com/gopherium/gophenberg-events),
which keeps reservations for events.

## Migration files

A migration file is one numbered SQL file that changes the database,
such as by creating a table or adding a column. The site runs each
file once, in number order, and never runs it backward.

A file uses the format of [goose](https://github.com/pressly/goose),
the migration tool the site runs. It starts with `-- +goose Up`. It
may end with a `-- +goose Down` part, which the site never runs. Each
file runs in one transaction, so a file that fails halfway changes
nothing. Do not start or end a transaction inside a file, such as with
`COMMIT`. A file marked `-- +goose NO TRANSACTION` is rejected. So is
a file marked `-- +goose ENVSUB ON`, since a file runs as it is
written, with nothing taken from the site's environment.

The example ships one file,
[`00001_create_reservations.sql`](https://github.com/gopherium/gophenberg-events/blob/main/migrations/shared/00001_create_reservations.sql).
It creates the table `plugin_events__reservations` and an index on
it.

## The folders

The files live in a `migrations` folder beside the plugin's code. It
holds up to three folders:

| Folder | Its files run on |
| --- | --- |
| `shared` | Every engine the plugin lists |
| `postgres` | PostgreSQL only |
| `sqlite` | SQLite only |

An engine is the database a site runs on, PostgreSQL or SQLite. A
site runs the files of its own engine's folder and of `shared`
together, as one list sorted by number. So a `postgres` file numbered
2 can add an index to a table that a `shared` file numbered 1
created.

`migrations` holds nothing but these folders, and they hold only
files. A folder for an engine the plugin does not list is rejected.
Each engine the plugin lists needs at least one file, in its own
folder or in `shared`.

## File names

A file name is a number above zero, an underscore, then lowercase
letters, digits, underscores or hyphens, then `.sql`, such as
`00001_create_reservations.sql`. A number may appear only once in the
list one engine runs, so `shared` and an engine's folder never hold
the same number.

## Table names

Start the name of every table and index with `plugin_`, then the
plugin's id with each hyphen written as an underscore, then two
underscores. For `events` that is `plugin_events__`, and for
`events-pro` it is `plugin_events_pro__`. This keeps each plugin's
tables apart from another plugin's and from the site's own.
`rules.TablePrefix` in the SDK returns it for an id. Nothing checks
the names yet, so check them in your own tests, as the example's
tests do.

A PostgreSQL name holds at most 63 bytes. PostgreSQL cuts a longer
table or index name to 63 bytes, while SQLite keeps it whole, so two
long names can end up the same on PostgreSQL alone. Keep each name
within 63 bytes.

## One file for both engines

Column types differ between PostgreSQL and SQLite. A file in `shared`
runs on both when its columns hold text and whole numbers. Keep a time
as Unix seconds in an 8-byte whole number, `BIGINT`. A 4-byte one,
such as `INTEGER` on PostgreSQL, runs out in January 2038. The
example's file follows these rules. When two rows of the same second
must keep their order, store microseconds instead, as the plugin that
[`plugin:create`](/self-hosting/commands/#plugincreate) writes does.

## The manifest and the method

A plugin with migration files lists the engines it runs on under
`engines` in its `plugin.json`, as the example does:

```json
"engines": ["postgres", "sqlite"]
```

Its id must not hold two hyphens in a row or end with one, so its
table names stay apart from another plugin's. It may take at most 38
bytes, so its version table, such as `plugin_events__goose_db_version`,
fits in a PostgreSQL name. Keeping the names of its other tables and
indexes short is up to you, see [table names](#table-names).

The plugin hands its files to the site with a `Migrations` method,
which makes it an `sdk.MigrationProvider`. Embed the `migrations`
folder and return it as it is, so the folder sits at the root of what
the method returns:

```go
//go:embed migrations
var migrationFiles embed.FS

// Migrations returns the plugin's migration files.
func (p *plugin) Migrations() fs.FS {
	return migrationFiles
}
```

The site asks for the files before `Start` runs, so `Migrations` must
work from `Register` on. The plugin reads and writes its tables
through `deps.DB`, see [the database](/extending/the-plugin-sdk/#the-database).

## How the site runs the files

`serve` runs each plugin's files before the plugin starts, and
`gophenberg migrate` and `gophenberg seed -yes` run them too. A site
runs only the files that have not run on it yet. It records them in a
table of the plugin's own, such as `plugin_events__goose_db_version`.

The site also keeps a version of each plugin's files on the plugin's
record. The version is the highest file number, a colon, then a hash
computed from every file up to that one. The transaction that runs a
file also records the version of the files up to it, so the record
covers every file that ran. The next run compares it with the files
and skips a plugin whose files all ran and did not change. A run that
applies every file it had left logs one line for the plugin:

```text
time=2026-12-13T09:30:12.345Z level=INFO msg="plugin migrations ran" plugin=events version=1:a3a5d16da765f4ad925b096082245d875aa286671d592e931e306c6121c8adfb
```

Before it runs a plugin's files, the site takes a lock that one
server holds at a time. While it holds the lock, it reads the record
again, checks the files against it and runs them, then lets go. A
server that waited and finds its files already ran runs nothing.

On PostgreSQL the files of one run share a connection of their own,
which the site closes after them. So a `SET` in a file changes
nothing for the rest of the site, but it stays on for the later files
of the same run. Write `SET LOCAL` instead, which ends with the file's
transaction. Do not change `search_path` with either one, or the site
may not find the table it records the file in.

Two servers can also start together with builds that hold different
files under one number. The second one then runs nothing and pauses
the plugin with the error in
[never change an applied file](#never-change-an-applied-file). When
its build stops at a lower file number than the first one's, it counts
as an older build instead, see below.

The wait for the lock counts toward
`GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT`. On SQLite the site locks the
folder that holds the database file, and the wait also stops after
`GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT`. Two sites whose files share a
folder take turns.

An older build, such as the one an update went back to, may stop at a
lower file number than the site ran. It runs none of its files,
starts the plugin and logs
`plugin migration files older than the recorded version`. The record
never goes back to a lower file number, so when two servers with
different builds start together, the record keeps the higher one.

## Never change an applied file

Once a site ran a file, leave it as it is. To change a table, add a
new file numbered above every file so far. The site checks the files
numbered up to the version it recorded. When one of them changes, or
a new file is numbered below that number, the site pauses the plugin
with:

```text
the files numbered up to 1 changed after the site applied them, add each change as a new file numbered above 1
```

When a run fails, or the server stops partway, the record holds the
version of the files that ran. A later change to one of them pauses
the plugin the same way.

An older build that stops below the recorded file number is not
checked, since the recorded version covers files it lacks. So never
change an applied file in an older build either.

A site can go back to the plugin version it had before, for example
when the new one does not start. The tables stay as the newer files
left them, so write each new file so that the version before still
works with the tables. Add a column first, and drop the old one a
version later. The tables also stay when someone removes the plugin,
and the plugin finds them again after a new install.

Renaming a file without changing its number or its text pauses
nothing. While you develop a plugin, an edit to its newest file
pauses it the same way. Put the file back, or start again from an
empty database. [`gophenberg dev`](/extending/run-a-plugin/) goes back
to the database from before the file ran, as long as the command that
ran the file still runs.

## When the site pauses a plugin

`serve` pauses the plugin at the step `migrate`, and the rest of the
site starts, when:

- its files break a rule the site checks, such as a file name with no
  number
- it ships migration files but lists no `engines`
- its `engines` leave out the site's engine, with or without files
- a file it already ran changed
- a file fails, or the site cannot record the version that goes with
  it, and the error names the file's number
- its wait for the lock and its files together take longer than
  `GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT`, 10 minutes unless set, and a
  file running then is rolled back
- on SQLite, it waits for the lock longer than
  `GOPHENBERG_SQLITE_MIGRATE_LOCK_WAIT`, 30 seconds unless set
- it still has a `Migrate(ctx) error` method of its own, which is
  rejected with `has a Migrate method, ship migration files instead`

The files that ran before a failing one stay applied. The
[Plugins screen](/guides/plugins/) shows the error after "It failed
while it updated its database tables." Every start tries the plugin
again, so fix the cause and restart, see
[a plugin that fails at start](/self-hosting/configuration/#a-plugin-that-fails-at-start).

`gophenberg migrate` pauses nothing. It stops at the first plugin
that fails, with that plugin's error, see
[migrate](/self-hosting/commands/#migrate).

To catch a broken rule before a site does, call
`rules.CheckMigrations` with your plugin and its engines in a test, as
the example does.

## On SQLite

The site runs the files on a SQLite database too, through a
connection it goes on using. A `PRAGMA` statement changes a setting of
SQLite. Most would stay set on that connection, and
`PRAGMA foreign_keys` does nothing inside a file's transaction, so
leave `PRAGMA` out of your files.

A plugin reads and writes its tables through `deps.DB` there too, with
the same `$1`, `$2` parameters as on PostgreSQL. A SQLite database
takes one write at a time, so keep each write and each transaction
short, see [the database](/extending/the-plugin-sdk/#the-database).

## Try the example

You need Go and the `gophenberg` program, see
[run a plugin](/extending/run-a-plugin/). Get the example's code and
run it on a site of its own, which keeps its data in SQLite:

```sh
git clone https://github.com/gopherium/gophenberg-events.git
cd gophenberg-events
gophenberg dev
```

The log shows `plugin migrations ran` for `events`. When the line
`The site runs at http://localhost:8081` follows, reserve 3 seats in a
second terminal, then read the total:

```sh
curl -i -X POST http://localhost:8081/api/plugins/events/reservations -H 'Content-Type: application/json' -d '{"event":"gophercon","seats":3}'
curl 'http://localhost:8081/api/plugins/events/reservations?event=gophercon'
```

The first answers 201, and the second `{"event":"gophercon","seats":3}`.
A reservation of more seats than the setting `max_seats`, 4 by
default, answers 400 with `seats must be from 1 to 4`. Stop the site
with Ctrl+C and run `gophenberg dev` again. The total is still there,
and the log shows no new run for `events`. So when you repeat the
steps, the total grows. `gophenberg dev -reset` deletes the content of
the site and starts with a new one, so the total is 0 again.

:::caution
The example takes reservations with no sign-in, and nothing limits how
often. Do not use it on a public site.
:::
