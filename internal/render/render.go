// Package render turns Discord data into lurk's output: a stable JSON shape
// for programs, and compact text for reading.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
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
	Content     string         `json:"content"`
	ReplyTo     *Reply         `json:"reply_to,omitempty"`
	Attachments []Attachment   `json:"attachments,omitempty"`
	Embeds      []string       `json:"embeds,omitempty"`
	Reactions   map[string]int `json:"reactions,omitempty"`
	URL         string         `json:"url"`
}

var userMention = regexp.MustCompile(`<@!?(\d+)>`)

// content replaces <@id> mentions with the names Discord sent along.
func content(m discord.Message) string {
	if len(m.Mentions) == 0 {
		return m.Content
	}
	return userMention.ReplaceAllStringFunc(m.Content, func(raw string) string {
		id := userMention.FindStringSubmatch(raw)[1]
		for _, u := range m.Mentions {
			if u.ID == id {
				return "@" + u.DisplayName()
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
		Time: m.Timestamp, Edited: m.EditedTimestamp != "", Content: content(m),
		URL: fmt.Sprintf("https://discord.com/channels/%s/%s/%s", scope, m.ChannelID, m.ID),
	}
	if r := m.ReferencedMessage; r != nil {
		out.ReplyTo = &Reply{ID: r.ID, Author: r.Author.DisplayName(), Content: content(*r)}
	}
	for _, a := range m.Attachments {
		out.Attachments = append(out.Attachments, Attachment{Name: a.Filename, URL: a.URL})
	}
	for _, e := range m.Embeds {
		if text := strings.TrimSpace(strings.Join(nonEmpty(e.Title, e.Description, e.URL), " — ")); text != "" {
			out.Embeds = append(out.Embeds, text)
		}
	}
	for _, r := range m.Reactions {
		if out.Reactions == nil {
			out.Reactions = map[string]int{}
		}
		out.Reactions[r.Emoji.Name] += r.Count
	}
	return out
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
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
			fmt.Fprintf(w, "  ↳ replying to %s: %s\n", m.ReplyTo.Author, oneLine(m.ReplyTo.Content, 80))
		}
		if m.Content != "" {
			fmt.Fprintln(w, "  "+strings.ReplaceAll(m.Content, "\n", "\n  "))
		}
		for _, a := range m.Attachments {
			fmt.Fprintf(w, "  [file] %s %s\n", a.Name, a.URL)
		}
		for _, e := range m.Embeds {
			fmt.Fprintf(w, "  [embed] %s\n", oneLine(e, 200))
		}
	}
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}
