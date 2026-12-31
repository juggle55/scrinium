package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/config"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/phrase"
)

const userUsage = `usage:
  scrinium user add [--admin] <name>    create a user, asks for the password
  scrinium user passwd <name>           change a password, and log the user out everywhere
  scrinium user invite <name>           print a link with which the user chooses a password
  scrinium user list                    show all users
  scrinium user admin <name> on|off     make someone an administrator, or take it back
  scrinium user factor <name> off       log in without a code again, for someone who has lost the app and the recovery codes
  scrinium user lock <name>             end all logins of a user, and allow no new ones
  scrinium user unlock <name>
  scrinium user delete <name>           delete a user and everything that Scrinium has of them`

// userCommand runs `scrinium user ...`. It works on the database directly, also while
// the server runs.
func userCommand(args []string) error {
	c := userCLI{in: os.Stdin, out: os.Stdout, notes: os.Stderr, password: readPassword}
	run, err := c.parse(args)
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	box, err := loadKey(cfg)
	if err != nil {
		return err
	}
	ctx := context.Background()
	database, err := db.Open(ctx, cfg.DatabasePath(), db.WithKey(box))
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()
	c.users, c.publicURL = auth.New(database, box), cfg.PublicURL
	return run(ctx)
}

// userCLI is what the commands need. The tests bring their own.
type userCLI struct {
	users     *auth.Service
	publicURL string
	in        io.Reader
	out       io.Writer // what was asked for
	notes     io.Writer // questions and explanations
	password  func() (string, error)
}

// parse finds the command, before anything is opened.
func (c *userCLI) parse(args []string) (run func(ctx context.Context) error, err error) {
	usage := errors.New(userUsage)
	if len(args) == 0 {
		return nil, usage
	}
	action, args := args[0], args[1:]
	switch action {
	case "list":
		if len(args) != 0 {
			return nil, usage
		}
		return c.list, nil
	case "add":
		admin := slices.Contains(args, "--admin")
		args = slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == "--admin" })
		if len(args) != 1 {
			return nil, usage
		}
		return func(ctx context.Context) error { return c.add(ctx, args[0], admin) }, auth.ValidateName(args[0])
	case "admin":
		if len(args) != 2 || args[1] != "on" && args[1] != "off" {
			return nil, usage
		}
		return c.with(args[0], func(ctx context.Context, u auth.UserEntry) error { return c.admin(ctx, u, args[1] == "on") }), nil
	case "factor": // only its user can turn it on
		if len(args) != 2 || args[1] != "off" {
			return nil, usage
		}
		return c.with(args[0], c.factorOff), nil
	}
	known := map[string]func(context.Context, auth.UserEntry) error{
		"passwd": c.passwd, "invite": c.invite, "lock": c.lock, "unlock": c.unlock, "delete": c.remove,
	}
	if known[action] == nil || len(args) != 1 {
		return nil, usage
	}
	return c.with(args[0], known[action]), nil
}

// with finds the user for a command. That comes first, so that nobody answers
// questions for nothing.
func (c *userCLI) with(name string, do func(context.Context, auth.UserEntry) error) func(context.Context) error {
	return func(ctx context.Context) error {
		u, err := c.find(ctx, name)
		if err != nil {
			return err
		}
		return do(ctx, u)
	}
}

func (c *userCLI) find(ctx context.Context, name string) (auth.UserEntry, error) {
	list, err := c.users.Users(ctx)
	if err != nil {
		return auth.UserEntry{}, err
	}
	for _, u := range list {
		if strings.EqualFold(u.Name, name) {
			return u, nil
		}
	}
	return auth.UserEntry{}, auth.ErrUserNotFound
}

