package render

import (
	"bytes"
	"testing"

	"github.com/julien-blanchon/lurk/internal/discord"
)

func TestNewMessage(t *testing.T) {
	raw := discord.Message{
		ID: "30", ChannelID: "20", Content: "hi <@1> and <@!2> and <@3>", Timestamp: "2026-12-26T13:03:00+00:00",
		Author:            discord.User{ID: "9", Username: "carol"},
		Mentions:          []discord.User{{ID: "1", Username: "alice", GlobalName: "Alice"}, {ID: "2", Username: "bob"}},
		Attachments:       []discord.Attachment{{Filename: "a.png", URL: "https://cdn/a.png"}},
		Embeds:            []discord.Embed{{Title: "Title", URL: "https://x"}, {}},
		Reactions:         []discord.Reaction{{Count: 2}},
		ReferencedMessage: &discord.Message{ID: "29", Content: "earlier", Author: discord.User{Username: "alice", GlobalName: "Alice"}},
	}
	raw.Reactions[0].Emoji.Name = "👍"

	m := NewMessage(raw, "10", map[string]string{"20": "general"})
	if m.Content != "hi @Alice and @bob and <@3>" {
		t.Errorf("content: %q", m.Content)
	}
	if m.URL != "https://discord.com/channels/10/20/30" || m.Channel != "general" || m.Author != "carol" {
		t.Errorf("identity: %+v", m)
	}
	if m.ReplyTo.Author != "Alice" || len(m.Embeds) != 1 || m.Embeds[0] != "Title — https://x" || m.Reactions["👍"] != 2 {
		t.Errorf("details: %+v", m)
	}
	if dm := NewMessage(raw, "", nil); dm.URL != "https://discord.com/channels/@me/20/30" {
		t.Errorf("dm url: %s", dm.URL)
	}
}

func TestMessagesText(t *testing.T) {
	var out bytes.Buffer
	Messages(&out, []Message{{
		ID: "30", Channel: "general", Author: "carol", Time: "not a time", Content: "line one\nline two",
		ReplyTo:     &Reply{Author: "Alice", Content: "earlier\nwords"},
		Attachments: []Attachment{{Name: "a.png", URL: "https://cdn/a.png"}},
	}})
	want := "[not a time] carol in #general · 30\n  ↳ replying to Alice: earlier words\n  line one\n  line two\n  [file] a.png https://cdn/a.png\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}
