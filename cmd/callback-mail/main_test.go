package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"callback-mail/internal/accounts"
	"callback-mail/internal/host"
	"callback-mail/internal/install"
	"callback-mail/internal/messages"
	"callback-mail/internal/service"
)

type streams struct {
	in       *bytes.Buffer
	out, err bytes.Buffer
}

func (s *streams) console() console {
	return console{in: s.in, out: &s.out, err: &s.err}
}

func newStreams(in string) *streams {
	return &streams{in: bytes.NewBufferString(in)}
}

func sandbox(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("LANGUAGE", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

func TestVersion(t *testing.T) {
	s := newStreams("")
	if code := run([]string{"version"}, s.console()); code != 0 || s.out.String() != version+"\n" {
		t.Fatalf("version = %d, %q", code, s.out.String())
	}
}

func TestUsage(t *testing.T) {
	sandbox(t)
	s := newStreams("")
	if code := run([]string{"--help"}, s.console()); code != 2 || s.err.String() != messages.Current().Usage+"\n" || s.out.Len() != 0 {
		t.Fatalf("usage = %d, out %q, err %q", code, s.out.String(), s.err.String())
	}
}

func TestServe(t *testing.T) {
	sandbox(t)
	path, err := accounts.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	store := accounts.NewStore(path, accounts.Keyring{Service: keyringService})
	if err := store.Save(accounts.Account{Address: "me@gmail.com", Host: "imap.gmail.com:993"}, "app-password"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	s := newStreams("")
	if err := host.Write(s.in, service.Request{Type: "ping"}); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"chrome-extension://" + extensionID + "/"}, s.console()); code != 0 {
		t.Fatalf("serve = %d, stderr %q", code, s.err.String())
	}
	var ping service.PingResult
	if err := host.Read(&s.out, &ping); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !ping.OK || ping.Version != version || len(ping.Accounts) != 1 || ping.Accounts[0] != "me@gmail.com" {
		t.Fatalf("ping = %+v", ping)
	}
}

func TestServeBadRequest(t *testing.T) {
	sandbox(t)
	s := newStreams("")
	if code := run([]string{"chrome-extension://" + extensionID + "/"}, s.console()); code != 0 {
		t.Fatalf("serve = %d", code)
	}
	var res service.Failure
	if err := host.Read(&s.out, &res); err != nil || res.Code != service.CodeBadRequest {
		t.Fatalf("empty request = %+v, %v", res, err)
	}
}

func TestServeFailures(t *testing.T) {
	sandbox(t)
	s := newStreams("")
	c := s.console()
	c.out = brokenWriter{}
	if code := run([]string{"chrome-extension://" + extensionID + "/"}, c); code != 1 || !strings.Contains(s.err.String(), "closed pipe") {
		t.Fatalf("serve to closed stdout = %d, stderr %q", code, s.err.String())
	}

	t.Setenv("HOME", "")
	t.Setenv("APPDATA", "")
	s = newStreams("")
	if code := run([]string{"chrome-extension://" + extensionID + "/"}, s.console()); code != 1 || !strings.Contains(s.err.String(), "open accounts") {
		t.Fatalf("serve without home = %d, stderr %q", code, s.err.String())
	}
}

func TestInstallAndUninstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install on Windows writes the registry")
	}
	sandbox(t)
	text := messages.Current()
	dir, err := install.Dir()
	if err != nil {
		t.Fatal(err)
	}

	s := newStreams("\n")
	if code := run(nil, s.console()); code != 0 {
		t.Fatalf("install = %d, stderr %q", code, s.err.String())
	}
	if want := text.Installed + "\n\n" + text.PressEnter + "\n"; s.out.String() != want {
		t.Fatalf("install output = %q, want %q", s.out.String(), want)
	}
	if s.in.Len() != 0 {
		t.Fatal("install did not wait for Enter")
	}
	if _, err := os.Stat(filepath.Join(dir, "callback-mail")); err != nil {
		t.Fatalf("program not installed: %v", err)
	}

	s = newStreams("")
	if code := run([]string{"install"}, s.console()); code != 0 || s.out.String() != text.Installed+"\n" {
		t.Fatalf("install = %d, %q", code, s.out.String())
	}

	path, err := accounts.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	store := accounts.NewStore(path, accounts.Keyring{Service: keyringService})
	if err := store.Save(accounts.Account{Address: "me@gmail.com"}, "app-password"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	s = newStreams("")
	if code := run([]string{"uninstall"}, s.console()); code != 0 || s.out.String() != text.Uninstalled+"\n" {
		t.Fatalf("uninstall = %d, %q, stderr %q", code, s.out.String(), s.err.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "callback-mail")); !os.IsNotExist(err) {
		t.Fatalf("program left: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("accounts left: %v", err)
	}
	if _, err := keyring.Get(keyringService, "me@gmail.com"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("password left: %v", err)
	}
}

func TestInstallFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install on Windows writes the registry")
	}
	sandbox(t)
	dir, err := install.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	text := messages.Current()
	s := newStreams("")
	if code := run([]string{"install"}, s.console()); code != 1 || !strings.HasPrefix(s.err.String(), text.Failed+" install:") {
		t.Fatalf("install = %d, stderr %q", code, s.err.String())
	}

	s = newStreams("")
	if code := run([]string{"uninstall"}, s.console()); code != 1 || !strings.HasPrefix(s.err.String(), text.Failed) {
		t.Fatalf("uninstall = %d, stderr %q", code, s.err.String())
	}
}
