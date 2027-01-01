package server

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
	"github.com/juggle55/scrinium/internal/transfer"
)

const (
	// What a route answers to its own user while everything is read-only. It is the
	// code of the reason, or one of these.

	// onlyHere means that it goes on, because it only changes something in Scrinium.
	onlyHere = "only here"
	// takesNothing means that it takes nothing that could be read-only.
	takesNothing = "takes nothing"
	// needsServer means that it has a test of its own, with a mail server.
	needsServer = "needs a server"

	account     = "accountReadOnly"
	oneCalendar = "calendarReadOnly"
	addressBook = "addressBookReadOnly"
)

// whenReadOnly has every route that changes something, with an entry for each call in
// routes, or one for all.
var whenReadOnly = map[string][]string{
	"POST /api/v1/auth/login":                   {takesNothing},
	"POST /api/v1/auth/logout":                  {takesNothing},
	"POST /api/v1/auth/login/code":              {takesNothing},
	"POST /api/v1/auth/second-factor":           {takesNothing},
	"DELETE /api/v1/auth/second-factor":         {takesNothing},
	"POST /api/v1/auth/second-factor/options":   {takesNothing},
	"POST /api/v1/auth/second-factor/codes":     {takesNothing},
	"POST /api/v1/auth/passkey":                 {takesNothing},
	"POST /api/v1/auth/passkey/options":         {takesNothing},
	"POST /api/v1/auth/confirm":                 {takesNothing},
	"POST /api/v1/auth/confirm/options":         {takesNothing},
	"POST /api/v1/auth/passkeys":                {takesNothing},
	"POST /api/v1/auth/passkeys/options":        {takesNothing},
	"PATCH /api/v1/auth/passkeys/{id}":          {takesNothing},
	"DELETE /api/v1/auth/passkeys/{id}":         {takesNothing},
	"DELETE /api/v1/auth/sessions":              {takesNothing},
	"DELETE /api/v1/auth/sessions/{id}":         {takesNothing},
	"POST /api/v1/password":                     {takesNothing},
	"POST /api/v1/setup":                        {takesNothing},
	"POST /api/v1/invite":                       {takesNothing},
	"POST /api/v1/invite/name":                  {takesNothing},
	"POST /api/v1/visibility":                   {takesNothing},
	"PATCH /api/v1/preferences":                 {takesNothing},
	"POST /api/v1/image-senders":                {takesNothing},
	"DELETE /api/v1/image-senders":              {takesNothing},
	"PUT /api/v1/notifications/device":          {takesNothing},
	"POST /api/v1/notifications/test":           {takesNothing},
	"POST /api/v1/notifications/messages":       {onlyHere, onlyHere}, // marking as read
	"POST /api/v1/notifications/again":          {takesNothing},
	"DELETE /api/v1/notifications/devices/{id}": {takesNothing},

	"POST /api/v1/admin/users":                 {takesNothing},
	"DELETE /api/v1/admin/users/{id}":          {takesNothing},
	"POST /api/v1/admin/users/{id}/invitation": {takesNothing},
	"POST /api/v1/admin/users/{id}/password":   {takesNothing},
	"PUT /api/v1/admin/users/{id}/locked":      {takesNothing},
	"PUT /api/v1/admin/users/{id}/admin":       {takesNothing},

	// See TestSharesOfReadOnly.
	"PUT /api/v1/shares/{kind}/{id}/{user}":    {"onlySharedToRead"},
	"DELETE /api/v1/shares/{kind}/{id}/{user}": {onlyHere},
	"DELETE /api/v1/shares/ended/{id}":         {onlyHere},
	"PATCH /api/v1/shared/{id}":                {onlyHere},

	// The settings of the account can change, also that it is read-only.
	"POST /api/v1/accounts":                         {takesNothing},
	"POST /api/v1/accounts/test":                    {needsServer},
	"POST /api/v1/accounts/refresh":                 {takesNothing},
	"POST /api/v1/accounts/calendar-server":         {takesNothing},
	"POST /api/v1/accounts/mail-server":             {takesNothing},
	"PATCH /api/v1/accounts/{id}":                   {onlyHere},
	"DELETE /api/v1/accounts/{id}":                  {onlyHere}, // but not while it has messages to send
	"PUT /api/v1/accounts/{id}/rules":               {account},
	"PUT /api/v1/accounts/{id}/auth-server":         {onlyHere},
	"PUT /api/v1/accounts/{id}/pace":                {onlyHere},
	"PUT /api/v1/accounts/order":                    {onlyHere},
	"PUT /api/v1/notifications/accounts/{id}":       {onlyHere},
	"POST /api/v1/oauth/{provider}/start":           {onlyHere},
	"POST /api/v1/oauth/code":                       {takesNothing},
	"PUT /api/v1/accounts/{id}/archive":             {account},
	"POST /api/v1/accounts/{id}/senders":            {account},
	"PATCH /api/v1/accounts/{id}/senders/{sender}":  {account},
	"DELETE /api/v1/accounts/{id}/senders/{sender}": {account},

	"POST /api/v1/messages/{id}/opened":      {onlyHere},
	"POST /api/v1/messages/{id}/invitation":  {needsServer},
	"POST /api/v1/messages/{id}/unsubscribe": {needsServer},                                  // nothing changes on that one
	"POST /api/v1/messages/actions":          {onlyHere, account, account, account, account}, // the first marks as read
	"POST /api/v1/later":                     {account},
	"PUT /api/v1/messages/{id}/await":        {account},
	"DELETE /api/v1/messages/{id}/await":     {account},
	"POST /api/v1/accounts/{id}/mailboxes":   {account},
	"PATCH /api/v1/mailboxes/{id}":           {account},
	"DELETE /api/v1/mailboxes/{id}":          {account},
	"POST /api/v1/mailboxes/{id}/empty":      {account},
	"POST /api/v1/mailboxes/{id}/seen":       {onlyHere},
	"POST /api/v1/mailboxes/{id}/unseen":     {onlyHere},
	"POST /api/v1/search":                    {onlyHere},
	"POST /api/v1/search/texts":              {needsServer},
	"POST /api/v1/search/contacts":           {takesNothing},
	"POST /api/v1/search/calendar":           {takesNothing},

	// A draft belongs to the user, who can choose another address.
	"POST /api/v1/keys":               {takesNothing},
	"POST /api/v1/keys/import":        {takesNothing},
	"POST /api/v1/keys/unlock":        {takesNothing},
	"POST /api/v1/keys/lock":          {takesNothing},
	"DELETE /api/v1/keys/{id}":        {takesNothing},
	"POST /api/v1/keys/others":        {takesNothing},
	"POST /api/v1/keys/others/search": {takesNothing},
	"PATCH /api/v1/keys/others/{id}":  {takesNothing},
	"DELETE /api/v1/keys/others/{id}": {takesNothing},
	"POST /api/v1/tags":               {takesNothing},
	"PUT /api/v1/tags/order":          {onlyHere},
	"PUT /api/v1/tags/{id}":           {onlyHere},
	"DELETE /api/v1/tags/{id}":        {onlyHere},
	"POST /api/v1/templates":          {takesNothing},
	"PUT /api/v1/templates/{id}":      {onlyHere},
	"DELETE /api/v1/templates/{id}":   {onlyHere},
	"POST /api/v1/drafts":             {needsServer, needsServer, account},
	"PUT /api/v1/drafts/{id}":         {onlyHere},
	"DELETE /api/v1/drafts/{id}":      {onlyHere},
	"POST /api/v1/drafts/{id}/closed": {onlyHere},
	"POST /api/v1/drafts/convert":     {takesNothing},
	"POST /api/v1/uploads":            {onlyHere},
	"DELETE /api/v1/uploads/{id}":     {onlyHere},
	"POST /api/v1/messages/send":      {account},
	"POST /api/v1/outbox/{id}/retry":  {account},
	"PUT /api/v1/outbox/{id}/time":    {account},
	"POST /api/v1/outbox/{id}/edit":   {onlyHere},
	"DELETE /api/v1/outbox/{id}":      {onlyHere},

	"POST /api/v1/calendars":                      {account},
	"POST /api/v1/calendars/refresh":              {takesNothing},
	"PATCH /api/v1/calendars/birthdays":           {takesNothing},
	"POST /api/v1/calendars/subscriptions":        {takesNothing},
	"POST /api/v1/calendars/subscriptions/look":   {takesNothing},
	"PATCH /api/v1/calendars/subscriptions/{id}":  {onlyHere},
	"DELETE /api/v1/calendars/subscriptions/{id}": {onlyHere},
	"PATCH /api/v1/calendars/{id}":                {onlyHere, oneCalendar},
	"DELETE /api/v1/calendars/{id}":               {oneCalendar},
	"POST /api/v1/calendar/events":                {oneCalendar},
	"POST /api/v1/calendar/events/undo":           {oneCalendar},
	"PUT /api/v1/calendar/events/{id}":            {oneCalendar},
	"DELETE /api/v1/calendar/events/{id}":         {oneCalendar},
	"POST /api/v1/calendar/events/{id}/answer":    {oneCalendar},
	"POST /api/v1/calendar/events/{id}/invite":    {oneCalendar},

	"POST /api/v1/tasks/lists":  {account},
	"POST /api/v1/search/tasks": {takesNothing},
	"POST /api/v1/tasks":        {oneCalendar, oneCalendar},
	"POST /api/v1/tasks/undo":   {oneCalendar},
	"PUT /api/v1/tasks/{id}":    {oneCalendar, oneCalendar, oneCalendar},
	"DELETE /api/v1/tasks/{id}": {oneCalendar},

	"POST /api/v1/address-books":              {account},
	"POST /api/v1/address-books/refresh":      {takesNothing},
	"PATCH /api/v1/address-books/{id}":        {onlyHere, addressBook},
	"DELETE /api/v1/address-books/{id}":       {addressBook},
	"POST /api/v1/contacts":                   {addressBook},
	"POST /api/v1/contacts/undo":              {addressBook},
	"PUT /api/v1/contacts/{id}":               {addressBook},
	"DELETE /api/v1/contacts/{id}":            {addressBook},
	"PUT /api/v1/contacts/{id}/category":      {addressBook},
	"POST /api/v1/contacts/duplicates/ignore": {addressBook, addressBook},
	"POST /api/v1/contacts/merge":             {addressBook, addressBook},
	"POST /api/v1/contacts/merge/preview":     {addressBook, addressBook},
	"POST /api/v1/contacts/merge/undo":        {addressBook},
	"POST /api/v1/contact-groups":             {addressBook, addressBook},
	"POST /api/v1/contact-groups/undo":        {addressBook},
	"PUT /api/v1/contact-groups/{id}":         {addressBook, addressBook, addressBook},
	"DELETE /api/v1/contact-groups/{id}":      {addressBook},

	"POST /api/v1/import":              {takesNothing},
	"POST /api/v1/import/{id}/preview": {oneCalendar, oneCalendar, account},
	"POST /api/v1/import/{id}/start":   {oneCalendar, oneCalendar, account},
	"POST /api/v1/import/{id}/undo":    {onlyHere}, // there is nothing to undo, see TestImportIntoReadOnly
	"DELETE /api/v1/import/{id}":       {onlyHere},
}

