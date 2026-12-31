package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/shares"
)

const (
	// What a route answers for something that someone else shares: the code of the reason,
	// or one of these.

	// likeNothing means that a share changes nothing: it answers as for an id that never
	// existed.
	likeNothing = "like nothing"
	// works means that it goes on. Whether it also does so with a mail server is in
	// TestSharedMail.
	works = "works"

	owner   = "onlyOwner"
	reading = "onlyReading"
	people  = "othersTakePart"

	// The owner would hear the same: the event in the test is no series, and the contact
	// has no photo.
	noSeries  = "noEvent"
	noPhoto   = "noContact"
	noPicture = "noPicture"
)

// shareResult is what happens with a share to read, and with one to write.
type shareResult struct{ read, write string }

// whenShared has every route that takes an id of something that can be shared, with an entry
// for each call in routes, or one for all.
var whenShared = map[string][]shareResult{
	// The connection and its settings are never shared.
	"POST /api/v1/accounts/test":                    {{likeNothing, likeNothing}},
	"PATCH /api/v1/accounts/{id}":                   {{likeNothing, likeNothing}},
	"DELETE /api/v1/accounts/{id}":                  {{likeNothing, likeNothing}},
	"GET /api/v1/accounts/{id}/picture":             {{noPicture, noPicture}}, // allowed, but there is none
	"GET /api/v1/accounts/{id}/status":              {{likeNothing, likeNothing}},
	"GET /api/v1/accounts/{id}/rules":               {{reading, owner}},
	"PUT /api/v1/accounts/{id}/rules":               {{reading, owner}},
	"GET /api/v1/accounts/{id}/auth-server":         {{likeNothing, likeNothing}},
	"PUT /api/v1/accounts/{id}/auth-server":         {{likeNothing, likeNothing}},
	"PUT /api/v1/accounts/{id}/pace":                {{likeNothing, likeNothing}},
	"PUT /api/v1/accounts/order":                    {{likeNothing, likeNothing}},
	"POST /api/v1/oauth/{provider}/start":           {{likeNothing, likeNothing}},
	"PUT /api/v1/notifications/accounts/{id}":       {{likeNothing, likeNothing}},
	"POST /api/v1/notifications/messages":           {{works, works}, {works, works}},
	"PUT /api/v1/accounts/{id}/archive":             {{reading, owner}, {reading, owner}, {reading, owner}},
	"POST /api/v1/accounts/{id}/senders":            {{reading, owner}},
	"PATCH /api/v1/accounts/{id}/senders/{sender}":  {{likeNothing, likeNothing}},
	"DELETE /api/v1/accounts/{id}/senders/{sender}": {{likeNothing, likeNothing}},

	// Nobody passes on what they were given.
	"GET /api/v1/shares/{kind}/{id}":           {{owner, owner}},
	"PUT /api/v1/shares/{kind}/{id}/{user}":    {{owner, owner}},
	"DELETE /api/v1/shares/{kind}/{id}/{user}": {{owner, owner}},

	// What becomes of a folder is up to the owner, also if others may change what is in it.
	"POST /api/v1/accounts/{id}/mailboxes": {{reading, owner}},
	"PATCH /api/v1/mailboxes/{id}":         {{reading, owner}},
	"DELETE /api/v1/mailboxes/{id}":        {{reading, owner}},
	"GET /api/v1/mailboxes/{id}/contents":  {{owner, owner}},
	"POST /api/v1/mailboxes/{id}/empty":    {{reading, owner}},
	// Everyone reads for themselves, or for all if they may change what is in it.
	"POST /api/v1/mailboxes/{id}/seen":   {{works, works}},
	"POST /api/v1/mailboxes/{id}/unseen": {{works, works}},

	"GET /api/v1/messages":                   {{works, works}},
	"GET /api/v1/views/{view}":               {{works, works}},
	"GET /api/v1/messages/{id}":              {{works, works}},
	"GET /api/v1/messages/{id}/conversation": {{works, works}},
	"GET /api/v1/messages/{id}/source":       {{works, works}},
	"GET /api/v1/messages/{id}/parts/{part}": {{works, works}},
	"GET /api/v1/messages/{id}/images/{n}":   {{works, works}},
	"POST /api/v1/messages/{id}/opened":      {{works, works}},
	"POST /api/v1/messages/{id}/unsubscribe": {{owner, owner}}, // the owner's subscriptions are theirs
	// The first marks as read, which is only remembered here for the one who reads.
	"POST /api/v1/messages/actions":      {{works, works}, {reading, works}, {reading, works}, {reading, "otherAccount"}, {reading, works}},
	"POST /api/v1/later":                 {{owner, owner}},
	"PUT /api/v1/messages/{id}/await":    {{reading, owner}},
	"DELETE /api/v1/messages/{id}/await": {{reading, owner}},
	"POST /api/v1/search":                {{works, works}},
	"POST /api/v1/search/texts":          {{works, works}},
	// It is only shown. Answering would be in the owner's name, and so would be going on with a
	// draft. A reply is in the name of the one who writes it.
	"GET /api/v1/messages/{id}/invitation":  {{works, works}},
	"POST /api/v1/messages/{id}/invitation": {{owner, owner}},
	"POST /api/v1/keys/others":              {{works, works}}, // the key of the sender, which is no secret
	"POST /api/v1/drafts":                   {{works, works}, {works, works}, {reading, owner}},

	"PATCH /api/v1/calendars/{id}":                {{owner, owner}, {reading, owner}},
	"PATCH /api/v1/calendars/subscriptions/{id}":  {{owner, owner}},
	"DELETE /api/v1/calendars/subscriptions/{id}": {{owner, owner}},
	"DELETE /api/v1/calendars/{id}":               {{reading, owner}},
	"GET /api/v1/calendars/{id}/export":           {{owner, owner}}, // it has private events
	"POST /api/v1/calendar/events":                {{reading, works}},
	"GET /api/v1/calendar/events/{id}":            {{works, works}, {noSeries, noSeries}},
	"PUT /api/v1/calendar/events/{id}":            {{reading, works}, {reading, noSeries}, {reading, owner}},
	"DELETE /api/v1/calendar/events/{id}":         {{reading, works}},
	"POST /api/v1/calendar/events/{id}/answer":    {{reading, owner}},
	"POST /api/v1/calendar/events/{id}/invite":    {{reading, owner}},

	"POST /api/v1/tasks":        {{reading, works}, {owner, owner}}, // nothing of one belongs to something of another
	"GET /api/v1/tasks/{id}":    {{works, works}},
	"PUT /api/v1/tasks/{id}":    {{reading, works}, {reading, owner}, {owner, owner}},
	"DELETE /api/v1/tasks/{id}": {{reading, works}},

	"PATCH /api/v1/address-books/{id}":      {{owner, owner}, {reading, owner}},
	"DELETE /api/v1/address-books/{id}":     {{reading, owner}},
	"GET /api/v1/address-books/{id}/export": {{owner, owner}},
	"POST /api/v1/contacts":                 {{reading, works}},
	"GET /api/v1/contacts/{id}":             {{works, works}},
	"GET /api/v1/contacts/{id}/messages":    {{works, works}},
	"GET /api/v1/contacts/{id}/photo":       {{noPhoto, noPhoto}},
	"PUT /api/v1/contacts/{id}":             {{reading, works}, {reading, owner}},
	"DELETE /api/v1/contacts/{id}":          {{reading, works}},
	"PUT /api/v1/contacts/{id}/category":    {{reading, works}},
	// It would take a contact away from its owner.
	"POST /api/v1/contacts/duplicates/ignore": {{reading, owner}, {reading, owner}},
	"POST /api/v1/contacts/merge":             {{reading, owner}, {reading, owner}},
	"POST /api/v1/contacts/merge/preview":     {{reading, owner}, {reading, owner}},
	// Members are of the same owner as the group.
	"POST /api/v1/contact-groups":        {{reading, works}, {"groupMembers", "groupMembers"}},
	"PUT /api/v1/contact-groups/{id}":    {{reading, works}, {"groupMembers", "groupMembers"}, {"groupMembers", "groupMembers"}},
	"DELETE /api/v1/contact-groups/{id}": {{reading, works}},

	"POST /api/v1/import/{id}/preview": {{likeNothing, likeNothing}, {reading, owner}, {likeNothing, likeNothing}},
	"POST /api/v1/import/{id}/start":   {{likeNothing, likeNothing}, {reading, owner}, {likeNothing, likeNothing}},
}

