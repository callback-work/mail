package mailbox

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"

	"callback-mail/internal/provider"
)

const (
	inbox          = "INBOX"
	dialTimeout    = 20 * time.Second
	commandTimeout = 60 * time.Second
	pageTextLimit  = 8_000
	fullTextLimit  = 200_000
	uidRefPrefix   = "uid:"
	closedPrefix   = "imap: connection closed"
)

var (
	ErrConnect  = errors.New("mailbox: cannot connect")
	ErrAuth     = errors.New("mailbox: sign-in refused")
	ErrMailbox  = errors.New("mailbox: cannot open inbox")
	ErrNotFound = errors.New("mailbox: letter not found")
	ErrServer   = errors.New("mailbox: server error")
)

type IMAP struct {
	TLS *tls.Config
}

type Credentials struct {
	Host     string
	Address  string
	Password string
}

type Cursor struct {
	Validity uint32 `json:"validity"`
	UID      uint32 `json:"uid"`
}

type Page struct {
	Letters   []Letter `json:"letters"`
	Cursor    Cursor   `json:"cursor"`
	More      bool     `json:"more"`
	Remaining int      `json:"remaining"`
}

func (m IMAP) Check(ctx context.Context, cred Credentials) error {
	c, release, err := m.connect(ctx, cred)
	if err != nil {
		return err
	}
	release()
	_ = c.Logout()
	return nil
}

func (m IMAP) Fetch(ctx context.Context, cred Credentials, after *Cursor, since time.Time, limit int) (Page, error) {
	s, err := m.open(ctx, cred)
	if err != nil {
		return Page{}, err
	}
	defer s.close()

	resume := after != nil && after.Validity == s.status.UidValidity
	var last uint32
	criteria := imap.NewSearchCriteria()
	if resume {
		last = after.UID
		criteria.Uid = new(imap.SeqSet)
		criteria.Uid.AddRange(last+1, 0)
	} else {
		criteria.Since = since
	}
	uids, err := s.client.UidSearch(criteria)
	if err != nil {
		return Page{}, fmt.Errorf("%w: search: %w", ErrServer, err)
	}
	uids = slices.DeleteFunc(uids, func(uid uint32) bool { return uid <= last })
	slices.Sort(uids)

	page := Page{Letters: []Letter{}, Cursor: Cursor{Validity: s.status.UidValidity, UID: last}}
	if len(uids) == 0 {
		if !resume && s.status.UidNext > 0 {
			page.Cursor.UID = s.status.UidNext - 1
		}
		return page, nil
	}
	if len(uids) > limit {
		page.Remaining = len(uids) - limit
		page.More = true
		uids = uids[:limit]
	}
	if page.Letters, err = s.read(uids, pageTextLimit, false); err != nil {
		return Page{}, err
	}
	page.Cursor.UID = uids[len(uids)-1]
	return page, nil
}

func (m IMAP) Get(ctx context.Context, cred Credentials, id string) (Letter, error) {
	s, err := m.open(ctx, cred)
	if err != nil {
		return Letter{}, err
	}
	defer s.close()

	uids, err := s.find(id)
	if err != nil {
		return Letter{}, err
	}
	letters, err := s.read(uids[:1], fullTextLimit, true)
	if err != nil {
		return Letter{}, err
	}
	if len(letters) == 0 {
		return Letter{}, ErrNotFound
	}
	return letters[0], nil
}

type session struct {
	client  *client.Client
	release func()
	status  *imap.MailboxStatus
}

func (m IMAP) connect(ctx context.Context, cred Credentials) (*client.Client, func(), error) {
	dialer := &net.Dialer{Timeout: dialTimeout}
	if deadline, ok := ctx.Deadline(); ok {
		dialer.Deadline = deadline
	}
	c, err := client.DialWithDialerTLS(dialer, provider.WithPort(cred.Host), m.TLS)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrConnect, err)
	}
	c.Timeout = commandTimeout
	stop := context.AfterFunc(ctx, func() { _ = c.Terminate() })
	release := func() { stop() }
	if err := c.Login(cred.Address, cred.Password); err != nil {
		release()
		_ = c.Logout()
		if disconnected(ctx, err) {
			return nil, nil, fmt.Errorf("%w: %w", ErrConnect, err)
		}
		return nil, nil, fmt.Errorf("%w: %w", ErrAuth, err)
	}
	return c, release, nil
}

func disconnected(ctx context.Context, err error) bool {
	var netErr net.Error
	return ctx.Err() != nil || errors.As(err, &netErr) || strings.HasPrefix(err.Error(), closedPrefix)
}

func (m IMAP) open(ctx context.Context, cred Credentials) (*session, error) {
	c, release, err := m.connect(ctx, cred)
	if err != nil {
		return nil, err
	}
	status, err := c.Select(inbox, true)
	if err != nil {
		release()
		_ = c.Logout()
		return nil, fmt.Errorf("%w: %w", ErrMailbox, err)
	}
	return &session{client: c, release: release, status: status}, nil
}

func (s *session) close() {
	s.release()
	_ = s.client.Logout()
}

func (s *session) find(id string) ([]uint32, error) {
	if validity, uid, ok := parseUIDRef(id); ok {
		if validity != s.status.UidValidity {
			return nil, ErrNotFound
		}
		return []uint32{uid}, nil
	}
	criteria := imap.NewSearchCriteria()
	criteria.Header.Add("Message-ID", id)
	uids, err := s.client.UidSearch(criteria)
	if err != nil {
		return nil, fmt.Errorf("%w: search: %w", ErrServer, err)
	}
	if len(uids) == 0 {
		return nil, ErrNotFound
	}
	return uids, nil
}

func (s *session) read(uids []uint32, textLimit int, withHTML bool) ([]Letter, error) {
	set := new(imap.SeqSet)
	set.AddNum(uids...)
	section := &imap.BodySectionName{Peek: true}
	items := []imap.FetchItem{imap.FetchUid, section.FetchItem()}

	messages := make(chan *imap.Message, len(uids))
	done := make(chan error, 1)
	go func() { done <- s.client.UidFetch(set, items, messages) }()

	letters := make([]Letter, 0, len(uids))
	for m := range messages {
		body := m.GetBody(section)
		if body == nil {
			continue
		}
		l, err := Parse(body, textLimit, withHTML)
		if err != nil {
			continue
		}
		if l.ID == "" {
			l.ID = uidRef(s.status.UidValidity, m.Uid)
		}
		letters = append(letters, l)
	}
	if err := <-done; err != nil {
		return nil, fmt.Errorf("%w: fetch: %w", ErrServer, err)
	}
	return letters, nil
}

func uidRef(validity, uid uint32) string {
	return fmt.Sprintf("%s%d:%d", uidRefPrefix, validity, uid)
}

func parseUIDRef(id string) (validity, uid uint32, ok bool) {
	rest, found := strings.CutPrefix(id, uidRefPrefix)
	if !found {
		return 0, 0, false
	}
	v, u, found := strings.Cut(rest, ":")
	if !found {
		return 0, 0, false
	}
	pv, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return 0, 0, false
	}
	pu, err := strconv.ParseUint(u, 10, 32)
	if err != nil {
		return 0, 0, false
	}
	return uint32(pv), uint32(pu), true
}
