package cmd

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/julien-blanchon/lurk/internal/discord"
	"github.com/julien-blanchon/lurk/internal/render"
	"github.com/julien-blanchon/lurk/internal/token"
	"github.com/spf13/cobra"
)

const maxMessages = 100 // per command, to keep use of the account light

// run adapts a command body that needs a signed-in client.
func run(body func(ctx context.Context, c *discord.Client, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err == nil {
			err = body(cmd.Context(), c, args)
		}
		if err != nil {
			return runError{err}
		}
		return nil
	}
}

type named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func init() {
	root.AddCommand(loginCmd(), logoutCmd(), meCmd(), serversCmd(), channelsCmd(), threadsCmd(), dmsCmd(), readCmd(), searchCmd(), mentionsCmd(), pinsCmd())
}

func loginCmd() *cobra.Command {
	var profile string
	cmd := &cobra.Command{
		Use:   "login --profile <browser profile folder>",
		Short: "Sign in with the Discord session of a browser",
		Long: `Sign in with the Discord session of a Chromium browser (Chrome, Brave,
terminal-browser, ...) where you are logged into discord.com. lurk reads the
session from the profile folder and keeps it in its own file, readable by you
only. The token is never printed.

On a machine with a system keychain you can sign in with discordo instead, and
skip this command.`,
		Example: `  lurk login --profile ~/.config/terminal-browser-4b1c6570
  lurk login --profile "~/Library/Application Support/BraveSoftware/Brave-Browser/Default"`,
		Args: cobra.NoArgs,
	}
	cmd.Flags().StringVar(&profile, "profile", "", "browser profile folder (the one holding \"Local Storage\")")
	_ = cmd.MarkFlagRequired("profile")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		tok, err := token.FromBrowserProfile(profile)
		if err != nil {
			return runError{err}
		}
		c, err := discord.New(tok)
		if err != nil {
			return runError{err}
		}
		u, err := c.Me(cmd.Context()) // proves the session is live before saving it
		if err != nil {
			return runError{err}
		}
		if err := token.Save(tok); err != nil {
			return runError{err}
		}
		fmt.Printf("Signed in as %s (@%s)\n", u.DisplayName(), u.Username)
		return nil
	}
	return cmd
}

func logoutCmd() *cobra.Command {
	return &cobra.Command{
		Use: "logout", Short: "Forget the session saved by lurk login", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := token.Forget(); err != nil {
				return runError{err}
			}
			fmt.Println("Signed out. A discordo login in the system keychain, if any, is untouched.")
			return nil
		},
	}
}

func meCmd() *cobra.Command {
	return &cobra.Command{
		Use: "me", Short: "Show the signed-in account", Args: cobra.NoArgs,
		RunE: run(func(ctx context.Context, c *discord.Client, _ []string) error {
			u, err := c.Me(ctx)
			if err != nil {
				return err
			}
			out := map[string]string{"id": u.ID, "username": u.Username, "name": u.DisplayName()}
			return print(out, func() { fmt.Printf("%s (@%s) · %s\n", u.DisplayName(), u.Username, u.ID) })
		}),
	}
}

func serversCmd() *cobra.Command {
	return &cobra.Command{
		Use: "servers", Short: "List your servers", Args: cobra.NoArgs,
		RunE: run(func(ctx context.Context, c *discord.Client, _ []string) error {
			guilds, err := c.Guilds(ctx)
			if err != nil {
				return err
			}
			out := make([]named, len(guilds))
			for i, g := range guilds {
				out[i] = named{g.ID, g.Name}
			}
			return print(map[string]any{"servers": out}, func() {
				for _, s := range out {
					fmt.Printf("%s · %s\n", s.Name, s.ID)
				}
			})
		}),
	}
}

type channelView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Category string `json:"category,omitempty"`
	Topic    string `json:"topic,omitempty"`
}

var channelKinds = map[int]string{
	discord.TypeText: "text", discord.TypeVoice: "voice", discord.TypeAnnouncement: "announcement",
	13: "stage", 15: "forum", 16: "media",
}

