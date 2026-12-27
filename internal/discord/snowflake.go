package discord

import (
	"cmp"
	"fmt"
	"strconv"
	"time"
)

// Discord ids ("snowflakes") carry their creation time: milliseconds since
// 2015-01-01 in the bits above the lowest 22.
const discordEpochMs = 1420070400000

// SnowflakeAt returns the smallest id created at t, usable as a before/after
// bound. A time before Discord existed gives the first id.
func SnowflakeAt(t time.Time) string {
	return strconv.FormatInt(max(0, t.UnixMilli()-discordEpochMs)<<22, 10)
}

// Older reports whether id a was created before id b.
func Older(a, b string) bool {
	return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) < 0
}

// SnowflakeTime returns when the id was created, or the zero time if id is not one.
func SnowflakeTime(id string) time.Time {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(n>>22 + discordEpochMs)
}

func IsSnowflake(s string) bool {
	if len(s) < 15 || len(s) > 20 {
		return false
	}
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}

// ParseBound turns a message id, a date (2026-12-01), a timestamp (RFC 3339)
// or an age (36h, 7d, 2w) into a message id bound.
func ParseBound(s string, now time.Time) (string, error) {
	if IsSnowflake(s) {
		return s, nil
	}
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return SnowflakeAt(t), nil
		}
	}
	if n := len(s); n > 1 {
		unit := map[byte]time.Duration{'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}[s[n-1]]
		if count, err := strconv.Atoi(s[:n-1]); err == nil && unit != 0 && count >= 0 {
			return SnowflakeAt(now.Add(-time.Duration(count) * unit)), nil
		}
	}
	return "", fmt.Errorf("%q is not a message id, a date (2026-12-01), a timestamp or an age (36h, 7d, 2w)", s)
}
