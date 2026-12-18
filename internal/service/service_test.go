package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"callback-mail/internal/accounts"
	"callback-mail/internal/host"
	"callback-mail/internal/mailbox"
	"callback-mail/internal/provider"
)

type memorySecrets map[string]string

func (m memorySecrets) Get(key string) (string, error) {
	v, ok := m[key]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}

func (m memorySecrets) Set(key, value string) error {
	m[key] = value
	return nil
}

func (m memorySecrets) Delete(key string) error {
	delete(m, key)
	return nil
}

type fakeMailbox struct {
	checkErr  error
	page      mailbox.Page
	letter    mailbox.Letter
	gotCred   mailbox.Credentials
	gotSince  time.Time
	gotLimit  int
	gotCursor *mailbox.Cursor
}

func (f *fakeMailbox) Check(_ context.Context, cred mailbox.Credentials) error {
	f.gotCred = cred
	return f.checkErr
}

func (f *fakeMailbox) Fetch(_ context.Context, cred mailbox.Credentials, after *mailbox.Cursor, since time.Time, limit int) (mailbox.Page, error) {
	f.gotCred, f.gotCursor, f.gotSince, f.gotLimit = cred, after, since, limit
	return f.page, nil
}

func (f *fakeMailbox) Get(_ context.Context, cred mailbox.Credentials, _ string) (mailbox.Letter, error) {
	f.gotCred = cred
	return f.letter, nil
}

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func newService(t *testing.T, m *fakeMailbox) (*Service, *accounts.Store) {
	t.Helper()
	store := accounts.NewStore(filepath.Join(t.TempDir(), "mail.json"), memorySecrets{})
	return New(store, "1.2.3", WithMailbox(m), WithClock(func() time.Time { return now })), store
}