// davChanges are the requests to a calendar server that change something there.
type davChanges struct {
	mu   sync.Mutex
	list []string
}

func (c *davChanges) hook(_ http.ResponseWriter, r *http.Request, _ string) bool {
	if !slices.Contains([]string{"GET", "PROPFIND", "REPORT", "OPTIONS"}, r.Method) {
		c.mu.Lock()
		c.list = append(c.list, r.Method+" "+r.URL.Path)
		c.mu.Unlock()
	}
	return false
}

func (c *davChanges) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.list
	c.list = nil
	return out
}

// everythingReadOnly turns on the switches of a user, as another tab would.
func (s *accountServer) everythingReadOnly(who *http.Cookie, x things, on bool) {
	s.t.Helper()
	body := fmt.Sprintf(`{"readOnly":%v}`, on)
	s.call(who, "PATCH", x.fill("/api/v1/accounts/$account"), body, 200)
	s.call(who, "PATCH", x.fill("/api/v1/calendars/$calendar"), body, 204)
	s.call(who, "PATCH", x.fill("/api/v1/address-books/$book"), body, 204)
}

// TestEveryRouteRefusesWhatIsReadOnly takes the routes from the table of the server, and
// calls each of them with what the user has made read-only a moment ago.
func TestEveryRouteRefusesWhatIsReadOnly(t *testing.T) {
	t.Parallel()
	s, alice, _ := newRouteServer(t)
	changes := &davChanges{}
	s.sim.Hook = changes.hook
	s.everythingReadOnly(s.alice, alice, true)
	s.call(s.alice, "PATCH", alice.fill("/api/v1/accounts/$davAccount"), `{"readOnly":true}`, 200)

	patterns := map[string]bool{}
	for _, rt := range newServer(Options{}).routes() {
		method, path, _ := strings.Cut(rt.pattern, " ")
		if method == "GET" || !strings.HasPrefix(path, "/api/v1/") {
			continue // a GET request changes nothing
		}
		patterns[rt.pattern] = true
		if whenReadOnly[rt.pattern] == nil {
			t.Errorf("%s: say what it does with something that is read-only", rt.pattern)
		}
	}
	for pattern := range whenReadOnly {
		if !patterns[pattern] {
			t.Errorf("%s does not exist any more", pattern)
		}
	}
	each := func(f func(pattern string, c routeCall, want string)) {
		for _, pattern := range slices.Sorted(maps.Keys(patterns)) {
			want := whenReadOnly[pattern]
			for i, c := range routes[pattern] {
				if len(want) == 1 {
					f(pattern, c, want[0])
				} else if i < len(want) {
					f(pattern, c, want[i])
				} else {
					t.Errorf("%s: nothing is known about call %d", pattern, i)
				}
			}
		}
	}

	before := dump(t, s.db)
	each(func(pattern string, c routeCall, want string) {
		if strings.Contains(want, " ") {
			return
		}
		rec := s.request(s.alice, pattern, c, alice.with(alice))
		// Each message has its own result, unless the folder to move it to is refused.
		if rec.Code != http.StatusForbidden && !(rec.Code == oneByOne && (strings.HasSuffix(pattern, "/actions") || strings.HasSuffix(pattern, "/later"))) || !strings.Contains(rec.Body.String(), `"code":"`+want+`"`) {
			t.Errorf("%s %s: %d %s, want %s", pattern, c.body, rec.Code, rec.Body, want)
		}
		if after := dump(t, s.db); after != before {
			t.Errorf("%s has changed the database:\n%s", pattern, difference(before, after))
			before = after
		}
	})
	if got := changes.take(); len(got) != 0 {
		t.Errorf("the calendar server was asked for %q", got)
	}

	// The others go on, but not on a server. Some of them delete what others need.
	each(func(pattern string, c routeCall, want string) {
		if want != onlyHere {
			return
		}
		if rec := s.request(s.alice, pattern, c, alice.with(alice)); rec.Code == http.StatusForbidden || strings.Contains(rec.Body.String(), "ReadOnly") {
			t.Errorf("%s %s: %d %s", pattern, c.body, rec.Code, rec.Body)
		}
	})
	if got := changes.take(); len(got) != 0 {
		t.Errorf("the calendar server was asked for %q", got)
	}
}