func (c *userCLI) add(ctx context.Context, name string, admin bool) error {
	if _, err := c.find(ctx, name); err == nil {
		return auth.ErrUserExists
	} else if !errors.Is(err, auth.ErrUserNotFound) {
		return err
	}
	password, err := c.password()
	if err != nil {
		return err
	}
	if err := auth.ValidatePassword(password); err != nil { // none is no invitation here
		return err
	}
	if _, _, err := c.users.Create(ctx, auth.NewUser{Name: name, Password: password, Admin: admin}); err != nil {
		return err
	}
	u, err := c.find(ctx, name)
	if err != nil {
		return err
	}
	role := ""
	if u.Admin { // also the first one
		role = " as an administrator"
	}
	fmt.Fprintf(c.out, "user %q created%s\n", u.Name, role)
	return nil
}

func (c *userCLI) passwd(ctx context.Context, u auth.UserEntry) error {
	password, err := c.password()
	if err != nil {
		return err
	}
	if err := c.users.SetPassword(ctx, u.Name, password); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "password of %q changed, all sessions ended\n", u.Name)
	if u.SecondFactor {
		fmt.Fprintf(c.notes, "A code is still needed, too. Without the app and the recovery codes: scrinium user factor %s off\n", u.Name)
	}
	return nil
}

func (c *userCLI) list(ctx context.Context) error {
	list, err := c.users.Users(ctx)
	if err != nil {
		return err
	}
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "-"
	}
	w := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tADMINISTRATOR\tLOCKED\tCODE\tLAST SEEN\tINVITED UNTIL")
	for _, u := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", u.Name, yes(u.Admin), yes(u.Locked), yes(u.SecondFactor), localTime(u.LastSeenAt), localTime(u.InvitedUntil))
	}
	return w.Flush()
}

// localTime is a dash if there is no time.
func localTime(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func (c *userCLI) admin(ctx context.Context, u auth.UserEntry, on bool) error {
	if err := c.users.SetAdmin(ctx, u.ID, on); err != nil {
		return err
	}
	if on {
		fmt.Fprintf(c.out, "user %q is an administrator\n", u.Name)
	} else {
		fmt.Fprintf(c.out, "user %q is not an administrator\n", u.Name)
	}
	return nil
}

func (c *userCLI) factorOff(ctx context.Context, u auth.UserEntry) error {
	if err := c.users.RemoveSecondFactor(ctx, u.ID); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "user %q logs in without a code\n", u.Name)
	return nil
}

func (c *userCLI) lock(ctx context.Context, u auth.UserEntry) error {
	if _, err := c.users.Lock(ctx, u.ID); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "user %q locked, all sessions ended\n", u.Name)
	return nil
}

func (c *userCLI) unlock(ctx context.Context, u auth.UserEntry) error {
	if err := c.users.Unlock(ctx, u.ID); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "user %q unlocked\n", u.Name)
	return nil
}

func (c *userCLI) remove(ctx context.Context, u auth.UserEntry) error {
	if u.LastAdmin {
		return auth.ErrLastAdmin
	}
	fmt.Fprintf(c.notes, "This deletes everything that Scrinium has of %q, also drafts and what is not sent yet.\nEnter the name again: ", u.Name)
	line, err := bufio.NewReader(io.LimitReader(c.in, 1<<10)).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(line), u.Name) {
		return errors.New("that is another name, nothing was deleted")
	}
	if _, err := c.users.Delete(ctx, u.ID); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "user %q deleted\n", u.Name)
	fmt.Fprintln(c.notes, phrase.UserDeleted.Say())
	return nil
}

// invite prints only the link to the standard output, so that it can go somewhere
// else.
func (c *userCLI) invite(ctx context.Context, u auth.UserEntry) error {
	if c.publicURL == "" {
		return auth.ErrNoAddress
	}
	invitation, err := c.users.Invite(ctx, u.ID, 0)
	if err != nil {
		return err
	}
	fmt.Fprintln(c.out, invitation.Link(c.publicURL))
	fmt.Fprintf(c.notes, "With this link, %q can choose a password, once and until %s. Earlier links do not work any more.\n", u.Name, localTime(invitation.ExpiresAt))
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
