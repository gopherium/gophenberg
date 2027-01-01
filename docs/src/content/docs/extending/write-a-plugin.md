---
title: Write a plugin
description: A backend plugin from empty directory to compiled in, with the RSS feed as the model.
---

A Gophenberg plugin is a Go package compiled into the binary, with
its own route namespace, its own database tables if it wants them,
and a read view of published posts. The built-in RSS feed in
`plugins/feed` is the reference to keep open.

This page adds a plugin to a clone of Gophenberg. A plugin can also
live in a folder of its own, with no clone. Its files are the same,
only its `backend` is the path of its own Go module.
`gophenberg plugin:create` writes them for you.
[Run a plugin](/extending/run-a-plugin/) shows how, and takes the place
of step 3. [Test a plugin](/extending/test-a-plugin/) takes that of
step 4.

## 1. The manifest

A plugin is a directory under `plugins/` with a `plugin.json`:

```json
{
  "id": "hello",
  "name": "Hello",
  "backend": "github.com/gopherium/gophenberg/plugins/hello"
}
```

| Field | Rules |
| --- | --- |
| `id` | Required. Lowercase letters, digits, and hyphens, starting with a letter. Must equal the directory name and what the plugin's `ID()` returns. The id of a plugin with settings or [migration files](/extending/plugin-tables/#the-manifest-and-the-method) must not hold two hyphens in a row or end with one. With migration files it takes at most 38 bytes |
| `name` | Required. The human readable name |
| `description` | One short sentence saying what the plugin does, such as `Serves your published posts as an RSS feed.` The [Plugins screen](/guides/plugins/) shows it on one line, so keep it short |
| `version` | The plugin's version as text, such as `0.0.1`. The Plugins screen shows it as written |
| `backend` | The Go import path of the plugin package |
| `frontend` | The package name of an admin screen, if any |
| `engines` | The databases the plugin runs on, `postgres`, `sqlite` or both. Required for a plugin with [migration files](/extending/plugin-tables/). `serve` pauses a plugin whose list leaves out the site's database |
| `hooks` | The [hooks](/extending/the-plugin-sdk/#hooks) the plugin joins, each listed once. A hook of the site needs its method. A plugin with that method must list the hook. Any other name needs no method, but a compiled plugin must define it. `serve` pauses a plugin whose list breaks these rules |
| `defines` | The [hooks](/extending/the-plugin-sdk/#define-a-hook) the plugin offers to other plugins. Each one is a name, such as `shop.order-placed`, or an object whose `hook` holds the name. `make generate` stops on an entry with no name |
| `settings` | The [settings](/extending/the-plugin-sdk/#settings) the plugin reads. Each has a `key`, a `type` and, for most types, a `default` written as text. A `count` may add `min` and `max`, and a `choice` lists its `options`. The [settings page](/guides/plugins/#the-settings-of-a-plugin) of the plugin shows `label` as the setting's name and `help` under its box. A line about the variable takes the place of `help` for a `secret` and for a setting its variable sets. End `help` with a full stop, since another sentence can follow it. A setting with no `label` shows its key. `serve` pauses a plugin whose settings break the rules |

At least one of `backend` and `frontend` is required.

For a plugin that ships inside Gophenberg, the `name`, the
`description` and each setting's `label` and `help` reach the
translators. Run `make pot` after you change one, as
[Add a translatable string](/contributing/add-a-translatable-string/#what-the-gates-check)
says.

Spell each key exactly as listed here, in lower case, and only once,
or `make generate` stops with an error such as:

```text
pluginwire: plugins/hello/plugin.json: the key "Version" must be spelled "version"
```

A plugin that reads settings lists them under `settings`. The feed
lists its two, after its description and its version:

```json
{
  "id": "feed",
  "name": "Feed",
  "description": "Serves your published posts as an RSS feed.",
  "version": "0.0.1",
  "backend": "github.com/gopherium/gophenberg/plugins/feed",
  "hooks": ["public.head-tags"],
  "settings": [
    { "key": "title", "type": "text", "default": "Gophenberg", "label": "Feed title", "help": "The channel title feed readers display." },
    { "key": "items", "type": "count", "default": "20", "min": 1, "label": "Posts in the feed", "help": "How many posts the feed carries." }
  ]
}
```

The site reads `title` from `GOPHENBERG_PLUGIN_FEED__TITLE` and
`items` from `GOPHENBERG_PLUGIN_FEED__ITEMS`. When a variable is
unset, the site takes the value saved in the admin, or the default
when nobody saved one.

A few ids are refused because they would clash with names in the
generated wiring, such as a Go keyword, `err` or `plugins`. The
[pluginkit docs](https://docs.gopherium.org/plugins/wiring-and-manifests/#ids-the-generator-refuses)
list them all. The id also names the plugin's commands, so
`help`, `list`, `version`, `check`, `serve`, `migrate`, `seed`,
`account`, `about`, `update`, `server`, `database`, `plugin`,
`theme`, `setup`, `build`, `health` and `dev` are rejected too. The
command line keeps those words for itself.

The ids `db`, `query`, `tx`, `start`, `hook`, `hook-save`,
`hook-timed` and `migration` are rejected as well. A plugin under
one of them would read its settings one underscore away from one of
the core's `GOPHENBERG_PLUGIN_` settings. A plugin `hook` with the
setting `budget` would read `GOPHENBERG_PLUGIN_HOOK__BUDGET`, beside
the core's `GOPHENBERG_PLUGIN_HOOK_BUDGET`, so one typo in `.env`
would set the wrong one.

## 2. The package

The entry point is `Register(deps sdk.Deps) (sdk.Plugin, error)`,
receiving the [SDK's Deps](/extending/the-plugin-sdk/). A minimal
plugin serving one route:

```go
package hello

import (
	"context"
	"net/http"

	"github.com/gopherium/gophenberg/sdk"
)

type Plugin struct{}

// Register builds the plugin from its dependencies.
func Register(deps sdk.Deps) (sdk.Plugin, error) {
	return &Plugin{}, nil
}

// ID names the plugin.
func (p *Plugin) ID() string { return "hello" }

// Start begins serving.
func (p *Plugin) Start(ctx context.Context) error { return nil }

// Stop ends serving.
func (p *Plugin) Stop(ctx context.Context) error { return nil }

// Routes serves the plugin's namespace.
func (p *Plugin) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/greeting", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello"))
	})
	return mux
}
```

`Register` checks settings and builds the plugin, nothing more.
Commands such as `list` and `check` register every plugin and stop
it again without starting it, so open connections in `Start`, and
make `Stop` work when `Start` never ran.

## 3. Wire it in

```sh
make generate
```

This regenerates the wiring from every manifest, and the next
build compiles your plugin in. There is no list to edit by hand.
Then `gophenberg check` registers your plugin and checks its
settings and command names without touching the database.

## 4. Test it

The conformance kit checks your plugin against the rules the site
holds every plugin to, migration files aside, see
[keep data in a plugin's own tables](/extending/plugin-tables/#when-the-site-pauses-a-plugin).
Add a test file beside the plugin:

```go
package hello_test

import (
	"testing"

	"github.com/gopherium/gophenberg/plugins/hello"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

func TestTheHelloPluginKeepsThePluginRules(t *testing.T) {
	sdktest.Check(t, ".", hello.Register)
}
```

```sh
go test ./plugins/hello/
```

`Check` runs every rule first, then reports each one as a subtest
named after it. A failure names the rule, says what is wrong and how
to fix it, and links the rule's part of
[Test a plugin](/extending/test-a-plugin/). That page also shows the
fakes the kit lends your other tests.

## What the host gives you

- **Routes** mount at `/api/plugins/hello`, prefix stripped, and
  require a login by default. A successful answer on those routes
  is marked `private, no-store`. A failed one, a refused login
  included, is marked `no-store`. Either way no cache keeps it,
  whatever header your plugin sets. Public paths keep your own
  header. `serve` asks for your routes before `Start` runs, so
  `Routes` must build its handler without anything `Start` opens.
  A panic in a route answers the site's internal error, status 500
  with the code `internal`, and `serve` logs your plugin's name with
  the stack.
- **Public paths**: declare `PublicPaths() []string` and those
  exact paths answer without a session, for every method. Exact
  match, never a prefix. This is how the feed serves
  `/api/plugins/feed/rss.xml` publicly. A write a browser sends
  from a page on another site is refused before it reaches you,
  with the code `request_cross_origin`. When the site names its
  public address, so is any write sent to another address, a
  webhook included. A read never is, so a public path must not
  change anything on a GET.
- **Migrations**: ship numbered SQL files in a `migrations` folder
  and hand them over from `Migrations() fs.FS`. The site runs each
  new file once before your plugin starts, and on
  `gophenberg migrate` and `gophenberg seed -yes`. A plugin with a
  `Migrate(ctx) error` method of its own is paused.
  [Keep data in a plugin's own tables](/extending/plugin-tables/)
  shows how.
- **Configuration** arrives through `deps.Settings`, which reads the
  settings the plugin lists in its `plugin.json`. The feed keeps it
  and reads `Text("title")` and `Count("items")` on each request, so
  a change saved in the admin shows in the next answer. The
  [plugin SDK](/extending/the-plugin-sdk/#settings) page lists the
  seven types and the rules.
- **Commands**: implement `Commands() []sdk.Command` and the
  `gophenberg` command line offers them as `hello:<command>`. The
  [plugin SDK](/extending/the-plugin-sdk/#commands) page shows one.
- **Content declarations**: implement `DeclareTypes` and the
  content types, field groups and fields your plugin needs exist
  on every site it is compiled into. The
  [plugin SDK](/extending/the-plugin-sdk/) page shows one.

## One honest boundary

Compiling a plugin in is a trust decision. The SDK is a clean
interface, not a sandbox: `deps.DB` reaches the same database the core
uses. Review what you compile in.
