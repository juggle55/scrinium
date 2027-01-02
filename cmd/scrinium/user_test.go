package main

import (
	"bytes"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/db"
)

const testPassword = "correct horse battery"

// console runs commands on a database of its own.
type console struct {
	t          *testing.T
	cli        userCLI
	out, notes bytes.Buffer
	db         *sql.DB
	asked      int // for passwords
}

func newConsole(t *testing.T) *console {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	c := &console{t: t, db: database}
	c.cli = userCLI{users: auth.New(database, nil), publicURL: "https://mail.example.org", out: &c.out, notes: &c.notes,
		password: func() (string, error) { c.asked++; return testPassword, nil }}
	return c
}

// run types a command, and input when it asks. It returns what the command prints.
func (c *console) run(command, input string) (string, error) {
	c.t.Helper()
	c.out.Reset()
	c.notes.Reset()
	c.cli.in = strings.NewReader(input)
	run, err := c.cli.parse(strings.Fields(command))
	if err == nil {
		err = run(c.t.Context())
	}
	return c.out.String(), err
}

func (c *console) works(command, input, want string) {
	c.t.Helper()
	if got, err := c.run(command, input); err != nil || got != want {
		c.t.Errorf("%s: %q, %v, want %q", command, got, err, want)
	}
}

func (c *console) fails(command, input string, want error) {
	c.t.Helper()
	if got, err := c.run(command, input); !errors.Is(err, want) || got != "" {
		c.t.Errorf("%s: %q, %v, want %v", command, got, err, want)
	}
}

func TestUserCommands(t *testing.T) {
	c := newConsole(t)
	c.works("add me", "", "user \"me\" created as an administrator\n") // the first one
	c.works("add bob", "", "user \"bob\" created\n")
	c.works("add --admin carol", "", "user \"carol\" created as an administrator\n")
	c.works("add dave --admin", "", "user \"dave\" created as an administrator\n")
	asked := c.asked
	c.fails("add BOB", "", auth.ErrUserExists)
	c.fails("passwd nobody", "", auth.ErrUserNotFound)
	if c.asked != asked {
		t.Error("it asks for a password for nothing")
	}
	c.works("passwd Bob", "", "password of \"bob\" changed, all sessions ended\n")

	c.works("admin dave off", "", "user \"dave\" is not an administrator\n")
	c.works("lock dave", "", "user \"dave\" locked, all sessions ended\n")
	if _, err := c.cli.users.Login(t.Context(), "dave", testPassword, auth.Client{}); err != auth.ErrLocked {
		t.Errorf("dave logs in: %v", err)
	}
	if _, err := c.cli.users.Login(t.Context(), "bob", testPassword, auth.Client{}); err != nil {
		t.Errorf("bob logs in: %v", err)
	}
	if _, err := c.run("invite carol", ""); err != nil {
		t.Error(err)
	}
	list, err := c.run("list", "")
	const at = `20\d\d-\d\d-\d\d \d\d:\d\d`
	if want := `^NAME +ADMINISTRATOR +LOCKED +CODE +LAST SEEN +INVITED UNTIL
bob +- +- +- +` + at + ` +-
carol +yes +- +- +- +` + at + `
dave +- +yes +- +- +-
me +yes +- +- +- +-
$`; err != nil || !regexp.MustCompile(want).MatchString(list) {
		t.Errorf("list, %v:\n%s", err, list)
	}
	c.works("unlock dave", "", "user \"dave\" unlocked\n")
	c.fails("factor dave off", "", auth.ErrNoFactor)
	if _, err := c.run("factor dave on", ""); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("only the user has the app: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO second_factors (user_id, key_enc, last_step, created_at) SELECT id, x'00', 0, 1767225600000 FROM users WHERE name = 'dave'`,
		`INSERT INTO recovery_codes (user_id, code_hash) SELECT id, x'00' FROM users WHERE name = 'dave'`,
	} {
		if _, err := c.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	c.works("passwd dave", "", "password of \"dave\" changed, all sessions ended\n")
	if !strings.Contains(c.notes.String(), "scrinium user factor dave off") {
		t.Errorf("notes: %s", &c.notes)
	}
	c.works("factor dave off", "", "user \"dave\" logs in without a code\n")
	if _, err := c.cli.users.Login(t.Context(), "dave", testPassword, auth.Client{}); err != nil {
		t.Errorf("dave logs in: %v", err)
	}

	for _, answer := range []string{"", "\n", "bobby\n", "y\n"} {
		if out, err := c.run("delete bob", answer); err == nil || out != "" {
			t.Errorf("answer %q: %q, %v", answer, out, err)
		}
	}
	c.works("delete bob", "bob\n", "user \"bob\" deleted\n")
	if notes := c.notes.String(); !strings.Contains(notes, "Enter the name again") || !strings.Contains(notes, "calendar server") {
		t.Errorf("it says %s", notes)
	}
	c.works("delete dave", "dave", "user \"dave\" deleted\n") // from a file without a line break
	c.fails("delete bob", "bob\n", auth.ErrUserNotFound)
}

func TestLastAdministratorOnTheCommandLine(t *testing.T) {
	c := newConsole(t)
	c.works("add me", "", "user \"me\" created as an administrator\n")
	c.works("add bob", "", "user \"bob\" created\n")
	for _, command := range []string{"admin me off", "lock me", "delete me"} {
		c.fails(command, "me\n", auth.ErrLastAdmin)
	}
	if c.notes.Len() > 0 {
		t.Errorf("it asks for nothing: %s", c.notes.String())
	}
	c.works("admin bob on", "", "user \"bob\" is an administrator\n")
	c.works("delete me", "me\n", "user \"me\" deleted\n")
	c.fails("lock bob", "", auth.ErrLastAdmin)
}

func TestInviteCommand(t *testing.T) {
	c := newConsole(t)
	c.works("add me", "", "user \"me\" created as an administrator\n")
	link, err := c.run("invite me", "")
	token, ok := strings.CutPrefix(strings.TrimSpace(link), "https://mail.example.org/invite#")
	if err != nil || !ok || strings.Contains(c.notes.String(), token) {
		t.Fatalf("link %q, %v, notes %s", link, err, c.notes.String())
	}
	if user, err := c.cli.users.Invited(t.Context(), token, auth.Client{}.IP); err != nil || user.Name != "me" {
		t.Errorf("it is for %+v, %v", user, err)
	}
	c.fails("invite nobody", "", auth.ErrUserNotFound)
	c.cli.publicURL = ""
	c.fails("invite me", "", auth.ErrNoAddress)
	if _, err := c.cli.users.Invited(t.Context(), token, auth.Client{}.IP); err != nil {
		t.Errorf("the one from before: %v", err)
	}
}

func TestWrongUserCommands(t *testing.T) {
	c := newConsole(t)
	for _, command := range []string{"", "add", "add a b", "add --admin", "list all", "admin me", "admin me maybe", "passwd", "lock", "delete a b", "rename a b", "add b!b", "invite"} {
		if run, err := c.cli.parse(strings.Fields(command)); err == nil {
			t.Errorf("%q is a command: %v", command, run != nil)
		}
	}
}