// TestSwitchingBack is about what works again without entering anything.
func TestSwitchingBack(t *testing.T) {
	t.Parallel()
	s, alice, _ := newRouteServer(t)
	get := func() accounts.Account {
		t.Helper()
		return decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0]
	}
	before := get()
	s.everythingReadOnly(s.alice, alice, true)
	now := get()
	if !now.ReadOnly || now.Mail.SMTPHost != before.Mail.SMTPHost || len(now.Mail.Senders) != len(before.Mail.Senders) || !now.Mail.HasPassword {
		t.Errorf("read-only: %+v", now)
	}
	if c := s.calendars(s.alice).Calendars[0]; !c.ReadOnly || c.ServerReadOnly {
		t.Errorf("calendar: %+v", c)
	}
	// The name can change with the same request that ends it, but not while it stays.
	path := alice.fill("/api/v1/calendars/$calendar")
	s.call(s.alice, "PATCH", path, `{"name":"Office","readOnly":true}`, 403)
	s.call(s.alice, "PATCH", path, `{"name":"Office","readOnly":false}`, 204)
	s.call(s.alice, "PATCH", path, `{"name":"Private","readOnly":true}`, 204)
	if c := s.calendars(s.alice).Calendars[0]; !c.ReadOnly || c.Name != "Private" {
		t.Errorf("calendar: %+v", c)
	}
	book := alice.fill("/api/v1/address-books/$book")
	s.call(s.alice, "PATCH", book, `{"name":"Family","readOnly":true}`, 403)
	s.call(s.alice, "PATCH", book, `{"name":"Family","readOnly":false}`, 204)
	s.call(s.alice, "PATCH", book, `{"readOnly":true}`, 204)
	s.call(s.alice, "PATCH", alice.fill("/api/v1/calendars/$book"), `{"readOnly":true}`, 404)
	s.call(s.bob, "PATCH", path, `{"readOnly":false}`, 404)

	s.everythingReadOnly(s.alice, alice, false)
	if after := get(); after.ReadOnly || !after.Mail.HasPassword || after.Mail.SMTPHost != before.Mail.SMTPHost {
		t.Errorf("switched back: %+v", after)
	}
	s.call(s.alice, "POST", "/api/v1/messages/send", alice.fill(`{"draftId":$draft}`), 202)
	s.call(s.alice, "POST", "/api/v1/calendar/events"+inZone, alice.fill(`{"calendarId":$calendar,`+times+`}`), 201)
	s.call(s.alice, "POST", "/api/v1/contacts", alice.fill(`{"addressBookId":$book,"firstName":"x"}`), 201)
}