// canBeShared finds ids in a call that a share can be about.
var canBeShared = regexp.MustCompile(`\$(account|mailbox|message|calendar|event|task|book|contact|group)\b`)

// shareWith shares everything of alice with bob, as she does it.
func (s *accountServer) shareWith(alice, bob things, p shares.Permission) {
	s.t.Helper()
	for _, what := range []string{"account/$account", "calendar/$calendar", "addressbook/$book"} {
		s.call(s.alice, "PUT", alice.fill("/api/v1/shares/"+what+"/")+bob["$user"], fmt.Sprintf(`{"permission":%q}`, p), 204)
	}
}

// sharedCalls runs f for every call that is about something shareable.
func sharedCalls(t *testing.T, f func(t *testing.T, pattern string, c routeCall, want shareResult)) {
	for _, pattern := range slices.Sorted(maps.Keys(routes)) {
		calls, want := routes[pattern], whenShared[pattern]
		if want == nil && slices.ContainsFunc(calls, func(c routeCall) bool { return canBeShared.MatchString(c.path + c.body) }) {
			t.Errorf("%s: say what it does with something that others share", pattern)
		}
		if want == nil {
			continue
		}
		if len(want) != 1 && len(want) != len(calls) {
			t.Errorf("%s: %d calls, but %d results", pattern, len(calls), len(want))
			continue
		}
		for i, c := range calls {
			w := want[0]
			if len(want) > 1 {
				w = want[i]
			}
			t.Run(fmt.Sprintf("%s %d", pattern, i), func(t *testing.T) { f(t, pattern, c, w) })
		}
	}
	for pattern := range whenShared {
		if len(routes[pattern]) == 0 {
			t.Errorf("%s does not exist any more, or takes no id", pattern)
		}
	}
}

