# Notice board

A plugin for [Gophenberg](https://github.com/gopherium/gophenberg).
Every visitor can read its short notices. Administrators, editors and
authors write them.

This is where a new plugin starts. Change it into the plugin you want.

## Run it

You need Go and the `gophenberg` program. In this folder:

```sh
gophenberg dev
```

It builds a site with the plugin and runs it on your own computer. Save
a file, and the site starts again with the change.
[Run a plugin](https://docs.gophenberg.org/extending/run-a-plugin/) says
more.

Read the notices in a second terminal. There are none yet, so the
answer is `[]`:

```sh
curl http://localhost:8081/api/plugins/notice-board/notices
```

To write one, sign in as the demo editor first:

```sh
curl -c /tmp/gophenberg-cookies -H 'Content-Type: application/json' -d '{"email": "editor@example.com", "password": "password1234"}' http://localhost:8081/api/auth/login
curl -b /tmp/gophenberg-cookies -H 'Content-Type: application/json' -d '{"message": "The shop opens at nine"}' http://localhost:8081/api/plugins/notice-board/notices/new
```

The last line prints nothing when the notice is saved. Read the notices
again, and it is there. When the last line answers `no session`, run the
first one again. The notices are JSON for a theme or another program to
read. No page of the site shows them.

## Its files

| File | What it holds |
| --- | --- |
| `plugin.json` | The id, the name, the settings and the databases the plugin runs on |
| `plugin.go` | The code, which starts at `Register` |
| `plugin_test.go` | The tests |
| `migrations/shared` | The SQL that creates the table, on PostgreSQL and on SQLite |
| `go.mod` | The path of the Go module and what it needs |
| `LICENSE` | The text of Apache-2.0, the license of these files |

A site runs each SQL file once. While you try things out, change the
file and start with a new site: `gophenberg dev -reset`. After you
publish the plugin, leave the file as it is and add one with the next
number, such as `00002_add_author.sql`.
[Keep data in a plugin's own tables](https://docs.gophenberg.org/extending/plugin-tables/)
says more.

The plugin has one setting, how many notices one answer holds. To change
it, sign in to the admin at `http://localhost:8081/admin/` as
`admin@example.com`, with the same password, and open the **Plugins**
screen. Point at the row of this plugin and press **Settings**. Or put
the line `GOPHENBERG_PLUGIN_NOTICE_BOARD__SHOWN_NOTICES=1` into a file
called `.env` in this folder, and only the newest notice shows.

## Test it

```sh
go test ./...
```

The tests need no database and no site. One of them checks the plugin
against [the rules every plugin follows](https://docs.gophenberg.org/extending/test-a-plugin/).
If a folder above this one has a `go.work` file, run `go work use .`
here first.

`gophenberg dev` runs on SQLite, and most servers run on PostgreSQL. So
write SQL that both know.

## Before you publish it

1. The path of the module is
   `github.com/gopherium/gophenberg/internal/pluginstarter/noticeboard`.
   It must be the address of your repository without `https://` and, on
   GitHub, without `.git` at the end. If it is not, change it in
   `go.mod` and in `plugin.json`.
2. Say on this page what your plugin does.

## License

[Apache-2.0](LICENSE)