// TestReadOnlyAccountWithoutSMTP is about adding an account that never sends.
func TestReadOnlyAccountWithoutSMTP(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	body := func(change map[string]any) string {
		m := map[string]any{"imapHost": "127.0.0.1", "imapPort": 1, "imapSecurity": "none", "smtpHost": nil, "smtpPort": nil, "smtpSecurity": nil, "readOnly": true}
		maps.Copy(m, change)
		return changedAccount(m)
	}
	for _, wrong := range []map[string]any{{"readOnly": false}, {"smtpHost": "https://x"}, {"imapHost": ""}} {
		s.call(s.alice, "POST", "/api/v1/accounts", body(wrong), 400)
	}
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", body(nil), 201))
	if !a.ReadOnly || a.Mail.SMTPHost != "" {
		t.Errorf("%+v", a)
	}
	path := fmt.Sprint("/api/v1/accounts/", a.ID)
	s.call(s.alice, "PATCH", path, `{"name":"Shop"}`, 200)

	// The connection test has nothing to say about sending.
	result := decode[accountTestResult](t, s.call(s.alice, "POST", "/api/v1/accounts/test", body(nil), 200))
	if result.IMAP.OK || result.IMAP.Error == nil || result.SMTP != nil {
		t.Errorf("test = %+v", result)
	}

	// Sending needs a server, and the password again, because it would go there.
	s.call(s.alice, "PATCH", path, `{"readOnly":false}`, 400)
	smtp := `"readOnly":false,"mail":{"smtpHost":"127.0.0.1","smtpPort":2,"smtpSecurity":"none"}`
	s.call(s.alice, "PATCH", path, `{`+smtp+`}`, 400)
	a = decode[accounts.Account](t, s.call(s.alice, "PATCH", path, `{`+smtp+`,"password":"`+mailPassword+`"}`, 200))
	if a.ReadOnly || a.Mail.SMTPHost != "127.0.0.1" {
		t.Errorf("%+v", a)
	}
}

