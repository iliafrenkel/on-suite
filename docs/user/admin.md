# Administration

This guide is for the person who runs ON Suite for the household: the
admin. It covers the admin page, adding and removing people, the jobs ON
Suite runs in the background, and the few tasks you do on the server
itself. Everything here is for admins only; other people don't see these
pages.

## Quick tour

Click **Admin** at the bottom of the sidebar to open the admin page.

![The Admin page, with its section buttons and the Build & runtime facts](images/admin-overview.png)

- **The section buttons** under the title jump to each part of the page:
  **Build & runtime**, **Database**, **Settings**, **Jobs**, **Apps**,
  **Users & sessions** and **Routes**.
- **The boxes** in each section show one fact each, such as the
  **Version** or the **Uptime**.
- **Manage jobs →** at the end of **Jobs** and **Manage users →** at the
  end of **Users & sessions** open the pages where you make changes.

The admin page itself only shows information: nothing on it changes
anything. The numbers are counted when the page opens, so reload it to see
current ones.

## Who is an admin

An admin is anyone whose role is **Administrator**. Everyone else is a
**User**. You can see your own role on your **Account** page. Only admins
see **Admin** in the sidebar and can open the admin pages.

The first admin is created on the server when ON Suite is installed (see
[Adding an account from the server](#adding-an-account-from-the-server)).
After that, any admin can make someone else an admin from the **Users**
page (see [Making someone an admin](#making-someone-an-admin)).

There's always at least one admin: you can't remove your own admin role or
delete your own account.

## What the admin page shows

When a newer ON Suite release is available on GitHub, **Admin** in the
sidebar shows a small dot and a notice appears at the top of the admin page
with a link to the release notes. Only admins see it; it clears once the
server is upgraded. To turn this off, start ON Suite with
`--check-updates=false` (`ONSUITE_CHECK_UPDATES=false`).

- **Build & runtime** — the **Version** of ON Suite, how long it has been
  running (**Uptime**) and when it **Started**, plus technical details
  about the computer it runs on. The **Version** is the same one shown in
  the footer.
- **Database** — how big the database file is (**File**), a few more
  technical sizes, where the file lives on the server, and a list of the
  database updates ON Suite has applied over time.
- **Settings** — every setting ON Suite is running with. The **Source**
  column says where each value came from: **flag** (typed on the command
  that starts ON Suite), **environment** (set in the server's
  environment), **default** (you didn't set it) or **derived** (worked
  out from another setting, such as TLS). **What it does** explains each
  one.
- **Jobs** — a summary of the background jobs (see
  [Background jobs](#background-jobs)).
- **Apps** — numbers from each app (see
  [What the app numbers mean](#what-the-app-numbers-mean)).
- **Users & sessions** — how many **Accounts** there are and how many
  **Live sessions**. A session is one browser where someone is signed in,
  so one person on a laptop and a phone has two. **Expired, not swept**
  counts old sessions that have run out but haven't been cleared away yet;
  the **sweep expired sessions** job removes them. The table lists each
  account with its role, the date it was created and its live sessions.
- **Routes** — every web address ON Suite answers, and whether each one
  is **public** (anyone can open it, such as the sign-in page and shared
  links) or needs someone **signed in**.

### What the app numbers mean

The numbers in **Apps** count everyone's data together, not just yours.
Each app shows its own set; ON Flash doesn't report any, so it doesn't
appear.

- **ON Notes** — **Bullets** (all bullets), **Done**, **Overdue** (due,
  not done and not archived), **Archived**, **Shared** (bullets anyone
  with the link can read) and **Newest bullet** (when the latest one was
  added).
- **ON Paste** — **Snippets**, **Shared**, **Total size** (the text of
  all snippets together), **Largest** (the biggest snippet) and
  **Newest**.
- **ON Reader** — **Feeds** (each website address counted once, however
  many people follow it), **Subscriptions** (each person following a feed
  counts once), **Articles**, **Cached images** and **Last poll** (how
  long ago a feed was last checked). **Failing feeds** appears only when a
  feed keeps failing to load; ON Reader then tries it less often.
- **ON Later** — **Articles** saved by everyone, split into **Unread**,
  **Reading** and **Archived**, the number of **Highlights**, and **Stored
  images** (how much space the pictures kept with saved articles take).

## Managing users

Click **Manage users →** on the admin page to open the **Users** page.

![The Users page, with the Add a user form and the Accounts table, and the menu open for sam](images/admin-users.png)

The **Accounts** table lists everyone, with their **Role**, the date their
account was **Created** and their **Live sessions**. Click **···** at the
end of a row for that person's menu. Your own row, marked **(you)**, has an
**Account** link instead: you change your own password there.

### Adding someone

1. Type a **Username** under **Add a user**. Usernames are 3 to 32
   letters, digits, dots, dashes or underscores, and start and end with a
   letter or digit.
2. Tick **Administrator** if they should be an admin too.
3. Click **Add user**.

ON Suite makes up a password for them and shows it at the top of the page,
such as **Password for sasha:** followed by the password. Click **Copy**
and pass it on to them. As the page says, **This is the only time it is
shown.** Once you leave the page, nobody can see it again. Ask them to
change it to one of their own on their **Account** page.

If the username is already in use, you see **The username "sasha" is
already taken.** Choose another.

### Resetting a password

If someone forgets their password, click **···** in their row and choose
**Reset password**. ON Suite makes up a new password and shows it once,
just like when you add someone. Pass it on, and ask them to change it on
their **Account** page.

Resetting signs them out everywhere straight away, so whoever had the old
password can't carry on using it.

You can't reset your own password here. Use your **Account** page, or, if
you can't get in at all, reset it on the server (see
[Resetting a password from the server](#resetting-a-password-from-the-server)).

### Making someone an admin

Click **···** in their row and choose **Make admin**. To take it away
again, choose **Remove admin**. The change applies as soon as they open
their next page.

### Deleting an account

1. Click **···** in their row and choose **Delete…**.
2. ON Suite asks **Permanently delete sam and everything they own in
   every app? This cannot be undone.**
3. Click **Delete sam** to go ahead, or **Cancel** to go back.

Deleting an account removes everything that person made, in every app:

- their notes, including any they had shared;
- their snippets, including any they had shared;
- the feeds they followed, their folders, what they had read or starred,
  and their reading stats (feeds other people also follow keep working
  for them);
- their decks, cards, tags and study history, and any deck they had
  offered to someone that hasn't been added yet (a copy someone already
  added to their own decks stays with them);
- all the places they're signed in.

Their shared links stop working straight away. Their data still exists in
any backups taken before you deleted them.

## Background jobs

ON Suite does some work on its own, on a timer: checking feeds, tidying up
and taking backups. Click **Manage jobs →** on the admin page to see these
jobs on the **Jobs** page.

![The Jobs page, listing the five jobs with their schedule and a Run now button each](images/admin-jobs.png)

Each row shows:

- **Job** — its name and what it does.
- **Every** — how often it runs, such as **24h0m0s** (once a day) or
  **5m0s** (every five minutes).
- **Last run**, **Took** and **Outcome** — when it last ran, how long it
  took, and **ok** or **failed** with the reason. **(manual)** after the
  time means someone clicked **Run now**.
- **Next run** — when it will run next.
- **Runs** — how many times it has run.

After ON Suite starts, each job waits one full interval before its first
run, so a daily job first runs a day later. The history on this page
starts again from **never** whenever ON Suite restarts.

The jobs are:

- **sweep expired sessions** — clears away sign-ins that have run out.
- **sweep expired AI tokens** — only when [AI access](#ai-access) is on:
  clears away assistants' expired sign-ins, connections that have no
  sign-in left, assistants that registered but never connected within a
  day, personal tokens nobody has used for 90 days, and activity records
  older than 90 days. If the server is set up
  to take backups some other way, `onsuite backup` does this instead.
- **database snapshot** — saves a copy of the whole database to the
  backups folder on the server, keeping the newest 7 unless the server is
  set up to keep a different number.
- **check for updates** — once a day on release builds (unless turned off
  with `--check-updates=false`), checks GitHub for a newer ON Suite release
  and caches the result in memory.
- **refresh feeds** — checks each ON Reader feed that's due for a check.
  Each feed is checked about every half hour; this job just looks for the
  ones whose turn has come.
- **purge old articles** — once a day, records ON Reader's reading
  stats, deletes read, unstarred articles published more than 60 days
  ago along with any cached images no article uses any more, and keeps
  ON Reader's search up to date.
- **purge orphan media and tags** — once a day, deletes ON Flash pictures,
  sounds and tags that no card uses any more.
- **download images** — every 10 minutes, downloads the pictures in saved
  ON Later articles that haven't been stored yet, so an article keeps its
  pictures even if the original site removes them. It also deletes stored
  pictures no article uses any more (for example after a user is
  deleted), and gives sites saved before ON Later showed site icons their
  icon.

### Running a job now

Click **Run now** next to a job to start it straight away, for example
**database snapshot** before you upgrade ON Suite. The job shows
**running** until it finishes, and the page updates by itself. Running a
job by hand doesn't change its **Next run**.

**Run now** is disabled while its job is already running. If someone else
starts it just before you, or your page is simply out of date, clicking it
anyway shows a message such as **database snapshot is already running.**

Running **refresh feeds** does the same as **Refresh all feeds** in ON
Reader: it checks only the feeds that are due. To check one particular
feed straight away, use **Refresh feed** in that feed's menu in ON Reader.

### Why a job says disabled

**disabled** in the **Every** column means the job has no timer, so its
**Next run** is empty. This happens to **sweep expired sessions** and
**database snapshot** when the server is set up to take backups some other
way. You can still click **Run now** on a disabled job.

A job that doesn't appear at all belongs to an app that is turned off on
this server.

## AI access

AI access lets people connect an AI assistant, such as Claude, ChatGPT or
Gemini, to ON Suite, so the assistant can read, and if the person allows
it, change their own things (today, their ON Books reading log, ON Notes
outline, ON Reader feeds, ON Later list and ON Journal). Each person
connects their own assistant and chooses what it may do; the
[AI assistants guide](ai-assistants.md) explains that side.

It's off until you turn it on. It needs three settings, set on the command
that starts ON Suite or in the server's environment:

- **`--mcp on`** (`ONSUITE_MCP=on`) — turns AI access on. The default is
  `off`.
- **`--public-url`** (`ONSUITE_PUBLIC_URL`) — the address people use to
  reach your ON Suite from the internet, such as
  `https://on.example.com`. It must start with `https://` and have nothing
  after the name. AI access won't start without it. With an `https://`
  public URL (or `--tls-domain`), ON Suite tells browsers to use HTTPS
  only (HSTS) for two years, for that name and every name under it, so
  pick a name where all of those already work over HTTPS.
- **`--oauth-redirect-uris`** (`ONSUITE_OAUTH_REDIRECT_URIS`) — the
  addresses assistants may send people back to after they allow access,
  separated by commas. The default lists Claude's and ChatGPT's, so those
  two work without changing it. An assistant whose address isn't on the
  list can't connect — Gemini included, until you add its addresses.
  Gemini registers six addresses per person, all with that person's own
  ID: `https://oauth-redirect.googleusercontent.com/r/user_bound_custom-mcp-<id>`,
  the same with `/a/`, and both again on
  `oauth-redirect-sandbox.googleusercontent.com` and
  `oauth-redirect-test.googleusercontent.com`. Connecting fails unless
  all six are on the list, and each household member who uses Gemini
  needs their own six. Setting this replaces the default list, so keep
  the addresses shown on the **AI access** page (below) for the
  assistants you still want (Claude's and ChatGPT's included), and add
  Gemini's to them.

Restart ON Suite after changing them. The assistants' companies connect
from their own servers, so your ON Suite must be reachable from the
internet at the public address.

When AI access is on, the admin page has an **AI access** section. Click
**Manage AI access →** to open the **AI access** page, which shows the
**Public URL**, the **Redirect allowlist** and every **Connection**: who
connected which assistant, what it can do and when it was last used.
Click **Revoke** to end a connection straight away. ON Suite also runs a
**sweep expired AI tokens** job (see [Background jobs](#background-jobs)).

People can also create **personal tokens** for apps that can't sign in to
ON Suite themselves, such as the Pebble ring (see the
[AI assistants guide](ai-assistants.md#apps-that-cant-sign-in-personal-tokens)).
They come with AI access, with no separate setting. They show on the
**AI access** page as **Personal token** and can be revoked like any
other connection. A personal token nobody has used for 90 days is
removed by the sweep job.

## Command-line tasks

A few tasks are done on the server itself, in a terminal. Each command
below needs the same data folder ON Suite uses, given with `--data-dir`
(for example `--data-dir /var/lib/onsuite`). The
[self-hosting guide](https://github.com/iliafrenkel/on-suite/blob/main/docs/self-hosting/deploying.md)
has the details.

### Adding an account from the server

```
onsuite user add ilia --admin --data-dir /var/lib/onsuite
```

This is how you create the first admin, before anyone can use the
**Users** page. It asks you to type a password twice; it needs at least 12
characters. Leave out `--admin` for an ordinary account. See
[Adding people](https://github.com/iliafrenkel/on-suite/blob/main/docs/self-hosting/deploying.md#adding-people).

### Resetting a password from the server

```
onsuite user reset-password ilia --data-dir /var/lib/onsuite
```

Use this when someone can't get in and there's no other admin to help, even
if it's you. It asks for the new password twice and signs that person out
everywhere. It works while ON Suite is running.

### Taking a backup

```
onsuite backup --data-dir /var/lib/onsuite
```

This saves a copy of the whole database into the backups folder, just like
the **database snapshot** job — but without `--keep`, it keeps every
snapshot forever, unlike the job's own default of keeping only 7. Add
`--keep 30` to keep only the newest 30 copies, or `--out` and a file name
to save the copy somewhere else. It's safe to run while ON Suite is
running. The self-hosting guide explains
[backups and restoring](https://github.com/iliafrenkel/on-suite/blob/main/docs/self-hosting/deploying.md#backups).

### Exporting someone's data

```
onsuite export sam --data-dir /var/lib/onsuite --out sam.json
```

This writes one person's ON Notes, ON Paste, ON Reader, ON Later, ON
Flash and ON Journal data into a single file you can give them. ON Flash
decks come with their review progress; pictures and sounds uploaded to
cards aren't included, only ones added from a web address. ON Later
articles come with their text, highlights, comments, notes and tags;
their pictures aren't included, only the web address each one came from.
ON Journal comes with its entries, photo details and templates; the
photo files aren't included.
Shared ON Notes bullets keep their share link in the file, so treat the
file as private; ON Paste's share links aren't included. See
[Exporting your data](https://github.com/iliafrenkel/on-suite/blob/main/docs/self-hosting/deploying.md#exporting-your-data).

Back to [all guides](index.md).
