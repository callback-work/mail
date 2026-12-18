package service

import (
	"bytes"
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/emersion/go-message/charset"
	"github.com/zalando/go-keyring"

	"callback-mail/internal/accounts"
	"callback-mail/internal/host"
	"callback-mail/internal/imaptest"
	"callback-mail/internal/mailbox"
)

const (
	imapAddress  = "me@example.com"
	imapPassword = "app-password"
	keyringName  = "Callback mail test"
)

var (
	letterDate = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	oldDate    = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
)

func letter(id, subject, contentType, body string) string {
	return "Message-ID: <" + id + ">\r\n" +
		"From: \"HR\" <hr@company.example>\r\n" +
		"To: " + imapAddress + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: " + contentType + "\r\n" +
		"\r\n" + body + "\r\n"
}

type endToEnd struct {
	server  *imaptest.Server
	service *Service
	store   *accounts.Store
}

func startEndToEnd(t *testing.T) endToEnd {
	t.Helper()
	keyring.MockInit()
	s := imaptest.Start(t, imapAddress, imapPassword)
	s.Add(oldDate, letter("old@company.example", "Old", "text/plain; charset=utf-8", "old"))
	s.Add(letterDate, letter("a1@company.example", "Interview", "text/plain; charset=utf-8", "See you on Wednesday."))
	s.Add(letterDate, letter("a2@company.example", "Offer", "text/html; charset=utf-8", "<p>Your <b>offer</b></p>"))
	s.Add(letterDate, letter("a3@company.example", "=?koi8-r?B?8NLJx8zB28XOycU=?=", "text/plain; charset=koi8-r", "\xf0\xd2\xc9\xd7\xc5\xd4"))
	store := accounts.NewStore(filepath.Join(t.TempDir(), "mail.json"), accounts.Keyring{Service: keyringName})
	svc := New(store, "1.2.3", WithMailbox(mailbox.IMAP{TLS: s.TLS}), WithClock(func() time.Time { return now }))
	return endToEnd{server: s, service: svc, store: store}
}

func callInto[T any](t *testing.T, s *Service, req Request) T {
	t.Helper()
	var in, out bytes.Buffer
	if err := host.Write(&in, req); err != nil {
		t.Fatalf("encode request: %v", err)
	}
	if err := s.Serve(context.Background(), &in, &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var res T
	if err := host.Read(&out, &res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("%d bytes after the response", out.Len())
	}
	return res
}

func (e endToEnd) login(t *testing.T) {
	t.Helper()
	res := callInto[LoginResult](t, e.service, Request{Type: "login", Address: imapAddress, Password: imapPassword, Host: e.server.Addr})
	if !res.OK || res.Address != imapAddress || res.Host != e.server.Addr {
		t.Fatalf("login = %+v", res)
	}
}

func subjectsOf(letters []mailbox.Letter) []string {
	out := make([]string, 0, len(letters))
	for _, l := range letters {
		out = append(out, l.Subject)
	}
	return out
}

func TestEndToEndLogin(t *testing.T) {
	e := startEndToEnd(t)
	refused := callInto[Failure](t, e.service, Request{Type: "login", Address: imapAddress, Password: "wrong", Host: e.server.Addr})
	if refused.Code != CodeAuth || refused.Detail != "Invalid credentials" {
		t.Fatalf("wrong password = %+v", refused)
	}
	if list, _ := e.store.List(); len(list) != 0 {
		t.Fatalf("refused mailbox kept: %+v", list)
	}
	if _, err := keyring.Get(keyringName, imapAddress); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("refused password kept in keyring: %v", err)
	}

	e.login(t)
	if password, err := keyring.Get(keyringName, imapAddress); err != nil || password != imapPassword {
		t.Fatalf("keyring = %q, %v", password, err)
	}
	ping := callInto[PingResult](t, e.service, Request{Type: "ping"})
	if !ping.OK || ping.Version != "1.2.3" || len(ping.Accounts) != 1 || ping.Accounts[0] != imapAddress {
		t.Fatalf("ping = %+v", ping)
	}

	if res := callInto[OKResult](t, e.service, Request{Type: "logout", Address: imapAddress}); !res.OK {
		t.Fatalf("logout = %+v", res)
	}
	if _, err := keyring.Get(keyringName, imapAddress); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("password left in keyring after logout: %v", err)
	}
	if res := callInto[Failure](t, e.service, Request{Type: "fetch", Address: imapAddress}); res.Code != CodeNoAccount {
		t.Fatalf("fetch after logout = %+v", res)
	}
}