func channelsCmd() *cobra.Command {
	return &cobra.Command{
		Use: "channels <server>", Short: "List a server's channels", Args: cobra.ExactArgs(1),
		RunE: run(func(ctx context.Context, c *discord.Client, args []string) error {
			guild, err := c.ResolveGuild(ctx, args[0])
			if err != nil {
				return err
			}
			channels, err := c.GuildChannels(ctx, guild.ID)
			if err != nil {
				return err
			}
			categories := map[string]discord.Channel{}
			for _, ch := range channels {
				if ch.Type == discord.TypeCategory {
					categories[ch.ID] = ch
				}
			}
			// Discord's own order: by category, then by position inside it.
			slices.SortStableFunc(channels, func(a, b discord.Channel) int {
				return cmp.Or(cmp.Compare(categories[a.ParentID].Position, categories[b.ParentID].Position), cmp.Compare(a.Position, b.Position))
			})
			var out []channelView
			for _, ch := range channels {
				if ch.Type == discord.TypeCategory {
					continue
				}
				kind := cmp.Or(channelKinds[ch.Type], "other")
				out = append(out, channelView{ch.ID, ch.Name, kind, categories[ch.ParentID].Name, ch.Topic})
			}
			return print(map[string]any{"server": named{guild.ID, guild.Name}, "channels": out}, func() {
				category := "\x00"
				for _, ch := range out {
					if ch.Category != category {
						category = ch.Category
						fmt.Println(cmp.Or(category, "(no category)"))
					}
					fmt.Printf("  #%s · %s · %s\n", ch.Name, ch.Kind, ch.ID)
				}
			})
		}),
	}
}

func dmsCmd() *cobra.Command {
	return &cobra.Command{
		Use: "dms", Short: "List your direct-message conversations, most recent first", Args: cobra.NoArgs,
		RunE: run(func(ctx context.Context, c *discord.Client, _ []string) error {
			dms, err := c.DMs(ctx)
			if err != nil {
				return err
			}
			// Ids grow with time, so the last message id orders conversations by activity.
			slices.SortFunc(dms, func(a, b discord.Channel) int {
				return cmp.Or(cmp.Compare(len(b.LastMessageID), len(a.LastMessageID)), cmp.Compare(b.LastMessageID, a.LastMessageID))
			})
			type dm struct {
				named
				LastActive string `json:"last_active,omitempty"`
			}
			out := make([]dm, len(dms))
			for i, ch := range dms {
				out[i] = dm{named{ch.ID, discord.DMName(ch)}, lastActive(ch)}
			}
			return print(map[string]any{"dms": out}, func() {
				for _, d := range out {
					fmt.Printf("@%s · %s · %s\n", d.Name, cmp.Or(d.LastActive, "no messages"), d.ID)
				}
			})
		}),
	}
}

