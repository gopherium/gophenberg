---
title: Site settings
description: The page size and the picture quality the whole site follows.
---

Two settings decide how the site serves what you publish. Both live
on the **Settings** screen, which only a role carrying
`manage_settings` reaches, such as admin. **Posts per page** sits in
the **Reading** card and **Picture quality** in the **Media** card.

## Posts per page

**Posts per page** is how many items a public listing carries. It
counts for the front page, for every archive, for the listings the
[content API](/reference/content-api/) answers, and for the items a
**Linked from** field lists. It starts at 20 and takes a whole
number from 1 to 100. The box turns any other number into one it
takes, see [saving the settings](#saving-the-settings).

This is the site's default rather than the last word. A theme that
names its own page size uses that instead, and a program reading
the content API can ask for a different number on the request, up
to the same 100.

Two lists do not follow it. The list of posts you work in inside
the admin pages by its own **Items per page** menu under **View
options**, which offers the sizes whoever runs the server allows,
see [the admin lists](/self-hosting/configuration/#the-admin-lists).
The [RSS feed](/reference/rss-feed/) carries its own number, which is
one of [the feed's settings](/guides/plugins/#the-settings-of-a-plugin).

## Picture quality

**Picture quality** is how carefully the smaller copies of a
picture are saved. It starts at 82 and takes a whole number from 1
to 100. A lower number makes lighter files that look rougher, and a
higher number makes heavier files that look better.

It reaches only the copies written as JPEG, and only pictures
uploaded after you change it. A picture sent as PNG or as a still
GIF gets PNG copies, which ignore the number entirely, and an
animated GIF is stored as it arrived with no copies at all. Copies
already on disk
stay as they were, so lowering the number to save room frees
nothing until new pictures arrive. A JPEG that arrives sideways
gains an upright copy saved at the quality you chose, which
[media](/guides/media/) explains.

## Saving the settings

**Save changes** at the top of the screen stays off until a box holds
something other than the number the site stores. Press it to save
both boxes. The boxes stay open to edits while the save runs, and a
message says *Settings saved.* once it worked.

Each box takes whole numbers from 1 to 100. When you leave a box or
save, it turns any other number into the nearest one it takes. So 500
turns into 100, 0 into 1 and 2.5 into 3, and the save sends the number
the box then shows. An emptied box stays empty, and *Type a whole
number.* shows under it once you leave it. When you save, the focus
moves to that box and nothing is sent.

When the server rejects the number still in a box, the reason shows
under that box. Any other failed save shows in a notice above the
cards, which says *Your changes couldn’t be saved.* and why. **Try
again** in the notice sends the save once more, and the notice goes
once the boxes hold what the site stores again.

Leaving the screen while a box holds a change not saved asks first.
Leaving while a save runs waits for the save to end, then asks only
if a box still holds a change not saved.

## When a change reaches readers

The admin shows the new number as soon as you save it. Readers may
wait a little longer.

Gophenberg tells a shared cache it may hold a content API answer
for a minute, and may serve that old answer for five minutes more
while it fetches a fresh one. Both windows are
[configurable](/self-hosting/configuration/). A theme reads the
site through that API, so a theme's listings can lag by that much.

The pages Gophenberg renders itself carry no caching instruction at
all, so whatever you put in front of them follows its own rules.

## The language the site answers in

That one is not here. It sits on the Language screen, under **The
site default**.
