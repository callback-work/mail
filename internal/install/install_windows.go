//go:build windows

package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

var browserKeys = []string{
	`Software\Google\Chrome`,
	`Software\Chromium`,
	`Software\Microsoft\Edge`,
	`Software\BraveSoftware\Brave-Browser`,
	`Software\Yandex\YandexBrowser`,
	`Software\Vivaldi`,
}

func hostKey(browser string) string {
	return browser + `\NativeMessagingHosts\` + HostName
}

func register(dir string, manifest []byte) error {
	path := filepath.Join(dir, HostName+".json")
	if err := os.WriteFile(path, manifest, 0o644); err != nil {
		return fmt.Errorf("install: write manifest: %w", err)
	}
	for _, b := range browserKeys {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, hostKey(b), registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("install: registry %s: %w", b, err)
		}
		err = k.SetStringValue("", path)
		k.Close()
		if err != nil {
			return fmt.Errorf("install: registry %s: %w", b, err)
		}
	}
	return nil
}

func unregister(dir string) error {
	var errs []error
	for _, b := range browserKeys {
		if err := registry.DeleteKey(registry.CURRENT_USER, hostKey(b)); err != nil && !errors.Is(err, registry.ErrNotExist) {
			errs = append(errs, fmt.Errorf("install: registry %s: %w", b, err))
		}
	}
	if err := os.Remove(filepath.Join(dir, HostName+".json")); err != nil && !os.IsNotExist(err) {
		errs = append(errs, fmt.Errorf("install: remove manifest: %w", err))
	}
	return errors.Join(errs...)
}
