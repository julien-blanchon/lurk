package discord

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// NotFoundError says a server, channel or conversation reference matched
// nothing, or matched several candidates.
type NotFoundError struct {
	Kind       string // "server", "channel" or "conversation"
	Ref        string
	Candidates []string // set when the reference is ambiguous
	Hint       string
}

func (e *NotFoundError) Error() string {
	if e.Hint != "" {
		return fmt.Sprintf("no %s matches %q: %s", e.Kind, e.Ref, e.Hint)
	}
	if len(e.Candidates) == 0 {
		return fmt.Sprintf("no %s matches %q", e.Kind, e.Ref)
	}
	return fmt.Sprintf("%q matches several %ss: %s", e.Ref, e.Kind, strings.Join(e.Candidates, "; "))
}

// Pick finds the item ref names: its id, else its exact name (case ignored),
// else the only name containing ref.
func Pick[T any](kind, ref string, items []T, id, name func(T) string) (T, error) {
	var zero T
	want := strings.ToLower(ref)
	var partial []T
	for _, it := range items {
		lower := strings.ToLower(name(it))
		if id(it) == ref || lower == want {
			return it, nil
		}
		if strings.Contains(lower, want) {
			partial = append(partial, it)
		}
	}
	switch len(partial) {
	case 0:
		return zero, &NotFoundError{Kind: kind, Ref: ref}
	case 1:
		return partial[0], nil
	}
	err := &NotFoundError{Kind: kind, Ref: ref}
	for _, it := range partial {
		err.Candidates = append(err.Candidates, fmt.Sprintf("%s (%s)", name(it), id(it)))
	}
	return zero, err
}

// ResolveGuild finds a server by id or name.
func (c *Client) ResolveGuild(ctx context.Context, ref string) (Guild, error) {
	guilds, err := c.Guilds(ctx)
	if err != nil {
		return Guild{}, err
	}
	return Pick("server", ref, guilds, func(g Guild) string { return g.ID }, func(g Guild) string { return g.Name })
}

var messageURL = regexp.MustCompile(`^https://(?:\w+\.)?discord(?:app)?\.com/channels/(?:@me|\d+)/(\d+)(?:/(\d+))?/?$`)

// ParseURL splits a Discord link into its channel id and, if the link points
// at one message, that message's id.
func ParseURL(ref string) (channelID, messageID string, ok bool) {
	m := messageURL.FindStringSubmatch(ref)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// ResolveChannel finds a channel (or thread) from one of four forms: its id, a
// Discord link, "server/channel" by names, or "@name" for a direct-message
// conversation.
func (c *Client) ResolveChannel(ctx context.Context, ref string) (Channel, error) {
	if id, _, ok := ParseURL(ref); ok {
		ref = id
	}
	switch {
	case IsSnowflake(ref):
		return c.Channel(ctx, ref)
	case strings.HasPrefix(ref, "@"):
		dms, err := c.DMs(ctx)
		if err != nil {
			return Channel{}, err
		}
		return Pick("conversation", ref[1:], dms, func(ch Channel) string { return ch.ID }, DMName)
	}
	// Channel names never contain "/", server names can: split on the last one.
	cut := strings.LastIndex(ref, "/")
	if cut < 0 {
		return Channel{}, &NotFoundError{Kind: "channel", Ref: ref, Hint: "give a channel id, a Discord link, server/channel, or @name for a direct message"}
	}
	guild, err := c.ResolveGuild(ctx, ref[:cut])
	if err != nil {
		return Channel{}, err
	}
	channels, err := c.GuildChannels(ctx, guild.ID)
	if err != nil {
		return Channel{}, err
	}
	readable := channels[:0:0]
	for _, ch := range channels {
		if ch.Type != TypeCategory {
			readable = append(readable, ch)
		}
	}
	return Pick("channel", strings.TrimPrefix(ref[cut+1:], "#"), readable, func(ch Channel) string { return ch.ID }, func(ch Channel) string { return ch.Name })
}

// DMName names a direct-message conversation: its group name, else the people in it.
func DMName(ch Channel) string {
	if ch.Name != "" {
		return ch.Name
	}
	names := make([]string, len(ch.Recipients))
	for i, u := range ch.Recipients {
		names[i] = u.Username
	}
	return strings.Join(names, ", ")
}
