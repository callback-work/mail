package mailbox

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"callback-mail/internal/imaptest"
)

const (
	testAddress  = "me@example.com"
	testPassword = "app-password"
	greeting     = "* OK [CAPABILITY IMAP4rev1] ready\r\n"
)

const cp1251 = "Message-ID: <a4@example.ru>\r\n" +
	"From: =?windows-1251?Q?=CF=E5=F2=F0?= <petr@example.ru>\r\n" +
	"Subject: =?windows-1251?Q?=CF=F0=E8=E2=E5=F2?=\r\n" +
	"Content-Type: text/plain; charset=windows-1251\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"=CF=F0=E8=E2=E5=F2, =EC=E8=F0!\r\n"

const withAttachments = "Message-ID: <a5@example.com>\r\n" +
	"From: hr@company.example\r\n" +
	"Subject: Documents\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=outer\r\n" +
	"\r\n" +
	"--outer\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Disposition: attachment; filename=notes.txt\r\n" +
	"\r\n" +
	"attached notes\r\n" +
	"--outer\r\n" +
	"Content-Type: multipart/alternative; boundary=inner\r\n" +
	"\r\n" +
	"--inner\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"\r\n" +
	"See the contract.\r\n" +
	"--inner\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<p>See the <b>contract</b>.</p>\r\n" +
	"--inner--\r\n" +
	"--outer\r\n" +
	"Content-Type: application/pdf\r\n" +
	"Content-Disposition: attachment; filename=contract.pdf\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"JVBERi0xLjQK\r\n" +
	"--outer--\r\n"

var (
	since  = time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	recent = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	old    = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
)

type seeded struct {
	server *imaptest.Server
	imap   IMAP
	cred   Credentials
	uids   map[string]uint32
}

func seed(t *testing.T) seeded {
	t.Helper()
	s := imaptest.Start(t, testAddress, testPassword)
	uids := map[string]uint32{"old": s.Add(old, "Message-ID: <old@example.com>\r\nSubject: Old\r\n\r\nold\r\n")}
	for _, l := range []struct{ name, raw string }{
		{"plain", plain},
		{"html", htmlOnly},
		{"alternative", alternative},
		{"koi8", koi8},
		{"cp1251", cp1251},
		{"attachments", withAttachments},
	} {
		uids[l.name] = s.Add(recent, l.raw)
	}
	return seeded{
		server: s,
		imap:   IMAP{TLS: s.TLS},
		cred:   Credentials{Host: s.Addr, Address: testAddress, Password: testPassword},
		uids:   uids,
	}
}

func subjects(letters []Letter) string {
	out := make([]string, 0, len(letters))
	for _, l := range letters {
		out = append(out, l.Subject)
	}
	return strings.Join(out, "|")
}

func TestIMAPCheck(t *testing.T) {
	m := seed(t)
	if err := m.imap.Check(context.Background(), m.cred); err != nil {
		t.Fatalf("Check: %v", err)
	}
	wrong := m.cred
	wrong.Password = "wrong"
	err := m.imap.Check(context.Background(), wrong)
	if !errors.Is(err, ErrAuth) || !strings.HasSuffix(err.Error(), "Invalid credentials") {
		t.Fatalf("wrong password: err = %v, want ErrAuth with server text", err)
	}
}

