package install

import (
	"encoding/json"
	"runtime"
	"testing"
)

func TestManifest(t *testing.T) {
	buf, err := Manifest("/opt/callback-mail", "abc")
	if err != nil {
		t.Fatalf("Manifest: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(buf, &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["name"] != HostName || m["path"] != "/opt/callback-mail" || m["type"] != "stdio" {
		t.Fatalf("manifest = %v", m)
	}
	origins, ok := m["allowed_origins"].([]any)
	if !ok || len(origins) != 1 || origins[0] != "chrome-extension://abc/" {
		t.Fatalf("allowed_origins = %v", m["allowed_origins"])
	}
}

func TestManifestEscapesPath(t *testing.T) {
	path := `C:\Users\Анна "Q"\AppData\Roaming\Callback\callback-mail.exe`
	buf, err := Manifest(path, "abc")
	if err != nil {
		t.Fatalf("Manifest: %v", err)
	}
	var m struct {
		Path        string `json:"path"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(buf, &m); err != nil || m.Path != path || m.Description == "" {
		t.Fatalf("manifest = %s, %v", buf, err)
	}
}

func TestBinaryName(t *testing.T) {
	want := "callback-mail"
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	if got := binaryName(); got != want {
		t.Fatalf("binaryName = %q, want %q", got, want)
	}
}
