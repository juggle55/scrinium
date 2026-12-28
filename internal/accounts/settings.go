package accounts

import (
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Settings is everything about an account that the user can edit, except the
// passwords. It has mail, calendars and contacts, or both.
type Settings struct {
	Name    string `json:"name"`
	Color   string `json:"color"`   // #rrggbb
	Icon    Icon   `json:"icon"`    // empty for the letter
	Enabled bool   `json:"enabled"` // false pauses syncing
	// ReadOnly changes nothing on the servers and sends nothing. The SMTP server can
	// be missing then; one from before stays as it is.
	ReadOnly bool          `json:"readOnly"`
	Mail     *MailSettings `json:"mail"` // null if it has none
	DAV      *DAVSettings  `json:"dav"`  // the same for calendars, contacts and tasks
}

// MailSettings are those of an account that has mail.
type MailSettings struct {
	Email        string           `json:"email"`
	IMAPHost     string           `json:"imapHost"`
	IMAPPort     int              `json:"imapPort"`
	IMAPSecurity connect.Security `json:"imapSecurity"`
	SMTPHost     string           `json:"smtpHost"`
	SMTPPort     int              `json:"smtpPort"`
	SMTPSecurity connect.Security `json:"smtpSecurity"`
	Username     string           `json:"username"`
	// SaveSent stores a copy of sent mail in the Sent folder. Off if the
	// provider does that itself.
	SaveSent bool `json:"saveSent"`
	// SaveDrafts keeps copies of drafts in the Drafts folder.
	SaveDrafts bool `json:"saveDrafts"`
	// The server for rules (ManageSieve). What is empty is that of IMAP, or usual.
	SieveHost     string           `json:"sieveHost,omitempty"`
	SievePort     int              `json:"sievePort,omitempty"`
	SieveSecurity connect.Security `json:"sieveSecurity,omitempty"`
}

// DAVSettings are those of an account that has calendars, contacts and tasks.
type DAVSettings struct {
	// Builtin is the server that the administrator has set. Its address cannot be changed.
	Builtin bool   `json:"builtin"`
	Address string `json:"address"`
	// ContactsAddress is only for providers that have the contacts on another server.
	ContactsAddress string `json:"contactsAddress,omitempty"`
	// MailLogin uses the login of the mail. Then the user name is that one.
	MailLogin bool   `json:"mailLogin"`
	Username  string `json:"username"`
	// AlsoTo are other servers that the login may go to, because the one of the address
	// has said that the data is there. See dav.Origin.
	AlsoTo []string `json:"alsoTo,omitempty"`
}

// clone copies the parts, too.
func (in Settings) clone() Settings {
	if in.Mail != nil {
		m := *in.Mail
		in.Mail = &m
	}
	if in.DAV != nil {
		d := *in.DAV
		d.AlsoTo = slices.Clone(d.AlsoTo)
		in.DAV = &d
	}
	return in
}

var (
	validColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	validHost  = regexp.MustCompile(`^[a-z0-9_:]([a-z0-9._:-]{0,252})$`) // name, IPv4 or IPv6
)

const (
	defaultColor = "#1f4e79"
	builtinName  = "Scrinium" // until the user renames it
	maxAddress   = 1000
	maxOthers    = 20
)

// normalize cleans up and checks the settings.
func (in *Settings) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Color = strings.ToLower(in.Color)
	if in.Color == "" {
		in.Color = defaultColor
	}
	usual := builtinName
	switch {
	case in.Mail == nil && in.DAV == nil:
		return invalid.New(phrase.NothingInAccount.Say())
	case in.Mail != nil:
		if err := in.Mail.normalize(in.ReadOnly); err != nil {
			return err
		}
		usual = in.Mail.Email
	}
	if in.DAV != nil {
		if err := in.DAV.normalize(in.Mail); err != nil {
			return err
		}
		if u, err := url.Parse(in.DAV.Address); in.Mail == nil && err == nil && u.Host != "" {
			usual = u.Hostname()
		}
	}
	if in.Name == "" {
		in.Name = usual
	}
	if utf8.RuneCountInString(in.Name) > 100 || hasControl(in.Name) {
		return invalid.New(phrase.BadAccountName.Say())
	}
	if !validColor.MatchString(in.Color) {
		return invalid.New(phrase.BadColor.Say())
	}
	if !in.Icon.valid() {
		return invalid.New(phrase.BadIcon.Say())
	}
	return nil
}