// refusals are all codes with which something is refused because of whose it is.
var refusals = regexp.MustCompile(`"code":"(no(Account|Folder|Message|Calendar|Event|AddressBook|Contact|Draft|Share)|gone|eventGone|contactGone|importGone|onlyOwner|onlyReading|othersTakePart|\w*ReadOnly)"`)

func (c routeCall) with(t *testing.T, want string, code int, body string) {
	t.Helper()
	switch {
	case want == works:
		if m := refusals.FindString(body); m != "" || code == http.StatusForbidden || code == http.StatusInternalServerError {
			t.Errorf("%s %s: %d %s, but it should work", c.path, c.body, code, body)
		}
	case !strings.Contains(body, `"code":"`+want+`"`) || strings.HasPrefix(want, "only") && code != http.StatusForbidden && code != oneByOne:
		t.Errorf("%s %s: %d %s, want %s", c.path, c.body, code, body, want)
	}
}

// TestRoutesWithAShare is the second half of TestRoutesWithIDsOfSomeoneElse: bob calls every
// route with the ids of alice, who shares everything that can be shared.
func TestRoutesWithAShare(t *testing.T) {
	t.Parallel()
	t.Run("read", func(t *testing.T) {
		t.Parallel()
		s, alice, bob := newRouteServer(t)
		changes := &davChanges{}
		s.sim.Hook = changes.hook
		s.shareWith(alice, bob, shares.Read)
		before := dump(t, s.db)
		sharedCalls(t, func(t *testing.T, pattern string, c routeCall, want shareResult) {
			got := s.request(s.bob, pattern, c, alice.with(bob))
			if want.read == likeNothing {
				c.refused(t, got)
			} else {
				c.with(t, want.read, got.Code, got.Body.String())
			}
			after := dump(t, s.db)
			if want.read == works && c.writes {
				// Only what bob has read himself.
				if d := difference(before, after); strings.Contains(d, "- ") || regexp.MustCompile(`(?m)^\+ (?:[^s]|s[^e])`).MatchString(d) || strings.Count(d, "+ ") != strings.Count(d, "+ seen_here | 2 | ") {
					t.Errorf("%s has changed more than what bob has read:\n%s", c.path, d)
				}
			} else if after != before {
				t.Errorf("%s has changed the database:\n%s", c.path, difference(before, after))
			}
			before = after
		})
		if got := changes.take(); len(got) != 0 {
			t.Errorf("the calendar server was asked for %q", got)
		}
	})
	t.Run("write", func(t *testing.T) {
		t.Parallel()
		shared, alice, bob := newRouteServer(t)
		shared.shareWith(alice, bob, shares.Write)
		before := dump(t, shared.db)
		sharedCalls(t, func(t *testing.T, pattern string, c routeCall, want shareResult) {
			s, alice, bob := shared, alice, bob
			if want.write == works && c.writes {
				s, alice, bob = newRouteServer(t) // it may delete what others need
				s.shareWith(alice, bob, shares.Write)
			}
			got := s.request(s.bob, pattern, c, alice.with(bob))
			if want.write == likeNothing {
				c.refused(t, got)
			} else {
				c.with(t, want.write, got.Code, got.Body.String())
			}
			if s == shared {
				if after := dump(t, s.db); after != before {
					t.Errorf("%s has changed the database:\n%s", c.path, difference(before, after))
					before = after
				}
			} else if strings.Contains(pattern, "/calendar") || strings.Contains(pattern, "/contacts") {
				var n int
				if err := s.db.QueryRow(`SELECT COUNT(*) FROM share_log WHERE owner_id = 1 AND actor_id = 2 AND actor_name = 'bob'`).Scan(&n); err != nil || n != 1 {
					t.Errorf("%s: %d rows in the log, %v", c.path, n, err)
				}
			}
		})
	})
}

