package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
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

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	command := ""
	if len(args) > 0 {
		command = args[0]
	}

	switch {
	case strings.HasPrefix(command, "chrome-extension://"):
		return serve(ctx)
	case command == "version":
		fmt.Println(version)
		return 0
	case command == "uninstall":
		text := messages.Current()
		return finish(uninstall(), text.Uninstalled, text, false)
	case command == "" || command == "install":
		text := messages.Current()
		return finish(install.Install(extensionID), text.Installed, text, command == "")
	default:
		fmt.Fprintln(os.Stderr, messages.Current().Usage)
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

func serve(ctx context.Context) int {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	s, err := store()
	if err != nil {
		logger.Error("open accounts", "err", err)
		return 1
	}
	if err := service.New(s, version).Serve(ctx, os.Stdin, os.Stdout); err != nil {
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

func finish(err error, done string, text messages.Text, wait bool) int {
	code := 0
	if err != nil {
		fmt.Fprintln(os.Stderr, text.Failed, err)
		code = 1
	} else {
		fmt.Println(done)
	}
	if wait {
		fmt.Println()
		fmt.Println(text.PressEnter)
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	return code
}
