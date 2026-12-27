package rules

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/managesieve"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	defaultTimeout = 20 * time.Second // for everything that one request does
	maxScript      = 1 << 20
)

// Page is what the user sees of an account.
type Page struct {
	// Problem says why there is nothing: the server has no rules, or cannot be reached.
	Problem phrase.Text `json:"problem,omitempty"`
	// Version goes back with a change. It is empty if there is no script of Scrinium yet.
	Version string `json:"version"`
	Content
	Features Features `json:"features"`
	// Active means that the rules count. Another program can have chosen another script.
	Active bool `json:"active"`
	// Other is the script of another program that counts at the moment.
	Other string `json:"other,omitempty"`
	// ByHand is the script of Scrinium if someone has changed it elsewhere. The rules are those from
	// before.
	ByHand string `json:"byHand,omitempty"`
	// Missing are folders that rules use and that do not exist.
	Missing []string `json:"missing"`
}

// Change is what the user wants to have.
type Change struct {
	Version string `json:"version"`
	Content
	// ReplaceByHand agrees to lose what was changed elsewhere.
	ReplaceByHand bool `json:"replaceByHand,omitempty"`
	// ReplaceOther agrees that the script of another program does not count any more. It stays on
	// the server.
	ReplaceOther bool `json:"replaceOther,omitempty"`
}

var (
	// ErrChanged means that the script is another one than that of the page.
	ErrChanged = errors.New("someone else has changed the rules")
	// ErrByHand means that someone has changed the script outside of Scrinium.
	ErrByHand = errors.New("the script was changed by hand")
)

// OtherError means that the script of another program counts, and that nobody has decided about it.
type OtherError struct{ Name string }

func (e *OtherError) Error() string { return "another script is active: " + e.Name }

// Folders is what the service needs to know of the cache.
type Folders interface {
	FolderIDs(ctx context.Context, accountID int64) (map[string]int64, error)
	RoleTarget(ctx context.Context, accountID int64, role cache.Role) (cache.Target, error)
}

// Service reads and changes the scripts of accounts. Whoever calls it has asked whether the user may.
type Service struct {
	accounts *accounts.Store
	folders  Folders
	hub      *events.Hub
	timeout  time.Duration

	ctx    context.Context // ends with Close
	cancel context.CancelFunc
	wg     sync.WaitGroup
	busy   sync.Map // a chan struct{} by account: one change at a time
}

func NewService(accounts *accounts.Store, folders Folders, hub *events.Hub) *Service {
	s := &Service{accounts: accounts, folders: folders, hub: hub, timeout: defaultTimeout}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return s
}

// Close waits for what goes on in the background.
func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

// state is what the server has.
type state struct {
	client *managesieve.Client
	server connect.Server
	names  map[string]bool
	active string
	script string // ours
	stored
	intact bool
	can    Features
}

// open connects and reads our script. Everything ends with ctx.
func (s *Service) open(ctx context.Context, accountID int64) (st state, err error) {
	account, err := s.accounts.ForSync(ctx, accountID)
	switch {
	case err != nil:
		return st, err
	case account.ReadOnly:
		return st, accounts.ErrReadOnly
	}
	if name := provider(account.IMAP.Host); name != "" {
		return st, &connect.Error{Message: phrase.RulesOfProvider.Say(name)}
	}
	if account.Sieve.Host == "" {
		return st, &connect.Error{Message: phrase.RulesUnsupported.Say()}
	}
	st.server, st.names = account.Sieve, map[string]bool{}
	if st.client, err = connect.Sieve(ctx, st.server); err != nil {
		var refused *connect.Error
		if errors.As(err, &refused) && (refused.Kind == connect.Refused || refused.Kind == connect.Timeout) {
			// Most of the servers without rules are like this.
			refused.Message = phrase.Join(phrase.RulesUnsupported.Say(), refused.Message)
		}
		return st, err
	}
	defer func() {
		if err != nil {
			st.client.Close()
		}
	}()
	st.can = featuresOf(st.client.Extensions())
	list, err := st.client.List()
	if err != nil {
		return st, st.explain(err)
	}
	for _, x := range list {
		st.names[x.Name] = true
		if x.Active {
			st.active = x.Name
		}
	}
	st.Rules, st.intact = []Rule{}, true
	if st.names[scriptName] {
		if st.script, err = st.client.Get(scriptName); err != nil {
			return st, st.explain(err)
		}
		st.stored, st.intact = read(st.script)
		if !st.names[st.Include] {
			st.Include = "" // the other program has removed it
		}
	}
	return st, nil
}

