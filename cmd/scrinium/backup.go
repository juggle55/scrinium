package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/config"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/transfer"
)

const backupUsage = `usage:
  scrinium backup [file]                     copy the database, also while Scrinium runs; without a file to stdout
  scrinium restore [--yes] <file>            put a backup in the place of the database, while Scrinium is stopped
  scrinium restore -  < file                 say what is in a backup, and change nothing
  scrinium restore --yes -  < file           restore it without asking
  scrinium export --from <backup> <user>     write the calendars and contacts of a user as a ZIP file to stdout
A - in place of a backup reads it from stdin.`

// backupCommand runs backup, restore and export.
func backupCommand(args []string) error {
	c := backupCLI{in: os.Stdin, out: os.Stdout, notes: os.Stderr, terminal: term.IsTerminal(int(os.Stdout.Fd())), now: time.Now}
	run, err := c.parse(args)
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	c.database = cfg.DatabasePath()
	if c.box, err = loadKey(cfg); err != nil {
		return err
	}
	// Whoever stops a command gets no unfinished files.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx)
}

// loadKey reads the secret key, or returns nil if none is set. One that is set but unusable is a
// mistake worth stopping for.
func loadKey(cfg config.Config) (*secrets.Box, error) {
	if cfg.SecretKeyFile == "" {
		return nil, nil
	}
	box, err := secrets.Load(cfg.SecretKeyFile)
	if err != nil {
		return nil, fmt.Errorf("SCRINIUM_SECRET_KEY_FILE: %w%s", err, keyHint(err))
	}
	return box, nil
}

// keyHint says what to do about a key that cannot be read. Docker gives a file to the container with
// the rights that it has on the host, and makes a directory of one that does not exist.
func keyHint(err error) string {
	const create = "If you have a copy of the key, put it back, because only that one reads the stored passwords. " +
		"For a new installation, create one with: scrinium keygen"
	switch {
	case errors.Is(err, fs.ErrPermission):
		return fmt.Sprintf(". Scrinium runs as user %d and has to be able to read this file. With Docker or Podman Compose, run on the host: "+
			"chmod 700 secrets && chmod 644 secrets/scrinium.key", os.Getuid())
	case errors.Is(err, syscall.EISDIR):
		return ". The file with the key was missing, and Docker has made a directory in its place. Run: docker compose down, and delete the directory. " + create
	case errors.Is(err, fs.ErrNotExist):
		return ". The file with the key is missing. " + create
	}
	return ""
}

// backupCLI is what the commands need. The tests bring their own.
type backupCLI struct {
	database string
	box      *secrets.Box
	in       io.Reader
	out      io.Writer // what was asked for
	terminal bool      // whether out is one
	notes    io.Writer // questions and explanations
	now      func() time.Time
}

func (c *backupCLI) parse(args []string) (func(context.Context) error, error) {
	usage := errors.New(backupUsage)
	command, args := args[0], args[1:]
	switch command {
	case "backup":
		switch {
		case len(args) == 0:
			return c.stream, nil
		case len(args) == 1 && args[0] != "" && args[0][0] != '-':
			return func(ctx context.Context) error { return c.backup(ctx, args[0]) }, nil
		}
	case "restore":
		yes := slices.Contains(args, "--yes")
		args = slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == "--yes" })
		if len(args) == 1 && (args[0] == "-" || args[0] != "" && args[0][0] != '-') {
			return func(ctx context.Context) error { return c.restore(ctx, args[0], yes) }, nil
		}
	case "export":
		if len(args) == 3 && args[0] == "--from" {
			return func(ctx context.Context) error { return c.export(ctx, args[1], args[2]) }, nil
		}
	}
	return nil, usage
}

var errTerminal = errors.New("this writes a file to stdout, which is a terminal: add > and a file name")

func (c *backupCLI) backup(ctx context.Context, target string) error {
	info, err := backup.Make(ctx, c.database, target, c.now())
	if err != nil {
		return err
	}
	c.made(info)
	return nil
}

func (c *backupCLI) made(info backup.Info) {
	fmt.Fprintf(c.notes, "backup made and checked: %s, %s\n", count(info.Users, "user"), size(info.Size))
}