func TestEndToEndFetch(t *testing.T) {
	e := startEndToEnd(t)
	e.login(t)
	first := callInto[FetchResult](t, e.service, Request{Type: "fetch", Address: imapAddress, SinceDays: 7, Limit: 2})
	if !first.OK || !first.More || first.Remaining != 1 || len(first.Letters) != 2 {
		t.Fatalf("first page = %+v", first)
	}
	if got := subjectsOf(first.Letters); got[0] != "Interview" || got[1] != "Offer" {
		t.Fatalf("first page subjects = %v", got)
	}
	if first.Letters[0].Text != "See you on Wednesday." || first.Letters[1].Text != "Your offer" || first.Letters[1].HTML != "" {
		t.Fatalf("first page letters = %+v", first.Letters)
	}

	second := callInto[FetchResult](t, e.service, Request{Type: "fetch", Address: imapAddress, After: &first.Cursor, Limit: 2})
	if !second.OK || second.More || len(second.Letters) != 1 || second.Letters[0].Subject != "Приглашение" || second.Letters[0].Text != "Привет" {
		t.Fatalf("second page = %+v", second)
	}

	last := callInto[FetchResult](t, e.service, Request{Type: "fetch", Address: imapAddress, After: &second.Cursor})
	if !last.OK || len(last.Letters) != 0 || last.Cursor != second.Cursor {
		t.Fatalf("caught up page = %+v", last)
	}

	e.server.SetValidity(9)
	reset := callInto[FetchResult](t, e.service, Request{Type: "fetch", Address: imapAddress, After: &second.Cursor, SinceDays: 365})
	if len(reset.Letters) != 4 || reset.Cursor.Validity != 9 || reset.Cursor.UID != second.Cursor.UID {
		t.Fatalf("page after UIDVALIDITY change = %+v", reset)
	}

	recent := callInto[FetchResult](t, e.service, Request{Type: "fetch", Address: imapAddress})
	if len(recent.Letters) != 0 || recent.Cursor.UID != second.Cursor.UID {
		t.Fatalf("default sinceDays page = %+v", recent)
	}
}

func TestEndToEndGet(t *testing.T) {
	e := startEndToEnd(t)
	e.login(t)
	res := callInto[GetResult](t, e.service, Request{Type: "get", Address: imapAddress, ID: "a2@company.example"})
	if !res.OK || res.Letter.ID != "a2@company.example" || res.Letter.Text != "Your offer" || res.Letter.HTML != "<p>Your <b>offer</b></p>\r\n" {
		t.Fatalf("get = %+v", res)
	}
	if res.Letter.From.Name != "HR" || len(res.Letter.To) != 1 || res.Letter.To[0].Address != imapAddress {
		t.Fatalf("get people = %+v", res.Letter)
	}
	if missing := callInto[Failure](t, e.service, Request{Type: "get", Address: imapAddress, ID: "missing@company.example"}); missing.Code != CodeNotFound || missing.Detail != "" {
		t.Fatalf("get missing = %+v", missing)
	}
}

func TestEndToEndServerFailures(t *testing.T) {
	e := startEndToEnd(t)
	e.login(t)

	e.server.FailSearch(true)
	if res := callInto[Failure](t, e.service, Request{Type: "fetch", Address: imapAddress}); res.Code != CodeServer || res.Detail == "" {
		t.Fatalf("failing search = %+v", res)
	}
	e.server.FailSearch(false)

	e.server.FailSelect(true)
	if res := callInto[Failure](t, e.service, Request{Type: "get", Address: imapAddress, ID: "a1@company.example"}); res.Code != CodeMailbox || res.Detail == "" {
		t.Fatalf("missing inbox = %+v", res)
	}
	e.server.FailSelect(false)

	if err := keyring.Set(keyringName, imapAddress, "changed"); err != nil {
		t.Fatal(err)
	}
	if res := callInto[Failure](t, e.service, Request{Type: "fetch", Address: imapAddress}); res.Code != CodeAuth {
		t.Fatalf("changed password = %+v", res)
	}
}

func TestEndToEndUnreachable(t *testing.T) {
	keyring.MockInit()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().String()
	l.Close()
	store := accounts.NewStore(filepath.Join(t.TempDir(), "mail.json"), accounts.Keyring{Service: keyringName})
	s := New(store, "1.2.3")
	res := callInto[Failure](t, s, Request{Type: "login", Address: imapAddress, Password: imapPassword, Host: closed})
	if res.Code != CodeConnect || res.Detail == "" {
		t.Fatalf("login to closed port = %+v", res)
	}
}

func TestEndToEndKeyringUnavailable(t *testing.T) {
	e := startEndToEnd(t)
	keyring.MockInitWithError(errors.New("locked"))
	t.Cleanup(keyring.MockInit)
	res := callInto[Failure](t, e.service, Request{Type: "login", Address: imapAddress, Password: imapPassword, Host: e.server.Addr})
	if res.Code != CodeSecrets {
		t.Fatalf("login with locked keyring = %+v", res)
	}
	if list, _ := e.store.List(); len(list) != 0 {
		t.Fatalf("account kept without password: %+v", list)
	}
}
