package render

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/julien-blanchon/lurk/internal/discord"
)

func TestNewMessage(t *testing.T) {
	raw := discord.Message{
		ID: "30", ChannelID: "20", Content: "hi <@1> and <@!2> and <@3> in <#20> or <#21> <:tux:5> <a:party:6> at <t:1798300000:R>", Timestamp: "2026-12-26T13:03:00+00:00",
		Author:            discord.User{ID: "9", Username: "carol"},
		Mentions:          []discord.User{{ID: "1", Username: "alice", GlobalName: "Alice"}, {ID: "2", Username: "bob"}},
		Attachments:       []discord.Attachment{{Filename: "a.png", URL: "https://cdn/a.png"}},
		Embeds:            []discord.Embed{{Title: "Title <:tux:5>", Description: strings.Repeat("long ", 100), URL: "https://x"}, {}},
		Reactions:         []discord.Reaction{{Count: 2}},
		ReferencedMessage: &discord.Message{ID: "29", Content: "earlier", Author: discord.User{Username: "alice", GlobalName: "Alice"}},
	}
	raw.Reactions[0].Emoji.Name = "👍"

	m := NewMessage(raw, "10", map[string]string{"20": "general"})
	at := time.Unix(1798300000, 0).Local().Format("2006-01-02 15:04")
	if m.Content != "hi @Alice and @bob and <@3> in #general or <#21> :tux: :party: at "+at {
		t.Errorf("content: %q", m.Content)
	}
	if m.URL != "https://discord.com/channels/10/20/30" || m.Channel != "general" || m.Author != "carol" {
		t.Errorf("identity: %+v", m)
	}
	if m.ReplyTo.Author != "Alice" || len(m.Embeds) != 1 || m.Embeds[0] != "Title :tux:\n"+strings.Repeat("long ", 100)+"\nhttps://x" || m.Reactions["👍"] != 2 {
		t.Errorf("details: %+v", m)
	}
	if dm := NewMessage(raw, "", nil); dm.URL != "https://discord.com/channels/@me/20/30" {
		t.Errorf("dm url: %s", dm.URL)
	}
}

func TestNewMessageForwarded(t *testing.T) {
	var raw discord.Message
	raw.ID, raw.ChannelID = "30", "20"
	raw.Snapshots = make([]struct {
		Message discord.Message `json:"message"`
	}, 1)
	raw.Snapshots[0].Message = discord.Message{Content: "original", Attachments: []discord.Attachment{{Filename: "a.png"}}}
	m := NewMessage(raw, "10", nil)
	if !m.Forwarded || m.Content != "original" || len(m.Attachments) != 1 {
		t.Errorf("got %+v", m)
	}
}

func TestMessagesText(t *testing.T) {
	var out bytes.Buffer
	Messages(&out, []Message{{
		ID: "30", Channel: "general", Author: "carol", Time: "not a time", Content: "line one\nline two",
		ReplyTo:     &Reply{Author: "Alice", Content: "earlier\nwords"},
		Attachments: []Attachment{{Name: "a.png", URL: "https://cdn/a.png"}},
		Embeds:      []string{"Title\nbody"}, Stickers: []string{"wave"}, Reactions: map[string]int{"👍": 2, "🎉": 1},
	}})
	want := "[not a time] carol in #general · 30\n  ↳ replying to Alice: earlier words\n  line one\n  line two\n  [file] a.png https://cdn/a.png\n  [embed] Title\n  body\n  [sticker] wave\n  [reactions] 🎉 1  👍 2\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}
