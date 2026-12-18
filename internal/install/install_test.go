package install

import (
	"encoding/json"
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
