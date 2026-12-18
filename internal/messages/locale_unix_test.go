//go:build !windows

package messages

import (
	"slices"
	"testing"
)

func setLocale(t *testing.T, language, all, messages, lang string) {
	t.Helper()
	t.Setenv("LANGUAGE", language)
	t.Setenv("LC_ALL", all)
	t.Setenv("LC_MESSAGES", messages)
	t.Setenv("LANG", lang)
}

func TestSystemLocales(t *testing.T) {
	setLocale(t, "de:ru", "C", "", "en_US.UTF-8")
	if got, want := systemLocales(), []string{"de", "ru", "C", "en_US.UTF-8"}; !slices.Equal(got, want) {
		t.Fatalf("systemLocales = %v, want %v", got, want)
	}
	setLocale(t, "", "", "", "")
	if got := systemLocales(); len(got) != 0 {
		t.Fatalf("systemLocales = %v, want none", got)
	}
}

func TestCurrent(t *testing.T) {
	tests := []struct {
		name                          string
		language, all, messages, lang string
		want                          Text
	}{
		{"lang", "", "", "", "ru_RU.UTF-8", texts["ru"]},
		{"lc_messages over lang", "", "", "en_US.UTF-8", "ru_RU.UTF-8", english},
		{"lc_all over lc_messages", "", "ru_RU.UTF-8", "en_US.UTF-8", "", texts["ru"]},
		{"language list first", "de:ru", "en_US.UTF-8", "", "", texts["ru"]},
		{"unset", "", "", "", "", english},
		{"unknown", "", "", "", "ja_JP.UTF-8", english},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLocale(t, tt.language, tt.all, tt.messages, tt.lang)
			if got := Current(); got != tt.want {
				t.Fatalf("Current() = %+v", got)
			}
		})
	}
}
