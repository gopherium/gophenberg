---
title: Fields
description: Grouping typed fields and choosing which content they appear on, including relations between types.
---

A field is one extra piece of information every item of a type
carries. A car can have a price, a recipe a cooking time. This page
shows how to declare fields, place them, set them up, fill them in,
and connect one type to another.

Fields live in groups. Declare a Price field in a group placed on
Cars, and every car gets a Price box in the editor.

## Field groups

Open **Field Groups** in the admin menu.

Press **Add Field Group** and give it a name. A new group starts
placed on one content type, and its page opens once it is created.

A group can be set aside without deleting it. **Deactivate** stops
it appearing anywhere and leaves its fields and their stored values
untouched. **Activate** brings it back.

## Where a group appears

Press a group's title to open its page. Beside its fields, or under
them in a window with no room for both, such as on a phone, sit the
group's **Title**, an **Active** box and its **Location rules**, which
say which content it appears on. Press **Save changes** at the top of
the page to keep what you changed. It stays off until you change
something. With the title empty, pressing it saves nothing and shows
*Please enter a title.* under the **Title** box. Leaving the page with
changes not saved asks first. Leaving while a save runs waits for the
save to end, then asks only if something is still not saved.

When someone else saved the group after you opened it, the save stops
and says so. **Load saved version** brings in their version and keeps
your own changes on top. Where you both changed the same part, their
value stays and the page tells you.

A rule reads like *Content type is Posts*, and the content type is
the only source today.

Rules are arranged in sets. Every condition in a set has to be true
at once, so **Add condition** narrows a set, and any one set being
true is enough, so **Add rule set** widens it. The trash icon at the
end of a rule takes it away. A set left with no rule goes with it.

A group with no rules at all appears nowhere, and the list says
**Nowhere** beside it.

## Declaring a field

Press the group's title to open its page. Its fields are listed in a
table, one row per field, in three columns:

