# lurk

[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/dl)
[![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

![A short conversation in a Discord channel, and the same messages printed in a terminal by lurk read.](docs/images/hero.png)

Read Discord from the terminal, as your own account. lurk opens the servers, channels and direct messages you already have access to, so your coding agent can look up what was said there. The output is plain enough to read yourself.

**It can only read.** lurk sends nothing but `GET` requests to Discord. It cannot post, react, edit, delete or mark a message as read, whatever an agent asks it to do.

## Try it

```sh
go install github.com/julien-blanchon/lurk@latest
```

Go puts the program in `~/go/bin`, which must be on your `PATH`. Then sign in once, from a Chromium browser such as Chrome or Brave where you are logged into discord.com. Give lurk that browser's profile folder:

```sh
lurk login --profile "$HOME/Library/Application Support/Google/Chrome/Default"   # macOS
lurk login --profile ~/.config/google-chrome/Default                             # Linux
```

lurk answers with your account name, and `lurk servers` lists your servers. If you already use [discordo](https://github.com/ayn2op/discordo), skip the login: lurk finds its session in the system keychain. [More about signing in](docs/reference.md#signing-in).

## Find what was said

Search takes the filters you know from Discord: a channel, a person, a date, a kind of attachment.

```console
$ lurk search "Paper Boat" january --since 30d
[2026-12-22 16:31] Lena in #builds · 1584956648194053521
  ↳ replying to Theo: No, it moves to January 14. The Windows build crashes on start.
  The crash is fixed. January 14 still holds, to leave a week for testing.
[2026-12-21 09:05] Theo in #general · 1584481970421848213
  ↳ replying to Maya: Is 2.0 still coming out this Friday?
  No, it moves to January 14. The Windows build crashes on start.
  [reactions] 👍 6
(2 of 2 matches, from offset 0)
```

You name things the way you would say them. Part of a name is enough when only one matches, and a link copied from Discord works too.

```sh
lurk read "Paper Boat/general" -n 20                         # the latest messages of a channel
lurk read @theo --after 7d                                   # a direct message, from a week ago
lurk mentions                                                # who mentioned you
lurk export "Paper Boat/general" --since 30d -o general.txt  # a month of history in a file
```

lurk also lists threads, forum posts and pinned messages. The [reference](docs/reference.md) has every command and search filter.

*Paper Boat and its members are invented for these examples.*

## Give it to your agent

Add this to your `AGENTS.md` or `CLAUDE.md`:

```markdown
To look something up on Discord, use the `lurk` command. Start with `lurk --help`.
It runs as my real account: make a few targeted searches, and do not loop over channels.
```

Then ask in plain words, for example "what did Paper Boat decide about the 2.0 release?". Text output keeps the agent's context small. When it needs ids or links, `--json` gives them, and [exit codes](docs/reference.md#json-and-exit-codes) tell it why a command failed.

## Before you use it

Discord's terms do not allow automating a user account, so there is a risk to yours. lurk keeps its use light: it reads at most 100 messages per command and waits when Discord asks it to. Only `export` reads more, with a pause between requests. Searches are limited the most, and about ten in quick succession earn a pause of a minute.

lurk is not affiliated with Discord.
