package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"callback-mail/internal/accounts"
	"callback-mail/internal/host"
	"callback-mail/internal/mailbox"
	"callback-mail/internal/provider"
)

type Code string

const (
	CodeBadRequest  Code = "request"
	CodeUnsupported Code = "outlook"
	CodeUnknownHost Code = "host"
	CodeNoAccount   Code = "noAccount"
	CodeSecrets     Code = "keyring"
	CodeAuth        Code = "auth"
	CodeConnect     Code = "connect"
	CodeMailbox     Code = "mailbox"
	CodeNotFound    Code = "gone"
	CodeServer      Code = "server"
	CodeTooLarge    Code = "tooBig"
	CodeInternal    Code = "internal"
)

const (
	requestTimeout   = 2 * time.Minute
	maxLimit         = 20
	defaultSinceDays = 1
	maxSinceDays     = 365
	responseHeadroom = 64 << 10
)

var ErrBadRequest = errors.New("service: bad request")

type Request struct {
	Type      string          `json:"type"`
	Address   string          `json:"address,omitempty"`
	Password  string          `json:"password,omitempty"`
	Host      string          `json:"host,omitempty"`
	ID        string          `json:"id,omitempty"`
	After     *mailbox.Cursor `json:"after,omitempty"`
	SinceDays int             `json:"sinceDays,omitempty"`
	Limit     int             `json:"limit,omitempty"`
}

type Failure struct {
	Code   Code   `json:"error"`
	Detail string `json:"detail,omitempty"`
}

type OKResult struct {
	OK bool `json:"ok"`
}

type PingResult struct {
	OK       bool     `json:"ok"`
	Version  string   `json:"version"`
	Accounts []string `json:"accounts"`
}

type LoginResult struct {
	OK      bool   `json:"ok"`
	Address string `json:"address"`
	Host    string `json:"host"`
}

type FetchResult struct {
	OK bool `json:"ok"`
	mailbox.Page
}

type GetResult struct {
	OK     bool           `json:"ok"`
	Letter mailbox.Letter `json:"letter"`
}

type Mailbox interface {
	Check(ctx context.Context, cred mailbox.Credentials) error
	Fetch(ctx context.Context, cred mailbox.Credentials, after *mailbox.Cursor, since time.Time, limit int) (mailbox.Page, error)
	Get(ctx context.Context, cred mailbox.Credentials, id string) (mailbox.Letter, error)
}

type Service struct {
	accounts *accounts.Store
	mailbox  Mailbox
	version  string
	now      func() time.Time
}

type Option func(*Service)

func WithMailbox(m Mailbox) Option {
	return func(s *Service) { s.mailbox = m }
}

func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

