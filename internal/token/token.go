// Package token finds and stores the Discord token lurk signs in with.
package token

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"github.com/zalando/go-keyring"
)

var ErrNotSignedIn = errors.New("not signed in: see `lurk login --help`")

// path is lurk's own token file, used on machines without a system keychain.
func path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "lurk", "token"), nil
}

// Load returns the token saved by `lurk login`, else the one discordo keeps in
// the system keychain.
func Load() (string, error) {
	file, err := path()
	if err != nil {
		return "", err
	}
	if data, err := os.ReadFile(file); err == nil {
		return strings.TrimSpace(string(data)), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	token, err := keyring.Get("discordo", "token")
	if err != nil {
		// No entry, or no keychain at all on this machine.
		return "", ErrNotSignedIn
	}
	return token, nil
}

// Save writes the token to lurk's own file, readable by the owner only.
func Save(token string) error {
	file, err := path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chmod(file, 0o600) // WriteFile keeps the mode of a file that already exists
}

// Forget removes the token saved by Save.
func Forget() error {
	file, err := path()
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// The key under which a Chromium profile stores discord.com's "token" entry.
const localStorageKey = "_https://discord.com\x00\x01token"

// FromBrowserProfile reads the token of the Discord session open in a Chromium
// profile (Chrome, Brave, terminal-browser, ...). The browser may be running:
// its storage is copied first, because it holds a lock on the original.
func FromBrowserProfile(profile string) (string, error) {
	source := filepath.Join(profile, "Local Storage", "leveldb")
	scratch, err := os.MkdirTemp("", "lurk-profile-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	if err := os.CopyFS(scratch, os.DirFS(source)); err != nil {
		return "", fmt.Errorf("read browser storage: %w", err)
	}
	os.Remove(filepath.Join(scratch, "LOCK"))

	db, err := leveldb.OpenFile(scratch, &opt.Options{ErrorIfMissing: true})
	if err != nil {
		return "", fmt.Errorf("open browser storage at %s: %w", source, err)
	}
	defer db.Close()
	raw, err := db.Get([]byte(localStorageKey), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return "", fmt.Errorf("no Discord session in %s: log into discord.com in that browser first", profile)
	}
	if err != nil {
		return "", err
	}
	return decodeStored(raw)
}

// decodeStored decodes a Chromium local-storage value: one byte for the
// encoding (0 is UTF-16, 1 is Latin-1), then the text, here a JSON string.
func decodeStored(raw []byte) (string, error) {
	if len(raw) < 2 {
		return "", errors.New("the stored Discord token is empty")
	}
	text := string(raw[1:])
	if raw[0] == 0 {
		units := make([]uint16, (len(raw)-1)/2)
		for i := range units {
			units[i] = uint16(raw[1+2*i]) | uint16(raw[2+2*i])<<8
		}
		text = string(utf16.Decode(units))
	}
	var token string
	if err := json.Unmarshal([]byte(text), &token); err != nil || token == "" {
		return "", errors.New("the stored Discord token has an unexpected form")
	}
	return token, nil
}
