package mailbox

import "testing"

func TestUIDRef(t *testing.T) {
	ref := uidRef(42, 1001)
	validity, uid, ok := parseUIDRef(ref)
	if !ok || validity != 42 || uid != 1001 {
		t.Fatalf("parseUIDRef(%q) = %d, %d, %v", ref, validity, uid, ok)
	}
}

func TestParseUIDRefRejects(t *testing.T) {
	for _, id := range []string{"a1@example.com", "uid:", "uid:1", "uid:x:2", "uid:1:y", "uid:99999999999:1"} {
		if _, _, ok := parseUIDRef(id); ok {
			t.Errorf("parseUIDRef(%q): want not ok", id)
		}
	}
}
