# Reference

Every command also explains itself with `--help`. To install lurk and see what it does, start with the [README](../README.md).

## Commands

| Command | What it does |
|---|---|
| `lurk servers` | Lists your servers |
| `lurk channels <server>` | Lists a server's channels, by category |
| `lurk threads <channel>` | Lists a channel's active threads or a forum's posts, or the old ones with `--archived` |
| `lurk dms` | Lists your direct messages, most recent first |
| `lurk read <channel>` | Shows the latest 50 messages, or up to 100 with `-n`. `--before`, `--after` and `--around` move in time |
| `lurk search <server or @name> [words]` | Searches a server or one direct message, [with filters](#search-filters) |
| `lurk mentions` | Shows recent messages that mention you |
| `lurk pins <channel>` | Shows a channel's pinned messages |
| `lurk export <channel>` | Saves a history, 1000 messages unless `--max` says otherwise. `--since` and `--until` bound it, `-o` names the file |
| `lurk me` | Shows the signed-in account |
| `lurk login`, `lurk logout` | Saves or forgets a [browser sign-in](#signing-in) |

## Naming servers, channels and dates

A server is its name or its id. A channel, thread or conversation can be written in four ways:

- `"Paper Boat/general"`, the server then the channel
- `@theo`, for a direct message
- a link copied from Discord; a link to one message shows the messages around it
- an id, which is how you open a thread listed by `lurk threads`

Names ignore case, and a unique part is enough. When several match, lurk lists them with their ids so you can choose.

The options that take a time accept a date (`2026-12-01`), a timestamp, an age (`36h`, `7d`, `2w`) or a message id. Only `--around` needs a message id.

## Search filters

Different filters narrow the search together. Repeating one widens it: `--from theo --from maya` finds messages by either. With a filter, the words are optional.

| Filter | Keeps messages |
|---|---|
| `--in` | in this channel, or this thread by its id |
| `--from`, `--mentions` | by a person, or mentioning them |
| `--author-type` | written by a `user`, `bot` or `webhook` |
| `--has` | with a `link`, `embed`, `file`, `image`, `video`, `sound`, `sticker`, `poll` or `snapshot` (a forwarded message) |
| `--link-host` | linking to a site, such as `github.com` |
| `--file-ext`, `--file-name` | with a type of file, such as `pdf`, or a file of exactly this name |
| `--pinned`, `--everyone` | that are pinned, or that mention @everyone |
| `--since`, `--until` | after or before a time |

Results come newest first. `--sort` also takes `oldest` and `relevance`. A search returns 25 matches, or up to 100 with `-n`, and `--offset` skips the ones you have seen.

A person is `me`, a user id, or the name of someone you have a direct message with. For anyone else, find a message of theirs with `--json` and use its `author_id`.

## JSON and exit codes

`--json` works with every command that reads Discord. Each message carries its id, its author's id and its link. When there may be more to read, `lurk read` also gives an `older` id, which you pass to `--before` for the previous page.

Errors go to stderr, as JSON too with `--json`. The exit code gives the reason:

| Code | Meaning |
|---|---|
| `1` | Something else went wrong |
| `2` | The command was written incorrectly |
| `3` | Not signed in, or the session has expired |
| `4` | Not found, closed to your account, or a name that matches several things |
| `5` | Discord asked for a longer wait than lurk accepts |

## Signing in

**From a browser.** `lurk login --profile` takes the profile folder of a Chromium browser, the one that contains `Local Storage`. The browser can stay open. lurk copies your Discord session into its own file, readable only by you: `~/Library/Application Support/lurk/token` on macOS, `~/.config/lurk/token` on Linux. This is the way to go on a server without a keychain.

**From discordo.** Sign in to [discordo](https://github.com/ayn2op/discordo), for instance by scanning its QR code with the Discord app. lurk reads the session from the system keychain each time and stores no copy.

When both exist, lurk uses the browser sign-in. `lurk logout` removes it and leaves discordo's alone.

Treat the token file like a password: whoever has it can use your whole account, not only read it.

lurk presents itself to Discord as the same browser as discordo, so the two look like one client.
