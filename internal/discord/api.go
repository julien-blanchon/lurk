package discord

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

type User struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Bot        bool   `json:"bot"`
}

// DisplayName is the name Discord shows for the user.
func (u User) DisplayName() string {
	if u.GlobalName != "" {
		return u.GlobalName
	}
	return u.Username
}

type Guild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Channel types, as numbered by Discord.
const (
	TypeText         = 0
	TypeDM           = 1
	TypeVoice        = 2
	TypeGroupDM      = 3
	TypeCategory     = 4
	TypeAnnouncement = 5
)

type Channel struct {
	ID            string `json:"id"`
	Type          int    `json:"type"`
	GuildID       string `json:"guild_id"`
	Name          string `json:"name"`
	Topic         string `json:"topic"`
	ParentID      string `json:"parent_id"`
	Position      int    `json:"position"`
	LastMessageID string `json:"last_message_id"`
	Recipients    []User `json:"recipients"`
	MessageCount  int    `json:"message_count"` // threads only
}

type Attachment struct {
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Size     int    `json:"size"`
}

type Embed struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Fields      []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"fields"`
}

type Reaction struct {
	Count int `json:"count"`
	Emoji struct {
		Name string `json:"name"`
	} `json:"emoji"`
}

type Message struct {
	ID                string       `json:"id"`
	ChannelID         string       `json:"channel_id"`
	Author            User         `json:"author"`
	Content           string       `json:"content"`
	Timestamp         string       `json:"timestamp"`
	EditedTimestamp   string       `json:"edited_timestamp"`
	Attachments       []Attachment `json:"attachments"`
	Embeds            []Embed      `json:"embeds"`
	Reactions         []Reaction   `json:"reactions"`
	Mentions          []User       `json:"mentions"`
	ReferencedMessage *Message     `json:"referenced_message"`
	Stickers          []struct {
		Name string `json:"name"`
	} `json:"sticker_items"`
	// A forwarded message carries the original here and has no content of its own.
	Snapshots []struct {
		Message Message `json:"message"`
	} `json:"message_snapshots"`
}

func (c *Client) Me(ctx context.Context) (User, error) {
	var u User
	return u, c.get(ctx, "/users/@me", nil, &u)
}

func (c *Client) Guilds(ctx context.Context) ([]Guild, error) {
	var g []Guild
	return g, c.get(ctx, "/users/@me/guilds", nil, &g)
}

func (c *Client) GuildChannels(ctx context.Context, guildID string) ([]Channel, error) {
	var ch []Channel
	return ch, c.get(ctx, "/guilds/"+guildID+"/channels", nil, &ch)
}

func (c *Client) DMs(ctx context.Context) ([]Channel, error) {
	var ch []Channel
	return ch, c.get(ctx, "/users/@me/channels", nil, &ch)
}

func (c *Client) Channel(ctx context.Context, id string) (Channel, error) {
	var ch Channel
	return ch, c.get(ctx, "/channels/"+id, nil, &ch)
}

// Page selects which messages of a channel to fetch. At most one of Before,
// After and Around is set; each is a message id.
type Page struct {
	Limit                 int
	Before, After, Around string
}

// Messages returns a channel's messages, newest first.
func (c *Client) Messages(ctx context.Context, channelID string, p Page) ([]Message, error) {
	q := url.Values{"limit": {strconv.Itoa(p.Limit)}}
	setIf(q, "before", p.Before)
	setIf(q, "after", p.After)
	setIf(q, "around", p.Around)
	var m []Message
	return m, c.get(ctx, "/channels/"+channelID+"/messages", q, &m)
}

// History returns up to limit messages of a channel, newest first: those
// before the id before (or the latest ones when it is empty), no older than
// the id oldest. It pauses between requests.
func (c *Client) History(ctx context.Context, channelID, oldest, before string, limit int) ([]Message, error) {
	var history []Message
	for len(history) < limit {
		want := min(100, limit-len(history))
		page, err := c.Messages(ctx, channelID, Page{Limit: want, Before: before})
		if err != nil {
			return nil, err
		}
		for _, m := range page {
			if oldest != "" && Older(m.ID, oldest) {
				return history, nil
			}
			history = append(history, m)
		}
		if len(page) < want {
			break
		}
		before = page[len(page)-1].ID
		select {
		case <-time.After(c.pause):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return history, nil
}

func (c *Client) Pins(ctx context.Context, channelID string) ([]Message, error) {
	var m []Message
	return m, c.get(ctx, "/channels/"+channelID+"/pins", nil, &m)
}

// Threads lists the threads of a channel, or the posts of a forum, most
// recently active first. Archived ones are a separate list on Discord's side.
func (c *Client) Threads(ctx context.Context, channelID string, archived bool, limit int) ([]Channel, error) {
	q := url.Values{
		"archived": {strconv.FormatBool(archived)}, "limit": {strconv.Itoa(limit)},
		"sort_by": {"last_message_time"}, "sort_order": {"desc"},
	}
	var res struct {
		Threads []Channel `json:"threads"`
	}
	return res.Threads, c.get(ctx, "/channels/"+channelID+"/threads/search", q, &res)
}

// Mentions returns recent messages that mention the account, newest first.
func (c *Client) Mentions(ctx context.Context, limit int) ([]Message, error) {
	q := url.Values{"limit": {strconv.Itoa(limit)}, "roles": {"true"}, "everyone": {"true"}}
	var m []Message
	return m, c.get(ctx, "/users/@me/mentions", q, &m)
}

// Query is a message search. Empty fields are left out; a field with several
// values matches any of them.
type Query struct {
	Content          string
	ChannelIDs       []string
	AuthorIDs        []string
	MentionIDs       []string
	AuthorTypes      []string // user, bot, webhook
	Has              []string // link, embed, file, image, video, sound, sticker, poll, snapshot
	LinkHosts        []string // example.com
	FileExtensions   []string // pdf
	FileNames        []string
	Pinned           bool
	MentionsEveryone bool
	MinID            string // only messages after this id
	MaxID            string // only messages before this id
	Sort             string // "newest" (default), "oldest" or "relevance"
	Offset           int
}

// SearchPageSize is how many results Discord returns per search request.
const SearchPageSize = 25

type SearchResult struct {
	Total    int
	Messages []Message
	Threads  []Channel // threads and forum posts the matches are in
}

// SearchGuild returns the first limit matches of q in a whole server.
func (c *Client) SearchGuild(ctx context.Context, guildID string, q Query, limit int) (SearchResult, error) {
	return c.search(ctx, "/guilds/"+guildID+"/messages/search", q, limit)
}

// SearchChannel returns the first limit matches of q in one direct-message conversation.
func (c *Client) SearchChannel(ctx context.Context, channelID string, q Query, limit int) (SearchResult, error) {
	return c.search(ctx, "/channels/"+channelID+"/messages/search", q, limit)
}

// search asks for page after page, from q.Offset, until it has limit matches
// or Discord has no more.
func (c *Client) search(ctx context.Context, path string, q Query, limit int) (SearchResult, error) {
	var res SearchResult
	for len(res.Messages) < limit {
		page, err := c.searchPage(ctx, path, q)
		if err != nil {
			return SearchResult{}, err
		}
		res.Total = page.Total
		res.Threads = append(res.Threads, page.Threads...)
		res.Messages = append(res.Messages, page.Messages...)
		q.Offset += len(page.Messages)
		if len(page.Messages) == 0 || q.Offset >= page.Total {
			break
		}
	}
	res.Messages = res.Messages[:min(limit, len(res.Messages))]
	return res, nil
}

func (c *Client) searchPage(ctx context.Context, path string, q Query) (SearchResult, error) {
	v := url.Values{"include_nsfw": {"true"}}
	setIf(v, "content", q.Content)
	setIf(v, "min_id", q.MinID)
	setIf(v, "max_id", q.MaxID)
	for key, values := range map[string][]string{
		"channel_id": q.ChannelIDs, "author_id": q.AuthorIDs, "mentions": q.MentionIDs,
		"author_type": q.AuthorTypes, "has": q.Has, "link_hostname": q.LinkHosts,
		"attachment_extension": q.FileExtensions, "attachment_filename": q.FileNames,
	} {
		for _, value := range values {
			v.Add(key, value)
		}
	}
	if q.Pinned {
		v.Set("pinned", "true")
	}
	if q.MentionsEveryone {
		v.Set("mention_everyone", "true")
	}
	switch q.Sort {
	case "oldest":
		v.Set("sort_by", "timestamp")
		v.Set("sort_order", "asc")
	case "relevance":
		v.Set("sort_by", "relevance")
	}
	if q.Offset > 0 {
		v.Set("offset", strconv.Itoa(q.Offset))
	}
	// Each hit arrives as a group of messages; the first one is the match.
	var raw struct {
		Total    int         `json:"total_results"`
		Messages [][]Message `json:"messages"`
		Threads  []Channel   `json:"threads"`
	}
	if err := c.get(ctx, path, v, &raw); err != nil {
		return SearchResult{}, err
	}
	res := SearchResult{Total: raw.Total, Threads: raw.Threads}
	for _, group := range raw.Messages {
		if len(group) > 0 {
			res.Messages = append(res.Messages, group[0])
		}
	}
	return res, nil
}

func setIf(v url.Values, key, value string) {
	if value != "" {
		v.Set(key, value)
	}
}
