package mailbox

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"

	"callback-mail/internal/plaintext"
)

const maxPartSize = 4 << 20

type Person struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

type Letter struct {
	ID      string   `json:"id"`
	Date    string   `json:"date,omitempty"`
	From    Person   `json:"from"`
	To      []Person `json:"to,omitempty"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html,omitempty"`
}

func Parse(r io.Reader, textLimit int, withHTML bool) (Letter, error) {
	mr, err := mail.CreateReader(r)
	if mr == nil {
		return Letter{}, fmt.Errorf("mailbox: parse letter: %w", err)
	}
	defer mr.Close()

	h := mr.Header
	var l Letter
	l.ID, _ = h.MessageID()
	l.Subject, _ = h.Subject()
	if d, err := h.Date(); err == nil && !d.IsZero() {
		l.Date = d.UTC().Format(time.RFC3339)
	}
	if from, err := h.AddressList("From"); err == nil && len(from) > 0 {
		l.From = person(from[0])
	}
	if to, err := h.AddressList("To"); err == nil {
		for _, a := range to {
			l.To = append(l.To, person(a))
		}
	}

	text, html := bodies(mr)
	if text == "" {
		text = plaintext.FromHTML(html)
	}
	l.Text = plaintext.Truncate(plaintext.Tidy(text), textLimit)
	if withHTML {
		l.HTML = html
	}
	return l, nil
}

func person(a *mail.Address) Person {
	return Person{Name: a.Name, Address: a.Address}
}

func bodies(mr *mail.Reader) (text, html string) {
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) || p == nil {
			return text, html
		}
		if err != nil && !message.IsUnknownCharset(err) {
			return text, html
		}
		h, ok := p.Header.(*mail.InlineHeader)
		if !ok {
			continue
		}
		kind, _, _ := h.ContentType()
		if (kind != "text/plain" || text != "") && (kind != "text/html" || html != "") {
			continue
		}
		buf, err := io.ReadAll(io.LimitReader(p.Body, maxPartSize))
		if err != nil {
			continue
		}
		if kind == "text/plain" {
			text = string(buf)
		} else {
			html = string(buf)
		}
	}
}