// stream makes the backup next to the database first, because only a complete one can
// be checked.
func (c *backupCLI) stream(ctx context.Context) error {
	if c.terminal {
		return errTerminal
	}
	dir, err := os.MkdirTemp(filepath.Dir(c.database), "backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "scrinium.db")
	info, err := backup.Make(ctx, c.database, path, c.now())
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(c.out, reader{ctx, f}); err != nil {
		return err
	}
	c.made(info)
	return nil
}

// reader ends with its context.
type reader struct {
	ctx context.Context
	io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// open makes a copy of a backup, next to the database.
func (c *backupCLI) open(ctx context.Context, name string) (*backup.Copy, error) {
	dir := filepath.Dir(c.database)
	if name == "-" {
		return backup.Open(ctx, reader{ctx, c.in}, nil, dir, c.box)
	}
	return backup.OpenFile(ctx, name, dir, c.box)
}

func (c *backupCLI) restore(ctx context.Context, name string, yes bool) error {
	// Without a yes, there is nobody to ask when the backup comes from stdin.
	onlyShow := name == "-" && !yes
	if !onlyShow {
		release, err := db.Reserve(ctx, c.database)
		if errors.Is(err, db.ErrInUse) {
			return errors.New("Scrinium is running, or one of its commands. Stop it first") //nolint:staticcheck // a name
		} else if err != nil {
			return err
		}
		defer release()
	}
	found, err := c.open(ctx, name)
	if err != nil {
		return err
	}
	defer found.Close()
	since, err := c.describe(ctx, found)
	if err != nil {
		return err
	}
	if onlyShow {
		fmt.Fprintln(c.notes, "\nNothing was changed. To restore this backup, stop Scrinium and add --yes.")
		return nil
	}
	if !yes {
		fmt.Fprint(c.notes, "\nRestore this backup? Enter yes: ")
		line, err := bufio.NewReader(io.LimitReader(c.in, 1<<10)).ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		if !strings.EqualFold(strings.TrimSpace(line), "yes") {
			return errors.New("nothing was changed")
		}
	}
	done, err := found.Restore(ctx, c.database, since, c.now())
	if err != nil {
		return err
	}
	fmt.Fprintln(c.out, "backup restored, Scrinium can be started")
	if done.Kept != "" {
		fmt.Fprintf(c.notes, "The database that was there is now %s. Delete it when you do not need it any more.\n", done.Kept)
	}
	if done.Held > 0 {
		fmt.Fprintf(c.notes, "%s in the outbox may have been sent since. Their users decide what to do with them.\n", count(done.Held, "message"))
	}
	fmt.Fprintln(c.notes, "Everyone has to log in again. Passwords, passkeys and second factors are those of that time.")
	fmt.Fprintln(c.notes, "Recovery codes do not work any more, everyone can make new ones in the settings. If someone cannot log in: scrinium user factor <name> off")
	return nil
}

// describe says what is in a backup, and what it would undo.
func (c *backupCLI) describe(ctx context.Context, found *backup.Copy) (since backup.Since, err error) {
	key, err := found.Key(ctx)
	if err != nil {
		return since, err
	}
	if since, err = found.Compare(ctx, c.database); err != nil {
		return since, err
	}
	say := func(format string, args ...any) { fmt.Fprintf(c.notes, format+"\n", args...) }
	made := "at an unknown time, by copying the files"
	if !found.MadeAt.IsZero() {
		made = found.MadeAt.Local().Format("2006-01-02 15:04")
	}
	say("Backup made %s: %s, %s, version %d of the database (this Scrinium has %d)", made, count(found.Users, "user"), size(found.Size), found.Version, db.LatestVersion())
	switch {
	case key.Sealed == 0:
		say("There are no mail or calendar passwords in it.")
	case key.Fit == key.Sealed:
		say("The secret key fits.")
	case c.box == nil:
		say("WARNING: no secret key is set (SCRINIUM_SECRET_KEY_FILE), so it cannot be said whether it fits. Passwords from an earlier version of Scrinium are lost if you restore it like that.")
	default:
		say("WARNING: the secret key does not fit %d of %d mail and calendar passwords. They would have to be entered again.", key.Sealed-key.Fit, key.Sealed)
	}

	if !since.Compared {
		say("There is no database to compare it with, or it is damaged or another one. So check who can log in, and what is shared.")
		return since, nil
	}
	if len(since.Locked) > 0 {
		say("Locked or deleted since the backup, and locked after restoring it: %s", strings.Join(since.Locked, ", "))
	}
	if since.Unlocked != "" {
		say("WARNING: %s was locked or deleted since, but will be able to log in: nobody else could manage the users.", since.Unlocked)
	}
	if len(since.Admins) > 0 {
		say("WARNING: administrators again, but not any more today: %s", strings.Join(since.Admins, ", "))
	}
	if len(since.Shares) > 0 {
		say("WARNING: shared again as at that time, but not any more today:")
		kinds := map[string]string{"account": "a mail account", "mailbox": "a mail folder", "calendar": "a calendar", "addressbook": "an address book"}
		for _, s := range since.Shares {
			may := "to read"
			if s.Write {
				may = "to change"
			}
			say("  %s of %s, for %s %s", kinds[s.Kind], s.Owner, s.Grantee, may)
		}
	}
	return since, nil
}

func (c *backupCLI) export(ctx context.Context, from, user string) error {
	if c.terminal {
		return errTerminal
	}
	found, err := c.open(ctx, from)
	if err != nil {
		return err
	}
	defer found.Close()
	id, err := auth.New(found.DB, nil).UserID(ctx, user)
	if err != nil {
		return err
	}
	// Only for reading, so nothing here needs the calendar server or the key.
	store := davstore.NewStore(found.DB, nil, calendar.Kind, contacts.Kind)
	service := transfer.NewService(store, nil, nil, nil, nil, nil)
	defer service.Close()
	file, err := service.Everything(ctx, id, c.now())
	if errors.Is(err, davstore.ErrNoLogin) {
		return fmt.Errorf("%s has no calendars or address books in this backup", user)
	} else if err != nil {
		return err
	}
	return file.Write(ctx, c.out)
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func size(bytes int64) string { return fmt.Sprintf("%.1f MB", float64(bytes)/1e6) }
