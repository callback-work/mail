package provider

import (
	"errors"
	"testing"
)

func TestIMAPHost(t *testing.T) {
	tests := []struct {
		address string
		want    string
		err     error
	}{
		{"name@gmail.com", "imap.gmail.com:993", nil},
		{"Name@GMail.com ", "imap.gmail.com:993", nil},
		{"name@yandex.ru", "imap.yandex.ru:993", nil},
		{"name@yandex.com", "imap.yandex.ru:993", nil},
		{"name@ya.ru", "imap.yandex.ru:993", nil},
		{"name@bk.ru", "imap.mail.ru:993", nil},
		{"name@icloud.com", "imap.mail.me.com:993", nil},
		{"name@outlook.com", "", ErrUnsupported},
		{"name@company.example", "", ErrUnknown},
		{"not an address", "", ErrUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			got, err := IMAPHost(tt.address)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWithPort(t *testing.T) {
	tests := map[string]string{
		"imap.example.com":     "imap.example.com:993",
		"imap.example.com:143": "imap.example.com:143",
	}
	for in, want := range tests {
		if got := WithPort(in); got != want {
			t.Errorf("WithPort(%q) = %q, want %q", in, got, want)
		}
	}
}
