package accounts

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

type Keyring struct {
	Service string
}

func (k Keyring) Get(key string) (string, error) {
	value, err := keyring.Get(k.Service, key)
	if err != nil {
		return "", fmt.Errorf("keyring get: %w", err)
	}
	return value, nil
}

func (k Keyring) Set(key, value string) error {
	if err := keyring.Set(k.Service, key, value); err != nil {
		return fmt.Errorf("keyring set: %w", err)
	}
	return nil
}

func (k Keyring) Delete(key string) error {
	if err := keyring.Delete(k.Service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("keyring delete: %w", err)
	}
	return nil
}
