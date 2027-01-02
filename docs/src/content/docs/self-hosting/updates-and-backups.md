---
title: Updates and backups
description: How to upgrade safely, what to back up, and how to restore it.
---

Two operational jobs: keeping Gophenberg current, and being able
to put it back after something goes wrong.

## Updating

These steps update the Docker image. A server install that runs the
binary itself updates with one command, see
[updating a server install](#updating-a-server-install). A site that
keeps its data in a SQLite file updates as
[updating a site on SQLite](#updating-a-site-on-sqlite) shows.
Whatever kind of site you run, read the notes for this release below
first.

Your compose file pins an exact version, so nothing updates behind
your back:

```sh
# 0. back up the database and the media volume, see What to back up
# 1. edit compose.yaml: change both image tags to the new version
docker compose pull
docker compose run --rm -T --no-deps gophenberg check
docker compose up -d
```

`check` reads your settings with the new version while the old one
still serves, and names the ones it refuses, see
[what stops startup](/self-hosting/configuration/#what-stops-startup).
It never connects to the database, so a problem there, such as the
role the site logs in as, shows only when the server starts.
Migrations run automatically when the new version starts, and
`docker compose run --rm -T gophenberg migrate` applies them without
starting the server. Two copies that migrate at once never apply the
same migration twice, the second waits for the first and then finds
nothing left to do. While Gophenberg is below 1.0, read the release
notes first, since a release can change behavior.

Updating to %VERSION% from the release before this one runs two
migrations when the server starts, or when you run `migrate`. The
first adds a table where the site keeps the state of each plugin, and
the second adds the step a paused plugin failed at. Neither changes a
row you wrote. On PostgreSQL the role the site logs in as needs no
right it did not use before, since it owns the schema they change.
The first start then adds one record for each plugin.

Once this release migrates the database, no older release may run on
it. The release before this one stops on that database before it
changes anything, with a message that names the version the database
needs and tells you to restore the backup taken before the update. So
the backup taken before this release first migrates the database is
the only way back, see
[going back from this release](#going-back-from-this-release).
The release before this one warns you. Its **Updates** screen says
the update needs a backup of the database, and `update:check` ends its
line with `and going back to this version after it needs the backup`.

This release serves the same theme kits as the release before it, so
no theme needs rebuilding. Ask a site which kits it serves through
[the handshake](/reference/content-api/).
[Theme compatibility](/themes/compatibility/) explains how long a
built theme keeps working.

Before you update:

- **Back up.** Nothing backs up a Docker site for you, so dump the
  database and copy the media volume before you change the image
  tags, as [what to back up](#what-to-back-up) shows. On a server
  install, `update:apply` backs up the database itself for this
  release, even with `-skip-backup`, and so does an update started
  from the admin. It first checks that `pg_dump` is installed, as new
  as your PostgreSQL, and that the disk has room for the backup. Copy
  the media folder yourself, `/opt/gophenberg/media` on a server that
  `install.sh` set up, and move both copies off the server.
- **The feed's settings.** `GOPHENBERG_FEED_TITLE` and
  `GOPHENBERG_FEED_ITEMS` are now `GOPHENBERG_PLUGIN_FEED__TITLE` and
  `GOPHENBERG_PLUGIN_FEED__ITEMS`, with two underscores before the
  last word. The old names do nothing now, and neither the server nor
  `check` names them, so a site that still sets them gets the title
  `Gophenberg` and 20 posts. Add the new names beside the old ones
  before the new version starts, in `compose.yaml` or in the site's
  `.env`. Keep the old ones while you may still go back, since the
  release before this one reads only those. See
  [RSS feed](/reference/rss-feed/).
- **Room for a backup, on a SQLite file.** The first command of this
  release that migrates the file, such as `migrate` or `serve`, copies
  it into its backups folder first, and stops before it migrates
  anything when the copy fails. With neither `GOPHENBERG_DATA_DIR` nor
  `GOPHENBERG_INSTALL_ROOT` set, that folder sits beside the file, such
  as `site.db.backups`. Otherwise it is `backups/` inside
  `GOPHENBERG_DATA_DIR`, or inside `GOPHENBERG_INSTALL_ROOT` when only
  that one is set. For this copy, its disk needs free space for the
  data in the file plus `GOPHENBERG_UPDATE_DISK_MARGIN_MB`, 64 MB
  unless set, and must be a local disk, not a network, shared or FUSE
  drive such as `/mnt/c` under WSL2.
  `GOPHENBERG_SQLITE_SKIP_BACKUP_FOR` cannot skip this copy, since this
  release raises the minimum version of the file. `check` tests neither
  the room nor the drive of the backups folder, so a failed copy shows
  only when a command that migrates the file runs, such as `migrate` or
  `serve`, which then stops with the reason before it migrates
  anything. Run them as the user that runs Gophenberg. See
  [backups of the file](/self-hosting/configuration/#backups-of-the-file).
- **Where the SQLite file sits.** IBRIX, StorNext, Oracle ACFS and the
  old VMware shared folders on Linux, and on macOS any drive macOS
  does not mark as local, now count as not local. Every command that
  opens a file there stops and says to keep the database on a local
  disk. `check` does not open the file, but it stops with the same
  message. Stop every command that uses the file, move it with its
  `-wal` and `-shm` files to a local disk, and change the path in
  `GOPHENBERG_DATABASE_URL`.

Some things work differently after this update:

- A plugin that fails while the site starts no longer stops the
  server on its own. `serve` pauses that plugin, serves the rest of the
  site and tries the plugin again at every start, where the release
  before this one stopped. A paused plugin's addresses answer 404, so
  a paused feed answers 404 and the built-in pages stop linking it.
  The log names the plugin, the step and the error:

  ```text
  time=2026-11-08T09:30:12.345Z level=WARN msg="plugin paused" plugin=feed step=register error="pluginkit: feed register: GOPHENBERG_PLUGIN_FEED__ITEMS: must be a whole number, got \"banana\""
  ```

  A plugin setting whose value its type rejects, such as `banana` for
  the feed's post count, pauses only that plugin. `check` still fails
  on it and names the variable, so run `check` first. Fix the cause
  and restart the server, and the plugin runs again. A
  `GOPHENBERG_DEFAULT_ROLE` that names a role of the paused plugin
  still stops the start. After the first start, open **Plugins**, or
  look in the log for `plugin paused`. See
  [a plugin that fails at start](/self-hosting/configuration/#a-plugin-that-fails-at-start).
- The `admin` role now sees a **Plugins** screen, after **Themes** in
  the admin menu. It lists every plugin built into the site as
  **Active** or **Paused**, and under a paused one the step it failed
  at and its error. It turns no plugin off or on. It opens for a role
  carrying the new `activate_plugins` capability, which `admin`
  carries. See [plugins](/guides/plugins/).
- Moving a post to the trash no longer asks first, from the list or
  from the editor. The message that says it moved offers **Undo** for
  10 seconds, unless `GOPHENBERG_TOAST_ACTION_DURATION` sets another
  length. The release before this one asked first and offered no
  **Undo**. **Permanently delete** and **Empty Trash** still ask, now
  with a red button. See [trash](/guides/posts/#trash).
- A post now keeps the unsaved work of every author while it waits in
  the trash, where the release before this one deleted it. Bring the
  post back with **Undo** or **Restore**, and opening it offers that
  work again. In the editor, **Move to trash** first saves your open
  edits this way, and when that save fails the post stays out of the
  trash. **Permanently delete** and **Empty Trash** remove the work
  with the post. Through the API, that work carries the time of the
  trash, then the time of the restore, as the `saved_at` of
  `/api/content/{id}/autosave` and the `created_at` of
  `/api/content/{id}/revisions`. See
  [autosave](/guides/publishing/#autosave).
- Admin dialogs now stay open, with their button busy, until the
  server answers. When a dialog acts on one item, such as **Rename** or
  **Change role**, a failure shows inside it and keeps what you typed,
  where the release before this one closed at once and named the
  failure at the bottom of the screen. A dialog over several items,
  **Permanently delete** and **Make default** still close and name a
  failure there. `GOPHENBERG_DIALOG_WRITE_TIMEOUT`, a new setting,
  `60s` unless set, is how long the admin waits on a change it sent
  from a dialog, a field group page or a form that adds a field. Then
  a dialog over one item says
  `Could not get a valid response from the server.` and lets you close
  it, and the field group page says *The field groups could not be
  reached.* The server may still finish the change.
- The admin lists move to newer WordPress parts. Action names lose
  their `…`, so **Rename…** now reads **Rename**, and ticking rows
  shows their actions in a bar at the top of the list.
- A field group now has a page of its own. Press its title under
  **Field Groups** to open it. The page lists the group's fields in a
  table and opens each one in place under its row, with the group's
  **Title**, **Active** box and **Location rules** beside them.
  **Save** at the top keeps what you changed. When someone else saved
  the group or one of its fields after you opened the page, that part
  is not saved, and the page says so and offers **Load saved
  version**. The **Rules**
  and **Fields** buttons on each group are gone, and a group a plugin
  declared keeps a **Fields** dialog that only shows its fields. See
  [field groups](/guides/fields/#field-groups).
- `PATCH /api/groups/{id}` now needs `updated_at`, the time the group
  was last saved, as `GET /api/groups` gives it. A request without it
  is rejected with `400` and `body_field_required`, and one whose time
  no longer matches the group with `409` and `content_stale_update`.
  The release before this one rejects that `updated_at`, so change a
  script that edits field groups at the moment you update.
- A save the database cannot finish, because another change holds what
  it needs, now answers `503` with the code `database_busy`, where the
  release before this one answered `500` with `internal`. The users API
  still answers `500` with `internal`. On a SQLite
  file, so does a save that waits longer than
  `GOPHENBERG_SQLITE_BUSY_TIMEOUT`. Nothing was saved, so trying again
  is safe. The admin says *The database was busy with another change,
  so nothing was saved. Try again.* and the editor keeps your words.
- While a theme you chose is down or does not load, the built-in pages
  that stand in for it, redirects included, now carry
  `Cache-Control: no-store`, so a browser or a cache in front of the
  site does not keep them. A cache set to ignore the site's own
  headers still keeps them.
- On a SQLite file, `seed -yes` now stores the demo data in the file,
  as on PostgreSQL. The release before this one stops it after it
  migrates the file. `database:create-owner` and `update:apply` still
  stop, and their error now reads:

  ```text
  gophenberg: update:apply: this command runs only on a PostgreSQL database, so GOPHENBERG_DATABASE_URL must name one
  ```

  Older releases say `do not run on SQLite yet` in that error, so
  update any script or alert that matches those words. A plugin can
  read posts on SQLite too, see
  [reading content](/extending/the-plugin-sdk/#reading-content).
- On a SQLite file, `serve` now runs the site: it migrates the file at
  start, backs it up first when a new version migrates it, and runs
  the cron jobs, the scheduled backup included. The admin says a
  SQLite site updates by hand, see
  [updating a site on SQLite](#updating-a-site-on-sqlite).
  The scheduled backup runs every `GOPHENBERG_SQLITE_BACKUP_INTERVAL`,
  a day unless set, and the backups folder keeps the newest
  `GOPHENBERG_SQLITE_BACKUPS_KEEP` update and scheduled copies, 3
  unless set, the one taken before this update among them.
  `database:backup` copies the file whenever you run it, outside that
  count. Leave room for four copies of the file plus
  `GOPHENBERG_UPDATE_DISK_MARGIN_MB`, since each scheduled backup
  writes its copy before it deletes the oldest. Move the backup taken
  before this update off the server, since the third scheduled backup
  deletes it.
- **Add User** now sends an invitation in place of asking for a
  password. The person opens the activation link in it, chooses a
  password and is signed in, and until then the Users list shows the
  account as Invited, with **Resend invitation** in its menu. To mail
  the invitations, name your mail server in `GOPHENBERG_SMTP_HOST`
  and `GOPHENBERG_SMTP_FROM`, and set `GOPHENBERG_PUBLIC_URL`, which
  the compose file from Install and a server install already set.
  While it is set, a write sent to any other address is rejected, so a
  script has to use the public address. With no mail server, Add User shows you the link to pass on
  yourself. An account whose link expires unused, after
  `GOPHENBERG_INVITE_TTL`, seven days unless set, is deleted by the
  cron job `core/session-sweep`. See
  [invitation mail](/self-hosting/configuration/#invitation-mail) and
  [accepting an invitation](/guides/users/#accepting-an-invitation).
- In new keys and route words, accented letters now become plain
  ones, so *Cafés* gives `cafes` where it gave `caf-s`. This covers
  fields, field groups and content types. *Café* and *Cafe* now give
  the same key. A second content type named either way asks for
  another name. So does a second field on the same items. An
  apostrophe in the name of a new field or content type now drops
  out, so *Editor's picks* gives `editors-picks` where it gave
  `editor-s-picks`. Saved keys and route words keep their names.
- Seventeen settings are new, beside the two feed settings that
  changed names, and none is required. Eight are for the invitations.
  Four tune the backups of a SQLite file, and only a `sqlite:` address
  reads them. Four time how long plugins take to start and to run
  their hooks. The last is `GOPHENBERG_DIALOG_WRITE_TIMEOUT`, above. A
  value out of range or outside its list, or a mail setting without
  the ones it needs, stops startup, so run `check` with your settings
  first. See [configuration](/self-hosting/configuration/).
- Building Gophenberg from source now needs Go 1.27.4.
- On a site that builds its own plugins, the Go SDK is now `v0.6.0`.
  A plugin that reads `deps.Env` or `deps.Getenv` no longer compiles,
  since both are gone with the `Env` type. A plugin lists its settings
  under `settings` in its `plugin.json` and reads them with
  `deps.Settings`, and each one is set as
  `GOPHENBERG_PLUGIN_<ID>__<KEY>`. The ids `db`, `query`, `tx`,
  `start`, `hook`, `hook-save` and `hook-timed` are now reserved, and
  `make generate` rejects a `plugin.json` that spells a key in another
  case, such as `Version`, or holds one key twice. At start, a plugin
  is paused when its `ID()` is not the id in its `plugin.json`, or when
  the hooks it lists do not match its methods, and a plugin route that
  panics now answers `500`. A plugin whose `Start` takes longer than
  `GOPHENBERG_PLUGIN_START_BUDGET`, 10ms unless set, logs
  `plugin started slower than its budget` at every start. A plugin's
  admin
  screens move to newer packages, and the frontend SDK drops its
  `/dialogs` entry. [v0.6.0](/extending/the-plugin-sdk/#v060) and
  [admin screens for plugins](/extending/the-plugin-sdk/#admin-screens-for-plugins)
  list every step to move a plugin.

Updating from further back also runs the migrations of every release
you skip, so read each of their notes.

Coming from two releases back or older, you also skip the release
before this one. It added no migration, but four of its changes can
stop the server at start: the role it logs in as,
`GOPHENBERG_WEB_DIR`, signs in the database address, and `PORT`. The
server stops when it logs in to PostgreSQL as `postgres` or another
role that can reach the database server, so add the `database-owner`
service as
[moving a site off `postgres`](/self-hosting/configuration/#moving-a-site-off-postgres)
shows, or set `GOPHENBERG_SUPERUSER_POLICY=warn`. `check` cannot see
the role. Delete any `GOPHENBERG_WEB_DIR=/web` line, since the image
no longer holds `/web`. Before you update, write each sign in the
database password or user name other than an unaccented letter or a
digit as its `%` code, and leave a `%` that already starts a code as
it is.
[The PostgreSQL address](/self-hosting/configuration/#the-postgresql-address)
lists the other forms to fix, such as a key set twice. Outside
Docker, set `GOPHENBERG_ADDR` to keep `localhost:8081`, since the
server now listens on any `PORT` the environment exports, and a
`PORT` that is not a whole number from 1 to 65535 stops it. The site
asks `https://updates.gophenberg.org` for a newer version twice a
day, so set `GOPHENBERG_UPDATE_CHECKS=false` on a host with no
internet access. The users API answers `user_not_editable` or
`role_not_grantable` where two releases back answered
`role_beyond_reach`. A script that calls `GET /api/content/counts`
needs updating, since it is gone. **Add User** starts on `member` unless
`GOPHENBERG_DEFAULT_ROLE` names another role. A binary you build
yourself needs `-tags embedweb` to serve the admin. On a site that
builds its own plugins, move each one as
[admin screens for plugins](/extending/the-plugin-sdk/#admin-screens-for-plugins)
lists.

Coming from three releases back or older, the update also runs the
two migrations that two releases back added. The first gives every
content type a short description, and the one of Posts reads *Manage
the posts on this site.* The second adds an empty table for the
[cron jobs](/self-hosting/cron/). The admin then opens only for a
role carrying `access_admin`, so run `account:list` first and give a
role to each account that holds none, see
[upgrading a site](/guides/users/#upgrading-a-site-that-ran-an-earlier-version).
Some API routes answer `capability_missing` where those releases
answered `role_insufficient`. A stop takes up to 25 seconds, so set
`stop_grace_period` above that. The sweep of expired sessions is a
cron job, so on a host that stops a quiet site, set
`GOPHENBERG_CRON_SECRET` and a host cron, and update any alert that
watched for `reap expired sessions`. The admin writes dates, times
and numbers in the format of `GOPHENBERG_FORMAT_LOCALE`, `es-ES`
unless set. On a site that builds its own plugins, a plugin requires
the SDK module alone, and a plugin role meant for the admin needs
`access_admin`.

Coming from four releases back or older, the update also runs the
migration that three releases back added. It adds the `gonsole`
schema, which keeps a record of each account change applied with
`-as`, so the database account needs the right to create a schema.
A run with no command lists the commands instead of serving, so a
setup that passes the image its own arguments, or runs the binary
itself, has to name `serve` first. `createadmin` is now
`account:create-admin`, and `grantrole` is now `account:grant-role`.
`seed` and the four account commands that change an account change
nothing until you add `-yes`, and those four need `-as`. Every start
deletes the files of an upload that a stop cut short, so run one
Gophenberg per media folder. A still picture over the pixel limit is
refused with `image_pixel_budget_exceeded`. A post in the trash is
read only. On a site that builds its own plugins, commands such as
`list` and `check` register every plugin and stop it without starting
it, so `Register` must open nothing, and `Stop` must work when
`Start` never ran.

Coming from five releases back or older, a browser that saves
anything from a page on another site is refused with
`request_cross_origin`, so a plugin form has to sit on this site's
own pages. Behind a reverse proxy, set `GOPHENBERG_PUBLIC_URL`, or set
`GOPHENBERG_TRUSTED_PROXIES` and let the proxy pass
`X-Forwarded-Proto`. Without one of them, a browser too old to say
where a request came from is refused on this site too.
**Move** also deletes the values a field leaves on the content its
new group does not reach, where those releases left them hidden.

If a type stopped nesting on an older release while its items still
sat inside other items, this release refuses to save those items.
Press **Let items nest** on that type. For a type a plugin declared,
move those items to the top level instead.

Coming from six releases back or older, the update also runs the
migration that five releases back added. On most sites it only adds
a database index, a rule that stops one container from holding two
fields of the same name, and changes no row. It never changes what
your items, revisions and autosaves store. The migration runs as one
step. If it fails, the server stops at start and the database stays
as it was, so the older image starts again.

The migration does more on a site where one container held two fields
of the same name. That can only happen where a release eight back or
older moved a Section, a Repeater or a Flexible content field to
another group without the fields inside it. The migration keeps one
copy. It keeps the copy stored in the same group as the top-level
field above it, or else the older one. The other copy is deleted with
its label and settings. If both copies are the same kind, and two
relations point at the same type, the fields inside the removed copy
move into the copy that stays. Where that copy already holds a field
of the same name, those two are settled by the same rule. Otherwise
everything inside the removed copy is deleted too. Its values stay in
your items, and the public API still serves them, even where they do
not fit the field that stays. Saving such an item can be refused
until that value is cleared. Last, every field inside a container
moves into the group of the top-level field above it.

The server logs nothing about what the migration removes, and only the
backup taken before the update brings it back. On such a site, press **Export
definitions** before you update to keep a record, and keep the backup
until you have checked those containers. Do not delete one of the two
copies by hand first, because on that release it clears the values
both copies read.

### Going back from this release

Going back to the release before this one needs the backup taken
before this release first migrated the database, since that release
rejects a database this release migrated.

On a Docker site, that backup is the dump you took before you changed
the image tags. If you may want what this release wrote, dump it
first into a file with another name:

```sh
docker compose exec -T db pg_dump -U postgres -Fc gophenberg > after-update.dump
```

Then stop the site, delete the database this release migrated, and
make an empty one in its place. `dropdb` deletes everything this
release wrote, for good:

```sh
docker compose stop gophenberg
docker compose exec -T db dropdb -U postgres gophenberg
docker compose exec -T db createdb -U postgres gophenberg
```

Put the older tag back on both images in `compose.yaml`, and restore
the dump as [restoring](#restoring) shows. Put back the media volume
from the same day as well, so the library and the files agree. Do not
start the older image before the restore. On the empty database it
sets up a new site, and the restore then fails. Started on the
database this release migrated, it stops at once, its log names the
version the database needs, and Docker starts it again and again,
since the compose file sets `restart: unless-stopped`.

On a server install, `update:apply` took that backup itself, and
`update:status` names it. `update:rollback` cannot go back once this
release has reached the database, even after it passed its start
check. It prints the restore steps instead, see
[an update that raised the minimum version](#an-update-that-raised-the-minimum-version)
and [restoring on a server install](#restoring-on-a-server-install).
If this release fails its start check after it reached the database,
it does not go back on its own either. The site stays down until you
restore the backup or fix what failed.

A site on SQLite has no older release to go back to, since no release
before this one serves from a SQLite file. If this release fails on
the file, put back the copy it took first, as
[restoring a backup](/self-hosting/configuration/#restoring-a-backup)
shows.

Everything written since the backup is lost. That includes the
accounts invited on this release, so their activation links stop
working for good. Invite those people again once you update again.

Your settings stay as you left them. The release before this one
ignores the settings this release added. It reads the feed's settings
only under their old names, `GOPHENBERG_FEED_TITLE` and
`GOPHENBERG_FEED_ITEMS`, and this release ignores those names, so keep
both forms while you move between the two releases.

Updating again runs this release's migrations once more on the
restored database, so back it up first, as before any update.

Going back further works the same way. To run an older release,
restore the backup you took just before you first updated past it,
with the media from the same day. Releases before 0.20.0 have no
`database:create-owner`, so keep `database-owner` on this release's
tag for them. A server install has no build of them to go back to.
Never start one of them on this release's database. They do not read
the minimum version, so nothing stops them there, and they run on
tables they do not know.

## How a site hears of a new version

Twice a day, on the next visit or when the host's cron calls the cron
address, a site asks `https://updates.gophenberg.org` for three files,
each with its signature:

- **The key list**, the list of the Gophenberg keys, which the two
  root keys built into the binary sign.
- **The timestamp file**, which the timestamp key signs every day.
- **The index** of the stable channel, the versions on offer, which a
  release key signs.

It checks every signature, refuses a file that expired or that is
older than the last one it took, and keeps what it found for the
admin. A check installs nothing. On a server install, `update:apply`
installs the update when you run it, or an administrator starts it
from the admin, see
[updating a server install](#updating-a-server-install). Everywhere
else, such as in the Docker image, you update by hand as
[updating](#updating) shows.

A check sends nothing about the site but the request itself, with
`Gophenberg/` and its version as its User-Agent. The site's address
never leaves it.

Run [`gophenberg update:check`](/self-hosting/commands/#updatecheck)
to check now. A site with no internet access sets
`GOPHENBERG_UPDATE_CHECKS` to `false`, which stops the checks it
makes on its own.

### Why a check fetches a timestamp file

An old index is how an attacker could hide a security fix from your
site. If they keep serving last month's index, honestly signed, the
site never hears of the fix. A signature cannot catch that. Only a
date can.

So a key that signs nothing else, the timestamp key, signs a short
timestamp file every day. The file names the newest key list and the
newest index of each channel by their serial numbers. It expires 7
days after it was signed. While it has not expired, it is fresh.

A site takes the key list and the index only when the timestamp file
is fresh and neither file is older than the one it names. A newer
file passes, so a new release reaches your site at once, before the
next timestamp file names it. A site refuses a timestamp file that is
missing, that expired, that another key signed, or that names no
index of the site's channel. A site never takes an index or an
archive the timestamp key signed.

The index keeps its own expiry as well, 90 days after it was signed.
A fresh timestamp file never carries an index past that date.

### Keep the site's clock right

These dates work only when the site's clock is right to within a few
days. A clock more than about 6 days fast refuses every timestamp
file. When a check refuses a file that expired, the error names the
expiry and the time the site's clock reads, so you can spot a wrong
clock. Most hosts keep the clock right with NTP.

### Your own copy of the update site

To try a release before it reaches every site, point
`GOPHENBERG_UPDATE_URL` at your own copy of the update site, and list
the root keys that sign its key list in `GOPHENBERG_TRUSTED_KEYS`.
See [configuration](/self-hosting/configuration/).

Your copy needs what the official site holds. Its key list must name
a timestamp key beside the release key, a different key for each.
It must also serve a fresh timestamp file at `v1/timestamp.json`,
signed by that timestamp key. Make it with `releasetool timestamp`,
the release tool in the Gophenberg source, and make a new one before
the last one expires. The official update site makes a new one every
day, and each lasts 7 days. Once the last one expires, every site
that follows your copy refuses its checks.

When those sites install plugins from a
[plugin repository](/guides/plugins/#adding-and-removing-a-plugin),
your key list must also name the two keys that sign the files of that
repository: one for its list of plugins, one for its timestamp. Give
both to `releasetool keys`, as `-plugin-list` and
`-plugin-timestamp`.

## Updating a server install

A server install runs the `gophenberg` binary itself, with no
container around it. It keeps each build of Gophenberg in its own
folder, all under one folder called the install root, and
`GOPHENBERG_INSTALL_ROOT` names that folder, such as
`/opt/gophenberg`. With it set, `gophenberg update:apply` updates the
site from the command line, an administrator can start the same
update from the admin, and the first start of the new build checks
itself and goes back on its own when it fails.

Four kinds of install keep the manual steps:

- **The Docker image**, and any install where `GOPHENBERG_INSTALL_ROOT`
  is empty. Update it as [updating](#updating) shows. `update:apply`
  and the admin refuse with `GOPHENBERG_INSTALL_ROOT is empty` and name
  the version to update to.
- **A binary you built yourself**, which `about` calls a
  `custom build`. An official archive would replace it without the
  plugins you built into it, so `update:apply` and the admin refuse and
  ask you to rebuild it on the new version.
- **A site with plugins from a plugin repository**, since an official
  archive has none of them either. Remove each one with
  [`plugin:remove`](/self-hosting/commands/#pluginremove), update, then
  install them again with
  [`plugin:install`](/self-hosting/commands/#plugininstall). What the
  plugins stored stays in the database all the while.
- **A site on SQLite**, since only a PostgreSQL site updates itself
  for now. `update:apply` and the admin say so. Update it as
  [updating a site on SQLite](#updating-a-site-on-sqlite) shows.

### Updating a site on SQLite

A site that keeps its data in a SQLite file updates by hand:

1. Stop the site.
2. Copy the media files in `GOPHENBERG_MEDIA_DIR` and your settings
   off the server. Your settings are the `.env` file and any setting
   that the service which starts Gophenberg passes to it, since those
   win over the `.env` file. The backup the new version takes holds only
   the database, so neither the media nor the settings are in it.
3. If the site runs a binary you built yourself, with your own
   plugins in it, build the new version the same way and skip the
   rest of this step, since an official archive has none of your
   plugins, see [write a plugin](/extending/write-a-plugin/).
   Otherwise, download the archive of the new release for your
   system, and the `.sig` file with its signature. The archives are
   `gophenberg_%VERSION%_linux_amd64.tar.gz` and
   `gophenberg_%VERSION%_linux_arm64.tar.gz` for Linux, and
   `gophenberg_%VERSION%_darwin_arm64.tar.gz` for macOS on Apple
   chips. Each one sits under
   `https://github.com/gopherium/gophenberg/releases/download/v%VERSION%/`.
   For Linux on `amd64`, the archive is at:

   ```text
   https://github.com/gopherium/gophenberg/releases/download/v%VERSION%/gophenberg_%VERSION%_linux_amd64.tar.gz
   ```

   The `.sig` file has the same address with `.sig` at its end.
   [Check the download](/self-hosting/install/#check-a-download)
   first. Then unpack the archive and put its `gophenberg` binary in
   place of the old one.
4. Run `gophenberg check`. It reads your settings with the new
   version and names any it rejects.
5. On a large file, run `gophenberg migrate`. It backs the file up
   and migrates it, so the start does not have to.
6. Start the site with `gophenberg serve`.

The first start of a new version backs the file up before it
migrates it, as `migrate` does, see
[backups of the file](/self-hosting/configuration/#backups-of-the-file).
A copy of a large file can take minutes on a host that limits disk
speed, which is why step 5 runs it first.

### The install root

Say the server runs Gophenberg 1.4.0 and has just updated to 1.4.1.
The install root then holds:

```text
/opt/gophenberg/
  versions/1.4.0/gophenberg              one folder for each build
  versions/1.4.1/gophenberg
  current -> versions/1.4.1              the build that runs
  previous -> versions/1.4.0             the build to go back to
  downloads/                             the archive while it downloads
  backups/1.4.0-20261020T120000Z.dump    the database just before the update
  state/update.json                      how far the last update got, the refused versions and the last failure
```

`current` and `previous` are links. Your service always starts
`/opt/gophenberg/current/gophenberg serve`. Pointing a link at another
build is one rename, so a sudden stop leaves the old link or the new
one, never half of each. The user Gophenberg runs as needs read and
write access to the whole install root. Leave `state/update.json` to
Gophenberg, since the next start reads it.

A site that installs a plugin with
[`plugin:install`](/self-hosting/commands/#plugininstall) holds three
more things in the install root:

```text
/opt/gophenberg/
  versions/1.4.1-plugins-3fa9c1d2e4b7/gophenberg    a build that holds plugins
  store/                                            the compiled parts of Gophenberg
  plugins/                                          the compiled files of each plugin
```

The end of the build's name comes from its plugins and their versions,
so the same plugins always give the same name. The switch to such a
build works like an update. It has the same backup, the same boot guard
and the same way back.

[Install on a Linux server](/self-hosting/server-install/) sets up
the install root for you. To set one up by hand, unpack the archive of
the release you run into its own folder and point `current` at it,
after you [check the download](/self-hosting/install/#check-a-download):

```sh
mkdir -p /opt/gophenberg/versions/%VERSION%
tar -xzf gophenberg_%VERSION%_linux_amd64.tar.gz -C /opt/gophenberg/versions/%VERSION%
ln -s versions/%VERSION% /opt/gophenberg/current
```

Then set `GOPHENBERG_INSTALL_ROOT=/opt/gophenberg` beside your other
settings.

### A data folder outside the install root

Set `GOPHENBERG_DATA_DIR` when something other than an update may
rebuild the install root, such as a redeploy on a small hosting plan.
It names a folder outside the install root, as an absolute path, and
`backups/` and `state/` move there under the same names. The builds,
the links and `downloads/` stay in the install root:

```text
/srv/gophenberg-data/
  backups/1.4.0-20261020T120000Z.dump
  state/update.json
  data/media/
```

`serve` and `update:apply` make the folder when it is not there, with
the mode `0700`, since a backup holds every account, and they leave
one that is there as it stands. An update asks for the same free disk
on the data folder as on the install root.

The folder must stand outside the install root, so a site with one
inside it stops at its start. Setting it on a site that already
updated leaves the old `backups/` and `state/` behind, so move them
into the new folder first.

[Install on a Linux server](/self-hosting/server-install/) sets up a
service that may write only under the install root, so leave
`GOPHENBERG_DATA_DIR` unset there.

### Running an update

On a server that `install.sh` set up, run `update:apply` through the
`gophenberg` command while the site keeps serving:

```sh
sudo gophenberg update:apply
```

On an install root you set up by hand, run the binary `current` names
from the install root, as the user Gophenberg runs as, since a command
reads the `.env` of the folder it runs in:

```sh
cd /opt/gophenberg && ./current/gophenberg update:apply
```

It takes the newest version the update site offers this site, or the
one you name in `-to`. It fetches and checks the signed key list and
index again, then works in these steps, writing each one to
`state/update.json` before it starts it:

1. **Plan.** It checks everything it can before it changes anything:
   the build stamp, the archive for this platform, the PostgreSQL
   version, the active theme, write access to the install root,
   `pg_dump`, and free disk for `GOPHENBERG_UPDATE_DOWNLOAD_CAP_MB`,
   the backup and `GOPHENBERG_UPDATE_DISK_MARGIN_MB`. When it refuses,
   it says what to do.
2. **Download.** It downloads the archive into `downloads/`, follows
   only HTTPS redirects, stops past `GOPHENBERG_UPDATE_DOWNLOAD_CAP_MB`
   or `GOPHENBERG_UPDATE_DOWNLOAD_TIMEOUT`, then checks the archive
   against the checksum in the release record and the signature of a
   release key from the key list.
3. **Stage.** It unpacks the archive into `versions/<version>/`,
   refusing any file outside that folder, and runs the new binary's
   `about -json` to check its version and that it is an official build.
4. **Backup.** It backs up the database with `pg_dump` into `backups/`,
   in the custom format, the password passed in `PGPASSWORD` and never
   on the command line. It keeps `GOPHENBERG_UPDATE_BACKUPS_KEEP`
   backups: always the one it just took and the one the last update
   names in `state/update.json`, then the newest others. With a setting
   of 1 it can keep those two. The backups of plugin changes, such as
   `1.4.1-plugins-20261020T120000Z.dump`, count on their own with the
   same limit, so they never push out the backup of an update.
   `-skip-backup` skips this step, except for a release that raised the
   minimum version.
5. **Switch.** It points `previous` at the build that runs and
   `current` at the new one.

It then asks for a restart and exits with code 75:

```text
gophenberg: restart Gophenberg to start 1.4.1
```

The server still runs the old build until it restarts. On a server
that `install.sh` set up, the `gophenberg` command restarts it for
you, see also
[a lost connection](/self-hosting/server-install/#a-lost-connection).
Otherwise restart it yourself, such as with
`systemctl restart gophenberg`. When a step fails, `update:apply`
deletes what it wrote, leaves `current` as it was and exits with code
1, so nothing changed for the site. It writes which update failed,
when, at which step and why into `state/update.json`, and
`update:status` shows that failure until the next update starts. A
second `update:apply` while one runs stops with `another update runs`.

### Updating from the admin

An administrator can start the same update from the Updates screen of
the admin. Before it answers, the server runs every check of the plan.
When one refuses, the admin shows the reason `update:apply` gives, and
nothing changes. Otherwise the server runs the download, the stage,
the backup and the switch on its own, so closing the page does not stop
the update. An update started from the admin always takes the backup.
One update runs at a time, so a second start, from the admin or from
`update:apply`, stops with `another update runs`.

Once it switched builds, the server stops as it does on `SIGTERM`. It
takes no new request and gives the requests still running
`GOPHENBERG_SHUTDOWN_GRACE` to finish, see
[stopping the server](/self-hosting/configuration/#stopping-the-server).
Then it exits with code 75, the code `update:apply` asks for a restart
with, and logs:

```text
gophenberg: restart Gophenberg to start 1.4.1
```

So an install root needs a service manager that starts Gophenberg
again when it exits. A server that `install.sh` set up has one, see
[the site's unit](/self-hosting/server-install/#the-sites-unit). A
systemd unit of your own needs that unit's `Restart`, `OnFailure` and
exit code 75 and 76 lines, and the rollback unit beside it. The next
start runs the new build, and [the boot guard](#the-boot-guard) checks
it as it does after `update:apply`. Without a service manager, the
site stays down after the switch until you start it again.

When a step fails, the server deletes what it wrote, leaves `current`
as it was and keeps serving the build that runs. It writes which update
failed, when, at which step and why into `state/update.json`, and the
admin and `update:status` show that failure. When the new build fails
its start check, it goes back on its own, as
[a version that fails its check](#a-version-that-fails-its-check)
shows, and the admin can try that version again once you have fixed
what failed.

### The Updates screen

**Updates** is the last item of the admin menu. It shows to every role
carrying `update_core`, which `admin` carries. While a newer version
waits, a small number sits beside **Updates**, and a line above every
other admin screen names the version and links to the screen. After an
update fails before it switches builds, a line says the update to that
version failed to complete and links to the screen to try again. When
the failed version is the one on offer, only that line shows.

From top to bottom, the screen shows:

- The version that runs, under the title.
- When the site last checked for a new version, and when the next
  check runs. When a check failed after the last good one, it also says
  when and why. **Check again** checks now. A second check within
  `GOPHENBERG_UPDATES_SCREEN_CHECK_AGE`, one minute unless set, is
  refused, and the screen asks you to try again later. When
  `GOPHENBERG_UPDATE_CHECKS` is `false`, the screen says the site does
  not check on its own.
- That the site receives no automatic updates. Nothing installs until
  you press the button.
- The version on offer and a link to its release notes, or that the
  site runs the latest version. Before the first good check it says
  neither, as it cannot know yet. There is no button to install the
  same version again, since the server refuses a version that is not
  newer than the one that runs.
- How many database backups of updates the install root keeps, and when
  the newest was taken. The backups of plugin changes are not in this
  count.
- On a SQLite site, how many update and scheduled backups its backups
  folder keeps out of `GOPHENBERG_SQLITE_BACKUPS_KEEP`, and when the
  newest was taken, then how many backups `database:backup` took, which
  stay out of that count. It also says to move each backup off the
  server. Until the folder holds a backup, the count does not show. When
  the site's data has not changed, the newest scheduled backup can be
  about three days old under the defaults, see
  [backups of the file](/self-hosting/configuration/#backups-of-the-file).
- On a SQLite site whose last scheduled backup failed, when it failed
  and the error it gave, such as:

  > Scheduled backup failed on 21/12/2026 at 03:15. This notice will
  > disappear once the scheduled backup runs without an error.
  >
  > `the backups folder /srv/gophenberg/site.db.backups has 120 MB
  > free, and the backup needs 450 MB for the copy and
  > GOPHENBERG_UPDATE_DISK_MARGIN_MB, so free some disk space first,
  > for example by moving backups off the server`

  The notice shows in the language you read the admin in. The error
  under it stays in English, as the server log writes it. Some errors
  say what to do, as above. Others do not: a full quota on a web host
  ends in `disk I/O error`, and a backups folder the server may not
  write in ends in `permission denied`. An error can hold the full path
  of the backups folder, so take the path out before you post the error
  in public.

  The notice shows even while the folder holds no backup. It goes once
  a later scheduled run takes a backup or finds that nothing changed.
  That run falls due at most one `GOPHENBERG_SQLITE_BACKUP_INTERVAL`
  after the failure, and the first
  [check for due cron jobs](/self-hosting/cron/) after that runs it. So
  under the defaults the notice can stay for a day after you fix the
  cause. A backup you take with `database:backup` does not clear it. A
  run that passed `GOPHENBERG_SQLITE_BACKUP_TIME_LIMIT` after its copy
  landed shows as failed, and that copy is kept and counted.
- On a SQLite site, to a role that also carries `download_backups`,
  the backups in its backups folder, the newest first, each with its
  name, when it was taken, its size and a **Download file** link. A
  role that also carries `delete_backups` gets a **Delete** button on
  each, which asks first. A download leaves the backup on the server, see
  [backups of the file](/self-hosting/configuration/#backups-of-the-file).

**Update to version** asks before it starts, and says what happens if
the new version fails. Once you confirm, the warning to back up and
the sentence above the button go away, and the screen shows each
step on its own line, the one under way marked: the download, the
unpacking, the check of the unpacked files, the database backup, the
restart and the check of the new version. It asks the server where the
update stands every `GOPHENBERG_UPDATES_SCREEN_PROGRESS_INTERVAL`, 2
seconds unless set. While the server restarts it cannot answer, so the
screen keeps asking for up to `GOPHENBERG_UPDATES_SCREEN_RESTART_WAIT`,
5 minutes unless set. Opening the screen while an update runs shows its
steps and its ending too.

The update ends in one of five ways:

- **Gophenberg updated successfully.** The open tab still runs the old
  admin, so press **Reload the admin**.
- **The update to 1.4.1 failed.** The message adds that Gophenberg went
  back to 1.4.0 and is running normally, since the new version failed
  its start check. It stays until you dismiss it. The version stays on
  offer, and under the line saying it failed its start check, the
  button now reads **Re-install version 1.4.1**. It tries that version
  again, as `-retry` does, so fix what failed first.
- **The update to 1.4.1 failed its start check, and Gophenberg cannot
  go back to 1.4.0 on its own.** An update that raised the minimum
  version failed its start check after it reached the database, and
  the screen says so once the service manager starts the new version
  again. Run `update:status` to see the backup taken before the update,
  then restore it or fix what failed, see
  [an update that raised the minimum version](#an-update-that-raised-the-minimum-version).
- **The update failed before anything changed.** A step before the
  switch failed, and the reason follows, in your language when the
  updater knows it and as the error of the server otherwise. The site
  keeps running the version it ran, and **Update to version** tries
  again. `update:status` on the server prints the full error.
- **Gophenberg has not come back yet.** The wait passed with no answer
  from the new version. Check that your service manager starts
  Gophenberg again after exit code 75, and run `update:status` on the
  server to see where the update stands. The screen keeps asking, and
  shows how the update ended once Gophenberg answers again.

Two offers show no button. An update that needs a newer PostgreSQL
names the version it needs and the version your server runs. The
screen reads your server each time it loads, so the button comes back
as soon as you upgrade PostgreSQL. An install that updates by hand,
such as the Docker image, a binary you built yourself or a site on
SQLite, says why and links to this page. An update that raised the
minimum version keeps its button, and says the backup is required and
that the site stays down if the new version fails after it reaches the
database, see
[an update that raised the minimum version](#an-update-that-raised-the-minimum-version).

### The boot guard

At every start, before it opens the database, Gophenberg reads
`state/update.json`. When the last update switched to this build and
the build has not passed its check yet, the start checks it:

1. It counts the attempt. A build that already tried to start
   `GOPHENBERG_UPDATE_ATTEMPTS` times, 3 unless set, fails at once.
2. It waits for a database that is not up yet, see
   [a database that starts late after an update](#a-database-that-starts-late-after-an-update).
   Once the database answers, it writes `database_reached` into
   `state/update.json`, then migrates the database, as every start
   does.
3. Within `GOPHENBERG_UPDATE_VERIFY_TIMEOUT`, one minute unless set, it
   checks that the public site serves through the theme the site chose.
   Then it asks itself over loopback for `/admin/` and `/api/locale`,
   which must answer 200, and for `/`, which must answer below 500.

When every check passes, it keeps the update, logs
`kept the update after its start check`, and deletes the oldest builds
past `GOPHENBERG_UPDATE_VERSIONS_KEEP`, 2 unless set. It never deletes
the builds `current` and `previous` name. Then it keeps serving.
`update:status` says `kept` from then on.

### A version that fails its check

When a check fails, the new build goes back on its own. It adds its
version to the refused versions, points `current` at the build before
it and exits with code 76, so the next start runs the older build.
The older build runs on the database as it stands, since the new one
kept the minimum version, see
[going back to an older version](#going-back-to-an-older-version).

`update:apply` never takes a refused version again on its own. It
takes a newer version when the update site offers one, and otherwise
stops and names the command that tries the refused one again. Once you
have fixed what failed, run:

```sh
sudo gophenberg update:apply -to 1.4.1 -retry
```

On an install root you set up by hand, run it from the install root:

```sh
cd /opt/gophenberg && ./current/gophenberg update:apply -to 1.4.1 -retry
```

Once systemd gave up restarting the site,
[the rollback unit](/self-hosting/server-install/#the-rollback-unit)
runs `update:rollback -after-failure` and then starts the site again.
Any result but success counts, such as a start that failed its check
with exit code 76 or a build that keeps crashing, see
[update:rollback](/self-hosting/commands/#updaterollback). To take
back an update that passed its check, run
`sudo gophenberg update:rollback`, which also restarts the site. On an
install root you set up by hand, run `./current/gophenberg update:rollback`
from the install root and restart Gophenberg yourself. That version is
refused from then on too. After an update that raised the minimum
version, `update:rollback` prints the restore steps instead, see
[an update that raised the minimum version](#an-update-that-raised-the-minimum-version).

### An update that raised the minimum version

A release that added a migration raises the minimum version past the
build before it, which then refuses the database the new build
migrated. `update:check` says `going back to this version after it
needs the backup` for such a release. For it, `update:apply` always
takes the backup, even with `-skip-backup`.

If such a build reached the database and then fails its check, it
does not go back on its own. The site stays down, and nothing restores
the backup on its own, since everything written after the backup would
be lost. The error, the log and `update:status` name the backup and the
steps:

```text
gophenberg: updater: restore the backup taken before the update, /opt/gophenberg/backups/1.4.0-20261020T120000Z.dump, into an empty database, point current at versions/1.4.0 and start Gophenberg again, as https://docs.gophenberg.org/self-hosting/updates-and-backups/#restoring-on-a-server-install shows, or fix what failed and start Gophenberg 1.4.1 again
```

A build that stops before its check, such as on a migration that
fails, ends the same way. Once systemd gave up restarting it, the
rollback unit writes that the update failed instead of going back, so
`update:status` shows the same steps.

A build that never reached the database cannot have migrated it, so it
goes back like any other update, see
[a version that fails its check](#a-version-that-fails-its-check).
That happens when every start stopped before the database answered,
such as while PostgreSQL was still down. `update:status -json` then
shows `database_reached` as `false`.

A start is not the only way the new build reaches the database. Every
command of the new build that migrates, such as `migrate`, `seed -yes`,
`account:create-admin` and `account:grant-role -yes`, sets
`database_reached` too, once the database lets that build on and
before the first schema step changes anything. So
once you run the new build's `migrate` by hand, the update counts as
one that may have migrated, and `update:rollback` prints the restore
steps instead of going back. The command marks the update only when it
runs with the settings of the service, `GOPHENBERG_INSTALL_ROOT` among
them.

[Restoring on a server install](#restoring-on-a-server-install) shows
each step. Or fix what failed, such as a setting or a full disk, and
start Gophenberg again. Either way, the build that starts runs the
start check once more, but it never goes back or stops on its own.
When the check passes, `update:status` says the update was kept, or
taken back after a restore. When it fails, the site keeps serving and
the log says `the update stays failed` with the reason.

### A database that starts late after an update

A server may start Gophenberg before PostgreSQL answers, such as when
both start at boot. `serve` then waits up to `GOPHENBERG_DATABASE_WAIT`,
60 seconds unless set, and stops with code 1 when the database still
does not answer, so the service manager starts it again, see
[a database that starts late](/self-hosting/configuration/#a-database-that-starts-late).
With no update waiting for its check, the boot guard counts nothing,
so a late database never takes anything back.

Right after an update, the boot guard counts each start of the new
build before it waits, so one late start costs one attempt. With the
defaults, 3 attempts of up to 60 seconds each, the database can stay
down for about three minutes after the first start, plus the time the
service manager waits between two starts. When it answers within that
time, the start goes on, migrates and runs its check as usual. The
bound is about `GOPHENBERG_UPDATE_ATTEMPTS` times
`GOPHENBERG_DATABASE_WAIT`, so raising either one gives the database
longer.

A database down for longer than that takes a good update back. The
start after the last attempt, the fourth with the defaults, fails its
check at once, the new build goes back as
[a version that fails its check](#a-version-that-fails-its-check)
shows, and its version joins the refused versions. Once the database
answers again, take the update again:

```sh
sudo gophenberg update:apply -to 1.4.1 -retry
```

On an install root you set up by hand, run it from the install root:

```sh
cd /opt/gophenberg && ./current/gophenberg update:apply -to 1.4.1 -retry
```

This holds for an update that raised the minimum version too. Its
starts never reached the database, so `database_reached` stays `false`
and the update goes back instead of staying down.

`update:rollback` takes such an update back too while its new build
still waits, since that build has not reached the database yet. The
waiting start then stops before it migrates, and the next start runs
the build before the update.

## Going back to an older version

Every release carries a minimum version, the oldest version allowed to
run on the database it leaves. A release that adds a migration sets
the minimum version to itself. A patch that adds none keeps the
minimum version of the release before it. `gophenberg about -json`
shows the minimum version of the binary you hold, under
`minimum_version`.

After it migrates, Gophenberg stores its minimum version in the
database, and it never lowers one stored there. Before it migrates, it
compares the stored minimum version with its own version. When the
stored one is newer, `serve`, `migrate` and every command that
migrates stop before they change anything. The message names the
version the database needs and the version you started, and tells you
to restore the backup taken before the update.

So you can set a patch back to the patch before it whenever the newer
patch added no migration. To go back past a release that added one, restore
the backup you took before you updated past it, with the media volume
from the same day, see [restoring](#restoring). Everything written
since that backup is lost.

Releases before 0.20.0 never read the stored minimum version, so
nothing stops their image on a database a newer release migrated.
Restore the backup before you start one.

## What to back up

**The database**, which holds everything you wrote, and the record of
each account change applied with `-as`:

```sh
docker compose exec -T db pg_dump -U postgres -Fc gophenberg > gophenberg.dump
```

The `-T` is required: without it Docker attaches a terminal that
corrupts the binary dump, and you find out when the restore fails.

That dump sits on the server's own disk, as do the ones `update:apply`
keeps in `backups/`. A copy on the server is a convenience, not a
backup, so move each dump off the server, by File Manager download or
SFTP.

**On a SQLite site**, the database is one file, so `pg_dump` does not
apply. Take a copy with `database:backup`, see
[backups of the file](/self-hosting/configuration/#backups-of-the-file).
The copy lands on the server, so move it off the server too, for
example with its **Download file** link on the **Updates** screen,
then its **Delete** button there. It holds only the database, so back
up your `.env` and your media folder as well.

**Your compose file and any `.env` beside it**, the only place
your configuration and passwords exist.

**The media volume**, which holds every file you uploaded. The
database records what each file is called and where it lives, but
never the file itself, so a lost volume leaves a library of broken
pictures no dump can repair:

```sh
docker compose cp gophenberg:/media ./media-backup
```

Back it up whenever you back up the database. The two have to come
back together, or the library and the files disagree.

**The themes volume**, if you upload themes in the admin. An
uploaded theme exists only there, so a lost volume means
re-uploading every theme:

```sh
docker compose cp gophenberg:/themes ./themes-backup
```

Which theme is active is stored in the database, not in the
volume, so both have to come back for the site to look the same.
Themes you install by hand need no backup, they are rebuilt from
their source projects.

## Restoring

Restore into a database Gophenberg has never touched, because the
tables it creates make the restore fail. Starting the server creates
them, and so do `migrate`, `seed -yes` and `account:create-admin`, so
run none of them before the restore:

```sh
docker compose run --rm database-owner
docker compose exec -T db pg_restore -U postgres -d gophenberg < gophenberg.dump
docker compose up -d
```

Running only `database-owner` first starts the database and makes the
role the restored tables belong to, and it keeps Gophenberg out of the
way until the restore is done. A backup from before you moved off
`postgres` restores too, and the last line moves it to the role.

### Restoring on a server install

After an update that raised the minimum version failed its check, or
when you go back from one by choice, the backup `update:apply` took
sits in the `backups` folder of the install root, or of
`GOPHENBERG_DATA_DIR` when that is set, and `update:status` names it.
Say the site went
from 1.4.0 to 1.4.1. On a server that `install.sh` set up, stop the
site and put the backup in place of the database the new build
migrated:

```sh
sudo systemctl stop gophenberg
sudo -u postgres dropdb gophenberg
sudo -u postgres createdb --owner=gophenberg --encoding=UTF8 --template=template0 --locale-provider=icu --icu-locale=und gophenberg
sudo -u gophenberg pg_restore -d gophenberg /opt/gophenberg/backups/1.4.0-20261020T120000Z.dump
```

- `dropdb` deletes the database the new build migrated, for good.
- The database keeps its name, `gophenberg`, since every
  `sudo gophenberg server:install` writes `GOPHENBERG_DATABASE_URL`
  back to it.
- `createdb` makes it as the install did. The owner matters. On
  PostgreSQL 15 and newer, only the owner of a database may create
  tables in it, and the next release that adds a migration has to.
- `pg_restore` runs as `gophenberg`, which owns the database and can
  read the backup.

Then point `current` back at the build before the update, and start
the site:

```sh
sudo -u gophenberg ln -sfn versions/1.4.0 /opt/gophenberg/current
sudo systemctl reset-failed gophenberg
sudo systemctl start gophenberg
```

On an install root you set up by hand, restore into a new empty
database the site's role owns instead, such as with
`createdb -O gophenberg gophenberg_restored` as the PostgreSQL
superuser and then `pg_restore -d gophenberg_restored` with the
backup. Point `GOPHENBERG_DATABASE_URL` at it, point `current` back,
and start Gophenberg.

After a failed start check, once 1.4.0 passes its own start check,
`update:status` says the update was taken back. Everything written
between the backup and the failed start is lost. Version 1.4.1 stays
refused, so `update:apply` takes it again only with
`-to 1.4.1 -retry`. After you go back by choice from an update that
passed its check, `update:status` still says that update was kept,
and `update:apply` offers the newer version again without `-retry`.
Restore the media folder from the same day
too, if you back it up apart, see [what to back up](#what-to-back-up).
