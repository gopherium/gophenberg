---
title: Licensing
description: Apache-2.0 source, GPL-conveyed bundles, and what that means for your themes and plugins.
---

Gophenberg's licensing has two layers, and the distinction is the
whole page.

## The source is Apache-2.0

The repository is Apache-2.0, and hand-written source files carry
an SPDX header saying so. That covers the Go backend, the admin
frontend sources, the plugin SDK, and the theme kit. Generated
files, such as the database access layer, are unmarked but sit
under the same license. Copyright is held by Manuel "SirLouen"
Camargo.

## Built bundles are conveyed under the GPL

The admin frontend and the theme kit build on WordPress packages,
such as the Gutenberg editor, which are licensed GPL-2.0-or-later.
A built artifact that bundles them combines Apache-2.0 code with
GPL code. The compiled admin is one, and it is in the container
image, in each release archive and in each
[store](/self-hosting/install/#check-a-download). A built theme is
another.

The combination is lawful because GPL-2.0-or-later allows applying
GPL-3.0, and Apache-2.0 is compatible with GPL-3.0. The practical
consequence: **built bundles are conveyed under GPLv3 terms**,
while every original source file stays Apache-2.0.

## The license texts in a release

A release holds code of other projects too: Go itself, the Go
libraries the server uses and the npm packages in the admin. Most of
their licenses ask the same of everyone who passes the code on, which
is to pass the license text on with it.

So each release archive and each store has a folder `LICENSES` with
the texts. In the container image the folder is
`/usr/share/doc/gophenberg/LICENSES`.

| File | What it holds |
| --- | --- |
| `GPL-3.0.txt` | The GNU General Public License, for the built admin |
| `Go-LICENSE.txt`, `Go-PATENTS.txt` | The license of Go and its patent grant |
| `Go-libraries.txt` | The license text of each Go library in the program |
| `npm-packages.txt` | The license text of each npm package in the admin, and the copyright notices in its files |

Every site also serves the last one at `/admin/licenses.txt`, because a
browser downloads the admin.

If you build Gophenberg yourself and pass it on, the texts go with it.
`make release-archives` and `docker build` add them for you. Both stop
at a library without a license text and name it.

## What this means for your code

- **A plugin's Go code** is written against the Apache-2.0 SDK
  and compiled with permissively licensed code. You choose the
  license of the code you write. The files that
  [`plugin:create`](/self-hosting/commands/#plugincreate) writes for
  you are Apache-2.0, and you can publish them without our copyright
  notice. If your plugin also ships an admin screen, that built
  frontend bundles the same WordPress packages the admin does, so the
  same GPL conveyance applies to that artifact.
- **A theme's source** is yours to license as you wish. Its built
  artifact bundles the GPL block parser, so distributing the
  artifact carries GPL obligations. Distributing the source does
  not.
- **Your content** is yours. Nothing about the software's license
  touches what you write with it.

This page describes the mechanics, not legal advice for your
situation.