func (in *MailSettings) normalize(readOnly bool) error {
	in.Email = strings.TrimSpace(in.Email)
	in.Username = strings.TrimSpace(in.Username)
	in.IMAPHost = strings.ToLower(strings.TrimSpace(in.IMAPHost))
	in.SMTPHost = strings.ToLower(strings.TrimSpace(in.SMTPHost))
	in.SieveHost = strings.ToLower(strings.TrimSpace(in.SieveHost))

	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email || len(in.Email) > 254 {
		return invalid.New(phrase.BadEmail.Say())
	}
	if in.Username == "" || len(in.Username) > 320 || hasControl(in.Username) {
		return invalid.New(phrase.EnterMailUser.Say())
	}
	withoutSMTP := readOnly && in.SMTPHost == ""
	if withoutSMTP {
		in.SMTPPort, in.SMTPSecurity = 465, connect.TLS // to begin with, if it ever gets one
	}
	for _, s := range []struct {
		name     string
		host     string
		port     int
		security connect.Security
	}{
		{"IMAP", in.IMAPHost, in.IMAPPort, in.IMAPSecurity},
		{"SMTP", in.SMTPHost, in.SMTPPort, in.SMTPSecurity},
	} {
		if s.name == "SMTP" && withoutSMTP {
			continue
		}
		if !validHost.MatchString(s.host) {
			return invalid.New(phrase.BadHost.Say(s.name))
		}
		if s.port < 1 || s.port > 65535 {
			return invalid.New(phrase.BadPort.Say(s.name))
		}
		switch s.security {
		case connect.TLS, connect.StartTLS, connect.None:
		default:
			return invalid.New(phrase.BadSecurity.Say(s.name))
		}
	}
	switch {
	case in.SieveHost != "" && !validHost.MatchString(in.SieveHost):
		return invalid.New(phrase.BadHost.Say("ManageSieve"))
	case in.SievePort < 0 || in.SievePort > 65535:
		return invalid.New(phrase.BadPort.Say("ManageSieve"))
	}
	switch in.SieveSecurity {
	case "", connect.TLS, connect.StartTLS, connect.None:
		return nil
	}
	return invalid.New(phrase.BadSecurity.Say("ManageSieve"))
}

func (in *DAVSettings) normalize(mail *MailSettings) (err error) {
	if mail != nil {
		if name := MailOnly(mail.IMAPHost); name != "" {
			return invalid.New(phrase.MailOnly.Say(name))
		}
	}
	if in.MailLogin = in.MailLogin && mail != nil; in.MailLogin {
		in.Username = mail.Username
	}
	if in.Username, err = checkDAVUser(in.Username); err != nil {
		return err
	}
	if in.Builtin {
		if mail != nil {
			return invalid.New(phrase.Untranslated("the built-in server is an account of its own"))
		}
		in.Address, in.ContactsAddress, in.AlsoTo = "", "", nil
		return nil
	}
	if in.Address, err = cleanAddress(in.Address); err != nil {
		return err
	}
	if strings.TrimSpace(in.ContactsAddress) != "" {
		if in.ContactsAddress, err = cleanAddress(in.ContactsAddress); err != nil {
			return err
		}
	}
	if in.ContactsAddress = strings.TrimSpace(in.ContactsAddress); in.ContactsAddress == in.Address {
		in.ContactsAddress = ""
	}
	if len(in.AlsoTo) > maxOthers {
		return invalid.New(phrase.CalendarAddress.Say())
	}
	var others []string
	for _, other := range in.AlsoTo {
		u, err := parseAddress(other)
		if err != nil {
			return err
		}
		if u.Scheme != "https" { // only the user can choose to go without encryption, with an address
			return invalid.New(phrase.CalendarOtherInsecure.Say())
		}
		if to := dav.Origin(u); !slices.Contains(in.addresses(), to) {
			others = append(others, to)
		}
	}
	slices.Sort(others)
	in.AlsoTo = slices.Compact(others)
	return nil
}

