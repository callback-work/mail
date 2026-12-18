package mailbox

import (
	"strings"
	"testing"

	_ "github.com/emersion/go-message/charset"
)

const plain = "Message-ID: <a1@example.com>\r\n" +
	"Date: Wed, 16 Dec 2026 10:30:00 +0300\r\n" +
	"From: \"Анна Рекрутер\" <anna@company.example>\r\n" +
	"To: me@example.com\r\n" +
	"Subject: =?utf-8?B?0J/RgNC40LPQu9Cw0YjQtdC90LjQtQ==?=\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"\r\n" +
	"Здравствуйте!\r\n\r\n\r\nЖдём вас   в среду в 15:00.\r\n"

const alternative = "Message-ID: <a2@example.com>\r\n" +
	"From: hr@company.example\r\n" +
	"Subject: Offer\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/alternative; boundary=b\r\n" +
	"\r\n" +
	"--b\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"\r\n" +
	"Plain part\r\n" +
	"--b\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<p>HTML part</p>\r\n" +
	"--b--\r\n"

const htmlOnly = "From: no-reply@hh.ru\r\n" +
	"Subject: Invitation\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<html><body><p>Приглашение</p><p>на <b>собеседование</b></p></body></html>\r\n"

const koi8 = "Message-ID: <a3@example.ru>\r\n" +
	"From: hr@example.ru\r\n" +
	"Subject: =?koi8-r?B?8NLJx8zB28XOycUgzsEg08/CxdPFxM/Xwc7JxQ==?=\r\n" +
	"Content-Type: text/plain; charset=koi8-r\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"=FA=C4=D2=C1=D7=D3=D4=D7=D5=CA=D4=C5! =F6=C4=A3=CD =D7=C1=D3 =D7 =D3=D2=C5=\r\n" +
	"=C4=D5.\r\n"

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		withHTML bool
		want     Letter
	}{
		{
			name: "plain",
			raw:  plain,
			want: Letter{
				ID:      "a1@example.com",
				Date:    "2026-12-16T07:30:00Z",
				From:    Person{Name: "Анна Рекрутер", Address: "anna@company.example"},
				To:      []Person{{Address: "me@example.com"}},
				Subject: "Приглашение",
				Text:    "Здравствуйте!\n\nЖдём вас в среду в 15:00.",
			},
		},
		{
			name:     "alternative prefers plain text",
			raw:      alternative,
			withHTML: true,
			want: Letter{
				ID:      "a2@example.com",
				From:    Person{Address: "hr@company.example"},
				Subject: "Offer",
				Text:    "Plain part",
				HTML:    "<p>HTML part</p>",
			},
		},
		{
			name: "html only becomes text",
			raw:  htmlOnly,
			want: Letter{
				From:    Person{Address: "no-reply@hh.ru"},
				Subject: "Invitation",
				Text:    "Приглашение\nна собеседование",
			},
		},
		{
			name: "koi8-r",
			raw:  koi8,
			want: Letter{
				ID:      "a3@example.ru",
				From:    Person{Address: "hr@example.ru"},
				Subject: "Приглашение на собеседование",
				Text:    "Здравствуйте! Ждём вас в среду.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.raw), 1000, tt.withHTML)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got.HTML = strings.TrimSpace(got.HTML)
			if !equal(got, tt.want) {
				t.Fatalf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestParseTruncatesText(t *testing.T) {
	got, err := Parse(strings.NewReader(plain), 5, false)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Text != "Здрав" {
		t.Fatalf("Text = %q, want %q", got.Text, "Здрав")
	}
}

func equal(a, b Letter) bool {
	if a.ID != b.ID || a.Date != b.Date || a.From != b.From || a.Subject != b.Subject || a.Text != b.Text || a.HTML != b.HTML {
		return false
	}
	if len(a.To) != len(b.To) {
		return false
	}
	for i := range a.To {
		if a.To[i] != b.To[i] {
			return false
		}
	}
	return true
}
