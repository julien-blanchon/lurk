# lurk

Read Discord from the terminal as your own account: servers, channels, direct messages, mentions and search. Built for coding agents, pleasant for people.

`lurk` only reads. It sends nothing but `GET` requests, so it has no way to post, react, edit, delete or mark anything as read.

```console
$ lurk search "My Server" "release date" --in general --since 30d -n 2
[2026-12-22 09:15] Bob in #general · 1585894753512329276
  ↳ replying to Alice: The release date moved to January, see the roadmap.
  Thanks, updating the docs.
[2026-12-20 18:42] Alice in #general · 1584976299120926832
  The release date moved to January, see the roadmap.
(2 of 14 matches, from offset 0)
```

## Setup

```sh
go install github.com/julien-blanchon/lurk@latest   # needs Go 1.27 or later
```

Sign in once, either way:

- **With [discordo](https://github.com/ayn2op/discordo)** (scan its QR code with the Discord app). `lurk` reads the token discordo keeps in the system keychain, so it is never typed, copied or stored a second time.
- **From a browser** where you are logged into discord.com, for machines without a keychain such as a headless server. Give the profile folder of any Chromium browser (Chrome, Brave, ...), the one holding `Local Storage`:
  ```sh
  lurk login --profile ~/.config/google-chrome/Default                                    # Linux
  lurk login --profile "$HOME/Library/Application Support/Google/Chrome/Default"          # macOS
  ```
  `lurk` reads the session from the profile and keeps it in `lurk/token` under your config folder (`~/.config` on Linux), readable by you only. When both sign-ins exist, this one is used.

Check with `lurk me`; `lurk logout` forgets a browser sign-in.

## Use

| Command | What it does |
|---|---|
| `lurk servers` | Your servers |
| `lurk channels <server>` | A server's channels, by category |
| `lurk dms` | Direct-message conversations, most recent first |
| `lurk threads <channel>` | A channel's threads or a forum's posts; `--archived` for old ones |
| `lurk read <channel>` | A channel's or thread's latest messages (`-n`, up to 100); `--before`, `--after`, `--around` to move in time |
| `lurk search <server \| @name> [words]` | Search a server or one conversation, newest match first, with Discord's search filters (below) |
| `lurk export <channel>` | Save a channel's, thread's or conversation's history, as text or JSON: `--since`, `--until`, `--max` (1000), `-o file` |
| `lurk mentions` | Recent messages that mention you |
| `lurk pins <channel>` | A channel's pinned messages |

**Naming things.** A server is its id or its name. A channel is its id, a Discord link, `server/channel`, or `@name` for a direct message. A link to one message shows that message in context. Names ignore case and a unique part is enough; an ambiguous name lists the candidates.

**Search filters.** `--in` channel or thread, `--from` and `--mentions` a person, `--has` (link, embed, file, image, video, sound, sticker, poll, snapshot), `--author-type` (user, bot, webhook), `--link-host`, `--file-ext`, `--file-name`, `--pinned`, `--everyone`, `--since`, `--until`, `--sort` (newest, oldest, relevance), and `-n` with `--offset` to page. Different filters narrow the search together; repeating one widens it. A person is `me`, a user id, or the name of someone you have a direct message with.

**What you see.** Mentions of people, channel links, custom emoji and timestamps are written out as names and dates. Embeds are printed in full, and forwarded messages, stickers and reactions are shown.

**Time.** Wherever a message id is accepted you can give a date (`2026-12-01`), a timestamp, or an age (`36h`, `7d`, `2w`).

**For programs.** `--json` prints a stable structure with every id, each message's link and, for `read`, the `older` id to pass to `--before`. Errors go to stderr (as JSON with `--json`), and the exit code says why: `2` usage, `3` not signed in, `4` not found, closed to your account or ambiguous, `5` rate limited, `1` anything else.

## Good to know

- Discord's terms do not allow automating a user account. `lurk` keeps to what the web app does when you read: a handful of requests per command, at most 100 messages, and it waits when Discord asks it to. Discord limits searches most: about ten in quick succession earn a pause of a minute. `export` is the one bulk command; it reads 100 messages per request and pauses between requests. Use it lightly, on your own account.
- It presents the same browser identity as discordo, so both look like one client.

MIT licence. Not affiliated with Discord.
