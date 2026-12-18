package accounts

import (
	"errors"
	"path/filepath"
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
