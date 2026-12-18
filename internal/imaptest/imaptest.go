package imaptest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/backend"
	"github.com/emersion/go-imap/backend/memory"
	"github.com/emersion/go-imap/server"
)

const inboxName = "INBOX"

var (
	errAuth   = errors.New("[AUTHENTICATIONFAILED] Invalid credentials")
	errSelect = errors.New("mailbox is unavailable")
	errSearch = errors.New("search is unavailable")
)

type Server struct {
	Addr string
	TLS  *tls.Config
	user *user
}

func Start(t testing.TB, address, password string) *Server {
	t.Helper()
	cert, roots := certificate(t)
	inbox := inboxOf(t)
	u := &user{inbox: &mailbox{Mailbox: inbox, validity: 1}}
	srv := server.New(&credentials{address: address, password: password, user: u})
	srv.ErrorLog = log.New(io.Discard, "", 0)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatalf("imaptest: listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
		<-done
	})
	return &Server{
		Addr: listener.Addr().String(),
		TLS:  &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		user: u,
	}
}

func (s *Server) Add(date time.Time, raw string) uint32 {
	return s.user.inbox.add(date, raw)
}

func (s *Server) SetValidity(validity uint32) {
	s.user.inbox.mu.Lock()
	defer s.user.inbox.mu.Unlock()
	s.user.inbox.validity = validity
}

func (s *Server) FailSelect(fail bool) {
	s.user.mu.Lock()
	defer s.user.mu.Unlock()
	s.user.failSelect = fail
}

func (s *Server) FailSearch(fail bool) {
	s.user.inbox.mu.Lock()
	defer s.user.inbox.mu.Unlock()
	s.user.inbox.failSearch = fail
}

func inboxOf(t testing.TB) *memory.Mailbox {
	t.Helper()
	u, err := memory.New().Login(nil, "username", "password")
	if err != nil {
		t.Fatalf("imaptest: memory backend: %v", err)
	}
	mb, err := u.GetMailbox(inboxName)
	if err != nil {
		t.Fatalf("imaptest: memory inbox: %v", err)
	}
	inbox, ok := mb.(*memory.Mailbox)
	if !ok {
		t.Fatalf("imaptest: memory inbox is %T", mb)
	}
	inbox.Messages = nil
	return inbox
}

func certificate(t testing.TB) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("imaptest: key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "imaptest"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("imaptest: certificate: %v", err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("imaptest: parse certificate: %v", err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, roots
}

type credentials struct {
	address  string
	password string
	user     *user
}

func (c *credentials) Login(_ *imap.ConnInfo, username, password string) (backend.User, error) {
	if username != c.address || password != c.password {
		return nil, errAuth
	}
	return c.user, nil
}

type user struct {
	mu         sync.Mutex
	inbox      *mailbox
	failSelect bool
}

func (u *user) Username() string { return "imaptest" }

func (u *user) ListMailboxes(bool) ([]backend.Mailbox, error) {
	return []backend.Mailbox{u.inbox}, nil
}

func (u *user) GetMailbox(name string) (backend.Mailbox, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failSelect || name != inboxName {
		return nil, errSelect
	}
	return u.inbox, nil
}

func (u *user) CreateMailbox(string) error { return backend.ErrMailboxAlreadyExists }

func (u *user) DeleteMailbox(string) error { return backend.ErrNoSuchMailbox }

func (u *user) RenameMailbox(string, string) error { return backend.ErrNoSuchMailbox }

func (u *user) Logout() error { return nil }

type mailbox struct {
	*memory.Mailbox
	mu         sync.Mutex
	validity   uint32
	failSearch bool
}

func (m *mailbox) add(date time.Time, raw string) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	var uid uint32 = 1
	for _, msg := range m.Messages {
		uid = max(uid, msg.Uid+1)
	}
	m.Messages = append(m.Messages, &memory.Message{Uid: uid, Date: date, Body: []byte(raw)})
	return uid
}

func (m *mailbox) Status(items []imap.StatusItem) (*imap.MailboxStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	status, err := m.Mailbox.Status(items)
	if err != nil {
		return nil, fmt.Errorf("imaptest: status: %w", err)
	}
	if _, ok := status.Items[imap.StatusUidValidity]; ok {
		status.UidValidity = m.validity
	}
	return status, nil
}

func (m *mailbox) ListMessages(uid bool, seqSet *imap.SeqSet, items []imap.FetchItem, ch chan<- *imap.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.Mailbox.ListMessages(uid, seqSet, items, ch); err != nil {
		return fmt.Errorf("imaptest: list: %w", err)
	}
	return nil
}

func (m *mailbox) SearchMessages(uid bool, criteria *imap.SearchCriteria) ([]uint32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failSearch {
		return nil, errSearch
	}
	ids, err := m.Mailbox.SearchMessages(uid, criteria)
	if err != nil {
		return nil, fmt.Errorf("imaptest: search: %w", err)
	}
	return ids, nil
}

func Raw(t testing.TB, handle func(net.Conn)) *Server {
	t.Helper()
	cert, roots := certificate(t)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatalf("imaptest: listen: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				handle(conn)
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		wg.Wait()
	})
	return &Server{Addr: listener.Addr().String(), TLS: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
}