// explain says what the server has against something.
func (st state) explain(err error) error {
	var refused *managesieve.Refused
	if errors.As(err, &refused) {
		return invalid.New(phrase.Join(phrase.RulesRefused.Say(), st.server.Quote(refused.Text)))
	}
	return &connect.Error{Message: phrase.MailServerFailed.Say(), Err: err}
}

var providers = map[string]*regexp.Regexp{
	"Gmail":       regexp.MustCompile(`(^|\.)(gmail|googlemail)\.com$`),
	"Outlook.com": regexp.MustCompile(`(^|\.)(outlook|office365)\.com$`),
}

// provider names those that are known to have no such server, so that nobody waits for it.
func provider(host string) string {
	for name, hosts := range providers {
		if hosts.MatchString(host) {
			return name
		}
	}
	return ""
}

func version(script string) string {
	if script == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(script))
	return hex.EncodeToString(sum[:16])
}

// Load returns what is on the server. If that does not work, the page says why.
func (s *Service) Load(ctx context.Context, userID, accountID int64) (Page, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	st, err := s.open(ctx, accountID)
	var failed *connect.Error
	if errors.As(err, &failed) {
		return Page{Problem: failed.Message, Content: Content{Rules: []Rule{}}, Missing: []string{}}, nil
	}
	if err != nil {
		return Page{}, err
	}
	defer st.client.Close()
	return s.page(ctx, userID, accountID, st)
}

// page also remembers what it has seen.
func (s *Service) page(ctx context.Context, userID, accountID int64, st state) (Page, error) {
	p := Page{Version: version(st.script), Content: st.Content, Features: st.can, Active: st.active == scriptName, Missing: []string{}}
	if st.active != scriptName && st.active != "" {
		p.Other = st.active
	}
	if !st.intact {
		p.ByHand = st.script
	}
	folders, err := s.folders.FolderIDs(ctx, accountID)
	if err != nil {
		return p, err
	}
	missing := map[string]bool{}
	for _, r := range p.Rules {
		if f := r.Then.Folder; f != "" && folders[f] == 0 && !strings.EqualFold(f, "INBOX") {
			missing[f] = true
		}
	}
	p.Missing = append(p.Missing, slices.Sorted(maps.Keys(missing))...)
	return p, s.remember(ctx, userID, accountID, st)
}

func (s *Service) remember(ctx context.Context, userID, accountID int64, st state) error {
	var reply *accounts.AutoReply
	if st.active == scriptName && st.intact && st.Reply.On {
		reply = &accounts.AutoReply{From: st.Reply.From, Until: st.Reply.Until}
	}
	changed, err := s.accounts.SetRules(ctx, accountID, st.names[scriptName], reply)
	if changed {
		s.hub.Publish(userID, events.Event{Type: events.TypeRulesChanged, Data: struct{}{}})
	}
	return err
}

