//go:build !windows

package messages

import (
	"os"
	"strings"
)

func systemLocales() []string {
	var out []string
	if list := os.Getenv("LANGUAGE"); list != "" {
		out = append(out, strings.Split(list, ":")...)
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			out = append(out, v)
		}
	}
	return out
}
