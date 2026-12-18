package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"

	_ "github.com/emersion/go-message/charset"

	"callback-mail/internal/accounts"
	"callback-mail/internal/install"
	"callback-mail/internal/messages"
	"callback-mail/internal/service"
)

var version = "dev"

const (
	extensionID    = "mlfijjgaephgfdildbeldeglllmeblda"
	keyringService = "Callback mail"
)

type console struct {
	in  io.Reader
	out io.Writer
	err io.Writer
}

func main() {
	os.Exit(run(os.Args[1:], console{in: os.Stdin, out: os.Stdout, err: os.Stderr}))
}

func run(args []string, c console) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	command := ""
	if len(args) > 0 {
		command = args[0]
	}

	switch {
	case strings.HasPrefix(command, "chrome-extension://"):
		return serve(ctx, c)
	case command == "version":
		fmt.Fprintln(c.out, version)
		return 0
	case command == "uninstall":
		text := messages.Current()
		return c.finish(uninstall(), text.Uninstalled, text, false)
	case command == "" || command == "install":
		text := messages.Current()
		return c.finish(install.Install(extensionID), text.Installed, text, command == "")
	default:
		fmt.Fprintln(c.err, messages.Current().Usage)
		return 2
	}
}

func store() (*accounts.Store, error) {
	path, err := accounts.DefaultPath()
	if err != nil {
		return nil, err
	}
	return accounts.NewStore(path, accounts.Keyring{Service: keyringService}), nil
}

func serve(ctx context.Context, c console) int {
	logger := slog.New(slog.NewTextHandler(c.err, nil))
	s, err := store()
	if err != nil {
		logger.Error("open accounts", "err", err)
		return 1
	}
	if err := service.New(s, version).Serve(ctx, c.in, c.out); err != nil {
		logger.Error("serve", "err", err)
		return 1
	}
	return 0
}

func uninstall() error {
	s, err := store()
	if err != nil {
		return err
	}
	return errors.Join(s.RemoveAll(), install.Uninstall())
}

func (c console) finish(err error, done string, text messages.Text, wait bool) int {
	code := 0
	if err != nil {
		fmt.Fprintln(c.err, text.Failed, err)
		code = 1
	} else {
		fmt.Fprintln(c.out, done)
	}
	if wait {
		fmt.Fprintln(c.out)
		fmt.Fprintln(c.out, text.PressEnter)
		_, _ = bufio.NewReader(c.in).ReadString('\n')
	}
	return code
}