func call(t *testing.T, s *Service, req any) map[string]any {
	t.Helper()
	var in, out bytes.Buffer
	if err := host.Write(&in, req); err != nil {
		t.Fatalf("encode request: %v", err)
	}
	if err := s.Serve(context.Background(), &in, &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var res map[string]any
	if err := host.Read(&out, &res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return res
}

func TestLoginKeepsWorkingMailbox(t *testing.T) {
	m := &fakeMailbox{}
	s, store := newService(t, m)
	res := call(t, s, Request{Type: "login", Address: " me@gmail.com ", Password: "app-password"})
	if res["ok"] != true || res["host"] != "imap.gmail.com:993" {
		t.Fatalf("login = %v", res)
	}
	if m.gotCred.Address != "me@gmail.com" || m.gotCred.Password != "app-password" {
		t.Fatalf("checked with %+v", m.gotCred)
	}
	if _, password, err := store.Find("me@gmail.com"); err != nil || password != "app-password" {
		t.Fatalf("Find = %q, %v", password, err)
	}
	ping := call(t, s, Request{Type: "ping"})
	if ping["version"] != "1.2.3" || fmt.Sprint(ping["accounts"]) != "[me@gmail.com]" {
		t.Fatalf("ping = %v", ping)
	}
}

func TestLoginRefused(t *testing.T) {
	s, store := newService(t, &fakeMailbox{checkErr: fmt.Errorf("%w: %w", mailbox.ErrAuth, errors.New("[AUTHENTICATIONFAILED] Invalid credentials (Failure)"))})
	res := call(t, s, Request{Type: "login", Address: "me@gmail.com", Password: "wrong"})
	if res["error"] != string(CodeAuth) || res["detail"] != "[AUTHENTICATIONFAILED] Invalid credentials (Failure)" {
		t.Fatalf("login = %v", res)
	}
	if list, _ := store.List(); len(list) != 0 {
		t.Fatalf("refused mailbox kept: %+v", list)
	}
}

func TestLoginHost(t *testing.T) {
	tests := []struct {
		name    string
		address string
		host    string
		want    string
		code    Code
	}{
		{"given host gets a port", "me@company.example", "imap.company.example", "imap.company.example:993", ""},
		{"unknown service", "me@company.example", "", "", CodeUnknownHost},
		{"outlook", "me@outlook.com", "", "", CodeUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newService(t, &fakeMailbox{})
			res := call(t, s, Request{Type: "login", Address: tt.address, Password: "x", Host: tt.host})
			if tt.code != "" {
				if res["error"] != string(tt.code) {
					t.Fatalf("login = %v, want error %q", res, tt.code)
				}
				return
			}
			if res["host"] != tt.want {
				t.Fatalf("host = %v, want %q", res["host"], tt.want)
			}
		})
	}
}

func TestFetch(t *testing.T) {
	m := &fakeMailbox{page: mailbox.Page{
		Letters: []mailbox.Letter{{ID: "a1", Subject: "Hi"}},
		Cursor:  mailbox.Cursor{Validity: 7, UID: 12},
		More:    true,
	}}
	s, store := newService(t, m)
	if err := store.Save(accounts.Account{Address: "me@gmail.com", Host: "imap.gmail.com:993"}, "pw"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	after := &mailbox.Cursor{Validity: 7, UID: 3}
	res := call(t, s, Request{Type: "fetch", Address: "me@gmail.com", After: after, SinceDays: 1000, Limit: 500})
	if res["ok"] != true || res["more"] != true || len(res["letters"].([]any)) != 1 {
		t.Fatalf("fetch = %v", res)
	}
	if m.gotLimit != maxLimit {
		t.Fatalf("limit = %d, want %d", m.gotLimit, maxLimit)
	}
	if want := now.AddDate(0, 0, -maxSinceDays); !m.gotSince.Equal(want) {
		t.Fatalf("since = %v, want %v", m.gotSince, want)
	}
	if *m.gotCursor != *after || m.gotCred.Password != "pw" {
		t.Fatalf("cursor %+v, cred %+v", m.gotCursor, m.gotCred)
	}
}

func TestFetchUnknownMailbox(t *testing.T) {
	s, _ := newService(t, &fakeMailbox{})
	if res := call(t, s, Request{Type: "fetch", Address: "me@gmail.com"}); res["error"] != string(CodeNoAccount) {
		t.Fatalf("fetch = %v", res)
	}
}

func TestGetDropsOversizedHTML(t *testing.T) {
	m := &fakeMailbox{letter: mailbox.Letter{ID: "a1", Text: "text", HTML: strings.Repeat("x", host.MaxResponseSize)}}
	s, store := newService(t, m)
	if err := store.Save(accounts.Account{Address: "me@gmail.com", Host: "imap.gmail.com:993"}, "pw"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	res := call(t, s, Request{Type: "get", Address: "me@gmail.com", ID: "a1"})
	letter, ok := res["letter"].(map[string]any)
	if !ok || letter["text"] != "text" || letter["html"] != nil {
		t.Fatalf("get = %v", res)
	}
}

func TestBadRequests(t *testing.T) {
	s, _ := newService(t, &fakeMailbox{})
	for _, req := range []Request{{Type: "nope"}, {Type: "login"}, {Type: "get", Address: "me@gmail.com"}} {
		if res := call(t, s, req); res["error"] != string(CodeBadRequest) {
			t.Errorf("%+v = %v", req, res)
		}
	}

	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader("garbage"), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var res Failure
	if err := host.Read(&out, &res); err != nil || res.Code != CodeBadRequest {
		t.Fatalf("garbage = %+v, %v", res, err)
	}
}

func TestFailureOfKeepsOnlyServerText(t *testing.T) {
	if f := FailureOf(accounts.ErrNotFound); f.Detail != "" {
		t.Fatalf("detail = %q", f.Detail)
	}
	long := fmt.Errorf("%w: %w", mailbox.ErrServer, errors.New(strings.Repeat("ы", 400)))
	if f := FailureOf(long); len(f.Detail) > maxDetail || !utf8.ValidString(f.Detail) {
		t.Fatalf("detail = %d bytes, valid %v", len(f.Detail), utf8.ValidString(f.Detail))
	}
}

func TestCodeOf(t *testing.T) {
	tests := []struct {
		err  error
		want Code
	}{
		{fmt.Errorf("%w: refused", mailbox.ErrAuth), CodeAuth},
		{fmt.Errorf("%w: dial", mailbox.ErrConnect), CodeConnect},
		{mailbox.ErrNotFound, CodeNotFound},
		{fmt.Errorf("%w: fetch", mailbox.ErrServer), CodeServer},
		{mailbox.ErrMailbox, CodeMailbox},
		{provider.ErrUnsupported, CodeUnsupported},
		{provider.ErrUnknown, CodeUnknownHost},
		{accounts.ErrNotFound, CodeNoAccount},
		{fmt.Errorf("%w: locked", accounts.ErrSecrets), CodeSecrets},
		{host.ErrTooLarge, CodeTooLarge},
		{ErrBadRequest, CodeBadRequest},
		{errors.New("other"), CodeInternal},
	}
	for _, tt := range tests {
		if got := CodeOf(tt.err); got != tt.want {
			t.Errorf("CodeOf(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestFetchResultIsFlat(t *testing.T) {
	buf, err := json.Marshal(FetchResult{OK: true, Page: mailbox.Page{Letters: []mailbox.Letter{}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(buf); got != `{"ok":true,"letters":[],"cursor":{"validity":0,"uid":0},"more":false,"remaining":0}` {
		t.Fatalf("json = %s", got)
	}
}

func TestGetDropsHTMLThatGrowsWhenEncoded(t *testing.T) {
	m := &fakeMailbox{letter: mailbox.Letter{ID: "a1", Text: "text", HTML: strings.Repeat("<b>x</b>", 60_000)}}
	s, store := newService(t, m)
	if err := store.Save(accounts.Account{Address: "me@gmail.com", Host: "imap.gmail.com:993"}, "pw"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	res := call(t, s, Request{Type: "get", Address: "me@gmail.com", ID: "a1"})
	letter, ok := res["letter"].(map[string]any)
	if !ok || letter["text"] != "text" || letter["html"] != nil {
		t.Fatalf("get = %v", res["error"])
	}
}

func TestServeTooLarge(t *testing.T) {
	big := strings.Repeat("x", host.MaxResponseSize/2)
	m := &fakeMailbox{page: mailbox.Page{Letters: []mailbox.Letter{{ID: "a1", Text: big}, {ID: "a2", Text: big}}}}
	s, store := newService(t, m)
	if err := store.Save(accounts.Account{Address: "me@gmail.com", Host: "imap.gmail.com:993"}, "pw"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res := call(t, s, Request{Type: "fetch", Address: "me@gmail.com"}); res["error"] != string(CodeTooLarge) {
		t.Fatalf("fetch = %v", res["error"])
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

func TestServeWriteFails(t *testing.T) {
	s, _ := newService(t, &fakeMailbox{})
	var in bytes.Buffer
	if err := host.Write(&in, Request{Type: "ping"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(context.Background(), &in, brokenWriter{}); err == nil || !strings.Contains(err.Error(), "closed pipe") {
		t.Fatalf("Serve: err = %v", err)
	}
}

type lockedSecrets struct{ memorySecrets }

func (lockedSecrets) Delete(string) error { return errors.New("locked") }

func TestLogoutKeyringLocked(t *testing.T) {
	store := accounts.NewStore(filepath.Join(t.TempDir(), "mail.json"), lockedSecrets{memorySecrets{}})
	if err := store.Save(accounts.Account{Address: "me@gmail.com"}, "pw"); err != nil {
		t.Fatal(err)
	}
	s := New(store, "1.2.3", WithMailbox(&fakeMailbox{}))
	if res := call(t, s, Request{Type: "logout", Address: "me@gmail.com"}); res["error"] != string(CodeSecrets) {
		t.Fatalf("logout = %v", res)
	}
}

func TestPingBrokenStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(accounts.NewStore(path, memorySecrets{}), "1.2.3", WithMailbox(&fakeMailbox{}))
	if res := call(t, s, Request{Type: "ping"}); res["error"] != string(CodeInternal) {
		t.Fatalf("ping = %v", res)
	}
}
