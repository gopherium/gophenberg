---
title: Plugins
description: Seeing which plugins the site runs, changing their settings, and why one is paused.
---

A plugin adds a feature to Gophenberg, such as the
[RSS feed](/reference/rss-feed/). Some plugins come with Gophenberg
and run from the first start. Whoever runs the server can install
more, see [adding and removing a plugin](#adding-and-removing-a-plugin).
The **Plugins** screen lists them all, says whether each one runs,
says why one stopped, and opens the settings of each plugin that has
some.

## The list of plugins

Open **Plugins** in the admin menu, the first one under **Manage**. It
shows to every role carrying `activate_plugins`, which `admin` carries,
see [roles](/guides/users/#roles). The screen lives at
`/admin/plugins` and is a list like the [posts list](/guides/posts/).
Under the title it says what the screen is for: *Every plugin this
site holds, and whether it runs.*

**Reading the list.** Each row shows the plugin's name, then its
Description, its Status and its Version. Status is a badge:

- **Active** for a plugin that runs.
- **Paused** for a plugin that failed while the site started, see
  [a paused plugin](#a-paused-plugin).
- **Inactive** for a plugin turned off on purpose. No screen or
  command turns a plugin off yet, so you will not meet this one for
  now.

The version is the one the plugin's `plugin.json` gives, such as
`0.0.1` for the feed. A plugin whose `plugin.json` gives no
description or no version shows an empty cell there.

The names, the descriptions and the setting labels of the plugins
Gophenberg ships, such as Feed, show in the language you read the
admin in. A plugin you build in yourself shows the words its
`plugin.json` gives.

On a phone the list shows one plugin per row with its name, its
description and its status. The version is not on the row. Turn it
on under **View options**.

**Opening a plugin's settings.** A plugin that has settings, such as
Feed, has a **Settings** button at the end of its row. It shows while
the pointer rests on the row, and on a phone it always shows. On a
screen in between, such as a small tablet, **Settings** sits in the
actions menu of the row. You see it only when your role also carries
`manage_settings`, which `admin` carries. It opens
[the settings of the plugin](#the-settings-of-a-plugin).

**Finding a plugin.** The search box reads `Search plugins…` and
matches names and descriptions, never the error of a paused plugin.
The list opens sorted by name, from A. Click the Plugin column
title, or use **View options**, to turn the order around. **View
options** also offers the page sizes the site allows, and hides any
column but Plugin. The list has no filters, since the tabs do that
work.

The tabs under the title narrow the list by state: **All**,
**Active** and **Paused**. They show no counts. All lists every
plugin. Active and Paused list only the plugins in that state, so a
paused plugin never shows under Active. The Status column shows only
on the All tab, since every other tab holds one state. Picking a tab
goes back to the first page and clears the search, and keeps the
sort and the page size.

The tab, the page, the page size, the sort and the search all live
in the address of the screen, such as `/admin/plugins?status=paused`
for the Paused tab. Reload it or share the link and the list opens
the same way.

**When the list is empty.** A tab with no plugin in its state says
so, such as *No paused plugins* on a site where every plugin runs. A
search that matches nothing says `No results found`. A site built
with no plugin at all says *No plugins yet*. When the server cannot
answer, the screen says *The plugins could not be loaded.* in place
of the list.

**Settings** is the only action a row offers. You cannot turn a
plugin off or on, add one or delete one from the admin.

## Adding and removing a plugin

Whoever runs the server adds and removes plugins with commands. This
works on a [server install](/self-hosting/server-install/) that names
a plugin repository in `GOPHENBERG_PLUGIN_REPOSITORY_URL`:

| Command | What it does |
| --- | --- |
| [`plugin:install events`](/self-hosting/commands/#plugininstall) | Installs the plugin `events` |
| [`plugin:update`](/self-hosting/commands/#pluginupdate) | Updates every plugin installed this way, or the one you name |
| [`plugin:remove events`](/self-hosting/commands/#pluginremove) | Removes the plugin and keeps what it stored |
| [`plugin:list`](/self-hosting/commands/#pluginlist) | Lists the plugins and whether each one runs |

On a server that `install.sh` set up, put `sudo gophenberg` in front,
such as `sudo gophenberg plugin:install events`. The site restarts to
take the change, and goes back to the build before it when the new one
does not start.

On any other install, or for a plugin of your own, build the
`gophenberg` program with or without the plugin, as
[write a plugin](/extending/write-a-plugin/) shows.

## The settings of a plugin

A plugin with settings has a page for them, such as
`/admin/plugins/feed/settings` for Feed. The page carries the
plugin's name and one card with every setting. Before the name comes a
link back to **Plugins**, if you may open that screen. Feed has two
settings, **Feed title** and **Posts in the feed**.

Change what you need and press **Save changes**. The page saves only
the settings you changed. The number boxes, a rejected value, a failed
save and leaving the page work as on the Settings screen, see
[saving the settings](/guides/settings/#saving-the-settings). Two
things differ.

- An emptied number box does not stay empty here. It turns into 0, or
  into the nearest number the setting takes, so an emptied **Posts in
  the feed** turns into 1.
- After a failed save, the page reads the settings again and keeps
  every change it can still save. If the site did store your change
  and only the answer got lost, *Settings saved.* shows. If the server
  now sets one of the settings, its box turns off and shows the
  server's value, and you can still save the others.

In a list, end each item with a comma or the Enter key. Text typed
without one is not saved.

An emptied text box saves an empty text, not the default. A feed
saved with an empty title has no title. To get the default back, type
it again, `Gophenberg` for the feed. A length of time, such as `30s`,
cannot be empty. The page asks for one and saves nothing until you
type it.

**When a change applies.** A saved change needs no restart. The feed
uses it the next time someone reads the feed. A plugin that reads a
setting only while it starts follows at the next restart.

**A setting you cannot change.** Whoever runs the server can set a
plugin's setting there, see
[plugin settings](/self-hosting/configuration/#plugin-settings). The
page then saves no change to it, and the line under its box names the
variable that sets it. For the feed title, it reads:

> Your server sets this with `GOPHENBERG_PLUGIN_FEED__TITLE`, so it
> cannot be changed here. Ask whoever looks after your site to change
> it.

A secret, such as an API key, is set on the server only. Its box is
always off and never shows the value.

## A paused plugin

When a plugin fails while the site starts, the site pauses that
plugin and serves everything else. While it is paused, its addresses
answer 404 and its roles are left out, see
[a plugin that fails at start](/self-hosting/configuration/#a-plugin-that-fails-at-start).

On the Plugins screen its badge reads **Paused**, and a line under
its name says at which step it failed, then gives the plugin's own
error. For the feed paused by a post count that is not a whole
number, the line reads:

> It failed while the site set it up. Error message:
> `GOPHENBERG_PLUGIN_FEED__ITEMS: must be a whole number, got "banana"`

Each step has a sentence of its own, then *Error message:* and the
error:

| Step | The line under the name starts with |
| --- | --- |
| `register` | It failed while the site set it up. |
| `roles` | It failed while it declared its roles. |
| `types` | It failed while it declared its content types. |
| `hooks` | It failed while the site checked its hooks. |
| `routes` | It failed while it handed over its web addresses. |
| `migrate` | It failed while it updated its database tables. |
| `start` | It failed while it started. |
| Any other step, or none | It failed. |

The sentence shows in the language you read the admin in. The error
after it stays as the plugin wrote it, in English. The server log
writes the same error with the plugin and the step in front, such as
`pluginkit: feed register:`, so you can search the log for it.

**Its settings.** A paused plugin keeps its **Settings** button. The
page says that the plugin is paused, with the same line as the list.
You can still change a setting and save it, and the change reaches
the plugin when the site restarts. When the settings themselves
paused the plugin, such as a bad value on the server, the page shows
no box. It asks you to have the value fixed first.

**Bringing it back.** The screen only shows the pause. Fix what the
error names, then restart the server. Every start tries a paused
plugin again, and once it starts, its row reads **Active** with
nothing under its name. Until that restart the row still reads
**Paused**, even after you fixed the cause, because the running site
still holds the plugin paused.

Here is the feed, from a bad value to a fix:

1. Whoever runs the server sets `GOPHENBERG_PLUGIN_FEED__ITEMS=banana`
   in `.env` and restarts it. The site starts and serves, but
   `banana` is not a whole number, so the feed is paused at its
   `register` step and its address answers 404.
2. You reload **Plugins**. The Feed row reads **Paused**, with the
   line above under its name. The **Paused** tab now holds the feed,
   and **Active** says *No active plugins*. **Settings** on the row
   opens a page with the same line and no box.
3. Whoever runs the server removes the line, or sets a whole number,
   and restarts it. The Feed row reads **Active** again.

[`gophenberg check`](/self-hosting/commands/) catches a bad plugin
setting before the server pauses the plugin, so run it before every
rollout.
