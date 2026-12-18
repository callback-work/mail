//go:build !windows

package install

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestBrowserRoots(t *testing.T) {
	tests := []struct {
		name, goos, xdg, want string
	}{
		{"macos", "darwin", "", filepath.Join("/home", "Library", "Application Support", "Google/Chrome")},
		{"linux default", "linux", "", filepath.Join("/home", ".config", "google-chrome")},
		{"linux xdg", "linux", "/xdg", filepath.Join("/xdg", "google-chrome")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if roots := browserRoots(tt.goos, "/home", tt.xdg); !slices.Contains(roots, tt.want) {
				t.Fatalf("roots %v lack %q", roots, tt.want)
			}
		})
	}
}

func fakeHome(t *testing.T) (home string, roots []string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	return home, browserRoots(runtime.GOOS, home, "")
}

func manifestPath(root string) string {
	return filepath.Join(root, "NativeMessagingHosts", HostName+".json")
}

func TestInstallUninstall(t *testing.T) {
	home, roots := fakeHome(t)
	installed := []string{roots[0], roots[4]}
	for _, root := range installed {
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	dir, err := Dir()
	if err != nil || !strings.HasPrefix(dir, home) || filepath.Base(dir) != "Callback" {
		t.Fatalf("Dir = %q, %v", dir, err)
	}

	if err := Install("abc"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := Install("abc"); err != nil {
		t.Fatalf("Install again: %v", err)
	}

	target := filepath.Join(dir, "callback-mail")
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("program = %v, %v", info, err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if selfInfo, err := os.Stat(self); err != nil || selfInfo.Size() != info.Size() {
		t.Fatalf("program is %d bytes, want a copy of %s", info.Size(), self)
	}
	if _, err := os.Stat(target + ".new"); !os.IsNotExist(err) {
		t.Fatalf("temporary copy left: %v", err)
	}

	want, err := Manifest(target, "abc")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range installed {
		buf, err := os.ReadFile(manifestPath(root))
		if err != nil || !bytes.Equal(buf, want) {
			t.Fatalf("manifest in %s = %s, %v", root, buf, err)
		}
	}
	for _, root := range roots {
		if slices.Contains(installed, root) {
			continue
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("created a folder for a missing browser: %s", root)
		}
	}

	if err := Uninstall(); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	for _, path := range []string{target, manifestPath(roots[0]), manifestPath(roots[4])} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s left after Uninstall: %v", path, err)
		}
	}
	if err := Uninstall(); err != nil {
		t.Fatalf("Uninstall again: %v", err)
	}
}

func TestInstallManifestFolderBlocked(t *testing.T) {
	_, roots := fakeHome(t)
	if err := os.MkdirAll(roots[0], 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roots[0], "NativeMessagingHosts"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Install("abc"); err == nil || !strings.Contains(err.Error(), "install: create") {
		t.Fatalf("Install: err = %v, want create error", err)
	}
}

func TestUninstallManifestBlocked(t *testing.T) {
	_, roots := fakeHome(t)
	if err := os.MkdirAll(filepath.Join(manifestPath(roots[0]), "busy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(); err == nil || !strings.Contains(err.Error(), "remove manifest") {
		t.Fatalf("Uninstall: err = %v, want remove manifest error", err)
	}
}

func TestBrowserRootsPerOS(t *testing.T) {
	darwin := browserRoots("darwin", "/home", "/xdg")
	if len(darwin) != len(darwinBrowsers) || darwin[len(darwin)-1] != filepath.Join("/home", "Library", "Application Support", "Arc/User Data") {
		t.Fatalf("darwin roots = %v", darwin)
	}
	linux := browserRoots("linux", "/home", "")
	if len(linux) != len(linuxBrowsers) {
		t.Fatalf("linux roots = %v", linux)
	}
	for _, root := range linux {
		if !strings.HasPrefix(root, filepath.Join("/home", ".config")) {
			t.Fatalf("linux root %q outside ~/.config", root)
		}
	}
}

func TestInstallWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	if err := Install("abc"); err == nil || !strings.Contains(err.Error(), "config dir") {
		t.Fatalf("Install: err = %v, want config dir error", err)
	}
	if err := Uninstall(); err == nil || !strings.Contains(err.Error(), "config dir") {
		t.Fatalf("Uninstall: err = %v, want config dir error", err)
	}
}

func TestInstallReadOnlyFolder(t *testing.T) {
	fakeHome(t)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		t.Skip("directory permissions are not enforced")
	}
	if err := Install("abc"); err == nil || !strings.Contains(err.Error(), "write program") {
		t.Fatalf("Install: err = %v, want write program error", err)
	}
}

func TestInstallFolderIsFile(t *testing.T) {
	fakeHome(t)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Install("abc"); err == nil || !strings.Contains(err.Error(), "create dir") {
		t.Fatalf("Install: err = %v, want create dir error", err)
	}
}