func New(store *accounts.Store, version string, opts ...Option) *Service {
	s := &Service{accounts: store, mailbox: mailbox.IMAP{}, version: version, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	var req Request
	if err := host.Read(r, &req); err != nil {
		return host.Write(w, Failure{Code: CodeBadRequest})
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := s.Handle(ctx, req)
	if err != nil {
		return host.Write(w, FailureOf(err))
	}
	if err := host.Write(w, res); err != nil {
		if errors.Is(err, host.ErrTooLarge) {
			return host.Write(w, Failure{Code: CodeTooLarge})
		}
		return err
	}
	return nil
}

func (s *Service) Handle(ctx context.Context, req Request) (any, error) {
	switch req.Type {
	case "ping":
		return s.ping()
	case "login":
		return s.login(ctx, req)
	case "logout":
		if err := s.accounts.Remove(req.Address); err != nil {
			return nil, err
		}
		return OKResult{OK: true}, nil
	case "fetch":
		return s.fetch(ctx, req)
	case "get":
		return s.get(ctx, req)
	default:
		return nil, ErrBadRequest
	}
}

func (s *Service) ping() (PingResult, error) {
	list, err := s.accounts.List()
	if err != nil {
		return PingResult{}, err
	}
	addresses := make([]string, 0, len(list))
	for _, a := range list {
		addresses = append(addresses, a.Address)
	}
	return PingResult{OK: true, Version: s.version, Accounts: addresses}, nil
}

func (s *Service) login(ctx context.Context, req Request) (LoginResult, error) {
	address := strings.TrimSpace(req.Address)
	if address == "" || req.Password == "" {
		return LoginResult{}, ErrBadRequest
	}
	hostname, err := s.hostFor(address, req.Host)
	if err != nil {
		return LoginResult{}, err
	}
	cred := mailbox.Credentials{Host: hostname, Address: address, Password: req.Password}
	if err := s.mailbox.Check(ctx, cred); err != nil {
		return LoginResult{}, err
	}
	if err := s.accounts.Save(accounts.Account{Address: address, Host: hostname}, req.Password); err != nil {
		return LoginResult{}, err
	}
	return LoginResult{OK: true, Address: address, Host: hostname}, nil
}

func (s *Service) hostFor(address, given string) (string, error) {
	if given = strings.TrimSpace(given); given != "" {
		return provider.WithPort(given), nil
	}
	return provider.IMAPHost(address)
}

func (s *Service) fetch(ctx context.Context, req Request) (FetchResult, error) {
	cred, err := s.credentials(req.Address)
	if err != nil {
		return FetchResult{}, err
	}
	days := clamp(req.SinceDays, defaultSinceDays, maxSinceDays)
	since := s.now().AddDate(0, 0, -days)
	page, err := s.mailbox.Fetch(ctx, cred, req.After, since, clamp(req.Limit, maxLimit, maxLimit))
	if err != nil {
		return FetchResult{}, err
	}
	return FetchResult{OK: true, Page: page}, nil
}

func (s *Service) get(ctx context.Context, req Request) (GetResult, error) {
	if req.ID == "" {
		return GetResult{}, ErrBadRequest
	}
	cred, err := s.credentials(req.Address)
	if err != nil {
		return GetResult{}, err
	}
	letter, err := s.mailbox.Get(ctx, cred, req.ID)
	if err != nil {
		return GetResult{}, err
	}
	if buf, err := json.Marshal(letter); err != nil || len(buf) > host.MaxResponseSize-responseHeadroom {
		letter.HTML = ""
	}
	return GetResult{OK: true, Letter: letter}, nil
}

func (s *Service) credentials(address string) (mailbox.Credentials, error) {
	a, password, err := s.accounts.Find(address)
	if err != nil {
		return mailbox.Credentials{}, err
	}
	return mailbox.Credentials{Host: a.Host, Address: a.Address, Password: password}, nil
}

func clamp(v, fallback, upper int) int {
	switch {
	case v <= 0:
		return fallback
	case v > upper:
		return upper
	default:
		return v
	}
}

const maxDetail = 300

var serverErrors = []error{mailbox.ErrAuth, mailbox.ErrConnect, mailbox.ErrMailbox, mailbox.ErrServer}

func FailureOf(err error) Failure {
	f := Failure{Code: CodeOf(err)}
	for _, sentinel := range serverErrors {
		if !errors.Is(err, sentinel) {
			continue
		}
		detail := strings.TrimSpace(strings.TrimPrefix(err.Error(), sentinel.Error()+":"))
		if len(detail) > maxDetail {
			detail = strings.ToValidUTF8(detail[:maxDetail], "")
		}
		f.Detail = detail
		break
	}
	return f
}

func CodeOf(err error) Code {
	switch {
	case errors.Is(err, ErrBadRequest):
		return CodeBadRequest
	case errors.Is(err, provider.ErrUnsupported):
		return CodeUnsupported
	case errors.Is(err, provider.ErrUnknown):
		return CodeUnknownHost
	case errors.Is(err, accounts.ErrNotFound):
		return CodeNoAccount
	case errors.Is(err, accounts.ErrSecrets):
		return CodeSecrets
	case errors.Is(err, mailbox.ErrAuth):
		return CodeAuth
	case errors.Is(err, mailbox.ErrConnect):
		return CodeConnect
	case errors.Is(err, mailbox.ErrMailbox):
		return CodeMailbox
	case errors.Is(err, mailbox.ErrNotFound):
		return CodeNotFound
	case errors.Is(err, mailbox.ErrServer):
		return CodeServer
	case errors.Is(err, host.ErrTooLarge):
		return CodeTooLarge
	default:
		return CodeInternal
	}
}
