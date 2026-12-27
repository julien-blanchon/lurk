package token

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/syndtr/goleveldb/leveldb"
)

// profile builds a browser profile whose discord.com storage holds value.
func profile(t *testing.T, key string, value []byte) string {
	t.Helper()
	dir := t.TempDir()
	db, err := leveldb.OpenFile(filepath.Join(dir, "Local Storage", "leveldb"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Put([]byte(key), value, nil); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFromBrowserProfile(t *testing.T) {
	latin1 := append([]byte{1}, `"abc.def"`...)
	utf16 := []byte{0, '"', 0, 'a', 0, 'b', 0, '"', 0}
	for name, value := range map[string][]byte{"abc.def": latin1, "ab": utf16} {
		if got, err := FromBrowserProfile(profile(t, localStorageKey, value)); err != nil || got != name {
			t.Errorf("got %q, %v; want %q", got, err, name)
		}
	}
	if _, err := FromBrowserProfile(profile(t, "_https://example.com\x00\x01token", latin1)); err == nil || !strings.Contains(err.Error(), "log into discord.com") {
		t.Errorf("other site: got %v", err)
	}
	if _, err := FromBrowserProfile(profile(t, localStorageKey, []byte{1, 'x'})); err == nil {
		t.Error("malformed value: want an error")
	}
	if _, err := FromBrowserProfile(t.TempDir()); err == nil {
		t.Error("not a profile: want an error")
	}
}

func TestSaveThenLoad(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := Save("abc.def"); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(); err != nil || got != "abc.def" {
		t.Fatalf("got %q, %v", got, err)
	}
	file, _ := path()
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode: %v, %v", info.Mode().Perm(), err)
	}
	// Saving over a file someone made readable by others closes it again.
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save("abc.def"); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode after a second Save: %v", info.Mode().Perm())
	}
	if err := Forget(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("after Forget: %v", err)
	}
	if err := Forget(); err != nil {
		t.Fatalf("Forget twice: %v", err)
	}
}