// sharedAccount is alice's account on a mail server, which she shares with bob.
func sharedAccount(t *testing.T, messages ...string) (s *accountServer, ids []int64) {
	t.Helper()
	s, ids = openServer(t, messages...)
	s.opts.Shares = shares.NewStore(s.db)
	s.h = newServer(s.opts).handler()
	return s, ids
}

func (s *accountServer) shareInbox(kind shares.Kind, p shares.Permission) (path string) {
	s.t.Helper()
	m := s.inbox()[0]
	id := map[shares.Kind]int64{shares.Account: m.AccountID, shares.Mailbox: m.MailboxID}[kind]
	path = fmt.Sprintf("/api/v1/shares/%s/%d", kind, id)
	s.call(s.alice, "PUT", path+"/2", fmt.Sprintf(`{"permission":%q}`, p), 204)
	return path
}

// TestSharedMail reads and changes shared messages on a mail server.
func TestSharedMail(t *testing.T) {
	t.Parallel()
	const marked = "From: anna@x.test\nTo: alice@example.test\nSubject: Marked-4711\nMessage-ID: <1@x.test>\n\nHello 4711"
	for _, kind := range []shares.Kind{shares.Mailbox, shares.Account} {
		t.Run(string(kind), func(t *testing.T) {
			s, ids := sharedAccount(t, marked)
			one := fmt.Sprint("/api/v1/messages/", ids[0])
			act := func(action string) string {
				t.Helper()
				return s.call(s.bob, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":%q}`, ids[0], action), 200).Body.String()
			}
			path := s.shareInbox(kind, shares.Read)
			if m := decode[messageResponse](t, s.call(s.bob, "GET", one, "", 200)); m.Subject != "Marked-4711" || m.Draft {
				t.Errorf("%+v", m)
			}
			// Bob has read it, and alice has not.
			s.call(s.bob, "POST", one+"/opened", "", 204)
			list := decode[struct {
				Messages []struct{ Seen, SeenOnServer bool }
			}](t, s.call(s.bob, "GET", fmt.Sprint("/api/v1/messages?mailbox=", s.inbox()[0].MailboxID), "", 200))
			if len(list.Messages) != 1 || !list.Messages[0].Seen || list.Messages[0].SeenOnServer || s.seen(ids[0]) {
				t.Errorf("bob sees %+v, alice has read it: %v", list, s.seen(ids[0]))
			}
			if got := act("flag"); !strings.Contains(got, `"onlyReading"`) {
				t.Errorf("flag: %s", got)
			}

			s.shareInbox(kind, shares.Write)
			if got := act("flag"); !strings.Contains(got, `"ok":true`) {
				t.Errorf("flag: %s", got)
			}
			s.call(s.bob, "POST", one+"/opened", "", 204)
			if !s.seen(ids[0]) {
				t.Error("with a share to write, the folder has one state for everyone")
			}
			log := decode[sharing](t, s.call(s.alice, "GET", path, "", 200)).Log
			if len(log) != 2 || log[0].Action != shares.Seen || log[1].Action != shares.Flag || log[1].Who != "bob" || log[1].Count != 1 || log[1].Name != "INBOX" {
				t.Errorf("log = %+v", log)
			}
			// What alice does herself is nobody's business.
			s.call(s.alice, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":"unflag"}`, ids[0]), 200)
			if again := decode[sharing](t, s.call(s.alice, "GET", path, "", 200)).Log; len(again) != 2 {
				t.Errorf("log = %+v", again)
			}

			// Nothing of the message is outside of the cache.
			for _, line := range strings.Split(dump(t, s.db), "\n") {
				if table, _, _ := strings.Cut(line, " | "); strings.Contains(line, "4711") && !strings.HasPrefix(table, "message") {
					t.Errorf("%s", line)
				}
			}

			s.call(s.alice, "DELETE", path+"/2", "", 204)
			s.call(s.bob, "GET", one, "", 404)
			s.call(s.alice, "DELETE", path+"/2", "", 404)
			if log := decode[sharing](t, s.call(s.alice, "GET", path, "", 200)); len(log.Log) != 2 || len(log.Shares) != 0 {
				t.Errorf("the log stays when the share ends: %+v", log)
			}
		})
	}
}

// TestConversationsStayInSharedFolders is about what a list says of messages in folders that
// are not shared.
func TestConversationsStayInSharedFolders(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	inbox := alice["$mailbox"]
	exec(`UPDATE messages SET conversation = 77, from_name = 'Open' WHERE mailbox_id = ?`, inbox)
	exec(`INSERT INTO messages (mailbox_id, uid, subject, from_name, from_addr, received_at, conversation, message_id, snippet)
		SELECT id, 1, 'hidden subject', 'Hidden Person', 'hidden@x.test', '2026-01-01T00:00:00.000Z', 77, 'h', 'hidden text' FROM mailboxes WHERE role = 'archive' AND account_id = ?`, alice["$account"])
	reads := map[string][2]string{
		"list":         {"GET", "/api/v1/messages?mailbox=" + inbox + "&grouped=1"},
		"conversation": {"GET", "/api/v1/messages/" + alice["$message"] + "/conversation"},
		"search":       {"POST", "/api/v1/search"},
	}
	body := fmt.Sprintf(`{"query":"alice","mailboxId":%s}`, inbox)
	look := func(who *http.Cookie, name string) string {
		b := ""
		if name == "search" {
			b = body
		}
		return s.call(who, reads[name][0], reads[name][1], b, 200).Body.String()
	}
	s.call(s.alice, "PUT", "/api/v1/shares/mailbox/"+inbox+"/"+bob["$user"], `{"permission":"write"}`, 204)
	for name := range reads {
		if got := look(s.alice, name); !strings.Contains(got, "Hidden Person") {
			t.Errorf("%s: alice does not see her own: %s", name, got)
		}
		if got := look(s.bob, name); strings.Contains(strings.ToLower(got), "hidden") || strings.Contains(got, `"count":3`) {
			t.Errorf("%s: bob sees more than the folder: %s", name, got)
		}
	}
	// With the whole account, they belong to it.
	s.call(s.alice, "PUT", "/api/v1/shares/account/"+alice["$account"]+"/"+bob["$user"], `{"permission":"read"}`, 204)
	if got := look(s.bob, "conversation"); !strings.Contains(got, "Hidden Person") {
		t.Errorf("whole account: %s", got)
	}
}

// TestSharedEventsOfOthers is about private events, and those with participants.
func TestSharedEventsOfOthers(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	s.shareWith(alice, bob, shares.Write)
	path := alice.fill("/api/v1/calendar/events/$event") + inZone
	change := func(etag string) string { return fmt.Sprintf(`{"etag":"%s","title":"Changed"}`, etag) }
	store := func(lines string) {
		t.Helper()
		if _, err := s.db.Exec(`UPDATE dav_objects SET data = ? WHERE id = ?`, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260302T090000Z\r\nDTEND:20260302T100000Z\r\nSUMMARY:secret\r\n"+lines+"END:VEVENT\r\nEND:VCALENDAR\r\n", alice["$event"]); err != nil {
			t.Fatal(err)
		}
	}
	etag := alice["$eventVersion"]
	none := func(what, method, body string, want int) {
		t.Helper()
		if got := s.call(s.bob, method, path, body, want).Body.String(); strings.Contains(got, "secret") {
			t.Errorf("%s: %s", what, got)
		}
	}
	store("CLASS:PRIVATE\r\n")
	none("private", "GET", "", 404)
	none("private", "PUT", change(etag), 409)
	none("private", "PUT", change("old"), 409) // the conflict would show it
	none("private", "DELETE", fmt.Sprintf(`{"etag":"%s"}`, etag), 409)
	s.call(s.alice, "GET", path, "", 200)

	store("ORGANIZER:mailto:alice@example.test\r\nATTENDEE;X-SCRINIUM-SENT=NO:mailto:x@x.test\r\n")
	if got := s.call(s.alice, "GET", path, "", 200).Body.String(); !strings.Contains(got, `"told":"nothing"`) && !strings.Contains(got, `"told":"old"`) {
		t.Errorf("alice has told nobody: %s", got)
	}
	if got := s.call(s.bob, "GET", path, "", 200).Body.String(); !strings.Contains(got, `"mine":null`) || !strings.Contains(got, `"senderId":0`) || strings.Count(got, `"told":""`) != strings.Count(got, `"told":`) {
		t.Errorf("with participants: %s", got)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		if got := s.call(s.bob, method, path, change(etag), 403).Body.String(); !strings.Contains(got, people) {
			t.Errorf("%s: %s", method, got)
		}
	}
	store("")
	invite := `,"attendees":[{"addr":"x@x.test"}]}`
	for _, c := range [][3]string{
		{"PUT", path, fmt.Sprintf(`{"etag":"%s"%s`, etag, invite)},
		{"POST", "/api/v1/calendar/events" + inZone, alice.fill(`{"calendarId":$calendar,` + times + invite)},
	} {
		if got := s.call(s.bob, c[0], c[1], c[2], 403).Body.String(); !strings.Contains(got, people) {
			t.Errorf("inviting: %s", got)
		}
	}
	// A conflict shows what others may see.
	if got := s.call(s.bob, "PUT", path, change("old"), 409).Body.String(); !strings.Contains(got, `"changed"`) || !strings.Contains(got, `"title":"secret"`) {
		t.Errorf("conflict: %s", got)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM share_log`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows for what was refused, %v", n, err)
	}
	// Nothing goes out in the name of alice.
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM outbox WHERE recipients LIKE '%x@x.test%' AND subject NOT LIKE '%secret%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d messages, %v", n, err)
	}
}

// TestSharesOfReadOnly changes the connection before and after sharing.
func TestSharesOfReadOnly(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	s.shareWith(alice, bob, shares.Write)
	received := func() string { return s.call(s.bob, "GET", "/api/v1/shared", "", 200).Body.String() }
	if got := received(); strings.Count(got, `"permission":"write"`) != 3 {
		t.Errorf("writable: %s", got)
	}
	s.everythingReadOnly(s.alice, alice, true)
	if got := received(); strings.Contains(got, `"permission":"write"`) {
		t.Errorf("read-only: %s", got)
	}
	create := alice.fill(`{"addressBookId":$book,"firstName":"x"}`)
	s.call(s.bob, "POST", "/api/v1/contacts", create, 403)
	path := alice.fill("/api/v1/shares/addressbook/$book")
	if got := decode[sharing](t, s.call(s.alice, "GET", path, "", 200)); !got.OnlyRead || len(got.Shares) != 1 || got.Shares[0].Permission != shares.Write {
		t.Errorf("the share stays as it is: %+v", got)
	}
	s.call(s.alice, "PUT", path+"/2", `{"permission":"write"}`, 403)
	s.call(s.alice, "PUT", path+"/2", `{"permission":"read"}`, 204)
	s.everythingReadOnly(s.alice, alice, false)
	s.call(s.bob, "POST", "/api/v1/contacts", create, 403) // now it is only to read
	s.call(s.alice, "PUT", path+"/2", `{"permission":"write"}`, 204)
	s.call(s.bob, "POST", "/api/v1/contacts", create, 201)
}

// TestWithWhom is about the other users, and who can be given something.
func TestWithWhom(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	if got := s.call(s.alice, "GET", "/api/v1/users", "", 200).Body.String(); strings.TrimSpace(got) != `[{"id":2,"name":"bob"},{"id":3,"name":"carol"}]` {
		t.Errorf("others: %s", got)
	}
	path := alice.fill("/api/v1/shares/calendar/$calendar/")
	for _, user := range []string{"1", "99", "0", "x"} {
		s.call(s.alice, "PUT", path+user, `{"permission":"read"}`, 404)
	}
	s.call(s.alice, "PUT", path+"2", `{"permission":"everything"}`, 400)
	s.call(s.alice, "PUT", alice.fill("/api/v1/shares/draft/$draft/2"), `{"permission":"read"}`, 404)
	s.call(s.alice, "PUT", alice.fill("/api/v1/shares/addressbook/$calendar/2"), `{"permission":"read"}`, 404)

	// Alice is an administrator, but that says nothing about what others share.
	s.call(s.alice, "PUT", bob.fill("/api/v1/shares/calendar/$calendar/3"), `{"permission":"read"}`, 404)
	s.call(s.alice, "DELETE", "/api/v1/shares/account/999/2", "", 403)

	ofBob, cancel := s.opts.Events.Subscribe(2)
	defer cancel()
	s.call(s.alice, "PUT", path+"2", `{"permission":"read"}`, 204)
	if e := <-ofBob; e.Type != "shares.changed" {
		t.Errorf("bob got %+v", e)
	}
	s.call(s.alice, "PUT", "/api/v1/admin/users/2/locked", `{"locked":true}`, 204)
	if got := s.call(s.alice, "GET", "/api/v1/users", "", 200).Body.String(); strings.Contains(got, "bob") {
		t.Errorf("a locked user is offered: %s", got)
	}
	s.call(s.alice, "PUT", alice.fill("/api/v1/shares/addressbook/$book/2"), `{"permission":"read"}`, 404)
	if got := decode[sharing](t, s.call(s.alice, "GET", strings.TrimSuffix(path, "/"), "", 200)); len(got.Shares) != 1 || !got.Shares[0].Locked {
		t.Errorf("a locked user keeps the share: %+v", got)
	}
}

// TestMarkSharedFolder marks a folder of someone else as read: for oneself, or for everyone.
func TestMarkSharedFolder(t *testing.T) {
	t.Parallel()
	message := func(n int) string {
		return fmt.Sprintf("From: anna@x.test\nTo: alice@example.test\nSubject: m%d\nMessage-ID: <%d@x.test>\n\nHello", n, n)
	}
	s, ids := sharedAccount(t, message(1), message(2))
	path := s.shareInbox(shares.Mailbox, shares.Read)
	box := fmt.Sprint("/api/v1/mailboxes/", s.inbox()[0].MailboxID)
	mark := func() folderMarked {
		t.Helper()
		return decode[folderMarked](t, s.call(s.bob, "POST", box+"/seen", `{"uidValidity":0,"uidNext":0}`, 200))
	}
	unmark := func(m folderMarked) {
		t.Helper()
		body, err := json.Marshal(folderUnmark{UIDValidity: m.UIDValidity, UIDs: m.UIDs})
		if err != nil {
			t.Fatal(err)
		}
		s.call(s.bob, "POST", box+"/unseen", string(body), 204)
	}
	unread := func(cookie *http.Cookie) int {
		t.Helper()
		return s.folders(cookie)["INBOX"].Unread
	}
	m := mark()
	if len(m.UIDs) != 2 || m.Left != 0 || unread(s.bob) != 0 || unread(s.alice) != 2 || s.seen(ids[0]) {
		t.Errorf("%+v, unread: %d for bob, %d for alice", m, unread(s.bob), unread(s.alice))
	}
	if again := mark(); len(again.UIDs) != 0 {
		t.Errorf("again: %+v", again)
	}
	unmark(m)
	if unread(s.bob) != 2 {
		t.Errorf("taken back: %d are unread", unread(s.bob))
	}

	s.shareInbox(shares.Mailbox, shares.Write)
	m = mark()
	if len(m.UIDs) != 2 || unread(s.alice) != 0 {
		t.Errorf("for everyone: %+v, %d unread for alice", m, unread(s.alice))
	}
	unmark(m)
	if unread(s.alice) != 2 {
		t.Errorf("taken back: %d unread for alice", unread(s.alice))
	}
	log := decode[sharing](t, s.call(s.alice, "GET", path, "", 200)).Log
	if len(log) != 2 || log[0].Action != shares.Unseen || log[1].Action != shares.Seen || log[1].Count != 2 || log[1].Who != "bob" {
		t.Errorf("log = %+v", log)
	}
	for _, body := range []string{`{"uidValidity":1,"uids":[]}`, `{"uidValidity":1,"uids":[0]}`, `{"uidValidity":-1,"uids":[1]}`, `{"uidValidity":1,"uids":[4294967296]}`} {
		s.call(s.bob, "POST", box+"/unseen", body, 400)
	}
	s.call(s.bob, "POST", box+"/seen", `{"uidValidity":1,"uidNext":4294967296}`, 400)
}
