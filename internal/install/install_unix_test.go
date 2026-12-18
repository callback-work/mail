//go:build !windows

package install

import (
	"path/filepath"
	"slices"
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
