---
title: Users and signing in
description: Accounts, the login screen, and adding, changing and disabling users.
---

Everyone who writes in Gophenberg, and every member of the site, has
an account with an email. An account has a password, or it is
invited: someone added it from the admin, and its person has not
chosen a password yet. An account holds one role, and the role
decides what it may do. Accounts made before roles
existed are the one exception.
They hold none until you give them one, and the last section covers
that.

## Roles

Gophenberg comes with four roles, and a plugin may declare more.
A role carries capabilities, such as `manage_users` or
`manage_themes`, and each one opens a part of the site. The admin,
the editor and the author carry `access_admin`, which lets them into
the admin at all.

An **admin** runs the site. It manages accounts, installs and
switches themes, reshapes the content model, writes the
[site settings](/guides/settings/) and
[the settings of each plugin](/guides/plugins/#the-settings-of-a-plugin)
with `manage_settings`, checks for a newer Gophenberg with
`update_core`, downloads the backups of a SQLite site with
`download_backups` and deletes them with `delete_backups`, sees which
[plugins](/guides/plugins/) run with `activate_plugins`, and changes
anyone's work.

An **editor** works everyone's content and media, including work
another account wrote, but does not manage accounts, themes, types
or settings.

An **author** writes and works only its own content and media.

A **member** signs in but never enters the admin. It keeps its own
session and its language, and a plugin decides what else it may do,
such as posting in a forum. A member who opens `/admin` reads *Sorry,
you are not allowed to access this page.*, with a link to the site
and a Log out button.

Nothing else changes with the role. Every role signs in the same way,
and every role carrying `access_admin` sees the same admin, minus the
screens its capabilities do not open. A role a plugin declares with
`access_admin` and `manage_themes`, for example, sees the Themes
screen and none of the other administration screens. Each further
capability the role carries opens its own screen too.

## Signing in

The admin lives at `/admin`. When a login fails, the message says
why: *Invalid email or password.*, *Too many attempts. Please wait
a minute and try again.*, or *Login failed, please try again.* for
anything else, including the server being unreachable.

Once signed in, the **Account** button at the end of the bar across the
top shows your initials. Press it and pick **Log out** to sign out. The
**Menu** button at the start of the bar hides the admin menu and shows
it again. On a phone it opens the menu. The running version shows on
[the Updates screen](/self-hosting/updates-and-backups/#the-updates-screen),
which opens for a role carrying `update_core`.

## Managing accounts

Open **Users** in the admin menu. It shows to every role carrying
`manage_users`, which `admin` carries. The screen is a list like the
[posts list](/guides/posts/), drawn the way WordPress draws its
lists. Under the title it says what the screen is for: *Manage who
can sign in and what they can do.*

**Reading the list.** Each row shows the account's name with its
email under it, then its Status, its Role and how many posts it
wrote. A long email stops at the edge of the column, and a tooltip
shows the whole address. Status is a badge, Active, Invited or
Disabled. Invited means the account has no password yet. An
account holding no role reads None. A role a plugin declares reads
as its name with a capital first letter, such as Archivist for
`archivist`.

The Created column is hidden by default, as WordPress's users list
has no such column. Turn it on under **View options** to see when
each account was created. It shows the date and time the way the
posts list writes them. Hidden or shown, the list still opens newest
first.

A small round avatar sits before each name, drawn the way the
site's [avatar settings](/self-hosting/configuration/#avatars) say,
as in the posts list. When the site shows no avatars, the list has
none at all. Otherwise you can hide it under **View options**, as
you can every column but the name.

The Posts column counts each account's published and private posts.
A count above 0 links to the posts list showing that account's
posts.
It takes its title from the Posts type, so it reads Posts until
someone renames that type. While that type is deactivated or
deleted, the column is gone.

On a phone the list shows one account per row, with its avatar, its
name, its email, its status and its role. The posts count and the
date the account was created are not on the row. Turn either one on
under **View options**. The posts count then shows as plain text,
with no link.

**Finding an account.** The search box reads `Search users…` and
matches names and emails. **Add filter** narrows the list by
**Role** or by **Status**, and each one offers only the values the
accounts hold. **View options** sorts by Name, Email or Created, and
offers the page sizes the site allows. The list opens newest first,
at the page size the site sets, 20 by default.

The page, the page size, the sort, the search and the filters all
live in the address of the screen. Reload it or share the link and
the list opens the same way. When nothing matches, the list says
`No results found`.

The screen reads every account at once, then searches, sorts and
pages them in your browser. On a site with very many accounts, it
takes longer to open.

**The actions on an account.** The actions menu of a row offers
**Change role**, **Resend invitation** on an invited account, and
**Enable** on a disabled account or **Disable** on any other. Enable
is the main action. While the pointer rests on the row of a disabled
account, Enable also shows as a button at the end of the row. On a
phone it shows beside the menu.

A row you may not change shows no menu, and its name is plain text.
That is your own row, and the row of any account whose role carries
a capability your role lacks. Enable shows only on an account whose
role you may give.

Tick several rows and the column titles turn into a bar offering the
same actions but Resend invitation, each for the ticked accounts it
applies to. A phone list has no tick boxes.

Each finished action shows a short message at the bottom of the
screen that names the account, such as `"Maria Perez" disabled.`,
or counts the accounts when you acted on several. When the server
refuses, the message says why instead. When some of several fail,
it counts the ones that failed.

**Changing a role** starts from **Change role** in the row's menu.
You can also click the name of an account you may change, or tap
its row on a phone. A small dialog opens with the line *Choose the
role of Maria Perez.* Its menu offers only the roles your own role
reaches, the one with the fewest capabilities first, so a role
carrying a capability yours lacks is not there. For one account the
menu starts on that account's role when you may give it. Otherwise,
and for several accounts, it starts on *Change role to…*.
**Change role** stays off until the role you pick would change at
least one account, so picking the role every chosen account already
holds leaves it off.

Press **Change role** and the button spins while the server works.
The dialog stays open until the server answers, and until then
Cancel, the close button, Escape and a click beside the dialog close
nothing. Once the role is changed the dialog closes, and the message
at the bottom says *Role changed for "Maria Perez".*, or *Changed
roles.* for several accounts. When the server turns down the change
of one account, the dialog stays open on the role you picked and
says why inside it, such as *Sorry, you are not allowed to give
users that role.* or *Somebody must be able to manage users.* Pick
another role or press Cancel. When the change of one account gets no
answer within the site's
[time limit](/self-hosting/configuration/#the-variables), the dialog
says *Could not get a valid response from the server.* the same way,
and Cancel works again. When some of several accounts fail, the
dialog closes and the message at the bottom counts them, such as
*The roles of 2 users could not be changed.* Once the dialog closes,
the focus goes back to what opened it.

**Disabling a user** blocks them from signing in and ends their
existing sessions immediately, so they are signed out everywhere.
You cannot disable your own account, which keeps the last account
that manages users from locking everyone out. An invited account
you disable loses its activation link too. **Enable** lets a
disabled account sign in again. Enable an invited one and send it a
new link with **Resend invitation**. An account whose role nothing
declares any more needs a new role from **Change role** before
Enable shows.

**Adding a user** starts from **Add** at the top of the list. The
**Add User** page says *Create a brand new user and add them to this
site.* and asks for an email, a name and a role. Email and Name are
marked *(Required)*. There is no password field. Add User sends the
person an invitation, and they choose their own password from the
activation link in it, as
[accepting an invitation](#accepting-an-invitation) shows. Until
then the account reads Invited.

The role menu offers the roles your own role reaches, the one with
the fewest capabilities first. It starts on the site's default role,
`GOPHENBERG_DEFAULT_ROLE` in the
[configuration](/self-hosting/configuration/), which is `member`
unless set. When you may not give that role, it starts on the role
with the fewest capabilities you may give.

Press **Send invitation** at the top of the page, or Enter, to add
the account. The button is on even while a field is empty. Press it
then and nothing is sent:
*Please enter an email address.* or *Please provide a name.* shows
in red under each empty field, and the cursor moves to the first
one. While the
server works, the button spins, and pressing it again sends nothing
more.

When the site has a mail server, the screen goes back to the list
and says *Invitation sent.* The mail goes to the address you typed.
Its subject reads *You have been invited to* and the site's name,
and it greets the person by name and holds the activation link.
[Invitation mail](/self-hosting/configuration/#invitation-mail) in
the configuration names the mail server and says how to word the
mail your own way.

When the site has no mail server, the form gives way to the words
*No mail server is configured. Deliver the activation link by hand.*
and the link itself, under **Activation link**, with the cursor on
it. Copy it and send it to the person yourself. The link starts with
the site's address only when `GOPHENBERG_PUBLIC_URL` is set.
Without it, the link is only the path, such as
`/admin/activate?token=...`, so put the site's address in front of
it. **Done** goes back to the list, where the new account reads
Invited.

When the server finds the email or the name wrong, its reason shows
in red under that field, such as *The email address is not correct.*
or *This name is too long.*, and the cursor moves to the field. The
form waits until you change that field. Any other failure shows a
message at the bottom of the screen, such as *Could not send the
invitation. Sorry, you are not allowed to give users that role.*,
and the form keeps what you typed. When the mail server fails, the
message reads *Could not send the invitation.* alone. The account is
added all the same and reads Invited, so send it a new link with
**Resend invitation** once the mail server works.

An address that already belongs to an account is not turned down.
The screen says *Invitation sent.* all the same. When the list shows
that account as Invited and you may change it, it gets a new link
and the link sent before stops working. It keeps the role it was
invited with, whatever role you picked, and without a mail server
the screen shows you the new link. Any other account gets no mail
and does not change. Search the list for the address to see whether
it is in use.

**Resending an invitation** starts from **Resend invitation** in the
menu of an invited account's row. A small dialog asks *Send a new
invitation to "Maria Perez" (`maria@example.com`)? The link sent
before stops working.* Press **Resend invitation** to send it. With a
mail server, the dialog closes and the message at the bottom says
*Invitation sent to "Maria Perez".* Without one, the dialog says *No
mail server is configured. Deliver the activation link by hand.* and
shows the new link under **Activation link**, with the cursor on it.
**Done** closes it. As with **Change role**, the dialog stays open
while the server works, and says why inside it when the resend
fails, such as *The invitation could not be sent.* when the mail
server fails.

Changing a password is not something the admin offers.

**Managing accounts from a shell** works too. `account:role` sets
one account's role, and `account:disable` and `account:enable`
switch one account off and back on. Each one names your own account
with `-as`, and that account must be enabled and hold a role carrying
`manage_users`, or the command refuses before changing anything.
Each one only says what it would change until you add `-yes`.
`account:role` and `account:disable` refuse to act on your own
account, and the last enabled account whose role carries
`manage_users` always stays. Ask another account holding
`manage_users` to change your role or disable your account.
With the Docker setup from [Install](/self-hosting/install/), this
makes an author an editor:

```sh
docker compose run --rm -T gophenberg \
  account:role -as admin@example.com -yes author@example.com editor
```

Every change applied this way is kept on record, naming who ran it.
`account:records` lists them, the newest first, and `account:list`
shows every account with its role. Every flag is on
[the commands page](/self-hosting/commands/).

## Accepting an invitation

The activation link opens a page at `/admin/activate`, which needs
no signing in. It shows the name Gophenberg, a **Password** field
and **Set password**, which stays off until something is typed. The
password must be at least 12 characters. A shorter one shows *Hint:
The password should be at least 12 characters long.* under the
button, with advice on making it stronger.

Once the password is set, the person is signed in. An account whose
role carries `access_admin` lands in the admin. Any other account,
such as a member, lands on the public site, signed in.

A link works once, and for seven days unless
`GOPHENBERG_INVITE_TTL` in the
[configuration](/self-hosting/configuration/) says otherwise. A link
that was already used, that expired, that a newer link replaced or
whose account was disabled shows *This link is no longer valid. Ask
the person who invited you for a new one.* After 10 such links within
a minute from the same network address, every try from there reads
*Too many attempts. Please wait a minute and try again.* for a minute
or two, with a good link too.

An invited account whose link expired before anyone used it is
removed the next time
[the cleanup of expired sessions](/self-hosting/cron/#the-jobs-that-ship)
runs, hourly unless set otherwise. Add the person again to send a new
invitation.

To try a link yourself, open it in a private window. The page shows
in a browser that is signed in too, and setting the password there
signs that browser in as the invited account.

## Upgrading a site that ran an earlier version

Two steps, in this order, and only on a site that ran a version
before this one.

The commands below match the Docker setup from
[Install](/self-hosting/install/), where the database service is
called `db`. If you run Gophenberg another way, drop the
`docker compose` wrappers and call `psql "$GOPHENBERG_DATABASE_URL"`
and `gophenberg` directly.

**First, rename the column, if your site still has the old one.**
Versions before this one stored the role in a column called `rank`.
The rename ships as an edit to the migration that creates it, and a
database that already ran the old one keeps the old name. Nothing
detects this, so the site starts, reports no error, and then fails
the first time anyone signs in. Check which name your database has:

```sh
docker compose exec -T db psql -U postgres -d gophenberg -tAc \
  "select column_name from information_schema.columns where table_schema='auth' and table_name='users' and column_name in ('rank','role');"
```

If it answers `role`, or nothing at all, skip this step. If it
answers `rank`, stop the site, rename the column, and start the new
version. With the new image tag already in your `compose.yaml`:

```sh
docker compose stop gophenberg
docker compose exec -T db psql -U postgres -d gophenberg \
  -v ON_ERROR_STOP=1 --single-transaction \
  -c "ALTER TABLE auth.users RENAME COLUMN rank TO role;" \
  -c "ALTER INDEX auth.users_rank_idx RENAME TO users_role_idx;"
docker compose up -d
```

Both renames happen together or neither does, so a failure halfway
leaves the database as it was. Every account keeps the role it held.

**Second, give a role to the accounts that hold none.**

Accounts made before roles existed hold no role, so the admin turns
them away with *Sorry, you are not allowed to access this page.*
until one is given. So does an account whose role belonged to a
plugin that is gone. That account still holds the role's name, so
`account:grant-role` skips it: find it with `account:list` and give
it a role with `account:role`. The `account:grant-role` command gives a
role to every account that holds none, and says how many it changed.

Like `account:role`, `account:disable` and `account:enable`, it names
the admin running it with `-as`. While no account holds a role, there
is no admin to name, so create one first with `account:create-admin`,
which takes no `-as`, using an address none of the existing accounts
has. It waits for you to type the password. Then give the role,
acting as that admin:

```sh
docker compose run --rm -T gophenberg \
  account:create-admin -email admin@example.com -name "Maria Perez" -role admin
docker compose run --rm -T gophenberg \
  account:grant-role -role admin -yes -as admin@example.com
```

Without `-yes`, `account:grant-role` only says how many accounts it
would change. Run it once after upgrading. It only touches accounts holding no
role, so running it again changes nothing, and an account that
already holds a role keeps it.

Pick the role you want those accounts to have. On a site where the
existing accounts are the people running it, `admin` is the usual
answer. On a larger site, give `author`, then change the few
accounts that need to do more.

The login machinery comes from the Gopherium authentication
bricks, documented at
[docs.gopherium.org](https://docs.gopherium.org/authentication/overview/).
