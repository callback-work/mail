package provider

import (
	"errors"
	"net"
	"strings"
)

const imapsPort = "993"

var (
	ErrUnknown     = errors.New("provider: unknown mail service")
	ErrUnsupported = errors.New("provider: password sign-in over IMAP is not supported")
)

var hosts = map[string]string{
	"gmail.com":      "imap.gmail.com",
	"googlemail.com": "imap.gmail.com",
	"ya.ru":          "imap.yandex.ru",
	"mail.ru":        "imap.mail.ru",
	"bk.ru":          "imap.mail.ru",
	"inbox.ru":       "imap.mail.ru",
	"list.ru":        "imap.mail.ru",
	"internet.ru":    "imap.mail.ru",
	"icloud.com":     "imap.mail.me.com",
	"me.com":         "imap.mail.me.com",
	"mac.com":        "imap.mail.me.com",
	"rambler.ru":     "imap.rambler.ru",
	"lenta.ru":       "imap.rambler.ru",
	"ro.ru":          "imap.rambler.ru",
	"yahoo.com":      "imap.mail.yahoo.com",
}

var unsupported = map[string]bool{
	"outlook.com": true,
	"hotmail.com": true,
	"live.com":    true,
	"msn.com":     true,
}

func IMAPHost(address string) (string, error) {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return "", ErrUnknown
	}
	domain := strings.ToLower(strings.TrimSpace(address[at+1:]))
	switch {
	case unsupported[domain]:
		return "", ErrUnsupported
	case hosts[domain] != "":
		return net.JoinHostPort(hosts[domain], imapsPort), nil
	case strings.HasPrefix(domain, "yandex."):
		return net.JoinHostPort("imap.yandex.ru", imapsPort), nil
	default:
		return "", ErrUnknown
	}
}

func WithPort(host string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(host, imapsPort)
}
