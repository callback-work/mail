package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	ErrNotFound = errors.New("accounts: no such mailbox")
	ErrSecrets  = errors.New("accounts: secret store unavailable")
)

type Account struct {
	Address string `json:"address"`
	Host    string `json:"host"`
}

type Secrets interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

type Store struct {
	path    string
	secrets Secrets
}

type file struct {
	Accounts []Account `json:"accounts"`
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("accounts: config dir: %w", err)
	}
	return filepath.Join(dir, "Callback", "mail.json"), nil
}

func NewStore(path string, secrets Secrets) *Store {
	return &Store{path: path, secrets: secrets}
}

func (s *Store) List() ([]Account, error) {
	f, err := s.load()
	if err != nil {
		return nil, err
	}
	return f.Accounts, nil
}

func (s *Store) Find(address string) (Account, string, error) {
	f, err := s.load()
	if err != nil {
		return Account{}, "", err
	}
	i := index(f.Accounts, address)
	if i < 0 {
		return Account{}, "", ErrNotFound
	}
	a := f.Accounts[i]
	password, err := s.secrets.Get(a.Address)
	if err != nil {
		return Account{}, "", fmt.Errorf("%w: %w", ErrSecrets, err)
	}
	return a, password, nil
}

func (s *Store) Save(a Account, password string) error {
	if err := s.secrets.Set(a.Address, password); err != nil {
		return fmt.Errorf("%w: %w", ErrSecrets, err)
	}
	f, err := s.load()
	if err != nil {
		return err
	}
	if i := index(f.Accounts, a.Address); i >= 0 {
		f.Accounts[i] = a
	} else {
		f.Accounts = append(f.Accounts, a)
	}
	return s.store(f)
}

func (s *Store) Remove(address string) error {
	f, err := s.load()
	if err != nil {
		return err
	}
	i := index(f.Accounts, address)
	if i < 0 {
		return nil
	}
	if err := s.secrets.Delete(f.Accounts[i].Address); err != nil {
		return fmt.Errorf("%w: %w", ErrSecrets, err)
	}
	f.Accounts = slices.Delete(f.Accounts, i, i+1)
	return s.store(f)
}

func (s *Store) RemoveAll() error {
	f, err := s.load()
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range f.Accounts {
		if err := s.secrets.Delete(a.Address); err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", ErrSecrets, err))
		}
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, fmt.Errorf("accounts: remove: %w", err))
	}
	return errors.Join(errs...)
}

func (s *Store) load() (file, error) {
	var f file
	buf, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, fmt.Errorf("accounts: read: %w", err)
	}
	if err := json.Unmarshal(buf, &f); err != nil {
		return f, fmt.Errorf("accounts: decode: %w", err)
	}
	return f, nil
}

func (s *Store) store(f file) error {
	buf, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("accounts: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("accounts: create dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".mail-*.json")
	if err != nil {
		return fmt.Errorf("accounts: write: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(buf); err != nil {
		tmp.Close()
		return fmt.Errorf("accounts: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("accounts: write: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return fmt.Errorf("accounts: write: %w", err)
	}
	return nil
}

func index(list []Account, address string) int {
	address = strings.TrimSpace(address)
	return slices.IndexFunc(list, func(a Account) bool { return strings.EqualFold(a.Address, address) })
}
