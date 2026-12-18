//go:build !windows

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

var (
	darwinBrowsers = []string{
		"Google/Chrome",
		"Google/Chrome Beta",
		"Chromium",
		"Microsoft Edge",
		"BraveSoftware/Brave-Browser",
		"Yandex/YandexBrowser",
		"Vivaldi",
		"Arc/User Data",
	}
	linuxBrowsers = []string{
		"google-chrome",
		"google-chrome-beta",
		"chromium",
		"microsoft-edge",
		"BraveSoftware/Brave-Browser",
		"yandex-browser",
		"vivaldi",
	}
)

func browserRoots(goos, home, xdgConfig string) []string {
	var base string
	var names []string
	if goos == "darwin" {
		base, names = filepath.Join(home, "Library", "Application Support"), darwinBrowsers
	} else {
		base, names = xdgConfig, linuxBrowsers
		if base == "" {
			base = filepath.Join(home, ".config")
		}
	}
	roots := make([]string, 0, len(names))
	for _, n := range names {
		roots = append(roots, filepath.Join(base, n))
	}
	return roots
}

func hostDirs() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("install: home dir: %w", err)
	}
	var dirs []string
	for _, root := range browserRoots(runtime.GOOS, home, os.Getenv("XDG_CONFIG_HOME")) {
		if _, err := os.Stat(root); err == nil {
			dirs = append(dirs, filepath.Join(root, "NativeMessagingHosts"))
		}
	}
	return dirs, nil
}

func register(_ string, manifest []byte) error {
	dirs, err := hostDirs()
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("install: create %s: %w", d, err)
		}
		if err := os.WriteFile(filepath.Join(d, HostName+".json"), manifest, 0o600); err != nil {
			return fmt.Errorf("install: write manifest: %w", err)
		}
	}
	return nil
}

func unregister(_ string) error {
	dirs, err := hostDirs()
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if err := os.Remove(filepath.Join(d, HostName+".json")); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("install: remove manifest: %w", err)
		}
	}
	return nil
}