// lock lets one change at a time go on in an account.
func (s *Service) lock(ctx context.Context, accountID int64) (unlock func(), err error) {
	x, _ := s.busy.LoadOrStore(accountID, make(chan struct{}, 1))
	busy := x.(chan struct{})
	select {
	case busy <- struct{}{}:
		return func() { <-busy }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Save replaces everything, if the script is still the one that the user has seen.
func (s *Service) Save(ctx context.Context, userID, accountID int64, c Change) (Page, error) {
	if err := c.check(); err != nil {
		return Page{}, err
	}
	// Once it has begun, it goes on if the browser gives up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.timeout)
	defer cancel()
	unlock, err := s.lock(ctx, accountID)
	if err != nil {
		return Page{}, err
	}
	defer unlock()
	st, err := s.open(ctx, accountID)
	if err != nil {
		return Page{}, err
	}
	defer st.client.Close()
	switch {
	case c.Version != version(st.script):
		return Page{}, ErrChanged
	case !st.intact && !c.ReplaceByHand:
		return Page{}, ErrByHand
	case st.active != "" && st.active != scriptName && st.active != c.Include && !c.ReplaceOther:
		return Page{}, &OtherError{st.active}
	case c.Include != "" && !st.names[c.Include]:
		return Page{}, ErrChanged
	}
	next := stored{Content: c.Content, ReplyID: st.ReplyID}
	if next.Reply.On && (next.ReplyID == "" || begins(st.Reply, next.Reply, time.Now())) {
		next.ReplyID = rand.Text()
	}
	if err := s.put(ctx, userID, accountID, &st, next); err != nil {
		return Page{}, err
	}
	if st.active != scriptName {
		if err := st.client.Activate(scriptName); err != nil {
			return Page{}, st.explain(err)
		}
		st.active = scriptName
	}
	return s.page(ctx, userID, accountID, st)
}

// begins tells whether a reply is another one than before, and not the same with other words.
func begins(old, next Reply, now time.Time) bool {
	_, until, err := old.period()
	return !old.On || old.From != next.From || err != nil || !until.IsZero() && until.Before(now)
}

// put stores a script. The server checks it before it takes the place of the one from before.
func (s *Service) put(ctx context.Context, userID, accountID int64, st *state, next stored) error {
	by, err := s.surroundings(ctx, userID, accountID, st.can)
	if err != nil {
		return err
	}
	script, err := write(next, by)
	switch {
	case errors.Is(err, errLacks):
		return invalid.New(phrase.RulesLack.Say())
	case errors.Is(err, errNoTrash):
		return invalid.New(phrase.RulesNoTrash.Say())
	case err != nil:
		return err
	case len(script) > maxScript:
		return invalid.New(phrase.TooLong.Say())
	}
	if err := st.client.Put(scriptName, script); err != nil {
		return st.explain(err)
	}
	st.names[scriptName] = true
	// As the server has it, because the version depends on that.
	if st.script, err = st.client.Get(scriptName); err != nil {
		return st.explain(err)
	}
	st.stored, st.intact = read(st.script)
	return nil
}

func (s *Service) surroundings(ctx context.Context, userID, accountID int64, f Features) (Surroundings, error) {
	by := Surroundings{Features: f}
	trash, err := s.folders.RoleTarget(ctx, accountID, cache.Trash)
	if err != nil && !errors.Is(err, cache.ErrNoFolder) {
		return by, err
	}
	by.Trash = trash.Name
	a, err := s.accounts.Get(ctx, userID, accountID)
	if err != nil {
		return by, err
	}
	for _, x := range a.Senders {
		by.Addresses = append(by.Addresses, x.Address)
	}
	by.From = mailbox(a.DefaultSender())
	return by, nil
}

// mailbox writes a sender for a header. The server encodes what is not ASCII.
func mailbox(x accounts.Sender) string {
	if x.Name == "" || x.Address == "" {
		return x.Address
	}
	name := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(x.Name) + `"`
	if _, err := mail.ParseAddress(name + " <" + x.Address + ">"); err != nil {
		return x.Address
	}
	return name + " <" + x.Address + ">"
}

// update changes rules that are there because of something else in Scrinium. It does nothing for an
// account without any.
func (s *Service) update(ctx context.Context, userID, accountID int64, change func(*stored) (needed bool)) error {
	a, err := s.accounts.Get(ctx, userID, accountID)
	if err != nil || !a.HasRules || a.ReadOnly {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	unlock, err := s.lock(ctx, accountID)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := s.open(ctx, accountID)
	if err != nil {
		return err
	}
	defer st.client.Close()
	next := st.stored
	next.Rules = slices.Clone(next.Rules)
	switch {
	case st.script == "" || !change(&next):
		return s.remember(ctx, userID, accountID, st)
	case !st.intact:
		return ErrByHand
	}
	if err := s.put(ctx, userID, accountID, &st, next); err != nil {
		return err
	}
	return s.remember(ctx, userID, accountID, st)
}

// FolderRenamed lets the rules follow a folder and those inside of it.
func (s *Service) FolderRenamed(ctx context.Context, userID, accountID int64, old cache.Folder, name string) error {
	if name == old.Name {
		return nil
	}
	return s.update(context.WithoutCancel(ctx), userID, accountID, func(next *stored) (needed bool) {
		for i := range next.Rules {
			f := &next.Rules[i].Then.Folder
			if *f == old.Name || (cache.Folder{Name: *f, Delimiter: old.Delimiter}).Inside(old.Name) {
				*f, needed = name+(*f)[len(old.Name):], true
			}
		}
		return needed
	})
}

// SendersChanged lets a reply know the addresses of the account, in the background. Without that, it
// would leave out who writes to a new one.
func (s *Service) SendersChanged(userID, accountID int64) {
	s.wg.Go(func() {
		err := s.update(s.ctx, userID, accountID, func(next *stored) bool { return next.Reply.On })
		if err != nil && s.ctx.Err() == nil {
			slog.Warn("cannot tell the holiday reply about the addresses", "account", accountID, "err", err)
		}
	})
}
