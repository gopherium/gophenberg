---
title: Choosing a database
description: When to keep a Gophenberg site in PostgreSQL and when in one SQLite file.
---

Gophenberg keeps your posts, accounts and settings in a database. It
works with two kinds. PostgreSQL is a database server that runs beside
Gophenberg. SQLite keeps the whole database in one file on the same
disk. This page helps you pick one before you install.

## Which one to pick

For small sites and small teams on shared hosting, use SQLite. For the
rest, use PostgreSQL, which scales better.

The [Docker install](/self-hosting/install/) and the
[Linux server install](/self-hosting/server-install/) set up
PostgreSQL. A SQLite site starts from an empty file, see
[a SQLite database](/self-hosting/configuration/#a-sqlite-database).

## One change at a time

A SQLite file saves one change at a time. While one change is saved, a
second one waits, up to `GOPHENBERG_SQLITE_BUSY_TIMEOUT`, 5 seconds
unless set. Visitors keep reading pages meanwhile. When the wait runs
out while you save in the admin, the admin says the database was busy
and nothing was saved, and you try again. Signing in at that moment
can show a server error instead. Try again and it works. A small team
rarely meets this. A site where many people save at once does better
on PostgreSQL.

## What does not run on SQLite yet

- An install for shared hosting. Gophenberg has none yet. Today a
  SQLite site runs on a server where you start the `gophenberg`
  binary yourself.
- Updating from the admin and `update:apply`. A SQLite site updates by
  hand, see [updating a site on SQLite](/self-hosting/updates-and-backups/#updating-a-site-on-sqlite).
- Plugins that keep tables of their own. A plugin gets no database on
  SQLite, see [the plugin SDK](/extending/the-plugin-sdk/#the-database).
- `database:create-owner`, which sets up a PostgreSQL role. A SQLite
  file has no roles.

## Backups

Gophenberg copies the file before a new version migrates it, once a
day on a schedule when the data changed, and when you run
`database:backup`, see
[backups of the file](/self-hosting/configuration/#backups-of-the-file).
A backup holds only the database. Your media folder and your `.env`
are not in it.

A copy on the server is a convenience, not a backup. Download each one
from the **Updates** screen of the admin, with your host's File
Manager or over SFTP. Then delete it on the server, with its
**Delete** button on the same screen or the same tool.

The scheduled backup is a [cron job](/self-hosting/cron/), so it runs
only while the site runs. If your host stops the site when nobody
visits, have the host's cron call the cron address once a day. The
call waits until the backup is taken or skipped, which can take
minutes on a large file, so give it a long enough time limit. When a
scheduled backup fails, the **Updates** screen of the admin says when
and why.

## Changing your mind later

No tool moves a site from one database to the other yet. Pick the one
that fits before you install.
