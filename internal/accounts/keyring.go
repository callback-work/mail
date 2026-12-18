package accounts

import (
	"errors"

	"github.com/zalando/go-keyring"
)

type Keyring struct {
	Service string
}

func (k Keyring) Get(key string) (string, error) {
	return keyring.Get(k.Service, key)
}

func (k Keyring) Set(key, value string) error {
	return keyring.Set(k.Service, key, value)
}

func (k Keyring) Delete(key string) error {
	if err := keyring.Delete(k.Service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
