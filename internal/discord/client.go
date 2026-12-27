// Package discord is a read-only client for the API the Discord web app uses.
package discord

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

const (
	apiBase = "https://discord.com/api/v9"

	// The same browser identity discordo presents, so both tools look like one client.
	browserName    = "Chrome"
	browserMajor   = "152"
	browserVersion = browserMajor + ".0.0.0"
	userAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + browserVersion + " Safari/537.36"
	// Build number of the web app; Discord only uses it for statistics.
	clientBuildNumber = 649389

	maxAttempts = 4
	maxWait     = 15 * time.Second
	// Between the requests of a long read (History), as a person scrolling would leave.
	pagePause = 700 * time.Millisecond
)

// Client sends authenticated GET requests. It has no way to send anything else,
// so it cannot post, react, edit, delete or mark anything as read.
type Client struct {
	http    tls_client.HttpClient
	headers fhttp.Header
	base    string
	pause   time.Duration
}

func New(token string) (*Client, error) {
	httpClient, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(),
		tls_client.WithClientProfile(profiles.Chrome_152),
		tls_client.WithRandomTLSExtensionOrder(),
		tls_client.WithTimeoutSeconds(30),
		tls_client.WithCookieJar(tls_client.NewCookieJar()),
		tls_client.WithNotFollowRedirects(), // the token goes to discord.com only
	)
	if err != nil {
		return nil, fmt.Errorf("create http client: %w", err)
	}
	superProps, err := json.Marshal(map[string]any{
		"os": "Windows", "os_version": "10", "device": "",
		"browser": browserName, "browser_version": browserVersion, "browser_user_agent": userAgent,
		"client_build_number": clientBuildNumber, "client_event_source": nil,
		"system_locale": "en-US", "release_channel": "stable", "has_client_mods": false,
		"referrer": "", "referrer_current": "", "referring_domain": "", "referring_domain_current": "",
		"client_app_state": "focused",
	})
	if err != nil {
		return nil, err
	}
	h := fhttp.Header{}
	h.Set("Authorization", token)
	h.Set("User-Agent", userAgent)
	h.Set("Accept", "*/*")
	h.Set("Accept-Language", "en-US,en;q=0.9")
	h.Set("Origin", "https://discord.com")
	h.Set("Referer", "https://discord.com/channels/@me")
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	h.Set("Sec-Ch-Ua", `"Chromium";v="`+browserMajor+`", "Google Chrome";v="`+browserMajor+`", "Not_A Brand";v="24"`)
	h.Set("Sec-Ch-Ua-Mobile", "?0")
	h.Set("Sec-Ch-Ua-Platform", `"Windows"`)
	h.Set("X-Discord-Locale", "en-US")
	h.Set("X-Super-Properties", base64.StdEncoding.EncodeToString(superProps))
	if tz := localTimezone(); tz != "" {
		h.Set("X-Discord-Timezone", tz)
	}
	return &Client{http: httpClient, headers: h, base: apiBase, pause: pagePause}, nil
}

// localTimezone returns the IANA name of the system time zone, or "" if unknown.
func localTimezone() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	target, err := os.Readlink("/etc/localtime")
	if err != nil {
		return ""
	}
	if _, name, ok := strings.Cut(target, "zoneinfo/"); ok {
		return name
	}
	return ""
}

// APIError is a non-success answer from Discord.
type APIError struct {
	Status  int
	Code    int
	Message string
}

func (e *APIError) Error() string {
	if e.Status == 401 {
		return "discord no longer accepts this session: sign in again, see `lurk login --help`"
	}
	if e.Message == "" {
		return fmt.Sprintf("discord answered HTTP %d", e.Status)
	}
	return fmt.Sprintf("discord answered HTTP %d: %s", e.Status, e.Message)
}

// NoAccess reports whether err is Discord saying the thing does not exist or
// is closed to this account; it answers the two alike.
func NoAccess(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Status == 403 || api.Status == 404)
}

var ErrRateLimited = errors.New("rate limited by Discord for longer than lurk is willing to wait")

// get fetches path and decodes the JSON answer into out. It waits and retries
// when Discord rate-limits the request (429) or is still building a search
// index (202).
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	for attempt := 1; ; attempt++ {
		req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, target, nil)
		if err != nil {
			return err
		}
		req.Header = c.headers.Clone()
		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("request %s: %w", path, err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}

		switch {
		case resp.StatusCode == 200:
			if err := json.Unmarshal(body, out); err != nil {
				return fmt.Errorf("decode %s: %w", path, err)
			}
			return nil
		case resp.StatusCode == 429 || resp.StatusCode == 202:
			var wait struct {
				RetryAfter float64 `json:"retry_after"`
			}
			_ = json.Unmarshal(body, &wait)
			delay := time.Duration(wait.RetryAfter*float64(time.Second)) + 250*time.Millisecond
			if attempt == maxAttempts || delay > maxWait {
				if resp.StatusCode == 202 {
					return errors.New("discord is still preparing this search: try again in a moment")
				}
				return fmt.Errorf("%w (asked to wait %s)", ErrRateLimited, delay.Round(time.Second))
			}
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return ctx.Err()
			}
		default:
			apiErr := &APIError{Status: resp.StatusCode}
			var payload struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}
			if json.Unmarshal(body, &payload) == nil {
				apiErr.Code, apiErr.Message = payload.Code, payload.Message
			}
			return apiErr
		}
	}
}
