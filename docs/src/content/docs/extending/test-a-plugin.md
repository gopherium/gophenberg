---
title: Test a plugin
description: Check a plugin against the rules the site holds every plugin to, from the plugin's own tests, with fakes of the parts only the site builds.
---

The conformance kit checks your plugin against the rules the site
holds every plugin to, from your plugin's own tests. One call runs
every rule and names each one your plugin breaks, with what is wrong
and how to fix it. The kit also lends your other tests the parts only
the site builds: the settings, a content reader, an account reader
and a database share.

The kit needs no database and no server, so it runs wherever
`go test` runs.

## Get the kit

The kit is the Go module `github.com/gopherium/gophenberg/sdk/sdktest`.
A plugin kept in its own repository takes it and the SDK from the
same commit of `main`:

```sh
go get github.com/gopherium/gophenberg/sdk@main
go get github.com/gopherium/gophenberg/sdk/sdktest@main
```

The kit has no version of its own yet, and it needs parts of the SDK
that came after the SDK's last version, see
[Unreleased](/extending/the-plugin-sdk/#unreleased). A plugin under
`plugins/` in Gophenberg itself has the kit already.

Import the kit from your `_test.go` files only. Your plugin's own code
never needs it.

## Check the rules

Write one test in your plugin's folder:

```go
package events_test

import (
	"testing"

	"github.com/gopherium/gophenberg/sdk/sdktest"

	"example.com/events"
)

func TestTheEventsPluginKeepsThePluginRules(t *testing.T) {
	sdktest.Check(t, ".", events.Register)
}
```

`Check` takes the folder that holds your `plugin.json` and your Go
files, and your plugin's `Register` function. `go test` runs a test in
the folder of its package, so `"."` is your plugin's folder.

`Check` reads `plugin.json` and your Go files first. Then it registers
your plugin over the kit's fakes, starts it and stops it the way the
site does, and calls each hook method it lists once. Each check
registers a new plugin over new fakes, so one broken rule does not
hide another.

Like the site, `Check` lends each setting the value its variable
`GOPHENBERG_PLUGIN_<ID>__<KEY>` holds in the environment `go test`
runs in, and its default while the variable is unset or empty. A
value the setting rejects is the error `Register` answers, as on the
site. Set a variable for one test with `t.Setenv` before `Check`:

```go
func TestTheEventsPluginKeepsThePluginRules(t *testing.T) {
	t.Setenv("GOPHENBERG_PLUGIN_EVENTS__MAIL_KEY", "a-test-key")
	sdktest.Check(t, ".", events.Register)
}
```

Each rule runs as a subtest named after it, sixteen in all, in the
order of [the rules](#the-rules) below. Name a rule after a slash to
see its findings alone:

```sh
go test -run 'TestTheEventsPluginKeepsThePluginRules/hooks-listed' .
```

When `plugin.json` breaks the rule `manifest`, `reserved-id` or
`settings`, the site never runs the plugin, so the kit does not
either. Fix those first, and the rules that run your plugin report on
the next run.

`sdktest.Findings(dir, register)` runs the same rules and returns a
list of `sdktest.Finding`, each with its `Rule`, its `Problem` and its
`Fix`, without failing a test. Use it when a test wants to read the
findings itself. A finding's `String` gives the three lines `Check`
prints.

## What a failure looks like

A finding fails the subtest of its rule with three lines: what is
wrong, how to fix it, and the address of the rule's part on this page.
Here the events plugin lists `content.changed` but has no method for
it, and reads `max_seat` where its `plugin.json` declares `max_seats`:

```text
--- FAIL: TestTheEventsPluginKeepsThePluginRules (0.00s)
    --- FAIL: TestTheEventsPluginKeepsThePluginRules/hooks-listed (0.00s)
        check.go:24: events lists content.changed but has no ContentChanged method
            Fix: List under hooks in plugin.json each hook the plugin has a method for, once, by the name the site gives it.
            Rule: https://docs.gophenberg.org/extending/test-a-plugin/#hooks-listed
    --- FAIL: TestTheEventsPluginKeepsThePluginRules/settings-reads (0.00s)
        check.go:24: events read max_seat, a key its plugin.json does not declare
            Fix: Read only the keys plugin.json declares under settings, each with the method for its type, and only the core settings the site lends to plugins.
            Rule: https://docs.gophenberg.org/extending/test-a-plugin/#settings-reads
```

## The fakes

The settings reader, the account reader and the database share are
sealed, so only the site implements them. A fake of your own has to
embed `sdk.HostOnly`, and it stops compiling when the SDK gains a
method. Take the kit's fakes instead. They answer the way the site's
parts answer, and they change with the SDK.

`sdktest.Deps(t, ".")` returns the dependencies the kit lends, each
one open, as the site's are from `Start` on:

| Field | What the kit lends |
| --- | --- |
| `Settings` | The settings your `plugin.json` declares, at their defaults, see [the settings reader](#the-settings-reader) |
| `Content` | A content reader holding no items, see [the content reader](#the-content-reader) |
| `Accounts` | An account reader holding nobody, see [the account reader](#the-account-reader) |
| `DB` | A database share on PostgreSQL, see [the database share](#the-database-share) |
| `DatabaseURL` | A PostgreSQL address no database answers at. A plugin that tries to connect waits until its own deadline |

Swap in the fake your test sets up, then register your plugin:

```go
deps := sdktest.Deps(t, ".")
deps.Content = sdktest.NewContent(springFair)
plugin, err := events.Register(deps)
```

### The settings reader

`sdktest.NewSettings(t, ".")` reads `plugin.json` and returns the
settings it declares, at their defaults. It checks them with the code
the site runs, and stops the test at once when the site would reject
them. It reads no variable from the environment. `Set` changes one
setting, with the value written as its variable would hold it:

```go
settings := sdktest.NewSettings(t, ".")
settings.Set("max_seats", "2")
deps := sdktest.Deps(t, ".")
deps.Settings = settings
```

`Set` fails the test when `plugin.json` declares no such key, or when
the setting rejects the value, with the reason the site gives:

```text
Set("max_seats"): GOPHENBERG_PLUGIN_EVENTS__MAX_SEATS: must be a whole number, got "banana"
```

`SetCore` sets one of the core settings the site lends to plugins,
only `TRUSTED_PROXIES` today, and fails the test for any other name.

A misread fails the test at the line that made it, under the rule
[`settings-reads`](#settings-reads), and answers the zero value, as
the site does. A misread is a read of a key `plugin.json` does not
declare, a read with the reader of another type, such as `Text` on a
count, or a read of a core setting the site does not lend. Each
misread fails the test once:

```text
--- FAIL: TestUpcomingShowsTheSeatsLeft (0.00s)
    events.go:52: events read max_seats, a count setting, with Text
        Fix: Read only the keys plugin.json declares under settings, each with the method for its type, and only the core settings the site lends to plugins.
        Rule: https://docs.gophenberg.org/extending/test-a-plugin/#settings-reads
```

### The content reader

`sdktest.NewContent` holds the items you give it. `ListPublished`
answers the items of the type asked, newest `PublishedAt` first, and
at most as many as the limit asks. `Requests` returns each call so
far, in order, as a `sdktest.ContentRequest` with its `Type` and its
`Limit`:

```go
content := sdktest.NewContent(sdk.Item{Type: "event", Title: "Spring fair", PublishedAt: springDay})
deps.Content = content
```

Once your plugin has served a page, check what it asked for:

```go
want := []sdktest.ContentRequest{{Type: "event", Limit: 4}}
if got := content.Requests(); !slices.Equal(got, want) {
	t.Errorf("requests = %v, want %v", got, want)
}
```

`FailReads(err)` makes every later read answer `err`, so a test can
check what your plugin does when the site cannot read.
`FailReads(nil)` lets reads answer the items again. A read that fails
still shows in `Requests`.

Each read answers `Fields` as the site serves them, through JSON. So a
number comes back as a `float64`, a list as a `[]any` and an object as
a `map[string]any`, whatever types you gave `NewContent`. Each read
builds the fields again, as the site does, so a change your plugin
makes to an item it read does not reach the next read. `NewContent`
keeps the fields as JSON, so a change to an item after you pass it
changes nothing. When JSON cannot hold a field value, such as a
channel or a function, each read that includes that item answers an
error, as the site's reader does.

The content reader is not sealed, so a reader of your own works as
well.

### The account reader

`sdktest.NewAccounts` holds the people you give it. `People` answers
the ones among the ids asked, keyed by id, and leaves out an id it
does not hold, as the site leaves out an account it does not hold. It
rejects an avatar size outside 1 to 2048 pixels, as the site does.
Each person's `Avatar` is what you gave it.

```go
host := sdk.Person{ID: hostID, Name: "Maria Perez", Role: "editor"}
deps.Accounts = sdktest.NewAccounts(host)
```

### The database share

`sdktest.NewDB(sdk.Postgres)` returns a share that runs nothing. It
keeps the text of each statement it is handed and answers as a
database with no rows:

- `Exec` answers no rows affected.
- `Query` answers no rows.
- `QueryRow` answers a row whose `Scan` returns `sql.ErrNoRows`.
- `Begin` answers a transaction that answers the same way. Its
  statements join the share's. `Commit` and `Rollback` return nil.
- `Engine` names the engine you gave `NewDB`.

`Statements` returns each statement so far, in order, so a test checks
that your plugin sends the ones it means to:

```go
db := sdktest.NewDB(sdk.Postgres)
deps := sdktest.Deps(t, ".")
deps.DB = db
```

Once your plugin has taken a reservation:

```go
if got := db.Statements(); len(got) != 1 {
	t.Errorf("statements = %q, want the one reservation", got)
}
```

`sdktest.NewDB(sdk.SQLite)` rejects every statement and every `Begin`
with the error the site's share gives on a SQLite database today:

```text
the plugin database share is closed while GOPHENBERG_DATABASE_URL names a SQLite database
```

It still keeps each statement. So a test of your plugin on SQLite
passes only when your plugin copes with a closed share, as it must on
the site, see [the database](/extending/the-plugin-sdk/#the-database).

## The kit's settings

The kit reads three settings from the environment `go test` runs in.
Each is a Go duration, such as `500ms` or `2s`:

| Setting | Default | What it sets |
| --- | --- | --- |
| `GOPHENBERG_SDKTEST_STEP_BUDGET` | `1s` | The longest one call of your plugin may take in the kit: `Register`, `Start`, `Stop`, `Routes`, `PublicPaths` or a hook method |
| `GOPHENBERG_SDKTEST_HOOK_BUDGET` | `2ms` | How long one hook call may take before `Benchmark` logs it. The site's `GOPHENBERG_PLUGIN_HOOK_BUDGET` has the same default |
| `GOPHENBERG_SDKTEST_GOROUTINE_WAIT` | `1s` | How long the kit waits, after `Start` returns, for the goroutines `Start` launched to end |

Give a slow CI runner more time:

```sh
GOPHENBERG_SDKTEST_STEP_BUDGET=3s go test ./...
```

A value that is not a duration above zero is a finding under
[`kit-settings`](#kit-settings), and the kit runs on the default.

## Time the hooks

```go
func BenchmarkTheEventsHooks(b *testing.B) {
	sdktest.Benchmark(b, ".", events.Register)
}
```

`go test -bench .` registers and starts your plugin, then runs one
sub-benchmark for each hook method it lists, named after the method.
Each method gets the page or the change that
[`hook-calls`](#hook-calls) passes it, and a context that ends at
`GOPHENBERG_SDKTEST_HOOK_BUDGET`, as the site's hook calls do. When
the slowest call of a method takes longer than the hook budget, the
benchmark logs it:

```text
BenchmarkTheEventsHooks/HeadTags-8   	     456	   2618304 ns/op
--- BENCH: BenchmarkTheEventsHooks/HeadTags-8
    benchmark.go:100: HeadTags took 4.1ms on a plain page at its slowest, over the hook budget of 2ms that GOPHENBERG_SDKTEST_HOOK_BUDGET sets
```

A call that does not return within `GOPHENBERG_SDKTEST_STEP_BUDGET`
ends the timing of its method, so `Benchmark` never hangs. The
benchmark logs the call and skips the rest of that sub-benchmark.
After the last sub-benchmark, the kit stops your plugin. It logs a
`Stop` that panics, answers an error or does not return within the
step budget. It logs nothing when `Stop` returns nil. `go test` prints
these lines only with `-v`:

```text
BenchmarkTheEventsHooks/HeadTags
    benchmark.go:96: HeadTags did not return within 1s on a plain page
--- SKIP: BenchmarkTheEventsHooks/HeadTags
    benchmark.go:180: Stop panicked: boom
```

The other two lines `Stop` can give read
`Stop answered the error: no database` and
`Stop did not return within 1s`.

`Benchmark` never fails, since a laptop and a CI runner run at
different speeds. It logs a panic of a hook method once and goes on
timing. It skips, and times nothing, when `plugin.json` breaks the
rule `manifest`, `reserved-id` or `settings`, or when `Register` or
`Start` fails. `Check` says why.

## The rules

Each part below is one rule. It says what breaks the rule, shows the
problem as the kit prints it, and says how to fix it.

### `manifest`

The site cannot read `plugin.json`. The kit reads it with the code
`make generate` runs for a plugin under `plugins/`. A missing file, a
key spelled in another case or written twice, text that is not valid
UTF-8, an id of the wrong shape, no `name`, neither `backend` nor
`frontend`, or a list of the wrong shape breaks this rule:

```text
plugin.json: the key "Name" must be spelled "name"
plugin.json: hooks[0]: must not be empty
```

The kit does not check that the folder's name is the id, since a
plugin kept in its own repository needs no such folder.
`make generate` checks it for a plugin under `plugins/`.

To fix it, correct `plugin.json` where the problem points.
[The manifest](/extending/write-a-plugin/#1-the-manifest) lists each
key and its rules.

### `reserved-id`

The plugin's id is one the site keeps for itself, or one the generated
wiring cannot name. The site keeps `help`, `list`, `version`, `check`,
`serve`, `migrate`, `seed`, `account`, `about`, `core`, `update`,
`server`, `plugin`, `theme`, `setup`, `build`, `health`, `db`,
`query`, `tx`, `start`, `hook`, `hook-save` and `hook-timed`. For a
plugin with a `backend`, the Go wiring cannot take a Go keyword or one
of its own names, such as `fmt`, `err` or `plugins`. For a plugin with
a `frontend`, the TypeScript wiring cannot take a word such as
`class`.

```text
id "core" is reserved
id "fmt" collides with the generated Go wiring
```

To fix it, give the plugin another id, in `plugin.json` and in its
`ID` method. For a plugin under `plugins/`, rename its folder to
match.

### `settings`

A setting under `settings` in `plugin.json` breaks a rule the site
checks at start. A key is lowercase words joined by one underscore,
and it must not start with `job_` or `db_`. Each key is declared
once, each type is one of the seven, and each default suits its type:

```text
settings[1] job_items: a key must not start with job_ or db_
```

To fix it, correct the setting the problem names by its place in the
list and its key. [Settings](/extending/the-plugin-sdk/#settings) on
the SDK page lists every rule.

### `host-only`

A Go file in your plugin's folder that is not a `_test.go` file refers
to `sdk.HostOnly`. The kit finds it through the name `sdk`, through
another name the file imports the SDK under, and through a dot import:

```text
fake.go:9 refers to sdk.HostOnly
```

The kit looks at what each name in the file refers to. A name your
own code declares hides the SDK's name. So a parameter, a variable or
a range variable named `sdk`, or a variable named `HostOnly` in a file
with the dot import, does not break this rule. The kit reads each file
alone, so it cannot always tell what a name refers to, such as a type
from another file or package. There, `HostOnly` after a name the file
imports the SDK under still counts, and so does `HostOnly` alone in a
file with the dot import.

`sdk.HostOnly` seals the settings reader, the account reader and the
database share, so only the site implements them. Your plugin reads
them and never builds one. A `_test.go` file is left alone, and so is
a file whose name starts with `_` or `.`, which `go build` leaves out
as well, such as an editor's lock file.

The kit reads only the folder you pass it, not the folders under it.
It cannot tell whether a Go file it cannot parse refers to
`sdk.HostOnly`, so such a file breaks this rule too:

```text
the kit cannot read broken.go as Go: broken.go:3:14: expected operand, found 'EOF'
```

To fix it, take the fakes your tests need from the kit, and keep
`sdk.HostOnly` out of every Go file that is not a `_test.go` file. For
a file the kit cannot read, make it Go the parser reads, or move what
is not Go out of the folder.

### `register`

`Register` answers an error, panics, answers no plugin, or answers a
plugin whose `ID` is not the `id` in `plugin.json`:

```text
Register answered the error: no database
Register panicked: boom
Register answered no plugin
Register answered a plugin that calls itself "news", not "events"
```

A secret, and a text or lines setting with no default, read empty
unless its variable is set, see [Check the rules](#check-the-rules).
So a `Register` that answers an error for an empty value breaks this
rule until the test sets the variable. A variable whose value the
setting rejects breaks it too, with the reason the site gives.

To fix it, return the plugin from `Register` with no error, and leave
work that can fail to `Start`. When the id differs, make `ID` return
the id in `plugin.json`.

While `Register` breaks this rule or
[`register-time`](#register-time), the kit has no plugin to run, so
the rules that start it find nothing.

### `register-time`

`Register` does not return within the step budget,
`GOPHENBERG_SDKTEST_STEP_BUDGET`, 1 second unless set. With the
setting at `200ms`:

```text
Register did not return within 200ms
```

The kit moves on to the other rules. Go cannot stop a running
function, so the stuck call goes on until the test binary ends.

To fix it, keep `Register` to building the plugin, and open
connections or read data in `Start`.

### `register-opens-nothing`

`Register` runs a statement on the database share, begins a
transaction on it, or reads the accounts. The site opens both only
once every plugin registered, so the kit keeps its fakes closed while
`Register` runs, and such a call answers an error:

```text
Register ran a statement on the database share before Start
Register read the accounts before Start
```

To fix it, keep `Register` to building the plugin. Keep `deps.DB` and
`deps.Accounts`, and run statements and read accounts from `Start` on.

### `routes-before-start`

`serve` asks a plugin for its routes before `Start` runs. The rule
breaks when, on a plugin that never started, `Routes` answers no
handler, or `Routes` or `PublicPaths` panics or does not return within
the step budget:

```text
Routes before Start answered no handler
PublicPaths before Start panicked: the paths are not ready
```

To fix it, build the handler and the paths in `Register`, so `Routes`
and `PublicPaths` answer whether or not `Start` ran.

### `stop-without-start`

Commands such as `list` and `check` register every plugin and stop it
again without starting it. The rule breaks when `Stop` on a plugin
that never started answers an error, panics or does not return within
the step budget:

```text
Stop before any Start answered the error: nothing to close
```

To fix it, let `Stop` release only what `Start` opened, and return nil
when `Start` never ran.

### `start-stop-again`

The kit starts, stops, starts and stops one plugin. The rule breaks at
the first of those four calls that answers an error, panics or does
not return within the step budget:

```text
the second Start answered the error: already started
```

To fix it, let `Start` open again what `Stop` released, and let each
call return by the time its context ends.

### `stop-twice`

A plugin may be stopped more than once. The kit starts a plugin and
stops it twice. The rule breaks when the second `Stop` answers an
error, panics or does not return within the step budget. A `Start` or
a first `Stop` that fails here is named under
[`start-stop-again`](#start-stop-again):

```text
the second of two Stops panicked: already closed
```

To fix it, let a second `Stop` find nothing left to release and return
nil.

### `hooks-listed`

The hooks under `hooks` in `plugin.json` differ from the plugin's hook
methods. The kit runs the check `serve` runs at the step `hooks`,
where it pauses the plugin. A listed hook with no method, a method
whose hook is not listed, a name listed twice, or a name no hook has
breaks this rule:

```text
feed lists public.head-tag, a hook neither the site nor a plugin defines
feed has a HeadTags method but does not list public.head-tags
feed lists public.head-tags twice
feed lists content.changed but has no ContentChanged method
```

The kit knows the hooks the site fires, but not the hooks other
plugins define.

To fix it, list under `hooks` each hook your plugin has a method for,
once, by the name the site gives it.
[Hooks](/extending/the-plugin-sdk/#hooks) on the SDK page names each
hook and its method.

### `hook-calls`

Once `Start` returns, the kit calls each hook method your plugin lists
once, while the context `Start` got is still open, as on the site.
`HeadTags` gets a plain page, the home listing of a site titled
Gophenberg. `ContentChanged` gets a plain change, a post published for
the first time. The rule breaks when a call panics or does not return
within the step budget:

```text
HeadTags panicked on a plain page: boom
HeadTags did not return within 1s on a plain page
```

An error from a hook method is no finding, since the site only logs
it, see
[a plugin whose hook fails](/self-hosting/configuration/#a-plugin-whose-hook-fails).

After the hook calls, the kit ends the context `Start` got and stops
the plugin. The other rules stop plugins that got no hook call, so
this `Stop` is the only one that runs after your hook methods. The
rule breaks when it answers an error, panics or does not return within
the step budget:

```text
Stop after the hook calls answered the error: cache not saved
Stop after the hook calls panicked: boom
Stop after the hook calls did not return within 1s
```

A plugin that lists no hook method gets no such finding, since the
kit called no hook method. Its `Stop` after `Start` is checked under
[`start-stop-again`](#start-stop-again).

To fix it, let each hook method answer any page or change the site
passes with no panic, and return by the time its context ends. Let
`Stop` release what `Start` and the hook methods opened, and return
nil by the time its context ends.

### `settings-reads`

Your plugin reads a key its `plugin.json` does not declare, reads a
setting with the reader of another type, or reads a core setting the
site does not lend:

```text
events read max_seats, a key its plugin.json does not declare
events read seats, a count setting, with Text
events read the core setting SITE_NAME, which the site does not lend to plugins
```

The kit catches a misread while it runs your plugin, and in your own
tests through [the settings reader](#the-settings-reader). The kit
serves no request, so a setting your plugin reads only inside a route
shows up only in a test that serves that route. The site answers such
a read with the zero value and logs an error.

To fix it, read only the keys `plugin.json` declares under `settings`,
each with the reader of its type, and only the core settings the site
lends. [Settings](/extending/the-plugin-sdk/#settings) on the SDK page
names the reader of each type.

### `no-standing-goroutines`

A goroutine `Start` launched still runs once the goroutine wait,
`GOPHENBERG_SDKTEST_GOROUTINE_WAIT`, has passed after `Start`
returned. The kit calls `Start` under a
[profiler label](https://pkg.go.dev/runtime/pprof#Do) of its own. Go
gives each new goroutine the labels of the goroutine that launched it,
so the label reaches every goroutine started from `Start`. The kit
counts each goroutine that still carries the label: one your code
launched, one a library launched for it, and one launched by a
goroutine that has already ended. A plugin checked at the same time
gets another label, so the kit never counts its goroutines here.

The context `Start` gets stays open until the kit stops the plugin, as
the site's stays open until the site shuts down, so a loop that runs
until that context ends counts. With the wait at `100ms`:

```text
events left 1 goroutine running 100ms after Start returned
```

Goroutines of the standard library count too. An HTTP client of your
own, with its own `Transport`, keeps each connection it reuses open
with two goroutines. So a `Start` that sends a request with it leaves
2 goroutines running. Call `CloseIdleConnections` on that client
before `Start` returns. Do not call it on `http.DefaultClient`, which
every plugin and the site share.

A database pool your plugin opens in `Start` counts the same way.
`sql.Open` keeps a goroutine that opens connections until the pool
closes, and `pgxpool` keeps one that checks the pool's connections. So
a plugin that opens a pool of its own from `deps.DatabaseURL` in
`Start` breaks this rule, even when `Stop` closes the pool. Keep
`deps.DB` in `Register` and use it from `Start` on instead. It is the
plugin's share of the site's one pool.

A site runs every plugin in one process, so a loop each plugin keeps
running adds up.

To fix it, let each goroutine `Start` launches end soon after `Start`
returns, and do your plugin's work inside its requests and its hook
methods.

### `kit-settings`

One of [the kit's settings](#the-kits-settings) is not a Go duration
above zero:

```text
GOPHENBERG_SDKTEST_STEP_BUDGET is "soon", not a duration above zero
```

The kit then runs on that setting's default, and `Benchmark` logs the
same finding.

To fix it, set the setting to a duration above zero, such as its
default, or leave it unset.