// TestNoSenderFromAReadOnlyAccount answers and forwards its messages, and starts new
// ones.
func TestNoSenderFromAReadOnlyAccount(t *testing.T) {
	t.Parallel()
	invitation := "From: bob@x.test\nTo: alice@example.test\nSubject: Invitation\nContent-Type: text/calendar; method=REQUEST\n\n" + googleEvent
	s, ids := openServer(t, "From: bob@x.test\nTo: alice@example.test\nSubject: Hi\n\nHello", invitation)
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	changes := &davChanges{}
	sim.Hook = changes.hook
	s.withCalendar(testBox(t), sim.URL)
	s.connect(s.alice, "alice", davPassword, 200)
	work := s.waitCalendars(s.alice, davstore.Idle, "Work").Calendars[0].ID

	mine := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0]
	draft := func(body string) send.Draft {
		t.Helper()
		return decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", body, 201))
	}
	old := draft(fmt.Sprintf(`{"accountId":%d}`, mine.ID))
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", mine.ID), `{"readOnly":true}`, 200)

	starts := []string{
		fmt.Sprintf(`{"mode":"new","accountId":%d}`, mine.ID),
		fmt.Sprintf(`{"mode":"reply","messageId":%d}`, ids[0]),
		fmt.Sprintf(`{"mode":"replyAll","messageId":%d}`, ids[0]),
		fmt.Sprintf(`{"mode":"forward","messageId":%d}`, ids[0]),
	}
	// Without another account, there is none to propose.
	for _, body := range starts {
		if d := draft(body); d.SenderID != 0 || d.AccountID != 0 {
			t.Errorf("%s: proposes %+v", body, d.Content)
		}
	}
	other := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", strings.Replace(newAccount, "alice@example.test", "second@example.test", 1), 201))
	for _, body := range starts {
		d := draft(body)
		if d.SenderID != other.Mail.Senders[0].ID || d.AccountID != other.ID {
			t.Errorf("%s: proposes %+v", body, d.Content)
		}
		if strings.Contains(d.To+d.Cc, "alice@") {
			t.Errorf("%s: goes to the user, too: %+v", body, d.Content)
		}
	}
	// It is not accepted either, neither for the old draft nor for a new one.
	path := fmt.Sprint("/api/v1/drafts/", old.ID)
	if d := decode[send.Draft](t, s.call(s.alice, "GET", path, "", 200)); d.SenderID != 0 {
		t.Errorf("the old draft still has its sender: %+v", d.Content)
	}
	s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, old.ID), 400) // nobody gets it
	s.call(s.alice, "PUT", path, fmt.Sprintf(`{"senderId":%d,"accountId":%d,"to":"bob@x.test"}`, mine.Mail.Senders[0].ID, mine.ID), 204)
	if d := decode[send.Draft](t, s.call(s.alice, "GET", path, "", 200)); d.SenderID != 0 || d.To != "bob@x.test" {
		t.Errorf("accepted: %+v", d.Content)
	}
	s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, old.ID), 400)

	// The invitation is for the address that cannot send.
	answers := fmt.Sprintf("/api/v1/messages/%d/invitation%s", ids[1], inZone)
	v := decode[calendar.Invitation](t, s.call(s.alice, "GET", answers, "", 200))
	if v.Mine == nil || v.Mine.SenderID != 0 || v.Mine.Address != "alice@example.test" || v.SenderID != other.Mail.Senders[0].ID {
		t.Errorf("invitation: %+v, proposed %d", v.Mine, v.SenderID)
	}
	s.call(s.alice, "POST", answers, fmt.Sprintf(`{"decision":"accepted","calendarId":%d,"senderId":%d}`, work, mine.Mail.Senders[0].ID), 400)
	if got := changes.take(); len(got) != 0 {
		t.Errorf("the calendar was changed without an answer: %q", got)
	}
	s.call(s.alice, "POST", answers, fmt.Sprintf(`{"decision":"accepted","calendarId":%d,"senderId":%d}`, work, v.SenderID), 200)
	var raw []byte
	if err := s.db.QueryRow(`SELECT message FROM outbox`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	m := mime.Parse(raw)
	if data, _, ok := m.Invitation(); !ok || m.From[0].Addr != "second@example.test" || !strings.Contains(data, "mailto:alice@example.test") {
		t.Errorf("the answer: from %+v\n%s", m.From, data)
	}

	// Answers are only stored in calendars that can be written. This one was for them.
	if c := s.calendars(s.alice).Calendars[0]; !c.Invitations {
		t.Errorf("calendar: %+v", c)
	}
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/calendars/", work), `{"readOnly":true}`, 204)
	if c := s.calendars(s.alice).Calendars[0]; c.Invitations {
		t.Errorf("read-only calendar: %+v", c)
	}
	changes.take()
	v = decode[calendar.Invitation](t, s.call(s.alice, "GET", answers, "", 200))
	if rec := s.call(s.alice, "POST", answers, fmt.Sprintf(`{"decision":"declined","keep":true,"version":%q,"senderId":%d}`, v.Version, v.SenderID), 403); !strings.Contains(rec.Body.String(), oneCalendar) {
		t.Errorf("answered: %s", rec.Body)
	}
	if got := changes.take(); len(got) != 0 {
		t.Errorf("the calendar server was asked for %q", got)
	}
}

