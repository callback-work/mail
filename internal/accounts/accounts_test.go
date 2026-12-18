package accounts

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type memorySecrets map[string]string

func (m memorySecrets) Get(key string) (string, error) {
	v, ok := m[key]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}

func (m memorySecrets) Set(key, value string) error {
	m[key] = value
	return nil
}

func (m memorySecrets) Delete(key string) error {
	delete(m, key)
	return nil
}

type brokenSecrets struct{ memorySecrets }

func (brokenSecrets) Set(string, string) error { return errors.New("locked") }

func newStore(t *testing.T) (*Store, memorySecrets) {
	t.Helper()
	secrets := memorySecrets{}
	return NewStore(filepath.Join(t.TempDir(), "Callback", "mail.json"), secrets), secrets
}

func TestSaveFindRemove(t *testing.T) {
	s, secrets := newStore(t)
	a := Account{Address: "me@example.com", Host: "imap.example.com:993"}
	if err := s.Save(a, "app-password"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, password, err := s.Find("ME@example.com ")
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if got != a || password != "app-password" {
		t.Fatalf("Find = %+v, %q", got, password)
	}
	if err := s.Save(Account{Address: "me@example.com", Host: "imap2.example.com:993"}, "new"); err != nil {
		t.Fatalf("Save again: %v", err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Host != "imap2.example.com:993" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if err := s.Remove("me@example.com"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, _, err := s.Find("me@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Find after Remove: err = %v, want ErrNotFound", err)
	}
	if len(secrets) != 0 {
		t.Fatalf("secrets left: %v", secrets)
	}
}

func TestEmptyStore(t *testing.T) {
	s, _ := newStore(t)
	list, err := s.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if err := s.Remove("nobody@example.com"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := s.RemoveAll(); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
}

func TestSaveWithoutSecretStore(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "mail.json"), brokenSecrets{memorySecrets{}})
	err := s.Save(Account{Address: "me@example.com"}, "x")
	if !errors.Is(err, ErrSecrets) {
		t.Fatalf("err = %v, want ErrSecrets", err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Fatalf("account kept without its password: %+v", list)
	}
}

func TestRemoveAll(t *testing.T) {
	s, secrets := newStore(t)
	for _, address := range []string{"a@example.com", "b@example.com"} {
		if err := s.Save(Account{Address: address}, "x"); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	if err := s.RemoveAll(); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if list, _ := s.List(); len(list) != 0 || len(secrets) != 0 {
		t.Fatalf("left: %+v, %v", list, secrets)
	}
}

type lockedSecrets struct{ memorySecrets }

func (lockedSecrets) Get(string) (string, error) { return "", errors.New("locked") }

func (lockedSecrets) Delete(string) error { return errors.New("locked") }

func TestDefaultPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path, err := DefaultPath()
	if err != nil || path != filepath.Join(dir, "Callback", "mail.json") {
		t.Fatalf("DefaultPath = %q, %v", path, err)
	}
	if !strings.HasPrefix(path, home) {
		t.Fatalf("DefaultPath %q is outside %q", path, home)
	}
}

func TestSecretsUnavailable(t *testing.T) {
	secrets := lockedSecrets{memorySecrets{}}
	s := NewStore(filepath.Join(t.TempDir(), "mail.json"), secrets)
	for _, address := range []string{"a@example.com", "b@example.com"} {
		if err := s.Save(Account{Address: address}, "x"); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	if _, _, err := s.Find("a@example.com"); !errors.Is(err, ErrSecrets) {
		t.Fatalf("Find: err = %v, want ErrSecrets", err)
	}
	if err := s.Remove("a@example.com"); !errors.Is(err, ErrSecrets) {
		t.Fatalf("Remove: err = %v, want ErrSecrets", err)
	}
	if list, _ := s.List(); len(list) != 2 {
		t.Fatalf("Remove dropped the account while its password stayed: %+v", list)
	}
	err := s.RemoveAll()
	if !errors.Is(err, ErrSecrets) || strings.Count(err.Error(), "locked") != 2 {
		t.Fatalf("RemoveAll: err = %v, want both failures", err)
	}
	if _, statErr := os.Stat(s.path); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("RemoveAll kept the file: %v", statErr)
	}
}

func TestCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path, memorySecrets{})
	if _, err := s.List(); err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("List: err = %v, want decode error", err)
	}
	if _, _, err := s.Find("me@example.com"); err == nil {
		t.Fatal("Find: want error")
	}
	if err := s.Save(Account{Address: "me@example.com"}, "x"); err == nil {
		t.Fatal("Save: want error")
	}
	if err := s.Remove("me@example.com"); err == nil {
		t.Fatal("Remove: want error")
	}
	if err := s.RemoveAll(); err == nil {
		t.Fatal("RemoveAll: want error")
	}
}

func TestUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, memorySecrets{})
	if _, err := s.List(); err == nil || !strings.Contains(err.Error(), "read") {
		t.Fatalf("List of a directory: err = %v", err)
	}
}

func TestSaveReadOnlyDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		t.Skip("directory permissions are not enforced")
	}
	s := NewStore(filepath.Join(dir, "mail.json"), memorySecrets{})
	if err := s.Save(Account{Address: "me@example.com"}, "x"); err == nil || !strings.Contains(err.Error(), "accounts: write") {
		t.Fatalf("Save: err = %v, want write error", err)
	}
}

func TestStoredFile(t *testing.T) {
	s, _ := newStore(t)
	if err := s.Save(Account{Address: "me@example.com", Host: "imap.example.com:993"}, "secret-password"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	buf, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(buf), "secret-password") {
		t.Fatalf("password written to %s", s.path)
	}
	var f file
	if err := json.Unmarshal(buf, &f); err != nil || len(f.Accounts) != 1 || f.Accounts[0].Host != "imap.example.com:993" {
		t.Fatalf("file = %s, %v", buf, err)
	}
	info, err := os.Stat(filepath.Dir(s.path))
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v, %v", info.Mode(), err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(s.path), ".mail-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp files left: %v", leftovers)
	}
}