// parseAddress reads the address of a calendar server. No error quotes it, because it could
// have a password in it.
func parseAddress(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	if address != "" && !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || len(address) > maxAddress || (u.Scheme != "http" && u.Scheme != "https") || !validHost.MatchString(strings.ToLower(u.Hostname())) ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || hasControl(address) {
		return nil, invalid.New(phrase.CalendarAddress.Say())
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func cleanAddress(address string) (string, error) {
	u, err := parseAddress(address)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func checkDAVUser(username string) (string, error) {
	username = strings.TrimSpace(username)
	switch {
	case username == "":
		return "", invalid.New(phrase.EnterCalendarLogin.Say())
	case len(username) > 255:
		return "", invalid.New(phrase.CalendarLoginTooLong.Say())
	case hasControl(username):
		return "", invalid.New(phrase.CalendarLoginCharacters.Say())
	case strings.Contains(username, ":"):
		// HTTP separates user name and password with it.
		return "", invalid.New(phrase.CalendarLoginColon.Say())
	}
	return username, nil
}

func checkPassword(password string) error {
	if password == "" || len(password) > 1024 || !utf8.ValidString(password) || hasControl(password) {
		return invalid.New(phrase.EnterMailPassword.Say())
	}
	return nil
}

func checkDAVPassword(password string) error {
	switch {
	case password == "":
		return invalid.New(phrase.EnterCalendarLogin.Say())
	case len(password) > 1024:
		return invalid.New(phrase.CalendarLoginTooLong.Say())
	case !utf8.ValidString(password) || hasControl(password):
		return invalid.New(phrase.CalendarLoginCharacters.Say())
	}
	return nil
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }

var mailOnly = map[string]*regexp.Regexp{
	"Gmail":       regexp.MustCompile(`(^|\.)(gmail|googlemail)\.com$`),
	"Outlook.com": regexp.MustCompile(`(^|\.)(outlook|office365)\.com$`),
}

// MailOnly names the provider of a mail server if it is known to have nothing else that Scrinium can
// use: neither rules, nor calendars and contacts with the same login. It is empty for others.
func MailOnly(imapHost string) string {
	for name, hosts := range mailOnly {
		if hosts.MatchString(imapHost) {
			return name
		}
	}
	return ""
}

// --- where passwords go ----------------------------------------------------------

// A password only goes to the places that it was entered for: a server with its port and the way
// it is encrypted. Migration 0044 writes them in the same way.

func place(security connect.Security, host string, port int) string {
	return fmt.Sprintf("%s://%s:%d", security, host, port)
}

// places are where the login of the mail goes. A provider's token never goes to the server for rules.
func (in MailSettings) places(token bool) []string {
	list := []string{place(in.IMAPSecurity, in.IMAPHost, in.IMAPPort)}
	if in.SMTPHost != "" {
		list = append(list, place(in.SMTPSecurity, in.SMTPHost, in.SMTPPort))
	}
	if !token {
		s := in.sieveServer(login{})
		list = append(list, place(s.Security, s.Host, s.Port))
	}
	return list
}

// addresses are the origins of both addresses.
func (in DAVSettings) addresses() (list []string) {
	for _, address := range []string{in.Address, in.ContactsAddress} {
		if u, err := url.Parse(address); err == nil && address != "" {
			list = append(list, dav.Origin(u))
		}
	}
	return list
}

// places is empty for the built-in server: the administrator decides where that is.
func (in DAVSettings) places() []string {
	if in.Builtin {
		return nil
	}
	return append(in.addresses(), in.AlsoTo...)
}

// server is what belongs to a calendar server. With another one, the copy of the calendars is of no use.
func (in DAVSettings) server() string {
	return fmt.Sprint(in.Builtin, in.Username, in.addresses())
}
