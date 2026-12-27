// Package render turns Discord data into lurk's output: a stable JSON shape
// for programs, and compact text for reading.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/julien-blanchon/lurk/internal/discord"
)

type Attachment struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type Reply struct {
	ID      string `json:"id"`
	Author  string `json:"author"`
	Content string `json:"content"`
}

// Message is one message as lurk prints it.
type Message struct {
	ID          string         `json:"id"`
	Channel     string         `json:"channel,omitempty"` // channel name, when known
	ChannelID   string         `json:"channel_id"`
	Author      string         `json:"author"`
	AuthorID    string         `json:"author_id"`
	Bot         bool           `json:"bot,omitempty"`
	Time        string         `json:"time"`
	Edited      bool           `json:"edited,omitempty"`
	Forwarded   bool           `json:"forwarded,omitempty"` // content is the forwarded message's
	Content     string         `json:"content"`
	ReplyTo     *Reply         `json:"reply_to,omitempty"`
	Attachments []Attachment   `json:"attachments,omitempty"`
	Embeds      []string       `json:"embeds,omitempty"`
	Stickers    []string       `json:"stickers,omitempty"`
	Reactions   map[string]int `json:"reactions,omitempty"`
	URL         string         `json:"url"`
}

// Discord's inline markup: <@id> and <@!id> users, <#id> channels, <t:unix>
// and <t:unix:style> times, <:name:id> and <a:name:id> custom emoji.
var markup = regexp.MustCompile(`<(?:(@!?|#|t:)(\d+)(?::\w)?|a?(:\w+:)\d+)>`)

// plain rewrites Discord's inline markup into what a person would read, using
// the names Discord sent with the message. Unknown ids are left as they are.
func plain(text string, mentions []discord.User, channelNames map[string]string) string {
	return markup.ReplaceAllStringFunc(text, func(raw string) string {
		m := markup.FindStringSubmatch(raw)
		kind, id, emoji := m[1], m[2], m[3]
		switch kind {
		case "":
			return emoji
		case "#":
			if name := channelNames[id]; name != "" {
				return "#" + name
			}
		case "t:":
			if unix, err := strconv.ParseInt(id, 10, 64); err == nil {
				return time.Unix(unix, 0).Local().Format("2006-01-02 15:04")
			}
		default:
			for _, u := range mentions {
				if u.ID == id {
					return "@" + u.DisplayName()
				}
			}
		}
		return raw
	})
}

// NewMessage builds the printed form of m. guildID is "" for direct messages;
// channelNames maps channel ids to names and may be nil.
func NewMessage(m discord.Message, guildID string, channelNames map[string]string) Message {
	scope := guildID
	if scope == "" {
		scope = "@me"
	}
	out := Message{
		ID: m.ID, Channel: channelNames[m.ChannelID], ChannelID: m.ChannelID,
		Author: m.Author.DisplayName(), AuthorID: m.Author.ID, Bot: m.Author.Bot,
		Time: m.Timestamp, Edited: m.EditedTimestamp != "",
		URL: fmt.Sprintf("https://discord.com/channels/%s/%s/%s", scope, m.ChannelID, m.ID),
	}
	if r := m.ReferencedMessage; r != nil {
		out.ReplyTo = &Reply{ID: r.ID, Author: r.Author.DisplayName(), Content: plain(r.Content, r.Mentions, channelNames)}
	}
	for _, r := range m.Reactions {
		if out.Reactions == nil {
			out.Reactions = map[string]int{}
		}
		out.Reactions[r.Emoji.Name] += r.Count
	}

	body := m
	if len(m.Snapshots) > 0 {
		body, out.Forwarded = m.Snapshots[0].Message, true
	}
	out.Content = plain(body.Content, body.Mentions, channelNames)
	for _, a := range body.Attachments {
		out.Attachments = append(out.Attachments, Attachment{Name: a.Filename, URL: a.URL})
	}
	for _, e := range body.Embeds {
		lines := []string{e.Title, e.Description}
		for _, f := range e.Fields {
			lines = append(lines, f.Name+": "+f.Value)
		}
		lines = append(lines, e.URL)
		lines = slices.DeleteFunc(lines, func(s string) bool { return strings.TrimSpace(s) == "" })
		if len(lines) > 0 {
			out.Embeds = append(out.Embeds, plain(strings.Join(lines, "\n"), body.Mentions, channelNames))
		}
	}
	for _, s := range body.Stickers {
		out.Stickers = append(out.Stickers, s.Name)
	}
	return out
}

// JSON writes v as indented JSON.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Messages writes messages as text, one block each:
//
//	[2026-12-26 14:03] Alice in #general · 1234567890123456789
//	  the message
func Messages(w io.Writer, messages []Message) {
	line := func(label, text string) {
		fmt.Fprintln(w, "  "+label+strings.ReplaceAll(text, "\n", "\n  "))
	}
	for _, m := range messages {
		when := m.Time
		if t, err := time.Parse(time.RFC3339, m.Time); err == nil {
			when = t.Local().Format("2006-01-02 15:04")
		}
		where := ""
		if m.Channel != "" {
			where = " in #" + m.Channel
		}
		fmt.Fprintf(w, "[%s] %s%s · %s\n", when, m.Author, where, m.ID)
		if m.ReplyTo != nil {
			line("↳ replying to "+m.ReplyTo.Author+": ", oneLine(m.ReplyTo.Content, 80))
		}
		if m.Forwarded {
			line("↪ forwarded", "")
		}
		if m.Content != "" {
			line("", m.Content)
		}
		for _, a := range m.Attachments {
			line("[file] ", a.Name+" "+a.URL)
		}
		for _, e := range m.Embeds {
			line("[embed] ", e)
		}
		for _, s := range m.Stickers {
			line("[sticker] ", s)
		}
		if len(m.Reactions) > 0 {
			emoji := slices.Sorted(maps.Keys(m.Reactions))
			for i, name := range emoji {
				emoji[i] = fmt.Sprintf("%s %d", name, m.Reactions[name])
			}
			line("[reactions] ", strings.Join(emoji, "  "))
		}
	}
}

func oneLine(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}
