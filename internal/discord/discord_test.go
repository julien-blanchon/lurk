package discord

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseBound(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"1234567890123456789":  "1234567890123456789",
		"0d":                   SnowflakeAt(now),
		"36h":                  SnowflakeAt(now.Add(-36 * time.Hour)),
		"2w":                   SnowflakeAt(now.Add(-14 * 24 * time.Hour)),
		"2026-12-01T10:00:00Z": SnowflakeAt(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)),
		"2026-12-01":           SnowflakeAt(time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)),
	} {
		if got, err := ParseBound(in, now); err != nil || got != want {
			t.Errorf("ParseBound(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "banana", "7", "d", "-3d", "7m", "12345"} {
		if got, err := ParseBound(bad, now); err == nil {
			t.Errorf("ParseBound(%q) = %q, want an error", bad, got)
		}
	}
}

func TestSnowflakeAt(t *testing.T) {
	// The first second of 2015 is the Discord epoch.
	if got := SnowflakeAt(time.Date(2015, 1, 1, 0, 0, 1, 0, time.UTC)); got != "4194304000" {
		t.Errorf("got %s", got)
	}
}

func TestPick(t *testing.T) {
	guilds := []Guild{{"111111111111111111", "Rex"}, {"222222222222222222", "Rex Beta"}, {"333333333333333333", "Homelab"}}
	id := func(g Guild) string { return g.ID }
	name := func(g Guild) string { return g.Name }

	for ref, want := range map[string]string{
		"rex": "Rex", "REX BETA": "Rex Beta", "home": "Homelab", "333333333333333333": "Homelab",
	} {
		if got, err := pick("server", ref, guilds, id, name); err != nil || got.Name != want {
			t.Errorf("pick(%q) = %q, %v; want %q", ref, got.Name, err, want)
		}
	}

	var notFound *NotFoundError
	if _, err := pick("server", "nope", guilds, id, name); !errors.As(err, &notFound) || len(notFound.Candidates) != 0 {
		t.Errorf("missing: got %v", err)
	}
	if _, err := pick("server", "e", guilds, id, name); !errors.As(err, &notFound) || len(notFound.Candidates) != 3 {
		t.Errorf("ambiguous: got %v", err)
	}
}

func TestDMName(t *testing.T) {
	if got := DMName(Channel{Name: "trip"}); got != "trip" {
		t.Errorf("group: %q", got)
	}
	if got := DMName(Channel{Recipients: []User{{Username: "alice"}, {Username: "bob"}}}); got != "alice, bob" {
		t.Errorf("people: %q", got)
	}
}

// serve points a client at a local server that answers with the given handler.
func serve(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New("test-token")
	if err != nil {
		t.Fatal(err)
	}
	c.base = srv.URL
	return c
}

func TestGetSendsOnlyAuthenticatedGETs(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "test-token" || r.Header.Get("X-Super-Properties") == "" {
			t.Errorf("unexpected request: %s, headers %v", r.Method, r.Header)
		}
		w.Write([]byte(`{"id":"1","username":"alice","global_name":"Alice"}`))
	})
	u, err := c.Me(context.Background())
	if err != nil || u.DisplayName() != "Alice" {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestGetWaitsWhenRateLimited(t *testing.T) {
	calls := 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if calls++; calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"retry_after":0.05}`))
			return
		}
		w.Write([]byte(`[{"id":"1","name":"Rex"}]`))
	})
	guilds, err := c.Guilds(context.Background())
	if err != nil || len(guilds) != 1 || calls != 2 {
		t.Fatalf("got %v, %v after %d calls", guilds, err, calls)
	}
}

func TestGetGivesUpOnLongRateLimit(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"retry_after":600}`))
	})
	if _, err := c.Guilds(context.Background()); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
}

func TestGetReportsAPIErrors(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"code":10003,"message":"Unknown Channel"}`))
	})
	var apiErr *APIError
	if _, err := c.Channel(context.Background(), "1"); !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Message != "Unknown Channel" {
		t.Fatalf("got %v", err)
	}
}

func TestSearchKeepsTheMatchOfEachGroup(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("content") != "hello" || q["channel_id"][1] != "8" || q.Get("sort_order") != "asc" || q.Get("offset") != "25" {
			t.Errorf("unexpected query: %v", q)
		}
		w.Write([]byte(`{"total_results":40,"threads":[{"id":"9","name":"a thread"}],
			"messages":[[{"id":"1","content":"hello"},{"id":"2","content":"context"}],[{"id":"3","content":"hello again"}]]}`))
	})
	res, err := c.SearchGuild(context.Background(), "5", Query{Content: "hello", ChannelIDs: []string{"7", "8"}, Offset: 25, OldestFirst: true})
	if err != nil || res.Total != 40 || len(res.Messages) != 2 || res.Messages[1].ID != "3" || res.Threads[0].Name != "a thread" {
		t.Fatalf("got %+v, %v", res, err)
	}
}
