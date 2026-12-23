package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/config"
	"github.com/juggle55/scrinium/internal/db"
)

// userCommand runs `scrinium user add <name>` and `scrinium user passwd
// <name>`. It works on the database directly, also while the server runs.
func userCommand(args []string) error {
	if len(args) != 2 || (args[0] != "add" && args[0] != "passwd") {
		return errors.New("usage: scrinium user add <name> | scrinium user passwd <name>")
	}
	action, name := args[0], args[1]
	if err := auth.ValidateName(name); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	database, err := db.Open(ctx, cfg.DatabasePath())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()
	users := auth.New(database)

	// Check first, so nobody types a password for nothing.
	exists, err := users.UserExists(ctx, name)
	if err != nil {
		return err
	}
	if action == "add" && exists {
		return auth.ErrUserExists
	}
	if action == "passwd" && !exists {
		return auth.ErrUserNotFound
	}

	password, err := readPassword()
	if err != nil {
		return err
	}
	if action == "add" {
		if err := users.AddUser(ctx, name, password); err != nil {
			return err
		}
		fmt.Printf("user %q created\n", name)
		return nil
	}
	if err := users.SetPassword(ctx, name, password); err != nil {
		return err
	}
	fmt.Printf("password of %q changed, all sessions ended\n", name)
	return nil
}

// readPassword asks twice on a terminal. Otherwise it reads all of stdin and
// drops one trailing line break.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
		if err != nil {
			return "", err
		}
		return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), nil
	}

	// Ctrl-C during the prompt would leave the terminal without echo.
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupted)
	go func() {
		<-interrupted
		term.Restore(fd, state) //nolint:errcheck
		fmt.Fprintln(os.Stderr)
		os.Exit(130)
	}()

	first, err := promptPassword(fd, "Password: ")
	if err != nil {
		return "", err
	}
	if err := auth.ValidatePassword(first); err != nil {
		return "", err
	}
	second, err := promptPassword(fd, "Repeat password: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("passwords do not match")
	}
	return first, nil
}

func promptPassword(fd int, prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(b), err
}
