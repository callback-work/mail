package accounts

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

const keyringService = "Callback mail test"

func TestKeyring(t *testing.T) {
	keyring.MockInit()
	k := Keyring{Service: keyringService}
	if _, err := k.Get("me@example.com"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("Get missing: err = %v, want keyring.ErrNotFound", err)
	}
	if err := k.Set("me@example.com", "app-password"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if v, err := k.Get("me@example.com"); err != nil || v != "app-password" {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if v, err := keyring.Get(keyringService, "me@example.com"); err != nil || v != "app-password" {
		t.Fatalf("stored under service %q: %q, %v", keyringService, v, err)
	}
	if err := k.Delete("me@example.com"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := k.Delete("me@example.com"); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}
	if _, err := k.Get("me@example.com"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("Get after Delete: err = %v", err)
	}
}

func TestKeyringFailures(t *testing.T) {
	locked := errors.New("locked")
	keyring.MockInitWithError(locked)
	t.Cleanup(keyring.MockInit)
	k := Keyring{Service: keyringService}
	if _, err := k.Get("me@example.com"); !errors.Is(err, locked) {
		t.Fatalf("Get: err = %v", err)
	}
	if err := k.Set("me@example.com", "x"); !errors.Is(err, locked) {
		t.Fatalf("Set: err = %v", err)
	}
	if err := k.Delete("me@example.com"); !errors.Is(err, locked) {
		t.Fatalf("Delete: err = %v", err)
	}
}

func TestStoreWithKeyring(t *testing.T) {
	keyring.MockInit()
	s := NewStore(filepath.Join(t.TempDir(), "mail.json"), Keyring{Service: keyringService})
	a := Account{Address: "me@example.com", Host: "imap.example.com:993"}
	if err := s.Save(a, "app-password"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, password, err := s.Find("me@example.com"); err != nil || got != a || password != "app-password" {
		t.Fatalf("Find = %+v, %q, %v", got, password, err)
	}
	if err := keyring.Delete(keyringService, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Find("me@example.com"); !errors.Is(err, ErrSecrets) {
		t.Fatalf("Find without password: err = %v, want ErrSecrets", err)
	}
	if err := s.RemoveAll(); err != nil {
		t.Fatalf("RemoveAll with password already gone: %v", err)
	}
}