// TestReadingInAReadOnlyAccount opens messages as the browser does, with the setting on
// and off.
func TestReadingInAReadOnlyAccount(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "Subject: one\n\nx", "Subject: two\n\nx", "Subject: three\n\nx")
	id := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0].ID
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", id), `{"readOnly":true}`, 200)
	unread := func() int {
		t.Helper()
		return decode[[]cache.Mailbox](t, s.call(s.alice, "GET", "/api/v1/mailboxes", "", 200))[0].Unread
	}
	opened := func(i int) {
		t.Helper()
		s.call(s.alice, "POST", fmt.Sprintf("/api/v1/messages/%d/opened", ids[i]), "", 204)
	}
	act := func(action string, i int) actionResult {
		t.Helper()
		return decode[actionResults](t, s.call(s.alice, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":%q}`, ids[i], action), 200)).Results[0]
	}

	opened(0)
	opened(0)
	if !s.seen(ids[0]) || unread() != 2 {
		t.Errorf("opened: read %v, %d unread", s.seen(ids[0]), unread())
	}
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"markSeenOnOpen":false}`, 200)
	opened(1)
	if s.seen(ids[1]) {
		t.Error("marked as read although that is turned off")
	}
	if r := act("seen", 1); !r.OK || unread() != 1 {
		t.Errorf("marked as read: %+v, %d unread", r, unread())
	}
	if r := act("unseen", 0); !r.OK || unread() != 2 {
		t.Errorf("marked as unread: %+v, %d unread", r, unread())
	}
	if n := decode[[]cache.ConversationMessage](t, s.call(s.alice, "GET", fmt.Sprintf("/api/v1/messages/%d/conversation", ids[1]), "", 200)); !n[0].Seen || n[0].SeenOnServer {
		t.Errorf("conversation: %+v", n)
	}
	var onServer int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE seen`).Scan(&onServer); err != nil || onServer != 0 {
		t.Errorf("%d are read on the server, %v", onServer, err)
	}

	// What the server says stays.
	if _, err := s.db.Exec(`UPDATE messages SET seen = 1, flags = '\Seen' WHERE id = ?`, ids[2]); err != nil {
		t.Fatal(err)
	}
	if r := act("unseen", 2); r.OK || r.Error[0].Code != "readElsewhere" {
		t.Errorf("marked as unread: %+v", r)
	}
	if r := act("flag", 2); r.OK || r.Error[0].Code != account {
		t.Errorf("flagged: %+v", r)
	}
}