func TestIMAPConnectErrors(t *testing.T) {
	m := seed(t)
	if err := (IMAP{}).Check(context.Background(), m.cred); !errors.Is(err, ErrConnect) {
		t.Fatalf("untrusted certificate: err = %v, want ErrConnect", err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().String()
	l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cred := m.cred
	cred.Host = closed
	if err := m.imap.Check(ctx, cred); !errors.Is(err, ErrConnect) {
		t.Fatalf("closed port: err = %v, want ErrConnect", err)
	}
	if _, err := m.imap.Fetch(ctx, cred, nil, since, 10); !errors.Is(err, ErrConnect) {
		t.Fatalf("Fetch on closed port: err = %v, want ErrConnect", err)
	}
	if _, err := m.imap.Get(ctx, cred, "a1@example.com"); !errors.Is(err, ErrConnect) {
		t.Fatalf("Get on closed port: err = %v, want ErrConnect", err)
	}
}

func TestIMAPFetchFirstPage(t *testing.T) {
	m := seed(t)
	page, err := m.imap.Fetch(context.Background(), m.cred, nil, since, 20)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	want := "Приглашение|Invitation|Offer|Приглашение на собеседование|Привет|Documents"
	if got := subjects(page.Letters); got != want {
		t.Fatalf("subjects = %q, want %q", got, want)
	}
	if page.More || page.Remaining != 0 || page.Cursor != (Cursor{Validity: 1, UID: m.uids["attachments"]}) {
		t.Fatalf("page = more %v, remaining %d, cursor %+v", page.More, page.Remaining, page.Cursor)
	}
	letters := page.Letters
	if letters[0].ID != "a1@example.com" || letters[0].Text != "Здравствуйте!\n\nЖдём вас в среду в 15:00." || letters[0].From.Name != "Анна Рекрутер" {
		t.Errorf("plain = %+v", letters[0])
	}
	if letters[1].ID != uidRef(1, m.uids["html"]) || letters[1].Text != "Приглашение\nна собеседование" || letters[1].HTML != "" {
		t.Errorf("html = %+v", letters[1])
	}
	if letters[2].Text != "Plain part" || letters[2].HTML != "" {
		t.Errorf("alternative = %+v", letters[2])
	}
	if letters[3].Text != "Здравствуйте! Ждём вас в среду." {
		t.Errorf("koi8-r = %+v", letters[3])
	}
	if letters[4].Text != "Привет, мир!" || letters[4].From != (Person{Name: "Петр", Address: "petr@example.ru"}) {
		t.Errorf("windows-1251 = %+v", letters[4])
	}
	if letters[5].Text != "See the contract." || letters[5].HTML != "" {
		t.Errorf("attachments = %+v", letters[5])
	}
}

func TestIMAPFetchPaging(t *testing.T) {
	m := seed(t)
	ctx := context.Background()
	var got []string
	var after *Cursor
	pages := []struct {
		count     int
		more      bool
		remaining int
	}{{2, true, 4}, {2, true, 2}, {2, false, 0}, {0, false, 0}}
	for i, want := range pages {
		page, err := m.imap.Fetch(ctx, m.cred, after, since, 2)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		if len(page.Letters) != want.count || page.More != want.more || page.Remaining != want.remaining {
			t.Fatalf("page %d = %d letters, more %v, remaining %d", i, len(page.Letters), page.More, page.Remaining)
		}
		if page.Cursor.Validity != 1 {
			t.Fatalf("page %d cursor = %+v", i, page.Cursor)
		}
		for _, l := range page.Letters {
			got = append(got, l.Subject)
		}
		after = &page.Cursor
	}
	if after.UID != m.uids["attachments"] {
		t.Fatalf("final cursor = %+v, want uid %d", after, m.uids["attachments"])
	}
	if strings.Join(got, "|") != "Приглашение|Invitation|Offer|Приглашение на собеседование|Привет|Documents" {
		t.Fatalf("paged subjects = %v", got)
	}

	next := m.server.Add(old, "Message-ID: <late@example.com>\r\nSubject: Late\r\n\r\nlate\r\n")
	page, err := m.imap.Fetch(ctx, m.cred, after, since, 2)
	if err != nil {
		t.Fatalf("Fetch after new letter: %v", err)
	}
	if subjects(page.Letters) != "Late" || page.Cursor.UID != next || page.More {
		t.Fatalf("after cursor = %q, cursor %+v, more %v", subjects(page.Letters), page.Cursor, page.More)
	}
}

func TestIMAPFetchAfterIgnoresSince(t *testing.T) {
	m := seed(t)
	page, err := m.imap.Fetch(context.Background(), m.cred, &Cursor{Validity: 1, UID: 0}, since, 1)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if subjects(page.Letters) != "Old" || page.Cursor.UID != m.uids["old"] || !page.More || page.Remaining != 6 {
		t.Fatalf("page = %q, cursor %+v, more %v, remaining %d", subjects(page.Letters), page.Cursor, page.More, page.Remaining)
	}
}

func TestIMAPFetchSinceAndLimit(t *testing.T) {
	m := seed(t)
	ctx := context.Background()
	page, err := m.imap.Fetch(ctx, m.cred, nil, old.AddDate(0, 0, -1), 3)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if subjects(page.Letters) != "Old|Приглашение|Invitation" || page.Remaining != 4 || !page.More {
		t.Fatalf("page = %q, remaining %d", subjects(page.Letters), page.Remaining)
	}

	page, err = m.imap.Fetch(ctx, m.cred, nil, recent.AddDate(0, 0, 1), 20)
	if err != nil {
		t.Fatalf("Fetch future: %v", err)
	}
	if len(page.Letters) != 0 || page.More || page.Cursor != (Cursor{Validity: 1, UID: m.uids["attachments"]}) {
		t.Fatalf("future page = %+v", page)
	}
}

func TestIMAPFetchEmptyInbox(t *testing.T) {
	s := imaptest.Start(t, testAddress, testPassword)
	cred := Credentials{Host: s.Addr, Address: testAddress, Password: testPassword}
	page, err := IMAP{TLS: s.TLS}.Fetch(context.Background(), cred, nil, since, 20)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if page.Letters == nil || len(page.Letters) != 0 || page.Cursor != (Cursor{Validity: 1}) {
		t.Fatalf("page = %+v", page)
	}
}

func TestIMAPFetchValidityChange(t *testing.T) {
	m := seed(t)
	ctx := context.Background()
	m.server.SetValidity(2)
	page, err := m.imap.Fetch(ctx, m.cred, &Cursor{Validity: 1, UID: m.uids["attachments"]}, since, 20)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(page.Letters) != 6 || page.Cursor != (Cursor{Validity: 2, UID: m.uids["attachments"]}) {
		t.Fatalf("page = %q, cursor %+v", subjects(page.Letters), page.Cursor)
	}
	if page.Letters[1].ID != uidRef(2, m.uids["html"]) {
		t.Fatalf("html letter id = %q", page.Letters[1].ID)
	}
	if _, err := m.imap.Get(ctx, m.cred, uidRef(1, m.uids["html"])); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get with stale uid ref: err = %v, want ErrNotFound", err)
	}
}

func TestIMAPFetchTruncatesText(t *testing.T) {
	m := seed(t)
	long := strings.Repeat("слово ", pageTextLimit)
	m.server.Add(recent, "Message-ID: <long@example.com>\r\nSubject: Long\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+long+"\r\n")
	ctx := context.Background()
	page, err := m.imap.Fetch(ctx, m.cred, &Cursor{Validity: 1, UID: m.uids["attachments"]}, since, 20)
	if err != nil || len(page.Letters) != 1 {
		t.Fatalf("Fetch = %+v, %v", page, err)
	}
	if n := len([]rune(page.Letters[0].Text)); n > pageTextLimit {
		t.Fatalf("page text = %d runes, want at most %d", n, pageTextLimit)
	}
	letter, err := m.imap.Get(ctx, m.cred, "long@example.com")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if letter.Text != strings.TrimSpace(long) {
		t.Fatalf("full text = %d runes, want %d", len([]rune(letter.Text)), len([]rune(strings.TrimSpace(long))))
	}
}

func TestIMAPGet(t *testing.T) {
	m := seed(t)
	ctx := context.Background()
	letter, err := m.imap.Get(ctx, m.cred, "a5@example.com")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if letter.ID != "a5@example.com" || letter.Text != "See the contract." || strings.TrimSpace(letter.HTML) != "<p>See the <b>contract</b>.</p>" {
		t.Fatalf("letter = %+v", letter)
	}

	letter, err = m.imap.Get(ctx, m.cred, uidRef(1, m.uids["html"]))
	if err != nil {
		t.Fatalf("Get by uid ref: %v", err)
	}
	if letter.Subject != "Invitation" || !strings.Contains(letter.HTML, "<b>собеседование</b>") {
		t.Fatalf("letter = %+v", letter)
	}

	letter, err = m.imap.Get(ctx, m.cred, "a3@example.ru")
	if err != nil || letter.Subject != "Приглашение на собеседование" {
		t.Fatalf("koi8-r letter = %+v, %v", letter, err)
	}
}

func TestIMAPGetMissing(t *testing.T) {
	m := seed(t)
	ctx := context.Background()
	for _, id := range []string{"missing@example.com", uidRef(1, 999)} {
		if _, err := m.imap.Get(ctx, m.cred, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q): err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestIMAPServerFailures(t *testing.T) {
	m := seed(t)
	ctx := context.Background()
	m.server.FailSearch(true)
	if _, err := m.imap.Fetch(ctx, m.cred, nil, since, 20); !errors.Is(err, ErrServer) {
		t.Fatalf("Fetch with failing search: err = %v, want ErrServer", err)
	}
	if _, err := m.imap.Get(ctx, m.cred, "a1@example.com"); !errors.Is(err, ErrServer) {
		t.Fatalf("Get with failing search: err = %v, want ErrServer", err)
	}
	m.server.FailSearch(false)
	m.server.FailSelect(true)
	if _, err := m.imap.Fetch(ctx, m.cred, nil, since, 20); !errors.Is(err, ErrMailbox) {
		t.Fatalf("Fetch without inbox: err = %v, want ErrMailbox", err)
	}
	wrong := m.cred
	wrong.Password = "wrong"
	if _, err := m.imap.Fetch(ctx, wrong, nil, since, 20); !errors.Is(err, ErrAuth) {
		t.Fatalf("Fetch with wrong password: err = %v, want ErrAuth", err)
	}
}

func TestIMAPConnectionLostDuringSignIn(t *testing.T) {
	s := imaptest.Raw(t, func(conn net.Conn) {
		_, _ = io.WriteString(conn, greeting)
		_, _ = bufio.NewReader(conn).ReadString('\n')
	})
	cred := Credentials{Host: s.Addr, Address: testAddress, Password: testPassword}
	if err := (IMAP{TLS: s.TLS}).Check(context.Background(), cred); !errors.Is(err, ErrConnect) || errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v, want ErrConnect", err)
	}
}

func TestIMAPCancelledDuringSignIn(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := imaptest.Raw(t, func(conn net.Conn) {
		_, _ = io.WriteString(conn, greeting)
		r := bufio.NewReader(conn)
		_, _ = r.ReadString('\n')
		cancel()
		_, _ = io.Copy(io.Discard, r)
	})
	cred := Credentials{Host: s.Addr, Address: testAddress, Password: testPassword}
	if err := (IMAP{TLS: s.TLS}).Check(ctx, cred); !errors.Is(err, ErrConnect) || errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v, want ErrConnect", err)
	}
}
