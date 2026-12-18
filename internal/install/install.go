package install

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

const HostName = "app.callback.mail"

func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("install: config dir: %w", err)
	}
	return filepath.Join(dir, "Callback"), nil
}

func Install(extensionID string) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("install: create dir: %w", err)
	}
	target := filepath.Join(dir, binaryName())
	if err := copySelf(target); err != nil {
		return err
	}
	m, err := Manifest(target, extensionID)
	if err != nil {
		return err
	}
	return register(dir, m)
}

func Uninstall() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := unregister(dir); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, binaryName())); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("install: remove program: %w", err)
	}
	return nil
}

func Manifest(path, extensionID string) ([]byte, error) {
	m := struct {
		Name           string   `json:"name"`
		Description    string   `json:"description"`
		Path           string   `json:"path"`
		Type           string   `json:"type"`
		AllowedOrigins []string `json:"allowed_origins"`
	}{
		Name:           HostName,
		Description:    "Callback mail helper",
		Path:           path,
		Type:           "stdio",
		AllowedOrigins: []string{"chrome-extension://" + extensionID + "/"},
	}
	buf, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("install: encode manifest: %w", err)
	}
	return buf, nil
}

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "callback-mail.exe"
	}
	return "callback-mail"
}

func copySelf(target string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("install: locate program: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	if self == target {
		return nil
	}
	in, err := os.Open(self)
	if err != nil {
		return fmt.Errorf("install: read program: %w", err)
	}
	defer in.Close()

	tmp := target + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("install: write program: %w", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return fmt.Errorf("install: write program: %w", err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("install: write program: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("install: write program: %w", err)
	}
	return nil
}