// lastActive is when the channel's latest message was sent, "" if it has none.
func lastActive(ch discord.Channel) string {
	t := discord.SnowflakeTime(ch.LastMessageID)
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

func threadsCmd() *cobra.Command {
	var n int
	var archived bool
	cmd := &cobra.Command{
		Use:   "threads <channel>",
		Short: "List a channel's threads, or a forum's posts, most recently active first",
		Long: `List a channel's threads, or a forum's posts, most recently active first.
Read one with "lurk read <thread id>".`,
		Args: cobra.ExactArgs(1),
	}
	cmd.Flags().IntVarP(&n, "count", "n", 25, "how many threads (1 to 25)")
	cmd.Flags().BoolVar(&archived, "archived", false, "list archived threads instead of active ones")
	cmd.RunE = run(func(ctx context.Context, c *discord.Client, args []string) error {
		if n < 1 || n > 25 {
			return usagef("--count must be between 1 and 25")
		}
		ch, err := c.ResolveChannel(ctx, args[0])
		if err != nil {
			return err
		}
		threads, err := c.Threads(ctx, ch.ID, archived, n)
		if err != nil {
			return err
		}
		type thread struct {
			named
			Messages   int    `json:"messages"`
			LastActive string `json:"last_active,omitempty"`
		}
		out := make([]thread, len(threads))
		for i, th := range threads {
			out[i] = thread{named{th.ID, th.Name}, th.MessageCount, lastActive(th)}
		}
		return print(map[string]any{"channel": named{ch.ID, ch.Name}, "threads": out}, func() {
			for _, th := range out {
				fmt.Printf("%s · %d messages · %s · %s\n", th.Name, th.Messages, th.LastActive, th.ID)
			}
			if len(out) == 0 {
				fmt.Println("(no threads)")
			}
		})
	})
	return cmd
}

func printMessages(extra map[string]any, messages []render.Message) error {
	out := map[string]any{"messages": messages}
	for k, v := range extra {
		out[k] = v
	}
	return print(out, func() {
		render.Messages(os.Stdout, messages)
		if len(messages) == 0 {
			fmt.Println("(no messages)")
		}
	})
}

// views converts newest-first API messages to printed ones, oldest first.
func views(messages []discord.Message, guildID string, names map[string]string) []render.Message {
	out := make([]render.Message, len(messages))
	for i, m := range messages {
		out[len(messages)-1-i] = render.NewMessage(m, guildID, names)
	}
	return out
}

func countFlag(cmd *cobra.Command, n *int, def int) {
	cmd.Flags().IntVarP(n, "count", "n", def, fmt.Sprintf("how many messages (1 to %d)", maxMessages))
}

func checkCount(n int) error {
	if n < 1 || n > maxMessages {
		return usagef("--count must be between 1 and %d", maxMessages)
	}
	return nil
}

func readCmd() *cobra.Command {
	var n int
	var before, after, around string
	cmd := &cobra.Command{
		Use:   "read <channel>",
		Short: "Read a channel or direct message, oldest first",
		Example: `  lurk read "My Server/general" -n 30
  lurk read @alice --after 7d
  lurk read https://discord.com/channels/1/2/3        # a message link: shows the messages around it`,
		Args: cobra.ExactArgs(1),
	}
	countFlag(cmd, &n, 50)
	cmd.Flags().StringVar(&before, "before", "", "only messages before this message id, date or age (7d)")
	cmd.Flags().StringVar(&after, "after", "", "the first messages after this message id, date or age (7d)")
	cmd.Flags().StringVar(&around, "around", "", "messages around this message id")
	cmd.MarkFlagsMutuallyExclusive("before", "after", "around")
	cmd.RunE = run(func(ctx context.Context, c *discord.Client, args []string) error {
		if err := checkCount(n); err != nil {
			return err
		}
		// A link to one message means "show me that message in context".
		if _, linked, _ := discord.ParseURL(args[0]); linked != "" && before == "" && after == "" && around == "" {
			around = linked
		}
		page := discord.Page{Limit: n, Around: around}
		var err error
		if page.Before, err = bound(before); err != nil {
			return err
		}
		if page.After, err = bound(after); err != nil {
			return err
		}
		ch, err := c.ResolveChannel(ctx, args[0])
		if err != nil {
			return err
		}
		messages, err := c.Messages(ctx, ch.ID, page)
		if err != nil {
			return err
		}
		extra := map[string]any{"channel": named{ch.ID, cmp.Or(ch.Name, discord.DMName(ch))}}
		if len(messages) == n && after == "" && around == "" {
			extra["older"] = messages[len(messages)-1].ID // pass to --before for the previous page
		}
		return printMessages(extra, views(messages, ch.GuildID, nil))
	})
	return cmd
}

// bound parses an optional --before/--after/--since/--until value.
func bound(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	id, err := discord.ParseBound(s, time.Now())
	if err != nil {
		return "", usageError{err}
	}
	return id, nil
}

func searchCmd() *cobra.Command {
	var n, offset int
	var in, has []string
	var from, mentions, since, until string
	var oldest bool
	cmd := &cobra.Command{
		Use:   "search <server | @name> [words]",
		Short: "Search a server's messages, or one direct-message conversation",
		Long: `Search a server's messages, or one direct-message conversation (@name).
Words are optional when a filter is given. Results are newest first unless
--oldest; --json adds the total number of matches.`,
		Example: `  lurk search "My Server" "release date" --in general --since 30d
  lurk search "My Server" --from me --has link -n 10
  lurk search @alice invoice`,
		Args: cobra.RangeArgs(1, 2),
	}
	countFlag(cmd, &n, discord.SearchPageSize)
	cmd.Flags().IntVar(&offset, "offset", 0, "skip this many matches")
	cmd.Flags().StringArrayVar(&in, "in", nil, "only this channel of the server (repeatable)")
	cmd.Flags().StringVar(&from, "from", "", `only messages by this user id, or "me"`)
	cmd.Flags().StringVar(&mentions, "mentions", "", `only messages mentioning this user id, or "me"`)
	cmd.Flags().StringArrayVar(&has, "has", nil, "only messages with: link, embed, file, image, video, sound (repeatable)")
	cmd.Flags().StringVar(&since, "since", "", "only messages after this date, age (7d) or message id")
	cmd.Flags().StringVar(&until, "until", "", "only messages before this date, age (7d) or message id")
	cmd.Flags().BoolVar(&oldest, "oldest", false, "oldest matches first")
	cmd.RunE = run(func(ctx context.Context, c *discord.Client, args []string) error {
		if err := checkCount(n); err != nil {
			return err
		}
		q := discord.Query{Has: has, Offset: offset, OldestFirst: oldest}
		if len(args) == 2 {
			q.Content = args[1]
		}
		var err error
		if q.MinID, err = bound(since); err != nil {
			return err
		}
		if q.MaxID, err = bound(until); err != nil {
			return err
		}
		if q.AuthorID, err = userID(ctx, c, from); err != nil {
			return err
		}
		if q.MentionsID, err = userID(ctx, c, mentions); err != nil {
			return err
		}

		var search func(discord.Query) (discord.SearchResult, error)
		var guildID string
		names := map[string]string{}
		if strings.HasPrefix(args[0], "@") {
			if len(in) > 0 {
				return usagef("--in applies to servers, not to a direct message")
			}
			ch, err := c.ResolveChannel(ctx, args[0])
			if err != nil {
				return err
			}
			search = func(q discord.Query) (discord.SearchResult, error) { return c.SearchChannel(ctx, ch.ID, q) }
		} else {
			guild, err := c.ResolveGuild(ctx, args[0])
			if err != nil {
				return err
			}
			guildID = guild.ID
			channels, err := c.GuildChannels(ctx, guild.ID)
			if err != nil {
				return err
			}
			for _, ch := range channels {
				names[ch.ID] = ch.Name
			}
			for _, ref := range in {
				ch, err := c.ResolveChannel(ctx, guild.ID+"/"+ref)
				if err != nil {
					return err
				}
				q.ChannelIDs = append(q.ChannelIDs, ch.ID)
			}
			search = func(q discord.Query) (discord.SearchResult, error) { return c.SearchGuild(ctx, guild.ID, q) }
		}

		var found []discord.Message
		total := 0
		for len(found) < n {
			res, err := search(q)
			if err != nil {
				return err
			}
			total = res.Total
			for _, th := range res.Threads {
				names[th.ID] = th.Name
			}
			found = append(found, res.Messages...)
			q.Offset += len(res.Messages)
			if len(res.Messages) < discord.SearchPageSize {
				break
			}
		}
		found = found[:min(n, len(found))]
		messages := make([]render.Message, len(found))
		for i, m := range found {
			messages[i] = render.NewMessage(m, guildID, names)
		}
		out := map[string]any{"total": total, "offset": offset, "messages": messages}
		return print(out, func() {
			render.Messages(os.Stdout, messages)
			fmt.Printf("(%d of %d matches, from offset %d)\n", len(messages), total, offset)
		})
	})
	return cmd
}

// userID accepts a user id or "me".
func userID(ctx context.Context, c *discord.Client, ref string) (string, error) {
	switch {
	case ref == "" || discord.IsSnowflake(ref):
		return ref, nil
	case ref == "me":
		u, err := c.Me(ctx)
		return u.ID, err
	}
	return "", usagef(`%q is not a user id or "me" (ids are the author_id of --json output)`, ref)
}

func mentionsCmd() *cobra.Command {
	var n int
	cmd := &cobra.Command{Use: "mentions", Short: "Recent messages that mention you, oldest first", Args: cobra.NoArgs}
	countFlag(cmd, &n, 25)
	cmd.RunE = run(func(ctx context.Context, c *discord.Client, _ []string) error {
		if err := checkCount(n); err != nil {
			return err
		}
		messages, err := c.Mentions(ctx, n)
		if err != nil {
			return err
		}
		// Mentions come from any server without saying which: look each channel up once.
		channels := map[string]discord.Channel{}
		names := map[string]string{}
		out := make([]render.Message, len(messages))
		for i, m := range messages {
			ch, seen := channels[m.ChannelID]
			if !seen {
				if ch, err = c.Channel(ctx, m.ChannelID); err != nil {
					return err
				}
				channels[m.ChannelID] = ch
				names[m.ChannelID] = cmp.Or(ch.Name, discord.DMName(ch))
			}
			out[len(messages)-1-i] = render.NewMessage(m, ch.GuildID, names)
		}
		return printMessages(nil, out)
	})
	return cmd
}

func pinsCmd() *cobra.Command {
	return &cobra.Command{
		Use: "pins <channel>", Short: "Show a channel's pinned messages, oldest first", Args: cobra.ExactArgs(1),
		RunE: run(func(ctx context.Context, c *discord.Client, args []string) error {
			ch, err := c.ResolveChannel(ctx, args[0])
			if err != nil {
				return err
			}
			messages, err := c.Pins(ctx, ch.ID)
			if err != nil {
				return err
			}
			return printMessages(nil, views(messages, ch.GuildID, nil))
		}),
	}
}
