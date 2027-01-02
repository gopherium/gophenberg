---
title: The plugin SDK
description: Everything the sdk package gives a plugin, and what it deliberately withholds.
---

The `sdk` package is the only Gophenberg package a plugin imports.
It is small on purpose, and this page is all of it. It names only
its own types and the standard library's, so a release of a module
the core uses never changes what a plugin compiles against.

The SDK is a Go module of its own,
`github.com/gopherium/gophenberg/sdk`. Its versions, such as
`v0.1.0`, come from git tags such as `sdk/v0.1.0`. A plugin kept in
its own repository requires that module alone, never the whole of
Gophenberg:

```sh
go get github.com/gopherium/gophenberg/sdk@latest
```

A plugin that `gophenberg plugin:create` wrote requires it already, and
`gophenberg dev` runs the plugin on a site on your own computer, see
[Run a plugin](/extending/run-a-plugin/).

[Versions](#versions), at the end of this page, says what changed in
each version and how to move your plugin to it.

## Deps

`Register` receives one value:

| Field | What it is |
| --- | --- |
| `DB` | The plugin's share of the site's database, described [below](#the-database) |
| `Content` | A read view of published content |
| `Accounts` | Reads the names, roles and avatars of many accounts in one call, described [below](#reading-account-names) |
| `Settings` | Reads the plugin's own settings, the ones its `plugin.json` declares, described [below](#settings) |

## Settings

A plugin lists the settings it reads under `settings` in its
`plugin.json`, each with a key, one of seven types and, for most
types, a default. [The manifest](/extending/write-a-plugin/#1-the-manifest)
shows the feed's two. `deps.Settings` reads each one back by its key,
with the reader of its type:

| Type | A value is | Default | Read with | In the admin |
| --- | --- | --- | --- | --- |
| `text` | Any text, the spaces around it trimmed | Optional, empty when left out | `Text` | A text box |
| `count` | A whole number, at or above `min` and at or below `max` when the manifest gives them | Required, within the bounds | `Count` | A number box |
| `flag` | `true` or `false`, or another word Go's `strconv.ParseBool` takes, such as `1` or `0` | Optional, `false` when left out | `Flag` | A checkbox |
| `duration` | A Go duration above zero, such as `30s` or `720h` | Required | `Duration` | A text box, its `help` followed by a hint on how to write one |
| `choice` | One of the setting's `options`, the spaces around it trimmed | Required, one of the options | `Text` | A menu of the options |
| `secret` | Any text, taken exactly as the environment holds it | None, see below | `Secret` | A box that is always off |
| `lines` | A comma list, such as `news, events`, each item trimmed and the empty items dropped | Optional, no items when left out | `Lines` | A box that adds an item at each comma or Enter. Its hint about that shows only without a `help`, so repeat it in yours |

A default is written as text, such as `"20"` or `"720h"`, and a
`lines` default as a comma list. A `count` with no `min` takes zero
and negative numbers too, so give it the floor it needs, as the feed
gives `items` a `min` of 1. `Lines` answers a new slice on every call,
so a plugin that changes one never changes the next read.

The site takes each value from the first of these places that holds
one:

1. The variable of the setting in the environment.
2. The value an administrator saved on
   [the plugin's settings page](/guides/plugins/#the-settings-of-a-plugin).
3. The default in the manifest.

A saved change reaches the next read of your plugin, with no restart.
A value your plugin keeps from `Register` or `Start` misses every
later save. A read costs no query and returns no error, so read a
setting where you use it, such as on each request, as the feed reads
its title and its post count:

```go
// seats returns how many seats one reservation may take.
func (p *plugin) seats() int {
	return p.settings.Count("max_seats")
}
```

Only `serve` loads the saved values. Every other command, your
plugin's own included, reads the environment and the defaults.

A change to the environment applies at the next start, and a variable
with a value locks its setting in the admin, see
[plugin settings](/self-hosting/configuration/#plugin-settings). Each
setting has one variable. Its name is `GOPHENBERG_PLUGIN_`, the
plugin's id in capitals with each hyphen written as an underscore, two
underscores, and the key in capitals:

| Plugin id | Key | Variable |
| --- | --- | --- |
| `feed` | `items` | `GOPHENBERG_PLUGIN_FEED__ITEMS` |
| `events` | `max_seats` | `GOPHENBERG_PLUGIN_EVENTS__MAX_SEATS` |
| `events-pro` | `max_seats` | `GOPHENBERG_PLUGIN_EVENTS_PRO__MAX_SEATS` |

An empty variable counts as unset, so the setting takes the saved
value or the default, or reads empty when it has neither. A saved
`text` or `lines` can be empty itself. It then reads empty, whatever
the default is.

A key is lowercase words of letters and digits joined by one
underscore, the first word starting with a letter, such as
`max_seats`. It must not start with `job_` or `db_`, and a plugin
declares each key once. The id of a plugin with settings must not hold
two hyphens in a row or end with one.

The site checks every declaration and the value of every variable
when it starts. When one breaks a rule, `serve` pauses the plugin at
the step `register` with the reason, and the rest of the site starts.
On the command line the plugin shows under "Not loaded:" and `check`
fails. A value's reason names its variable, such as
`GOPHENBERG_PLUGIN_FEED__ITEMS: must be a whole number, got "banana"`,
and a declaration's reason names its place in the list, such as
`settings[0] max_seats: a count needs a default`.

The site checks a value from the admin by the same rules before it
saves it, and it never pauses your plugin over a saved value. Your own
`Register` or `Start` still can, when it returns an error over one.
When a new `plugin.json` no longer takes a saved value, such as a 60
once `max` is 50, the setting reads its default and the saved value
stays in the database. `serve` then logs one warning with the plugin,
the key and the reason:

```text
time=2026-11-08T09:30:12.345Z level=WARN msg="plugin setting stored value rejected, the default applies" plugin=events key=max_seats reason=above_max
```

A `secret`, such as an API key or a password, comes from the
environment only. It takes no default, because `plugin.json` is public
and ships inside the binary. The site never writes a secret's value in
a log line or an error, and your plugin must never log one either. The
settings page never shows it. In place of the secret's `help`, it
names the variable and says whether it is set. A secret is not
trimmed, since a password may end in a space on purpose.

No setting is required. A `text` or `lines` with no default, and a
`secret`, read empty when nothing sets them. When your plugin cannot
run without a secret, check it in your own `Register` and return an
error naming the variable, so the site pauses the plugin with that
reason:

```go
// Register builds the events plugin, which cannot run without its API key.
func Register(deps sdk.Deps) (sdk.Plugin, error) {
	if deps.Settings.Secret("api_key") == "" {
		return nil, errors.New("GOPHENBERG_PLUGIN_EVENTS__API_KEY must be set")
	}
	return &plugin{settings: deps.Settings}, nil
}
```

Check only a secret this way. Any other setting can be saved in the
admin, and `check`, `migrate` and `seed -yes` do not read saved
values, so they would fail on a site that runs well. When another
setting may be empty, handle that where you read it.

A read of a key the manifest does not declare, or a read with another
type's reader, such as `Count` on a text setting, answers the zero
value: `0`, `false`, empty text or no items. `Text` on a secret
answers empty too, and so does `Secret` on any other type. The site
logs one error for each plugin and key, naming them and never a value.

`Core` reads one of the site's own settings, from a short list the
site publishes. The list holds `TRUSTED_PROXIES` alone, the text of
[`GOPHENBERG_TRUSTED_PROXIES`](/self-hosting/configuration/#trusted-proxies)
with the spaces around it trimmed, for a plugin that works out a
visitor's address. The plugin parses the text itself. A name off the
list answers empty, and the site logs it once. A plugin reads no other
variable.

`Settings` is never nil. A plugin that declares no settings gets a
reader with no keys. Only the site implements it, so a test takes
`sdktest.NewSettings` from the conformance kit, which reads the
plugin's own `plugin.json` and fails the test on a misread, see
[the settings reader](/extending/test-a-plugin/#the-settings-reader).

## The lifecycle interfaces

`sdk.Plugin` is required: `ID`, `Start`, `Stop`. Seven optional
interfaces add capabilities the host discovers automatically:
`MigrationProvider` for the [migration files](/extending/plugin-tables/)
of the plugin's own tables, `RouteProvider` for HTTP under
`/api/plugins/{id}`, `PublicPathProvider` for the exact paths that
answer without a login, `TypeDeclarer` for content types, field
groups and fields the plugin brings with it, `CommandProvider`
for [commands](#commands) on the `gophenberg` command line,
`RoleProvider` for the [roles and capabilities](#roles-and-capabilities)
the plugin brings, and `HeadContributor` for tags in the head of
every page, through a [hook](#hooks).

`Register` only checks the plugin's settings and builds it. It
opens nothing, no connection, no file and no goroutine. `Start`
does that. Commands such as `list`, `check` and `migrate` register
every plugin and stop it again without ever starting it. Only
`serve` starts the plugins. So `Stop` must work even when `Start`
never ran, and return by the time its context ends.

`serve` takes the plugins one by one. When a plugin fails to
register, a panic in `Register` included, or fails to declare its
roles, to declare its types, to match the hooks it lists, to hand
over its routes, to migrate or to start, `serve` pauses that plugin
and the rest of the site starts. A paused plugin's routes are not mounted, its roles are
left out, and every start tries it again, see
[a plugin that fails at start](/self-hosting/configuration/#a-plugin-that-fails-at-start).
A panic in one of its routes while it answers a request pauses
nothing. The visitor gets the site's internal error, and `serve`
logs the plugin's name with the stack, see
[a plugin whose route panics](/self-hosting/configuration/#a-plugin-whose-route-panics).
`serve` also logs a warning when a plugin's `Start` takes longer
than `GOPHENBERG_PLUGIN_START_BUDGET`, 10 milliseconds unless set,
though the plugin still starts.

Every other command registers every plugin and pauses none. On the
command line, a plugin that fails to register shows under
"Not loaded:" in `gophenberg list`, and `check`, `migrate` and
`seed -yes` fail. The error names the plugin and the step, such as
`pluginkit: feed register:` in front of what `Register` returned.

## The database

`deps.DB` is the plugin's share of the site's one database pool. A
plugin never needs a pool of its own, so many plugins cannot use up
the connections PostgreSQL allows.

```go
_, err := p.db.Exec(ctx, "INSERT INTO greetings (name) VALUES ($1)", name)
```

- `Exec`, `Query` and `QueryRow` take PostgreSQL's `$1`, `$2`
  placeholders on both engines. `Begin` starts a transaction that
  offers the same three, plus `Commit` and `Rollback`. `Engine` names
  the engine, `sdk.Postgres` on PostgreSQL and `sdk.SQLite` on SQLite.
- Start and end a transaction with `Begin`, `Commit` and `Rollback`
  only. The share rejects a statement that does it, such as `BEGIN`,
  `COMMIT` or `ROLLBACK`, with
  `dbkit: start and end a transaction with Begin, Commit and Rollback`.
  Inside a transaction, `SAVEPOINT`, `RELEASE` and `ROLLBACK TO` work.
- When a statement of a transaction fails, roll back and begin again.
  PostgreSQL rejects every later statement until you roll back. SQLite
  keeps the transaction open after most failures, but rolls it back by
  itself after some, such as a write past its deadline or a full disk.
  The share then rejects every later statement and `Commit` with
  `dbkit: SQLite rolled the transaction back, start a new one with Begin`,
  and `Rollback` returns no error.
- On a SQLite database the share rewrites these placeholders for
  SQLite before the statement runs. It rejects a statement that writes
  a parameter as `?`, such as `WHERE id = ?`, with
  `dbkit: write every parameter as $N`.
- Each statement, open result set and transaction holds one slot
  until it ends, so close every `Rows`. The share holds
  `GOPHENBERG_PLUGIN_DB_CONNS` slots for each plugin, 4 by default.
  Today all plugins draw from one share of that size.
- The share always leaves `GOPHENBERG_PLUGIN_DB_RESERVE` of the pool's
  connections to the site, 2 by default, so it may hold fewer slots
  than the plugins add up to. A statement that finds no free slot
  before its deadline fails.
- A statement ends at `GOPHENBERG_PLUGIN_QUERY_TIMEOUT`, 5 seconds by
  default, its wait for a slot included. A transaction ends at
  `GOPHENBERG_PLUGIN_TX_TIMEOUT`. By default that is 30 seconds on
  PostgreSQL, and half of `GOPHENBERG_SQLITE_BUSY_TIMEOUT` on SQLite,
  so 2.5 seconds at its default.
- On a SQLite database a transaction takes the site's only write lock
  when it begins, even one that only reads. A statement that writes
  holds the same lock until it ends. Every other write of the site
  waits for it, and fails once it has waited
  `GOPHENBERG_SQLITE_BUSY_TIMEOUT`. So keep each transaction and each
  write short, and make no network call inside a transaction.
- The share opens once every plugin registered. Keep `deps.DB` in
  `Register` and use it from `Start` on. A statement during
  `Register` is refused.
- On a SQLite database the share works as on PostgreSQL, with the
  same slots, reserve and statement timeout. `Engine` tells a plugin
  which database it runs on before it sends a statement.
- Never change a connection's settings, such as with `PRAGMA` on
  SQLite or `SET` on PostgreSQL. The site uses each connection again
  after your plugin, so the change would stay for the site's own
  statements.
- On a SQLite database the content reads and the account reads of
  `Deps` work as on PostgreSQL.
- Only the site implements the share, so a test takes `sdktest.NewDB`
  from the conformance kit, see
  [the database share](/extending/test-a-plugin/#the-database-share).

## Reading content

```go
posts, err := deps.Content.ListPublished(ctx, "post", 10)
```

Each `sdk.Item` carries `ID`, `Type`, `Path`, `Slug`, `Title`,
`Excerpt`, `Content`, `Fields`, `PublishedAt`, and `UpdatedAt`.
`ID` is an `sdk.ID`, sixteen bytes whose `String` gives the
36 character form, such as `019fb000-0000-7000-8000-000000000001`.
JSON carries an `sdk.ID` as that same text, in both directions.
`Path` is the item's public address, so a plugin building links
prefixes it with `/` and nothing else. The `Content` has the same
HTML filter applied that the public API uses, block markers intact.
`Title` and `Excerpt` arrive as stored, so if your plugin serves
HTML, escaping everything but `Content` is your job.

`Fields` holds the item's field values keyed by field key, shaped
the way the [content API](/reference/content-api/) serves them and
decoded the way `encoding/json` decodes them. A media value is an
object naming the file, a relation lists the items it points at,
and a Linked from field lists the items pointing this way. They are
data, not markup, so escape them too before serving them as HTML.

Only the site implements the reader, so a test takes
`sdktest.NewContent` from the conformance kit, see
[the content reader](/extending/test-a-plugin/#the-content-reader).

## Reading account names

`deps.Accounts` turns account ids into the names people see. Ask
for every id a page needs in one call, with the avatar size you
draw, so a page of fifteen authors costs one read:

```go
people, err := deps.Accounts.People(ctx, authorIDs, 96)
```

`People` works the same way on a SQLite database.

The answer is a map keyed by `sdk.ID`. Each `sdk.Person` carries
`ID`, `Name`, `Role`, `Avatar` and `Disabled`. `Name` is the display
name. `Role` is the stored role, such as `member`. Build profile
links from `ID`.

`Avatar` is an image address at the size you asked, from 1 to 2048
pixels. A size outside that range is refused. For sharp screens, ask
for twice the size you draw, and ask once with the largest size the
page shows. The site's [avatar settings](/self-hosting/configuration/#avatars)
decide what the address holds. By default it is a
`data:image/svg+xml;base64,` address that holds the picture itself,
so the browser makes no request. With Gravatar it points at
`secure.gravatar.com`. With avatars off it is empty, so draw no
picture then. Put the address in an `<img src>` as it is.
`html/template` writes `#ZgotmplZ` in place of a `data:` address, so
pass it as `template.URL(person.Avatar)`. The site builds every
avatar address, so it is safe to mark:

```go
data := struct{ Avatar template.URL }{template.URL(person.Avatar)}
```

`Disabled` is true for an account an administrator turned off. Show
its name, link nowhere, and show your own word for its role, such as
"Inactive".

An id the site does not hold is missing from the map, and so is an
account that never confirmed its address. Show your own words for
it, such as "Former member". An id asked twice comes back once, and
asking for no ids reads nothing. Keep `deps.Accounts` in `Register`
and use it from `Start` on. A read during `Register` is refused, and
a read ends at `GOPHENBERG_PLUGIN_QUERY_TIMEOUT`.

Only the site implements the reader, so a test takes
`sdktest.NewAccounts` from the conformance kit, see
[the account reader](/extending/test-a-plugin/#the-account-reader).

## Declaring content

A plugin that implements `TypeDeclarer` is handed a `TypeRegistrar`
once at every start, before anything serves:

```go
func (p plugin) DeclareTypes(ctx context.Context, types sdk.TypeRegistrar) error {
	if err := types.DeclareType(ctx, sdk.TypeDeclaration{
		Key: "event", SingularLabel: "Event", PluralLabel: "Events", RouteWord: "events",
		Description: "Gatherings near you.",
	}); err != nil {
		return err
	}
	return types.DeclareGroup(ctx, sdk.GroupDeclaration{
		Key:      "event-details",
		Title:    "Event details",
		Location: [][]sdk.Rule{{{Source: "content_type", Operator: "==", Value: "event"}}},
		Fields:   []sdk.FieldDeclaration{{Key: "venue", Label: "Venue", Kind: "text"}},
	})
}
```

Declaring is safe to repeat. A definition that is not there yet is
created, one that is there is left alone, and a changed label,
description, required flag, setting or location is carried onto it.
Two things are refused: changing a field's kind, and changing a
type's route word, because both would strand stored content. A
definition the plugin stops declaring stays in place.

What a plugin declares belongs to that plugin. The admin shows it
with a badge naming the plugin and offers no way to change or delete
it, though it can still be turned off. If the site already holds a
type or group under the same key, the plugin's declaration is
skipped and the start log says so.

Only the site implements the registrar, so a test takes
`sdktest.NewTypes` from the conformance kit, see
[the type registrar](/extending/test-a-plugin/#the-type-registrar).

## Commands

A plugin that implements `CommandProvider` offers commands on the
`gophenberg` command line. Each command's name is the plugin id, a
colon, then the command:

```go
func (p plugin) Commands() []sdk.Command {
	return []sdk.Command{{
		Name:    "hello:greet",
		Summary: "print a greeting for one name",
		Args:    []string{"name"},
		Run: func(ctx context.Context, call sdk.Call) error {
			name := strings.TrimSpace(call.Args[0])
			if name == "" {
				return sdk.Misuse(errors.New("hello:greet wants a name that is not blank"))
			}
			_, err := fmt.Fprintf(call.Stdout, "hello, %s\n", name)
			return err
		},
	}}
}
```

`gophenberg list` shows it under the plugin id,
`gophenberg help hello:greet` prints its page, and
`gophenberg hello:greet Maria` runs it.

| Field | What it is |
| --- | --- |
| `Name` | `<plugin id>:<command>`, in lowercase words joined by hyphens |
| `Summary` | The one line the listing prints beside the name |
| `Args` | The names of the positional arguments, in order, each one required |
| `Flags` | Declares the command's own flags on a `flag.FlagSet`. The flags `h`, `help`, `yes`, `json` and `as` belong to the command line |
| `Needs` | The names of the flags every run must set, each one declared by `Flags` and taking a value |
| `Writes` | Makes the command a dry run until `-yes` |
| `JSON` | Offers `-json` |
| `Capability` | A capability the core or a plugin declares, such as `manage_users` or `notes.manage`, which adds `-as <email>` |
| `Run` | Does the work |

`Run` receives a `sdk.Call`. `Args` holds the arguments, and `Flags`
maps each of the command's own flags the line set to its value as
text. `Stdout` takes the answer, `Stderr` takes progress and
warnings, and `Stdin` holds any input. `call.JSON` reports whether
`-json` was passed, and `call.Encode` writes one JSON document to
`Stdout`. A command reads its settings and reaches the site's database
through the `Deps` the plugin kept at `Register`. No value saved in
the admin is among the settings, see [settings](#settings). The
database share, `deps.DB`, is open inside `Run`. `Start` never ran, so
a command opens anything else it needs inside `Run` and closes it
before it returns.

A command that sets `Writes` runs on every call, but `call.Apply`
stays false until `-yes`. The command line does not stop a write,
so `Run` checks `call.Apply` and, until it is true, prints what it
would change and changes nothing. The command line then adds
`dry run, nothing changed, pass -yes to apply` on stderr.

A command that names a `Capability` is refused before `Run` unless
the `-as` account exists, is enabled and activated, and holds a
role with that capability. Each run it applies is stored as one
record, which `gophenberg account:records` lists. Name a capability
the core declares, such as `manage_users`, or one your plugin
declares through [`RoleProvider`](#roles-and-capabilities), such as
`notes.manage`. No account carries a capability nobody declares, so
a command naming one refuses every account.

An error from `Run` exits with code 1. Wrap it in `sdk.Misuse` when
the command line itself is wrong, a bad argument value for example.
It then exits with code 2 and prints the command's help under the
error. A missing argument or an unknown flag is already refused that
way. A command that breaks a rule, such as a name outside its
plugin's id, a malformed or repeated name, an empty summary, no
`Run`, a flag the command line owns, or a needed flag it does not
declare, is dropped, and `gophenberg check` names it. The
[commands](/self-hosting/commands/) page shows all of this from the
operator's side.

## Flags a run must set

`Flags` declares the command's own flags with Go's standard `flag`
package, and `Needs` names the ones every run must set. This command
of an `archive` plugin brings back the rows archived since the day the
line names:

```go
// restore returns archive:restore, which brings back the rows archived since the day -since names.
func (p plugin) restore() sdk.Command {
	return sdk.Command{
		Name:    "archive:restore",
		Summary: "bring back the rows archived since one day",
		Flags: func(fs *flag.FlagSet) {
			fs.String("since", "", "first `day` to bring back, such as 2026-10-01")
		},
		Needs:  []string{"since"},
		Writes: true,
		Run: func(ctx context.Context, call sdk.Call) error {
			day := call.Flags["since"]
			since, err := time.Parse(time.DateOnly, day)
			if err != nil {
				return sdk.Misuse(fmt.Errorf("archive:restore: -since %q is not a day like 2026-10-01", day))
			}
			return p.bringBack(ctx, call, since)
		},
	}
}
```

Add `p.restore()` to the list `Commands` returns. A line that leaves
`-since` out, or gives it empty text or only spaces, exits 2 with
`gophenberg: archive:restore wants -since <day>` and the help page.
The command line checks this as soon as it has read the line, before
it calls `Run`, so `Run` never has to look for a missing `-since`
itself. `gophenberg archive:restore -h` still prints the help page.

The placeholder `day` is the word in backquotes in the flag's usage.
Without backquotes it names the kind of value, such as `string` or
`int`, or just `value`.

The command line checks the text the line types for the flag, not the
value the flag reads back. So a flag declared with `fs.Func`, which
keeps no value of its own, works in `Needs` too. A default does not
count. A flag declared as `fs.Int("batch", 500, ...)` and named in
`Needs` still stops a line that leaves `-batch` out. Each name in
`Needs` must be a flag that `Flags` declares and that takes a value,
unlike a `bool` flag. Otherwise the command line drops the command,
`gophenberg check` names it, and running it exits 1.

`Needs` only checks that a value is there. To stop a bad value, such
as `-since soon`, `Run` returns the error wrapped in `sdk.Misuse`, as
above, so the run exits 2 with the help page the same way.
[Writing commands](https://docs.gopherium.org/command-line/writing-commands/)
covers `Needs` in full.

## Roles and capabilities

A capability is one named permission, such as `notes.manage`. A role
is a set of capabilities an account holds. The core declares four
roles, `admin`, `editor`, `author` and `member`, and ten
capabilities. A plugin adds its own through `RoleProvider`, which
returns them as data:

```go
// Roles returns the role the notes plugin brings and the capability it adds to editors.
func (plugin) Roles() []sdk.RoleDeclaration {
	return []sdk.RoleDeclaration{
		{Name: "archivist", Capabilities: []string{"notes.manage"}},
		{Name: "editor", Capabilities: []string{"notes.edit"}},
	}
}
```

The first entry brings a new role. The second adds a capability to a
role the core already has. In WordPress, these are `add_role` and
`add_cap`. The site declares every plugin's roles into one
[registry](https://docs.gopherium.org/authorization/plugin-roles/),
under these rules:

- **A new capability starts with your plugin's id and a dot,** such
  as `notes.manage`, so two plugins never share one by accident. You
  may still grant a capability that already exists, such as the
  core's `manage_users`.
- **The administrator carries every capability a plugin declares,**
  so it can hand out your roles.
- **Names** use lowercase letters, digits, `_`, `.` and `-`, start
  with a letter, and hold at most 64 characters. Role names take no
  prefix, and two plugins that declare the same role widen it
  together.
- **Order matters.** Plugins declare in the order of their folders
  under `plugins/`. A plugin that grants another plugin's capability
  must come after it, so name it after its parent, such as
  `notes-tags` after `notes`. The id `core` is reserved.
- **A declaration that breaks a rule pauses your plugin** when
  `serve` starts, so the site serves without its routes and its
  roles. It stops `check`, `migrate`, `seed -yes`, every plugin
  command and every account command except `account:list` and
  `account:records`, and the error names your plugin:
  `plugin notes: goncierge: new capability outside the source's prefix "notes.": "manage_archive"`.

Ask for a capability, never a role name: `session.Can("notes.manage")`
in a route, and `Capability: "notes.manage"` on a command. The
account commands take your roles too:

```sh
gophenberg account:role maria@example.com archivist -yes -as admin@example.com
```

An account whose role nobody declares any more, after its plugin is
removed, keeps the stored name and carries no capability.

The admin opens only for a role carrying `access_admin`, which the
core's `admin`, `editor` and `author` carry. The core's `member`
carries no capability: it signs in and keeps a session, but never
enters the admin. Your routes see members too, so ask `session.Can` before
a member acts, the way a forum asks whether it may post. A role you
declare for the admin needs `access_admin` beside its own
capabilities, and granting `access_admin` opens the admin's content
and media to every account holding that role.

## The signed-in account

A request reaches your routes only with a login, except on the
paths `PublicPaths` names. The host files the account on the
request's context, and `sdk.SessionFrom` reads it:

```go
session, ok := sdk.SessionFrom(r.Context())
if !ok || !session.Can("manage_settings") {
	http.Error(w, "forbidden", http.StatusForbidden)
	return
}
```

`ok` is false on a public path, where nobody has to sign in. An
`sdk.Session` carries `ID`, an `sdk.ID` like an item's, and the
account's `Email`, `Name` and `Role`. `Can` reports whether the
account's role holds a capability, such as `manage_users` or one a
plugin declares.

## Hooks

A hook is a moment where the site lets plugins join in, the way
WordPress calls `wp_head` while it draws a page. A plugin joins a
hook of the site by having its method and listing the hook's name
under `hooks` in its `plugin.json`:

```json
{
  "id": "hello",
  "name": "Hello",
  "backend": "github.com/gopherium/gophenberg/plugins/hello",
  "hooks": ["public.head-tags"]
}
```

At start, `serve` checks the list against the plugin's methods. It
pauses the plugin at the step `hooks` when a listed hook of the site
has no method, a method's hook is not listed, a name is listed twice,
or neither the site nor a plugin defines the name. A hook that only a
plugin defines needs no method, see [define a hook](#define-a-hook).

The site calls each of its own hooks only for the plugins that
started and implement it, in the order the plugins are compiled.

| Hook | Interface and method | When the site calls it |
| --- | --- | --- |
| `public.head-tags` | `HeadContributor`, `HeadTags(ctx, sdk.PageMeta) ([]sdk.HeadTag, error)` | Once for each page the built-in site draws |
| `content.changed` | `ContentListener`, `ContentChanged(ctx, sdk.ContentChange) error` | After each saved write that changes what visitors see |

`PageMeta` says which page is drawn: its `Kind`, which is `archive`,
`item`, `term` or `notfound`, the content type's key in `Type`, the
address in `Path`, the listing page in `Page`, the item of an item or
term page in `Item`, with its `Content` and `Fields` left empty, and
`SiteTitle`. The feed links its channel this way:

```go
// HeadTags links the channel from the head of every page, titled with the site's name.
func (p *plugin) HeadTags(_ context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
	return []sdk.HeadTag{{Tag: "link", Attrs: []sdk.Attr{
		{Key: "rel", Value: "alternate"}, {Key: "type", Value: "application/rss+xml"},
		{Key: "title", Value: page.SiteTitle}, {Key: "href", Value: sdk.PluginRoutesPrefix + pluginID + feedPath},
	}}}, nil
}
```

The site writes the tags itself. A tag must be `meta` or `link`. Its
attribute names are lowercase letters, digits and hyphens with a
letter first, none `style` or starting with `on`. Its `href` or `src`
is an `http` or `https` address or a path on the site, with no space
or control character. The site drops any other tag and keeps the
plugin's other tags. Tags reach the pages the built-in site draws. A
theme draws its own head.

`content.changed` is how a plugin keeps its own data about content up
to date, the way WordPress plugins use `save_post` and
`transition_post_status`. `ContentChange.Kind` says what visitors now
see: `Published` for an item published, or edited while visitors see
it, `Unpublished` for one set back to draft, pending review, private
or scheduled, `Trashed` for one moved to the trash and `Deleted` for
one deleted for good. `ContentChange.Item` is the item as visitors see
it after a `Published` write, or as they saw it before the others,
with its content and fields as the content API serves them. An item
of a type the site does not serve is one visitors never see.

When a write moves a published item to a new address, through its
slug or its parent, `ContentChange.PreviousPath` is the path visitors
reached it at before, so a plugin can send the old address on or drop
what it cached there. It is empty when the item did not move. Each
published item under a moved one, at any depth, reaches the plugin
after it as its own `Published` change with its own `PreviousPath`,
even when the moved one is a draft. A published item that another
write changes at the same moment reaches the plugin through that
write instead, without the path it had before the move. One that
another write holds for longer than the save budget is left out and
logged, so the plugin may not hear its new path at all.

Writes visitors never see call no plugin: creating an item, an
autosave, an edit to a draft, a restore from the trash, emptying the
trash and the daily delete of new items nobody saved. The site calls
the hook after the write is saved, so a plugin that fails cannot undo
the save. The changes of one item reach plugins in the order they were
saved, since the next write of that item waits until the plugins heard
the last one:

```go
// ContentChanged frees the seats of an event visitors can no longer book.
func (p *plugin) ContentChanged(ctx context.Context, change sdk.ContentChange) error {
	if change.Item.Type != "event" || change.Kind == sdk.Published {
		return nil
	}
	_, err := p.db.Exec(ctx, "DELETE FROM plugin_events__seats WHERE event_id = $1", change.Item.ID.String())
	return err
}
```

All the plugins of one call share a time budget, as the deadline of
the context they get, so return when it ends. A page gives
`public.head-tags` `GOPHENBERG_PLUGIN_HOOK_BUDGET`, 2 milliseconds
unless set. A save gives `content.changed`
`GOPHENBERG_PLUGIN_HOOK_SAVE_BUDGET`, 50 milliseconds unless set, so a
plugin that writes to the database has time to finish. The save
answers the editor once the plugins heard its changes, and each read
the site makes to hand an item to plugins gets the same budget, so a
save that moves many published pages takes longer. Go cannot stop
a running function, and a plugin that ignores its context holds the
page or the save until it returns. An error or a panic inside a hook
drops what the plugin answered in that call, the site logs it under
the plugin's name and still draws the page or keeps the save, see
[a plugin whose hook fails](/self-hosting/configuration/#a-plugin-whose-hook-fails).

### Define a hook

A plugin can offer a hook of its own to other plugins. It lists the
hook's name under `defines` in its `plugin.json`:

```json
{
  "id": "shop",
  "name": "Shop",
  "backend": "github.com/gopherium/gophenberg/plugins/shop",
  "defines": ["shop.order-placed"]
}
```

Each entry is a name, or an object whose `hook` holds the name. An
object may also hold `kind` and `fires` as text, which the site does
not read. `make generate` stops on an entry with no name:

```text
pluginwire: plugins/shop/plugin.json: defines[0]: hook is required
```

A plugin joins a defined hook by listing its name under `hooks`. It
needs no method for it, and the plugin that defines the hook may list
it too. `serve` checks only that a compiled plugin defines the name.
Nothing fires a defined hook. The site and the
[conformance kit](/extending/test-a-plugin/#hook-calls) call no method
for it, and the SDK has no call that fires it.

Defining `public.head-tags` or `content.changed` changes nothing. A
plugin that lists one of them still needs its method.

## What the SDK withholds

The absences are deliberate, so build against them:

- **No content writes.** Plugins read published content, the
  editor is the one writer.
- **No account changes.** You read the signed-in account, and the
  SDK gives you nothing to change accounts with.
- **No other account's email address.** `Accounts` gives names,
  never addresses. The signed-in account's own `Email` stays on its
  `Session`.

## Admin screens for plugins

A plugin can add screens to the admin. Name the package in the
manifest's `frontend` field and export an object called `plugin`:

```ts
import type { FrontendPlugin } from '@gophenberg/frontend-sdk'

export const plugin: FrontendPlugin = {
	id: 'hello',
	routes: (parent) => [/* routes, as children of parent */],
	nav: [{ label: 'Hello', to: '/hello', icon: someIcon, group: 'manage', capability: 'hello.manage' }],
}
```

`make generate` wires it in: routes mount inside the admin layout
and the rows of `nav` appear in the menu. Each row is a `MenuItem`:
the `label` it shows, the address `to`, and an optional `icon`,
`group`, `capability` and `count`. No built-in plugin uses this path
yet, so expect to be the first through it.

A `group` puts the row at the end of a section of the menu:
`'content'` for **Content**, `'design'` for **Design** and `'manage'`
for **Manage**. A row with no `group` stands below the sections.

A `count` is `{ value, label }`: the number drawn after the label,
hidden at zero, and the translated sentence a screen reader reads for
it, such as `1 update available`. The core's Updates row counts the
update that waits this way. A plugin's `nav` is plain data, so a count
there stays the same while the admin is open.

A row naming a `capability` shows only to an account whose role
carries it. The screen still opens from a pasted link, so the Go
routes your plugin serves must check `session.Can` themselves, as
[the signed-in account](#the-signed-in-account) shows. In the
browser, a screen asks the same question through the frontend SDK's
`can(session, capability)`, which reads the capabilities the
signed-in account carries:

```ts
import { can, useSession } from '@gophenberg/frontend-sdk'

const session = useSession().data
const manages = can(session, 'hello.manage')
```

The SDK names the core's capabilities as constants, such as
`MANAGE_USERS`, `UPDATE_CORE` and `ACTIVATE_PLUGINS`, so
`can(session, UPDATE_CORE)` asks whether the account may update
Gophenberg, and `can(session, ACTIVATE_PLUGINS)` whether it may open
the [Plugins screen](/guides/plugins/).

A row can open a sub menu of its own, as the Site Editor's Navigation
row opens the list of menus. Give the route a `staticData.Sidebar`
component that draws a `NavigationScreen`. The admin swaps the main
menu for it, slides it in, and puts Back at its top, which leads to
the list the admin opens on. Put its rows in a `NavigationList`, each
one a `NavigationItem`. A sub menu on a parent route stays while the
reader moves between the screens under it:

```tsx
import { NavigationItem, NavigationList, NavigationScreen } from '@gophenberg/frontend-sdk'
import type { FrontendPlugin } from '@gophenberg/frontend-sdk'
import { createRoute } from '@tanstack/react-router'

function HelloSidebar() {
	return (
		<NavigationScreen title="Hello">
			<NavigationList>
				<NavigationItem to="/hello/drafts">Drafts</NavigationItem>
				<NavigationItem to="/hello/archive">Archive</NavigationItem>
			</NavigationList>
		</NavigationScreen>
	)
}

export const plugin: FrontendPlugin = {
	id: 'hello',
	routes: (parent) => [
		createRoute({
			getParentRoute: () => parent,
			path: '/hello',
			staticData: { Sidebar: HelloSidebar },
		}),
	],
	nav: [{ label: 'Hello', to: '/hello', group: 'manage' }],
}
```

Leave out the screen's `back`, so Back goes where the admin's own sub
menus go. `NavigationList` also takes `items`, rows as `MenuItem`
data, and hides a row whose `capability` the reader lacks. A
`NavigationItem` hides itself when its address opens a route the
reader may not open. `DrilldownItem` draws a row that opens a further
sub menu, with a chevron, and `MenuCount` draws a number at the end of
a row, such as the updates waiting.

`renderPluginAt` from `@gophenberg/frontend-sdk/testing` mounts your
plugin inside the admin's real bar and menu, with Back, the focus
moves and the phone drawer. That bar has no **Account** button. Pass
`session` to seed the account a test reads, or `null` for none. A row
that names a `capability` shows only when that account carries it.
Leave `session` out and the test asks the server for the account at
`/api/auth/session`, so serve that address with `http` and `server`
from the same entry.

Your plugin keeps its styles in one stylesheet at the root of its
`frontend` folder, such as `plugins/hello/frontend/hello.css`. Never
edit the admin's own stylesheets under `frontend/src` for your plugin.

Draw each screen as a `Page`, and import the stylesheet from each
screen that draws its classes:

```tsx
import { Page } from '@gophenberg/frontend-sdk'

import './hello.css'

export function HelloScreen() {
	return (
		<Page title="Hello">
			<p className="gophenberg-plugin-hello-greeting">Good morning</p>
		</Page>
	)
}
```

The `title` is the `h1` of your screen and names the browser's tab.
In a window 782 pixels wide or wider, the bar across the top of the
admin shows the title and the buttons you pass as `actions`. Give a
`Button` there `size="compact"`, so it fits the bar. Start the
headings of your own at `h2`.

A screen that shows one record often has to load it first. While it
loads, give the `Page` one `LoadingScreen` as its only child. The
browser's tab and a screen reader then wait up to one second for the
name of the record:

```tsx
import { LoadingScreen, Page } from '@gophenberg/frontend-sdk'

<Page title={note?.title ?? 'Note'}>
	{note === undefined ? <LoadingScreen label="Loading the note." /> : <p>{note.text}</p>}
</Page>
```

For a trail of links to the screens above yours, pass `breadcrumbs` a
`PageBreadcrumbs` with one `PageBreadcrumb` for each link:

```tsx
import { Page, PageBreadcrumb, PageBreadcrumbs } from '@gophenberg/frontend-sdk'
import { Link } from '@tanstack/react-router'

<Page
	title="Drafts"
	breadcrumbs={
		<PageBreadcrumbs label="Breadcrumbs">
			<PageBreadcrumb render={<Link to="/hello" activeOptions={{ exact: true }} />}>Hello</PageBreadcrumb>
		</PageBreadcrumbs>
	}
>
	<DraftList />
</Page>
```

The `label` is the name a screen reader gives the trail. Take `Link`
from `@tanstack/react-router`, which opens the screen inside the
admin. Without `activeOptions`, a screen reader says that link is the
page on screen.

Load `HelloScreen` with `lazyRouteComponent`, as the admin loads its own
screens:

```ts
import type { FrontendPlugin } from '@gophenberg/frontend-sdk'
import { createRoute, lazyRouteComponent } from '@tanstack/react-router'

export const plugin: FrontendPlugin = {
	id: 'hello',
	routes: (parent) => [
		createRoute({
			getParentRoute: () => parent,
			path: '/hello',
			component: lazyRouteComponent(() => import('./HelloScreen'), 'HelloScreen'),
		}),
	],
	nav: [{ label: 'Hello', to: '/hello', group: 'manage' }],
}
```

The stylesheet then loads with the screen's code. Never import it from
the file that exports `plugin`, and never import the screen there with
a plain `import`. The admin loads that file before it draws anything,
so the stylesheet would load on every visit.

Start every class with `gophenberg-plugin-` and your plugin's id, such
as `gophenberg-plugin-hello-greeting`. The admin's own classes start
with `gophenberg-` too, and the word `plugin` keeps yours apart from
them. A stylesheet stays loaded for the rest of the visit once a screen
brought it in, so a class name two plugins share would take the rules
of both. When a rule has to reach a class of a shared component, start
its selector with a class of your own, such as
`.gophenberg-plugin-hello-list .dataviews-view-table`, so it reaches
your screen alone.

The `lint:css` script of `frontend/package.json` reads each stylesheet
at the root of a plugin's `frontend` folder, with the same rules as
the admin's own. A stylesheet in a folder below is not read.

**To move** a plugin written for Gophenberg v0.19.0 or earlier:

1. Replace the type `NavItem` with `MenuItem` from
   `@gophenberg/frontend-sdk`. `NavItem` is gone, with no alias.
2. If a route declares `staticData.Sidebar`, draw it as a
   `NavigationScreen` with its rows in a `NavigationList`, so it gets
   its title, Back and the focus the admin moves to it.
3. In a test through `renderPluginAt`, seed a session that carries
   the capability a row names, or serve the session address. The test
   host now hides a row the reader cannot open, and asks the server
   for the session when the test seeds none.
4. Remove `StyleProvider` and keep what it wrapped. The SDK no longer
   passes it on, with no alias, since the WordPress components now
   load their own styles into the admin page.
5. In your plugin's `package.json`, take `msw` 3 and `vitest` 5.0.4
   or newer. The `http` and `server` that
   `@gophenberg/frontend-sdk/testing` hands out now need them.
6. If your plugin imports a `@wordpress` package itself, take the
   major version the SDK pins. Every one of them moved a major, such
   as `@wordpress/components` from 42 to 43 and `@wordpress/ui` from
   0.24 to 0.25.
7. If your plugin imports `@gopherium/godmin` itself, move it from
   0.18 to 0.31 as this step says, then follow the list for v0.20.1
   below. `useToaster().name` is gone, so put the whole name in the
   message. `ListEmpty` takes `description` in place of `hint`, and
   `actions` for its buttons. The SDK passes on both, so you can
   import them from it instead. `LoadingRows` is gone, so pass the
   list's loading state to `isLoading` on DataViews, or show
   `LoadingScreen`. `NavScreen` and `NavScreenProps` are now
   `NavigationScreen` and `NavigationScreenProps`, which the SDK
   passes on. `Frame.Rail` and `FrameRailProps` are `Frame.Sidebar`
   and `FrameSidebarProps`, and `RAIL_BREAKPOINT` is
   `SIDEBAR_BREAKPOINT`. godmin now needs `@tanstack/react-router`
   1.170.44 or newer.
8. If your plugin's id is `about`, `update`, `server`, `plugin`,
   `theme`, `setup`, `build` or `health`, give it another one. These
   ids are now reserved, and `make generate` stops on them with
   `id "update" is reserved`. Rename its folder under `plugins/` to
   match, and start the names of its commands and of the capabilities
   it declares with the new id.

**To move** a plugin written for Gophenberg v0.20.1 or earlier:

1. Import `ConfirmDialog` and `FormDialog` from
   `@gophenberg/frontend-sdk`. The `/dialogs` entry is gone.
2. Give `ConfirmDialog` the question as `title` and what will happen
   as `description`, in place of its children. `size` is gone.
3. `RunConfirm`, `ConfirmBody`, `FormBody`, `RenameBody`,
   `useCloseWhileOpen` and their props types are gone, with no alias.
   A dialog over list rows is now an action `callback` that stores the
   rows, and a dialog your screen renders from them, as shown below.
4. `FormDialog` has no `kind` and no `size`. It closes itself when the
   promise from `onSubmit` ends, so stop closing it from your handler.
5. In a test, find a confirm by the role `alertdialog`, not `dialog`.
   `onClose` runs once the card has left the screen, so wait for it,
   such as with `waitFor`.
6. If your plugin imports `@gopherium/godmin`, `@gopherium/react-auth`
   or a `@wordpress` package itself, take the version the SDK pins, such
   as godmin 0.37.0, react-auth 0.24.0 and `@wordpress/dataviews`
   22.3.1.
7. A dialog now hands `onConfirm` and `onSubmit` a signal as their
   last argument, which fires at the site's time limit. Pass it to every
   request the dialog waits on, such as `fetch(url, { signal })`, and
   to `write` as its fourth argument. `bulk` takes no signal, so pass
   it to each call yourself.
8. Write action labels with no ellipsis, such as `Rename` in place of
   `Rename…`, as DataViews 22 asks.
9. In a test of a list, find the bulk actions in
   `.dataviews-bulk-actions__actions`, at the top of the list. A row
   checkbox is now a `span`, so check it with `toBeChecked()`, and Sort
   by is no longer a `select`.
10. Drop `activeProps` and `activeOptions` from a `DrilldownItem`,
    which no longer takes them.

**To move** a plugin written for Gophenberg v0.21.0 or earlier:

1. If your plugin imports `@gopherium/godmin`, `@gopherium/react-auth`
   or a `@wordpress` package itself, take the version the SDK pins, such
   as godmin 0.37.0, react-auth 0.24.0, `@wordpress/dataviews` 22.3.1,
   `@wordpress/icons` 21.2.1 and `@wordpress/ui` 0.29.1. An older
   react-auth does not take godmin 0.37.0.
2. If your plugin imports `@gopherium/godmin` itself, list
   `@wordpress/compose` 9.4.1, `@wordpress/is-shallow-equal` 6.4.1 and
   `react-dom` 19.2.8 or later beside it in your plugin's
   `package.json`, as the SDK does. godmin asks for all three.
3. If it imports `@gopherium/godmin/dates`, list `moment` 2.31.0
   beside `@wordpress/date`.
4. `startListDates` is now `startDates`. `listChromeCatalogFor`,
   `LIST_CHROME_DOMAIN` and the type `ListChromeCatalog` are now
   `defaultDomainCatalogFor`, `DEFAULT_TEXT_DOMAIN` and
   `DefaultDomainCatalog`, with no alias.
5. `RowControls` takes `index`, `isMovable` and `isRemovable` in place
   of `at`, `movable` and `removable`. `RepeatRows` takes `newRow` in
   place of `blank`.
6. `UnsavedChangesDialog` takes `isDirty` in place of `when`. Pass
   `isSaving` while your page saves, so leaving waits for the save to
   end, then asks only if something is still not saved.
7. If a `godmin-form__row` holds a submit button beside labelled
   fields, move the button after the row. The row now lines its fields
   up at their top.
8. Import each icon from `@gophenberg/frontend-sdk` under the name
   `@wordpress/icons` gives it, without the `Icon` suffix.
   [Versions](#versions) lists the eight icons that change more than
   their suffix.
9. In a test of a list, find a row checkbox as `Select` and the title
   of its row, such as `Select First note`.
10. In a test, the words of a `Badge` are now in a `span` inside it, so
    read the classes of the badge from the element around its words.
11. In a test, send the form before you read the message of a required
    field that was left empty from the start.
12. In a style rule, `dataviews-view-table__actions-column--sticky` is
    now `dataviews-view-table__actions-column`. The
    [godmin upgrade notes](https://github.com/gopherium/godmin/blob/v0.37.0/docs/build-and-versioning.md#upgrading-from-godmin-0350)
    list what else a style rule or a test may meet, such as the new
    look of a toast and a tooltip.
13. Draw each screen as a `Page`, which `@gophenberg/frontend-sdk` now
    passes on. In a window 782 pixels wide or wider, its title, its
    breadcrumbs and its `actions` show in the bar across the top of
    the admin. The title is the `h1` of the page and names the
    browser's tab. So drop `headingLevel` from a `Page` and `level`
    from a `PageTitle`, and start the headings of your own at `h2`.
14. `actions` sits outside the form of your page. Give a button there
    that sends the form a `form`, the `id` of that form. Give each
    `Button` there `size="compact"`, so it fits the bar. Keep one main
    button there and put every other action in a **More options** menu
    after it, as `Menu` below shows. The bar has little room, and a
    second button can push the title out of it. Move a control that is
    no action, such as a day picker, into the page.
15. `useListRun` hands out `listRef` and `isRefreshing` in place of
    `region` and `refreshing`. A `Page` takes `isList` in place of
    `list`, and a `FileButton` takes `loading` in place of `busy`. A
    `FileButton` is now an outline button, so give it
    `variant="solid"` and `tone="brand"` when it is the main button of
    your screen.
16. Give each row of `nav` a `group`, or it stands below the sections
    of the menu. Type your `plugin` as a `FrontendPlugin`, or
    TypeScript rejects the word.
17. `SIDEBAR_BREAKPOINT` is gone. The menu turns into a drawer below
    782 pixels, the width of `EDGE_BREAKPOINT`. Between 782 and 1023
    pixels it was a drawer and now stands beside your screen, so your
    screen has less room there. Look at each screen in a window 782
    and 820 pixels wide. A style rule that followed the menu at 1024
    pixels now changes at 782.
18. In a test, find the menu by the role `navigation` and the name
    `Admin`. Find your screen by the role `region` and its title, in
    place of the role `main`, and a list you named with `listLabel` by
    the role `group`. The title of your screen and its `actions` are
    in the bar, outside that region, so look for them on the whole
    page, such as `screen.getByRole('button', { name: 'Add note' })`.
    On a phone, the button `Menu` opens the menu as the dialog
    `Admin`.
19. In a browser test, wait after a move for the new screen, such as
    for its title, then until the `html` element no longer matches
    `:active-view-transition`. The admin fades from one screen to the
    next, and a press during the fade reaches no button.
20. The [notes of godmin 0.37.0](https://github.com/gopherium/godmin/blob/v0.37.0/docs/build-and-versioning.md#upgrading-from-godmin-0360)
    list what else a style rule or a test may meet, such as the new
    look of a table. Read them too if a screen of yours draws a
    `godmin-table`, or a `PageTitle` with no `Page` around it.

The frontend SDK, `@gophenberg/frontend-sdk`, passes on a few icons
from `@wordpress/icons`, each under the name `@wordpress/icons` gives
it, so a plugin imports an icon by the same name in both: `audio`,
`backup`, `brush`, `category`, `check`, `chevronDown`, `chevronLeft`,
`chevronUp`, `closeSmall`, `cloudUpload`, `commentAuthorAvatar`,
`customPostType`, `drawerLeft`, `drawerRight`, `file`, `image`,
`language`, `list`, `listView`, `media`, `moreHorizontal`,
`notAllowed`, `page`, `plugins`, `post`, `redo`, `settings`, `trash`,
`undo`, `update`, `upload` and `video`. `commentAuthorAvatar` is the
one an author cell shows when the site shows no avatars, `post` the
one an empty content list shows, `media` the one an empty media
library shows, `plugins` the one an empty Plugins list shows,
`upload` the one an upload button carries, and `moreHorizontal` the
one a **More options** button carries.
`image`, `video`, `audio` and `file` are the ones a
media card draws for a file that shows no picture, picked by its
file type as WordPress picks them.
`drawerRight` is the one the editor's Settings button carries, and
`drawerLeft` its mirror for a language written right to left.
`cloudUpload` is the one Save draft shows on a phone, and `closeSmall`
the one a panel's close button carries.
The menu rows carry the icons WordPress draws for the same rows:
`post` for Posts and every type a site adds, `page` for
Pages, `category` for Categories, `media` for Media,
`brush` for Themes, `plugins` for Plugins,
`customPostType` for Content Types,
`list` for Field Groups, `language` for Language,
`settings` for Settings and `update` for Updates.
Import them from the SDK, so the admin keeps one copy of the icon set:

```ts
import { trash } from '@gophenberg/frontend-sdk'
```

Where a name of your own already takes an icon's name, rename the
icon on import, such as
`import { upload as uploadIcon } from '@gophenberg/frontend-sdk'`.

A write that fails says why. A dialog that stays open says it inside.
A dialog that closes, and a write with no dialog, say it in a toast
at the bottom of the screen, as WordPress does. `useToaster` from the
SDK hands you the admin's own toasts:

```ts
const toaster = useToaster()

toaster.show(failure.message)
```

`ConfirmDialog` and `FormDialog` from `@gophenberg/frontend-sdk` are
the admin's own dialogs. Each is a card in the middle of the screen,
a phone too. A confirm asks one question before an action, with
Cancel focused. Give it the question as `title` and what will happen
as `description`. Add `intent="irreversible"` for an action that
cannot be undone, which draws its button red. Render it only while
you ask:

```tsx
import { Button, ConfirmDialog, useToaster } from '@gophenberg/frontend-sdk'

const remove = () => {
	setRemoving(true)
	removeItem(item.id)
		.then(() => toaster.show(done))
		.catch((failure) => toaster.show(failure.message))
		.finally(() => setRemoving(false))
}

<Button variant="outline" loading={removing} onClick={() => setAsking(true)}>{label}</Button>
{asking ? (
	<ConfirmDialog
		intent="irreversible"
		title={question}
		description={warning}
		confirmLabel={label}
		cancelLabel={cancel}
		onConfirm={remove}
		onClose={() => setAsking(false)}
	/>
) : null}
```

What `onConfirm` returns decides when the dialog goes. A plain
function that returns nothing, as `remove` is, closes it at once
while your write runs, and the button that opened it shows the work.
An `async` function always returns a promise, so keep it plain. Return
the write's promise instead, and the dialog stays open with its button
busy until the promise ends, or until the write runs longer than
`GOPHENBERG_DIALOG_WRITE_TIMEOUT`, 60 seconds unless set. Cancel and
Escape close nothing until then. `onConfirm` gets a signal that fires
at that limit, and the dialog then says "Could not get a valid
response from the server." Pass the signal to your request, such as
`fetch(url, { signal })`, so the request stops too. Your route may
still finish a write it already received. Answer `{ error }` with
words, at once or through the promise, and the dialog stays open and
shows them. `{ close: false }` keeps it open with nothing said.
`DialogAnswer` types both answers. `onClose` runs once the card has
left the screen, so take the dialog away there.

`FormDialog` asks for a short form, as WordPress opens Add Page: a
title, an optional `description` before the fields, and the first
field focused. `onSubmit` gets the same signal and answers as
`onConfirm` does, and the dialog closes itself when its promise ends,
so call nothing to close it. Answer `{ error }` to stay open with the
words and what the reader typed. Pass a function as its children to
read `busy`, such as to make a field `readOnly` while the write runs.

The SDK still passes on `AlertDialog` and `Dialog` from
`@wordpress/ui`. The two dialogs above hold the rules for a write, so
prefer them.

`Popover` from `@gophenberg/frontend-sdk` is the one from
`@wordpress/ui`. It anchors a small panel to a button, and it paints
above a dialog. The `Popover` from `@gophenberg/frontend-sdk/editor`
is a different one, from `@wordpress/components`. Reach for it inside
the block editor, and for its `Popover.Slot`, which a dialog needs to
show the controls a components overlay draws.

`Menu` from `@gophenberg/frontend-sdk` is the one from
`@wordpress/ui`. It lists actions behind a button and closes once the
reader picks one. **Field Groups** and the Trash tab of a content list
show one main button at the top and keep the other actions in a menu
like this one:

```tsx
import { IconButton, Menu, moreHorizontal } from '@gophenberg/frontend-sdk'

<Menu.Root>
	<Menu.Trigger
		render={
			<IconButton
				variant="minimal"
				tone="neutral"
				size="compact"
				icon={moreHorizontal}
				label="More options"
			/>
		}
	/>
	<Menu.Popup positioner={<Menu.Positioner align="end" />}>
		<Menu.Item onClick={() => setIsImportOpen(true)}>
			<Menu.ItemLabel>Import notes</Menu.ItemLabel>
		</Menu.Item>
	</Menu.Popup>
</Menu.Root>
```

Draw a dialog that an item opens in your page, not inside the menu,
since the menu leaves the page as it closes. A `Menu.LinkItem`, such as
one for a download, closes the menu only with `closeOnClick`. While an
action runs, set `disabled` on `Menu.Trigger` and `loading` on its
`IconButton`. The button then shows a spinner and opens nothing.

`Checkbox` from `@gophenberg/frontend-sdk` is the bare box from
`@wordpress/ui`. It carries no words of its own, so wrap it and its
words in a `label`. `CheckboxControl` is a different one, the labelled
box from `@wordpress/components`.

`Collapsible` from `@gophenberg/frontend-sdk` is the one from
`@wordpress/ui`. It shows a part of a screen only while the reader
wants it. `Collapsible.Root` holds whether the part is open,
`Collapsible.Trigger` is the button that opens and closes it, and
`Collapsible.Panel` is the part itself. The button tells a screen
reader whether its part is open. `Collapsible` draws no look of its
own, so style each piece through its `className`. Give the panel
`hiddenUntilFound` and the browser's find in page still reads a closed
part, and opens it on a match. When your screen keeps which parts are
open, through `open` and `onOpenChange` on the root, open a part
whenever `onOpenChange` hands you `true`, even with no press, or a part
that find in page opened closes again.

`Fieldset` from `@gophenberg/frontend-sdk` is the one from
`@wordpress/ui`. It names a group of controls that belong together,
such as the rows of a list. `Fieldset.Root` holds the controls and
`Fieldset.Legend` is the group's name, drawn like the label of a
single control. A screen reader reads the name when it enters the
group. `Fieldset.Description` adds a line of plain text under the
name.

A block that fails at something, such as an upload the server
refused, leaves a message for the block editor and draws nothing
itself. `useBlockNotices` from `@gophenberg/frontend-sdk/editor`
hands you each message, so a screen holding the block editor can show
it, in a toast for example.

A field the reader has to fill, or that the server may refuse, draws
through `ValidatedInputControl` from `@gophenberg/frontend-sdk`, as
the Email and Name of Add User do. Give it `required` and its label
ends in `(Required)`. Its message shows under the field once the
reader leaves it or sends the form. A required field the reader never
left filled shows its message only once the form is sent. To show the
server's reason about that field there, such as an address the server
finds wrong, pass
`customValidity={{ type: 'invalid', message }}`. Then call the
form's `reportValidity()` in an effect that runs once the message is
set, as Settings does. The reader may have sent the form with Enter
from that very field. The field was never left, so its message stays
hidden. `reportValidity()` shows it and moves the focus to the field.
Set `customValidity` back to `undefined` once the reader changes the
field, since the browser holds back a form while one of its fields
is invalid. A failure about no one field still goes to a toast. A
page that saves from a **Save changes** button at its top, as
Settings does, shows that failure in a `Notice` at the top of the
page instead, with a **Try again** button that sends the save once
more.

A dialog over list rows lives in your screen, not in DataViews. Give
the row action a `callback` that stores the rows, and render the
dialog from them. DataViews calls the same `callback` from a row's
actions menu and from the bulk bar.

`useListRun`, `useBulkRun` and `useDialogRun` from
`@gophenberg/frontend-sdk` are the hooks the admin's own lists run
their actions with:

```tsx
const { run, listRef, isRefreshing } = useListRun('notes', setSelection)
const bulk = useBulkRun<Note>(run, refresh)
const write = useDialogRun<Note>(run, refresh)
```

`useListRun` takes the name of the list on show and the setter of its
ticked rows. It holds the ticked rows and the focus after a run. Pass
its `listRef` to the `Page` that holds the list, beside `isList` and
a `listLabel`, the name a screen reader gives the list. Pass its
`isRefreshing` to the `isLoading` of your DataViews beside your own
loading state, so the old rows stay on screen, dimmed, while the list
reloads. `bulk` and `write` take its `run` and the function that
reloads your list.

`bulk` makes one call per picked row. The list shows as reloading as
the first call that works ends. One toast shows as the last call
ends, in the words you pass as `BulkWords`: the failure words when a
row failed, else the done words. Your list then reloads. A confirm
over the rows returns that run from `onConfirm`, so it stays open
until the run ends. `bulk` takes no signal, so pass the dialog's
signal to each call, such as `deleteNote(note.id, signal)`.

An action that can be undone asks nothing, so a trash runs at once.
Give its words an `undo`, and the done toast offers it once every row
worked:

```tsx
callback: (notes) =>
	bulk(notes, (note) => trashNote(note.id), {
		...trashWords,
		undo: (done) => ({ label: 'Undo', onAct: () => void bulk(done, (note) => restoreNote(note.id), restoreWords) }),
	})
```

As the list starts to reload, the list itself takes the focus from
the table, the bulk bar or the footer, and after a run started from
the keyboard it draws the focus ring. Once the new rows land, the
focus goes back to the control the reader pressed, or to the first
control of the row in its place. It stays on the list when that
control is a primary action, so a one click action of your plugin
never takes a second Enter meant for another row.

For a write that is no run, show its toast as the call ends, then
mark the list around your reload:

```tsx
const ended = run.onRefresh()
await refresh().then(ended, ended)
```

A form over rows writes through `write`, which takes what `bulk`
takes, then the dialog's signal, and answers the dialog. A call still
running when the signal fires counts as failed. Hand the signal to the
call too, as `renameNote` takes it below, so the request stops. When
its one row failed, the dialog stays open with your failure words and
what the reader typed. Over several rows the dialog closes, and one
toast says how the run went.
`RenameDialog` asks for a new name. Its button stays on, and the
browser refuses a blank name. Label it **Save**, as WordPress does:

```tsx
import { RenameDialog } from '@gophenberg/frontend-sdk'
import type { BulkWords } from '@gophenberg/frontend-sdk'
import type { Action } from '@gophenberg/frontend-sdk/dataviews'

const nameWords: BulkWords<Note> = {
	done: () => 'Name updated.',
	failed: ([{ error }]) => `Could not save the name. ${(error as Error).message}`,
}

const [renaming, setRenaming] = useState<Note>()
const rename: Action<Note> = { id: 'rename', label: 'Rename', callback: ([note]) => setRenaming(note) }

{renaming ? (
	<RenameDialog
		title="Rename"
		name={renaming.title}
		fieldLabel="Name"
		submitLabel="Save"
		cancelLabel="Cancel"
		onSubmit={(title, signal) =>
			write([renaming], (note) => renameNote(note.id, title, signal), nameWords, signal)
		}
		onClose={() => setRenaming(undefined)}
	/>
) : null}
```

A dialog that writes through `write` keeps what the reader typed
after a failure, so it needs no store of its own. For a dialog that
closes before its write, the SDK still
passes on `useUnsavedText`, which keeps the typed text by item id,
and `markLatest`, which stops an earlier write that fails late from
overwriting a later one.

When a dialog goes, the focus goes back to what opened it. A dialog
your screen holds open on one row loses that button when the list
draws the row again, and the focus falls to the page. `useFocusBack`
finds the row again and puts the focus back on the `Trigger` that
`focusedTrigger()` noted when the dialog opened. Mark the title cell
of each row with the id DataViews keys the row by, as `data-item-id`.
`useListRun` reads the same mark to find an item a reload moved,
before the focus falls to the row in its place. `focusInDialog()`
tells whether a dialog holds the focus, for a write you finish
yourself outside a run.

`ListEmpty` is what your list shows when it has no rows. It titles
the empty list one level under your page's title, as the admin's own
lists do. Pass it to DataViews as `empty`, with an icon and a short
title with no full stop. An optional `description` goes under the
title, and `actions` holds the buttons under that. Draw your add
button there at its default size.

When a search or a filter emptied the list, show `ListNoResults`
instead. It takes no props, and the admin already loads its words.
`viewNarrows` tells the two cases apart:

```tsx
import { ListEmpty, ListNoResults, post, viewNarrows } from '@gophenberg/frontend-sdk'
import { DataViews } from '@gophenberg/frontend-sdk/dataviews'

const empty = viewNarrows(view) ? (
	<ListNoResults />
) : (
	<ListEmpty icon={post} title="No notes yet" actions={<AddNote size="default" />} />
)

<DataViews {...props} empty={empty} />
```

## Versions

Each version below says what it adds and what it changes. When a
change stops a plugin from compiling, **To move** lists the steps.
To take a version, pass its number to `go get`, such as
`github.com/gopherium/gophenberg/sdk@v0.6.0`.

Your plugin compiles into Gophenberg, so it builds against the SDK
inside the Gophenberg you build. Build with one that holds the
version your plugin requires, or a later one.

### Unreleased

On `main`, not tagged yet. A plugin that builds against it requires
a commit of the SDK, such as `github.com/gopherium/gophenberg/sdk@main`.

- New: the `rules` package lists the rules the site holds every
  plugin to, which the site and the conformance kit both read.
- New: the conformance kit, the module
  `github.com/gopherium/gophenberg/sdk/sdktest`. A plugin's tests call
  it to check the plugin against the plugin rules, and take from it
  the settings, the content reader, the account reader, the database
  share and the type registrar in place of fakes that embed
  `sdk.HostOnly`. See [test a plugin](/extending/test-a-plugin/).
- New: the `MigrationProvider` interface. A plugin with a `Migrations`
  method hands the site numbered SQL files, which the site runs on
  PostgreSQL and SQLite. See
  [keep data in a plugin's own tables](/extending/plugin-tables/).
- New in `rules`: `CheckMigrations` checks a plugin's migration files,
  `EngineMigrations` picks the ones one engine runs, `TablePrefix` and
  `MigrationVersionTable` name the plugin's tables, and
  `MigrationsFolder` and `SharedMigrationsFolder` name its folders.
- New: an administrator can change a plugin's settings in the admin,
  on a page that names each setting by its `label`. A setting can
  change while the plugin runs, so read it where you use it. See
  [settings](#settings).
- `Migrator` is gone, a breaking change. The site pauses a plugin with
  a `Migrate` method of its own at the step `migrate`.
- `Deps.DatabaseURL` is gone, a breaking change. A plugin reaches the
  site's database through its share, `deps.DB`, see
  [the database](#the-database).
- Only the site implements `ContentReader` and `TypeRegistrar` now, a
  breaking change for a test with a fake of its own. The conformance
  kit lends both, see [the fakes](/extending/test-a-plugin/#the-fakes).
- The id `migration` is now reserved, since a plugin under it would
  read its settings beside `GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT`.
- The ids `database` and `dev` are now reserved. A plugin's id starts
  the names of its commands, and the command line keeps these two words
  for itself.
- New: on a SQLite database `deps.DB` works as on PostgreSQL, with
  `$1`, `$2` parameters. Before, it answered every statement with an
  error. See [the database](#the-database).
- On a SQLite database a plugin transaction ends at half of
  `GOPHENBERG_SQLITE_BUSY_TIMEOUT` unless `GOPHENBERG_PLUGIN_TX_TIMEOUT`
  is set, and the site does not start when that setting stands at or
  above the busy timeout.
- On a SQLite database the site now also does not start when
  `GOPHENBERG_PLUGIN_DB_RESERVE` leaves the plugins no connection,
  even with no plugin. So a cap of 2 needs a reserve of 1.
- On both engines `deps.DB` rejects a statement that starts or ends a
  transaction, such as `BEGIN` or `COMMIT`. Use `Begin`, `Commit` and
  `Rollback`, see [the database](#the-database).
- `sdktest.NewDB(sdk.SQLite)` answers statements as on PostgreSQL. It
  records each one and answers no rows. Before, it rejected every
  statement and every `Begin`.
- The frontend SDK hands out each icon under the name
  `@wordpress/icons` gives it, such as `trash` for `trashIcon`. The
  names that end in `Icon` are gone, a breaking change. See
  [admin screens for plugins](#admin-screens-for-plugins).
- New: the frontend SDK hands out `Menu` and the `moreHorizontal`
  icon, for a **More options** menu at the top of a screen. See
  [admin screens for plugins](#admin-screens-for-plugins).
- New: the frontend SDK hands out `Page`, `PageBreadcrumbs` and
  `PageBreadcrumb`, which put the title, the trail and the buttons of
  a screen in the bar across the top of the admin. `LoadingScreen` is
  new too, for a `Page` whose record still loads.
- New: a row of `nav` can name the `group` of the menu it stands in.
- `useListRun` hands out `listRef` and `isRefreshing` in place of
  `region` and `refreshing`, a breaking change.
- `renderPluginAt` draws the bar too, so a test finds the title and
  the `actions` of a `Page` there.

**To move:**

1. Import each icon from `@gophenberg/frontend-sdk` without its `Icon`
   suffix, such as `post` for `postIcon`.
2. Eight icons change more than their suffix: `authorIcon` is
   `commentAuthorAvatar`, `backIcon` is `chevronLeft`, `closeIcon` is
   `closeSmall`, `downIcon` is `chevronDown`, `saveIcon` is
   `cloudUpload`, `sidebarIcon` is `drawerRight`, `sidebarRtlIcon` is
   `drawerLeft` and `upIcon` is `chevronUp`.
3. Where a name of your own already takes an icon's name, rename the
   icon on import, such as
   `import { upload as uploadIcon } from '@gophenberg/frontend-sdk'`.
4. If your plugin has a `Migrate` method and a schema of its own,
   create each table again in a numbered SQL file in
   `migrations/shared` or `migrations/postgres`, and name each table
   `plugin_<id>__<name>`, with each hyphen of the id written as an
   underscore. Hand the `migrations` folder over from `Migrations`,
   then delete `Migrate`.
   [Keep data in a plugin's own tables](/extending/plugin-tables/)
   lists the rules.
5. The site does not touch the old schema, so its rows stay there. To
   keep them, copy them into the new tables in a later file of
   `migrations/postgres`, since the old schema exists only on
   PostgreSQL. A new site has no old schema, so the file copies only
   when the old table exists. Write that check from the start, since an
   applied file must never change:

   ```sql
   -- +goose Up
   -- +goose StatementBegin
   DO $$ BEGIN
     IF to_regclass('notes.items') IS NOT NULL THEN
       INSERT INTO plugin_notes__items (title) SELECT title FROM notes.items;
     END IF;
   END $$;
   -- +goose StatementEnd
   ```

   Stop every server that runs the old build before the new build
   starts, so nothing writes to the old schema after the copy. To go
   back to the old build, restore the backup taken before the update, see
   [going back to an older version](/self-hosting/updates-and-backups/#going-back-to-an-older-version).
   That backup does not hold the new tables yet, so the next update
   creates them and copies every old row again.
6. List the engines those files run on under `engines` in
   `plugin.json`.
7. If your plugin's id is `migration`, `database` or `dev`, give it
   another one, in `plugin.json` and in what its `ID` method returns.
   Rename the rest as step 6 of [v0.6.0](#v060) says for the ids
   reserved there, and use the new id in the table names of step 4. Your
   plugin's routes then answer under `/api/plugins/<new id>`. The
   variables of its settings carry the new id too, so tell your
   operators to rename the ones they set. The content types and field
   groups your plugin declared stay with the old id. The site keeps them
   as they are and skips what your plugin declares under the same keys,
   see
   [what the site owns and what you own](/extending/declare-content/#what-the-site-owns-and-what-you-own).
8. If your `Register` answers an error over a setting that is not a
   secret, take that check out and handle the value where you read it.
   `check` and `migrate` do not see a value saved in the admin, so
   they would fail over it.
9. If your plugin opens a connection from `deps.DatabaseURL`, take that
   code out and send its statements through `deps.DB`, as
   [the database](#the-database) shows.
10. If a test has a fake of its own for the content reader or the type
    registrar, take `sdktest.NewContent` or `sdktest.NewTypes` instead.
11. Read `listRef` and `isRefreshing` from `useListRun` where you read
    `region` and `refreshing`.

### v0.6.0

Tagged 2026-12-01. A plugin can declare settings and add tags to the
head of each page.

- New: [hooks](#hooks). The `HeadContributor` interface adds tags to
  the head of every page the built-in site draws, with the
  `PageMeta`, `PageKind`, `HeadTag` and `Attr` types and the hook's
  name in `HeadTagsHook`.
- New: `PluginRoutesPrefix`, the address every plugin's routes answer
  under, before the plugin's id.
- New: the `ContentListener` interface hears each saved write that
  changes what visitors see, with the `ContentChange` type and the
  path a moved item left in its `PreviousPath`, the `ChangeKind` type,
  the kinds `Published`, `Unpublished`, `Trashed` and `Deleted`, and
  the hook's name in `ContentChangedHook`.
- New: `Settings` and `Deps.Settings` read the settings a plugin
  declares in its `plugin.json`, in seven types, with `Core` for the
  trusted proxies. See [settings](#settings).
- New: the admin's [Plugins screen](/guides/plugins/) lists every
  plugin with the `name`, `description` and `version` its
  `plugin.json` gives, and why one is paused. `description` is a new
  key, see [the manifest](/extending/write-a-plugin/#1-the-manifest).
- New: the frontend SDK passes on `Collapsible` from `@wordpress/ui`,
  a part of a screen that a button opens and closes. See
  [admin screens for plugins](#admin-screens-for-plugins).
- New: the frontend SDK passes on `Fieldset` from `@wordpress/ui`,
  a named group of controls. See
  [admin screens for plugins](#admin-screens-for-plugins).
- `Deps.Getenv`, `Deps.Env` and the `Env` type are gone, a breaking
  change.
- `make generate` rejects a `plugin.json` that spells a key in
  another case, such as `Version` for `version`, holds one key twice,
  or holds text that is not valid UTF-8, a breaking change.

**To move:**

1. Declare each setting under `settings` in `plugin.json`, a secret
   with no default.
2. Read it with `deps.Settings`, such as
   `deps.Settings.Count("max_seats")` or
   `deps.Settings.Secret("api_key")`, where you read `deps.Env` or
   `deps.Getenv`.
3. Read `TRUSTED_PROXIES` with `deps.Settings.Core`, where you read
   `deps.Getenv`.
4. Check in your own `Register` a secret your plugin cannot run
   without, and answer an error naming its variable.
5. Rename the variables your operators set to
   `GOPHENBERG_PLUGIN_<ID>__<KEY>`.
6. If your plugin's id is `db`, `query`, `tx`, `start`, `hook`,
   `hook-save` or `hook-timed`, give it another one. These ids are now
   reserved, and `make generate` stops on them with
   `id "hook" is reserved`. Rename its folder under `plugins/` to
   match, and start the names of its commands and of the capabilities
   it declares with the new id.
7. Spell each key of your `plugin.json` in lower case, exactly as
   [the manifest](/extending/write-a-plugin/#1-the-manifest) lists
   it, and keep one of any key you wrote twice.

### v0.5.0

Tagged 2026-10-14. A plugin can show who wrote something.

- New: the `Accounts` field on `Deps`, an `AccountReader`. Its
  `People` method takes many account ids and an avatar size, and
  returns the public face of each account in one call. See
  [reading account names](#reading-account-names).
- New: the `Person` type, with `ID`, `Name`, `Role`, `Avatar` and
  `Disabled`, and never an email address.
- Nothing breaks for a plugin that names the fields of `Deps`.

### v0.4.0

Tagged 2026-10-12. A plugin can declare roles and capabilities.

- New: the `RoleProvider` interface. A plugin with a `Roles` method
  returning `[]sdk.RoleDeclaration` brings new roles, or adds
  capabilities to roles the site already has. See
  [roles and capabilities](#roles-and-capabilities).
- New: the `RoleDeclaration` type, a role's `Name` and the
  `Capabilities` it carries.
- A command's `Capability` can now name a capability your plugin
  declares, such as `notes.manage`. Before, only the core's
  capabilities worked.
- In the frontend SDK, which ships inside Gophenberg with no versions
  of its own, `can` takes the signed-in session instead of its role,
  and a nav row can name the `capability` it needs.
- Gophenberg built after this version opens the admin only for a role
  carrying `access_admin`. Before, every role entered it.

**To move:**

1. If a screen calls `can`, pass it the session, as in
   `can(session, 'hello.manage')`, where you passed `session.role`.
2. If a role your plugin declares should work in the admin, add
   `access_admin` to its `Capabilities`.

### v0.3.0

Tagged 2026-10-10. A command can name the flags every run must set.

- New: the `Needs` field on `sdk.Command`, the names of the flags
  every run must set. The command line refuses a run that leaves one
  out before `Run` starts. See
  [flags a run must set](#flags-a-run-must-set).
- Nothing breaks. A command that looks for a missing flag inside
  `Run` can name the flag in `Needs` and drop that check.

### v0.2.0

Tagged 2026-10-09. Each plugin gets a capped share of the site's
database.

- New: the `DB` field on `Deps`, the plugin's share of the site's one
  database pool. See [the database](#the-database).
- New types for it: `DB`, `Tx`, `Querier`, `Rows`, `Row`, and
  `Engine` with the values `Postgres` and `SQLite`. The site reports
  `Postgres` today.
- New: the `HostOnly` type, which the site embeds in the share it
  lends.
- Nothing breaks. `DatabaseURL` stays, so a plugin that opens its own
  connection keeps working. To use the share instead, keep `deps.DB`
  in `Register`, use it from `Start` on, and stop opening a pool of
  your own.

### v0.1.0

Tagged 2026-10-08. The SDK becomes a Go module of its own.

Before this version, the `sdk` package lived inside the Gophenberg
module, and its last release there was Gophenberg v0.18.2, which
holds the same package as v0.18.1. The import path stays
`github.com/gopherium/gophenberg/sdk`, so your `import` lines do not
change. What changes is the module your plugin requires, and the SDK
now names only its own types and the standard library's. Compared
with Gophenberg v0.18.2:

- The SDK is the module `github.com/gopherium/gophenberg/sdk`. Its
  versions come from tags such as `sdk/v0.1.0`.
- `Item.ID` and `Session.ID` are an `sdk.ID`, no longer a `uuid.UUID`
  from `github.com/google/uuid`. `NewSession` takes an `sdk.ID` too.
  Text and JSON show the same 36 characters as before, and reading
  one from text accepts only that form.
- `Plugin`, `Migrator`, `RouteProvider`, `PublicPathProvider`,
  `Command`, `Call`, `CommandProvider` and `Env` are the SDK's own
  types now, no longer other names for pluginkit's and gonsole's. The
  lifecycle interfaces keep their methods, so a plugin that implements
  them needs no change.
- `Call` loses `Env`, `Describe`, `DatabaseURL()` and `Plugins()`.
  `Command` loses `Migrates`.
- `Env.Duration` and `Env.Count` take no bounds any more, and
  `Env.Timeouts` is gone. `Env.Counts` is new.
- `Misuse` is a function now, and `ErrMisused` is new, so
  `errors.Is(err, sdk.ErrMisused)` spots a misused command line.
- New: the `Description` field on `TypeDeclaration`.

**To move:**

1. Swap the module your plugin requires:

   ```sh
   go mod edit -droprequire=github.com/gopherium/gophenberg
   go get github.com/gopherium/gophenberg/sdk@v0.1.0
   go mod tidy
   ```

   Keep no requirement on Gophenberg v0.18.2 or earlier. Each of those
   releases holds the `sdk` package too, so Go stops the build with
   `ambiguous import`.
2. Where you still need a `uuid.UUID`, convert it. Both are sixteen
   bytes, so `uuid.UUID(item.ID)` and `sdk.ID(someUUID)` work.
3. A command reads its settings and the database address from the
   `Deps` it kept at `Register`, `deps.Env` and `deps.DatabaseURL`,
   not from the `Call`.
4. Drop `Migrates` from your commands. Check a limit such as a highest
   count yourself, after `Env` reads the value.
5. Compare with `sdk.ErrMisused` where you compared with
   `gonsole.ErrMisused`.
