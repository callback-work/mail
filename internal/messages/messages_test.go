package messages

import "testing"

func TestFor(t *testing.T) {
	tests := []struct {
		name    string
		locales []string
		want    Text
	}{
		{"posix russian", []string{"ru_RU.UTF-8"}, texts["ru"]},
		{"windows russian", []string{"ru-RU"}, texts["ru"]},
		{"english", []string{"en_US.UTF-8"}, english},
		{"first known wins", []string{"de_DE", "ru_RU"}, texts["ru"]},
		{"c locale", []string{"C"}, english},
		{"modifier", []string{"ru_UA@euro"}, texts["ru"]},
		{"nothing", nil, english},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := For(tt.locales...); got != tt.want {
				t.Fatalf("For(%v) = %+v", tt.locales, got)
			}
		})
	}
}

func TestTextsComplete(t *testing.T) {
	for lang, text := range texts {
		if text.Installed == "" || text.Uninstalled == "" || text.Failed == "" || text.PressEnter == "" || text.Usage == "" {
			t.Errorf("%s: missing text: %+v", lang, text)
		}
	}
}