- **Label**, the name editors see. Press it to open the field, as
  [Editing a field](#editing-a-field) explains.
- **Kind**, the entry you picked when you added the field, so an
  Email field reads Email.
- **API name**, the key the field is stored under. A theme reads the
  field's value by this key, and so does the
  [content API](/reference/content-api/).

Where the table has less than 640 pixels of room, such as beside the
group's settings on a laptop or on a phone, each field shows as one
item instead, with its kind and API name under its label.

A group with no fields yet says so where the table would be.

To add a field, use **Add a field** under the table. Type a
**Label**, pick a **Kind** and press **Add field**. Gophenberg makes
the key from the label, so a field called Sold On is stored under
`sold-on`. Accented letters become plain ones, so Café Hours is
stored under `cafe-hours`.
The key and the entry you picked are fixed once the field
exists, so an Email field stays an email box. A new field starts
optional. Open it to set it up. When the key made from the label is
taken or cannot be made, the reason shows under the **Label** box
until you change the label. An add that gets no answer within the
site's [time limit](/self-hosting/configuration/#the-variables) fails,
and the label you typed stays in the box.

**Move** sits under a field's label, then badges such as
**Required**. At the end of each row, the up and down arrows move the
field one place, and the new order is stored at once. Once it is
stored, a screen reader says the fields order has been saved. The
trash icon beside them deletes the field, as
[Deleting a field](#deleting-a-field) explains.

Two fields cannot share a key on the same content. If another group
reaching the same items already holds that key, the save is refused
and says so.

A new content type can make two groups meet on a key. The first
group serves the field, the other is marked **Shadowed**, and
changing one group's rules parts them.

**Move** carries a field to another group, into a container of any
group, or out of one to a group's top. Between the tops of two groups
the values stay on the content both groups reach, and go from the
content the new group does not reach, unless another group still
serves the field there. Into or out of a container the values stored
at the old place are deleted from every item and revision. The dialog
says which before you confirm.

## The kinds

The picker offers twenty one entries. Twenty of them store eleven
kinds of value, so several entries share a kind.

| Stores | Pick |
| --- | --- |
| A line of text | Text, Text area, Email, Web address, Color |
| A number | Number, Range |
| A check | Yes or no |
| A day | Date |
| One of a list | Select, Radio group, Checkbox group, Button group |
| Items from the media library | Media, Gallery |
| An address on this site or away from it | Link |
| Links to items of another type | Relation |
| Fields of its own | Section |
| Rows of fields of its own | Repeater |
| Rows that each pick a shape | Flexible content |

**Email** and **Web address** are checked when you save, and a web
address has to start with `http://` or `https://`. **Color** stores
a hash and six digits, or eight when the one you pick is partly
see through, and offers a color control rather than a text box.
**Range** draws a slider. **Gallery** is a Media field holding
several items.

**Link** holds three things at once: the address, the words it is
read under, and whether it opens in a new tab. The address may be a
web address, an email one written as `mailto:someone@example.com`,
or a path on this site beginning with a slash. A path beginning
with two slashes, or with a slash and a backslash, is refused, since
a browser opens it on another site. Anything else is refused when
you save. The field is empty until you write an address, so a
required Link blocks publishing until it points somewhere.

There is no icon field, and a Media field holding an SVG does the
same job while keeping every icon in one library.

The twenty first entry, **Linked from**, stores nothing of its own.
It reads a relation and lists the items pointing this way. Reading
a relation backwards, below, says how.

## Editing a field

Press a field's label to open it in place, under its row. Press the
label again to close it. Several fields can stay open at once.

An open field sorts its settings into three tabs, **General**,
**Validation** and **Presentation**. [The settings](#the-settings)
says what each tab holds. A kind with nothing to check, such as
Linked from, has no Validation tab. A fourth tab,
**Conditional logic**, holds the rules that decide when the field
shows. It appears only while a rule has a field beside it to read, as
[Showing a field by rule](#showing-a-field-by-rule) explains.

General starts with the **Label**. Changing it renames the field and
moves nothing stored under it. Under the label, General shows what is
fixed once the field exists, such as its API name and its kind.

Under the tabs, a section, a repeater or a layout lists the fields it
holds under **Sub fields**, then its own **Add a field** form. A
flexible content field lists its layouts under **Layouts**, then an
**Add a layout** form.
[Fields inside fields](#fields-inside-fields) says how both work.
**Close field** comes last, under a line across the open field.
Closing a field keeps your edits. Its row
shows **Unsaved changes** while it holds them. **Discard changes**
drops the edits and closes the field.

## Saving fields

**Save changes** at the top of the page saves every field you changed,
one after another in table order, then the group's own details.
Pressing Enter in a field's text box saves the same way.
**Instructions** is the one box where Enter starts a new line
instead. Every box stays open to edits while the save runs. Once it
ends, every open field closes, the ones you did not change too. A
field that did not save is left open, and it opens if it was closed.
A field you changed while the save ran stays open too, and that
change waits for the next save. Once every change saved, a message
says the group was updated.

When the server rejects a field, the other changes still save. The
rejected field opens with your edits kept. When it sits inside a
container, the container opens too, so you see the field in place.
The reason shows under the setting it names, with that setting's tab
chosen, or at the top of the field. A notice above the fields says
*Your changes couldn’t be saved.*, names each field that did not save
and counts the changes that did. **Try again** in the notice sends the
save once more.

A field someone else saved after you opened it keeps your edits too.
It says so and offers **Load saved version**, which works as it does
for [the group](#where-a-group-appears).

**Move**, the arrows and the trash in a field's row save on their
own, without **Save changes** at the top. **Move** is off while the
field, or a field inside it, holds edits not saved. Save or discard
the edits first.

## The settings

Each setting sits in one tab of an open field. A kind shows only the
settings it takes.

| Tab | Settings |
| --- | --- |
| General | Label, Default, Choices, Many values |
| Validation | Required, Longest, Lowest, Highest, Allow empty, Fewest files, Most files, Fewest rows, Most rows |
| Presentation | Instructions, Placeholder, Steps of, Allow custom, Show in the list |

**Instructions** is the help line under the control, and
**Placeholder** the hint inside an empty text box.

**Default** fills the control in as you press the add button of a
list, such as Add Post, and never reaches an item that already exists.

A choice field lists its answers under **Choices**. Each answer has
a **Value**, which is what gets stored, and a **Label**, which is
what the editor reads. **Add choice** adds an empty answer at the
end. The arrows beside an answer move it up or down, and its trash
removes it. These changes wait for **Save changes** at the top. When you
save, an answer missing its Value or its Label is dropped. A field
listing no answers takes whatever is typed, so add them first.
**Many values** lets an item hold several answers, in a box you add
them into. **Allow custom** lets the field take answers outside its
list. A Many values box, a Radio group and a Checkbox group each
grow an Other box for typing one. A Select or a Button group offers
no way to type, so pick another presentation when you need one.
**Allow empty** adds a None entry that clears the field.

**Longest**, **Lowest** and **Highest** are limits. Longest stops
your typing. A number outside Lowest or Highest, and an answer a
choice does not list, are named under the control as you fill the
item in, so you can mend them where you wrote them. An address that
does not read as one waits for the save. All three are refused when
you save, drafts included, and autosave keeps the value meanwhile
so you fix it rather than lose it. Tightening any of these leaves
stored values alone, and is refused while the field's own Default
falls outside.

**Steps of** moves a Range field's slider one notch. A Range needs
both Lowest and Highest before it draws a slider, and is a plain
number box without them, where Steps of reaches nothing.

**Fewest files** and **Most files** bound a Gallery. They count
files, not letters, and they are checked when you save, drafts
included.

**Show in the list** puts the field in the content list as a column
of its own. Only a text, number, switch, date or choice field at the
top of a group offers it. The list opens with these columns at every
width. A table too wide for its space scrolls sideways, and on a wide
screen its checkbox and title stay in place. A switch or a choice
field can also be picked under **Add filter**, so you can narrow the
list to the items holding one value. See
[the content list](/guides/posts/).

## Fields inside fields

A **Section** bundles fields under one name. An Author section might
hold a Name, a Photo and a Bio, kept together in the editor and
stored together on the item.

A **Repeater** holds rows of fields. A Team repeater whose row has a
Name and a Role lets an author add a row per person, in any order,
with as many or as few as the work needs.

A **Flexible content** field also holds rows, but each row picks one
of the shapes the field offers, and those shapes are called layouts.
A Features field offering a Hero layout and a Quote layout lets an
author build a page as a hero, then a quote, then another hero, in
whatever order the page needs. Each row carries only the fields of
the layout it picked.

In the fields table, a closed section, repeater or layout lists the
labels of the fields it holds in small text under its kind. A closed
Team repeater holding a Name and a Role reads *Name, Role* there. A
closed flexible content field lists its layouts the same way. A label
you change shows there once you press **Save changes**. Where the
table shows each field as one item, the line takes its own row under
the kind and the API name. The line hides while the container is
open, because its own table then lists the same fields. A closed
container inside it still lists its own.

Open a section, a repeater or a layout to see the fields it holds.
Under the container's tabs, **Sub fields** lists them in a table of
their own, with the same columns. A container holding no fields yet
says so in place of the table. A field inside opens, saves and moves
up or down the same way as one at the top.

To declare a field inside, use the container's own **Add a field**
form, under its sub fields. Type a **Label**, pick a **Kind** and
press **Add field**, or press Enter in the Label box. The Kind list
offers only the kinds that may stand inside. The field is stored at
once, without **Save changes** at the top, and edits you have not saved
stay as they are. Its row stays closed and the form clears. After Enter
the focus stays in the Label box, so you can type the next label
straight away. After a click it stays on the button.

A screen reader names the form and its button after the container,
such as Add field to Team, so neither sounds like the group's own
**Add field**. It reads the titles over them the same way, such as
Sub fields of Team, so a list of headings tells the levels apart.
Two containers may each hold a field of the same name, because a
field is named inside the container that holds it. One container
holds each name once, so a second field of that name inside it is
rejected, and the reason shows under the **Label** box. The label you
typed stays there, so you can change it and try again. An add that
gets no answer within the site's
[time limit](/self-hosting/configuration/#the-variables) fails with a
message above the fields, and it keeps the label too.

A flexible content field takes layouts rather than fields. Open it
and **Layouts** lists its layouts in a table. A flexible content
field holding none yet says so instead. An **Add a layout** form
comes next. Type the layout's **Label** and press
**Add layout**. A layout is the only kind the field takes, so the form
asks no Kind. The new layout is stored at once, and its row stays
closed.

A layout opens like any other row. Its Validation tab holds its own
**Fewest rows** and **Most rows**. Under its tabs sit its own
**Sub fields** and its own **Add a field** form, where you declare
what its rows carry. Two layouts may each hold a field of the same
name for the same reason two containers may. A layout stands nowhere
but inside a flexible content field, and a field stands nowhere
directly under one.

**Fewest rows** and **Most rows** bound how many rows a repeater or a
flexible content field takes. Set them on a layout instead and they
bound how many rows may pick that one layout, counted across the
whole field. Once a field or a layout holds its most rows, the editor
turns its Add button off.

Deleting a layout takes its rows away, the way deleting a field
takes its values. A row without its layout carries nothing anyone
can read. Going back to an earlier revision does not bring those
rows back.

A field inside a container moves like any other, to the top of a
group or into another container, and the values stored at its old
place are deleted. The move is refused when:

- the field would stand inside itself, or deeper than the site allows
- the destination already holds that name, or another active group on
  the same content holds it at the top
- its kind cannot stand at the destination
- a field it leaves behind still reads it, or its own rules read a
  field that would not stand beside it
- a Linked from field reads it, or reads a relation inside it
- a plugin owns the field or the destination

A container may hold another container, up to 32 levels deep by
default. A Repeater row can hold a Section, and that Section can hold
a Repeater of its own. Deeper than that the field is refused, which is
far more nesting than a page needs.

The operator can change that limit with `GOPHENBERG_FIELD_DEPTH`, see
[configuration](/self-hosting/configuration/). A layout counts as one
level, so a field inside a Flexible content layout already stands two
deep, and a limit below 2 leaves layouts unable to hold a field. A
lower limit leaves the fields already stored deeper as they are, and
they can still be edited. It refuses only new ones. An imported file
may still name the deep fields the site already stores, but a field it
adds or replaces past the limit is refused.

A Relation stands inside a container as happily as a text field does,
so a Repeater row can point at an item of its own. Only a Linked from
field stands outside, so declare that one beside the container rather
than in it.

Deleting a field inside a container takes the values stored under it
too.

A theme reads these the same way it reads any field. The
[theme guide](/themes/writing-a-theme/) shows the helpers that walk
a section and a repeater's rows.

## Filling fields in

The editor's Document panel shows one control per field reaching the
item, under the excerpt and the **Move to trash** button, which a new
item gets with its first save. The plain controls come first, then
Sections, Repeaters and Flexible content fields, then the relation
and media pickers, and last the Linked from lists. Each of those
sets follows group order. Values save with the item and travel with
its revisions.

A **Media** field holds one item and a **Gallery** holds several,
both picked from the [media library](/guides/media/). A Gallery
shows each file it holds by its picture and its name, and ignores an
item it already has. Pick several files in one visit to the library
and they all arrive together. **Move up** and **Move down** order
them, and that order is what a theme reads. A file taken out of the
library shows by its number so you can still remove it.

Autosave keeps what an item points at, the same as every other
value it holds. An item that was deleted stays in the picker of
whatever pointed at it, shown by its number so you can take it out,
and a reader of the site is never shown it. It stays until you take
it out yourself, the same as a file taken out of the library, and
saving the item again in the meantime is never blocked by it.

Tick **Required** in a field's Validation tab, then press **Save changes**, to
make the field required. It never blocks a draft save, only
publishing, so an item goes public only once the field holds
something. A Linked from field and a layout hold no value of their
own, so neither can be required.

## Showing a field by rule

A field can wait until another field says so. Open it and choose its
last tab, **Conditional logic**. Press **Add rule set** and a rule
appears. Pick its **Source**, the field it reads, then its
**Condition**, then pick or type its **Value**. A condition such as
*is empty* takes no value. The field then shows only while the rule
holds, and the editor hides it the moment you change what it reads.

The sets are named **Rule set 1**, **Rule set 2** and so on.
**Add condition** adds a rule to its set, and every rule in a set has
to hold. **Add rule set** adds another set, and the field shows when
any one set holds. The trash icon at the end of a rule takes it away.
A set left with no rule goes with it.

While the field holds a rule, a small green dot sits after the tab's
name, and a screen reader reads it as **Active**. It shows as soon as
you add the rule, before you save. A field with no rule always shows,
and the tab says so.

Rules wait for **Save changes** at the top, like every other setting.
Changing them shows **Unsaved changes** on the field's row, and
**Discard changes** puts the saved rules back. Saving sends the rules
with the field's other edits, and they save or fail together.

A rule reads the fields standing beside it. A field at the top of a
group reads the group's other fields, and a field inside a section or
a repeater row reads the others in that same row, row by row. A rule
cannot read a field in another group, and it cannot lead back to
itself.

Not every kind can be read. A rule reads a text, number, switch,
date, choice, media or link field, a link only for whether it is
filled. A relation, a container and a **Linked from** field can
each be shown by a rule but never read by one, so they are not
offered when you pick what a rule reads.

So **Source** offers only the fields beside this one that a rule can
read. A field inside a section or a repeater offers the other fields
inside that same container, and nothing outside it. A field with no
such field beside it has no Conditional logic tab.

What a hidden field already holds stays where it is. Turn the switch
back on and the value is still there. While the field is hidden its
value is not required to publish, and it never reaches visitors.

A field inside a section or a repeater row keeps its value the same
way, with one difference worth knowing. A row is saved whole, so the
editor keeps sending what a hidden field in that row holds. Nothing
is lost when you delete the row above it or drag it somewhere else.

Removing a field another field's rules read is refused, and so is
moving it away from that field. Change those rules first.

## Relations connect types

A relation field points items of one type at items of another.
Categories work this way: a hierarchical Categories type, plus a
relation field in a group placed on Posts pointing at it.

A relation field declares which type it points at under **Points
at**, and whether an item holds one target or many under **Holds**.
The editor then offers a picker listing the items of that type. A
type whose items should list what points at them declares the
archive page kind, covered in
[content types](/guides/content-types/).

## Reading a relation backwards

A relation points one way. **Linked from** reads it the other way,
and lists every item whose relation points at the one you are
editing. On a category it answers the question the relation cannot,
which is which posts were filed here.

Declaring one asks two things. **Reads from** is the group holding
the relation, and **Through** is the relation in it. Only groups
holding a relation are offered, so declare the relation first.

The Linked from field then has to sit in a group placed on the type
that relation points at. Categories work this way. The relation
sits on Posts and points at Categories, so the Linked from field
sits on Categories.

**Location rules** on that group's page also lists its Linked from
fields, each with its own **Reads from** and **Through**. To move the
group onto other content, change the rules and point each Linked from
field at a relation on that content, then press **Save changes** once. Both
changes are checked together, and when either one does not fit,
nothing is saved. A
Linked from field that reads a relation inside a Section or a
Repeater gets no pickers there, and only an import can point it
elsewhere.

The list shows the newest published items, as many as the site's
**Posts per page** setting allows, and says how many point in all
when more do than it shows. Nothing in the editor asks for the ones
behind them. Only published items of active types are
listed, so a draft pointing this way waits until it is published.
Each entry links to its own editor.

Nobody fills a Linked from field in, so it takes no value from you
and sends none back when you save. It stands at the top of a group
rather than inside a Section, a Repeater or a Flexible content
field.

Removing the relation a Linked from field reads is refused, wherever
it stands, and so is moving it to another group. Deleting the group
holding it is refused too, unless the Linked from field goes with
it. Point the Linked from field at another relation first, under
**Location rules** on its group's page.

## Deleting a field

The trash icon at the end of a field's row removes the field and
everything stored under it, from every item and revision that holds
it. A field inside a container has the same trash in its own table.
A dialog says so first. Nothing is deleted until you press its red
**Delete the field** button. Edits not saved in the field, or in a
field inside it, go too, and the dialog says so.

Where another active group serves a field at the same place, inside
containers of the same names, its value stays. Everywhere else the
value goes, even on content the group stopped reaching when its rules
changed.

Deleting a whole group takes its fields with it, and their stored
values too. If you only want the group to stop appearing, deactivate
it instead.

## Moving definitions between sites

Both steps are in the **More options** menu, the three dots at the
top of **Field Groups**.

**Export definitions** downloads a file holding every content type
and field group the site made, with the fields inside them. It
carries no content and no plugin definitions, only the shapes your
site defined. Each type's description travels with it, and a file
exported by an older release, which holds no descriptions, leaves the
descriptions on your site as they stand.

**Import definitions** reads that file back. It never applies
straight away. It first shows you what would change, one line per
type, group and field, split into what it would add, what it would
change, and what it would take away.

Anything that would take a definition away carries a tick box, and
nothing is removed unless you tick it. That includes changes that
look small. Changing a field's kind loses what is stored under it,
so it asks. Moving a field to another group asks too, and its line
says whether the values follow. They do when the field keeps its
kind and the new group reaches the same content, the way **Move**
keeps them. They go when the field changes kind or moves onto other
content. The same holds for a group you tick away whose fields the
file declares again in another group: those fields move there,
values and all, and the rest go with the group.

A move you leave unticked keeps the field in its old group, and the
file's copy of it is not added. A new group the file declares only
for such fields is not created either. When the import is done, it
lists everything it left alone, those included.

Say you tick a field that another field reads, through its rules or
as a Linked from list. If the file also takes that reader away or
moves it, tick the reader too. Leave its box empty and the import
stops before it changes anything, naming the field that still reads
it.

The rest of the file is judged the same way, against what it leaves
behind once your ticks are counted. A field the file adds beside a
move you left unticked cannot read the field that stayed put. A
content type you tick stays while a relation the file keeps points
at it. A field the file adds to a group is refused while another
group on the same type still holds that key, unless you tick that
group away, because a group you tick goes before the file's other
groups land. Each refusal names what stands in the way, and nothing
is written.

An import reads keys exactly as the file writes them. A type, group or
field key with spaces around it is refused before anything changes.

Two things an import never does. It never hands the site's root to
another content type, because that changes every stored address.
And it never touches a definition a plugin declared.

## Fields a plugin brought

A plugin can declare its own types, groups and fields. They appear
here with a badge naming the plugin, and they are read only: the
plugin's code is where they change.

Three things can happen to them, and each shows up as a notice on this
screen:

- **The plugin stopped declaring one.** The definition stays, and
  the notice offers **Adopt**, which hands it to your site. After
  that it edits and deletes like anything you made yourself. A
  plugin the site paused at start has not stopped declaring, so this
  notice never shows for its definitions.
- **A plugin wants a key you already use.** Your own definition
  keeps it and the plugin's is skipped. The notice names the plugin
  so you can decide whether to rename yours.
- **A plugin turns nesting off on a type whose items nest.** The type
  keeps nesting until those items move to the top level, the ones in
  the trash included, and the site starts again.