// TestReadOnlyImportNamesTheKind is about the words: the same check is for calendars and
// address books.
func TestReadOnlyImportNamesTheKind(t *testing.T) {
	t.Parallel()
	s, alice, _ := newRouteServer(t)
	s.call(s.alice, "PATCH", alice.fill("/api/v1/address-books/$book"), `{"readOnly":true}`, 204)
	i := decode[transfer.Import](t, s.uploadImport(s.alice, 201, davtest.Contact("a", "Ann")))
	rec := s.call(s.alice, "POST", "/api/v1/import/"+i.ID+"/start", alice.fill(`{"targets":[{"collectionId":$book}]}`), 403)
	if !strings.Contains(rec.Body.String(), addressBook) {
		t.Error(rec.Body)
	}
	list := decode[addressBooksResponse](t, s.call(s.alice, "GET", "/api/v1/address-books", "", 200)).AddressBooks
	if want := (contacts.AddressBook{ID: list[0].ID, AccountID: list[0].AccountID, Name: "Friends", ReadOnly: true, Contacts: 2}); list[0] != want {
		t.Errorf("address book: %+v", list[0])
	}
}

// TestSignInReadOnly needs no permission to send, which many companies turn off.
func TestSignInReadOnly(t *testing.T) {
	s := newSignInServer(t, "microsoft")
	s.g.Set(oauthtest.Knobs{SMTPError: "SmtpClientAuthentication is disabled for the Tenant"})
	if r := s.signIn(newAccountAt, gmailAlice); r.Error == nil {
		t.Error("signed in without being able to send")
	}
	if r := s.signIn(strings.Replace(newAccountAt, "{", `{"readOnly":true,`, 1), gmailBob); r.Error == nil {
		t.Error("signed in with another address")
	}
	r := s.signIn(strings.Replace(newAccountAt, "{", `{"readOnly":true,`, 1), gmailAlice)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	a := s.account(r.AccountID)
	if !a.ReadOnly || a.Mail.SMTPHost == "" {
		t.Errorf("%+v", a)
	}
	// Signing in again changes nothing about it.
	if r := s.signIn(fmt.Sprintf(`{"accountId":%d}`, a.ID), gmailAlice); r.Error != nil || !s.account(a.ID).ReadOnly {
		t.Errorf("signed in again: %+v", r)
	}
}
