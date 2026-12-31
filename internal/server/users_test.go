package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/auth/authtest"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/db"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

const (
	anotherPassword = "another long password"
	publicURL       = "https://example.com"
)

// newUserServer has alice, who is an administrator, and bob, who is not. Alice has
// confirmed who she is.
func newUserServer(t *testing.T) *accountServer {
	t.Helper()
	s := newAccountServer(t, testBox(t))
	s.opts.PublicURL = publicURL
	s.withCalendar(testBox(t), "")
	s.confirm(s.alice)
	return s
}

func user(id int64, more string) string { return fmt.Sprint(adminPath, "users/", id, more) }

// hasCode checks the reason in an answer.
func hasCode(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
		t.Errorf("answer %d %s, want %s", rec.Code, rec.Body, code)
	}
}

func (s *accountServer) users() map[string]auth.UserEntry {
	s.t.Helper()
	all := map[string]auth.UserEntry{}
	for _, u := range decode[userList](s.t, s.call(s.alice, "GET", adminPath+"users", "", 200)).Users {
		all[u.Name] = u
	}
	return all
}

// confirmedLongAgo is what the time does.
func (s *accountServer) confirmedLongAgo() {
	s.t.Helper()
	if _, err := s.db.Exec(`UPDATE sessions SET confirmed_at = ? WHERE confirmed_at <> ''`, db.Timestamp(time.Now().Add(-5*time.Minute-time.Second))); err != nil {
		s.t.Fatal(err)
	}
}

func tokenOf(t *testing.T, i *userInvitation) string {
	t.Helper()
	if i == nil {
		t.Fatal("no invitation")
	}
	token, ok := strings.CutPrefix(i.Link, publicURL+"/invite#")
	if !ok || len(token) < 40 {
		t.Fatalf("link = %s", i.Link)
	}
	return token
}

// TestAdminRoutesNeedAnAdministrator asks each route of the table, and some that
// nobody has thought about.
func TestAdminRoutesNeedAnAdministrator(t *testing.T) {
	t.Parallel()
	s := newUserServer(t)
	srv := newServer(s.opts)
	answer := func(w http.ResponseWriter, _ *http.Request, _ none) { w.Write([]byte("open")) } //nolint:errcheck
	table := srv.routes()
	n := len(table)
	table = append(table, route{"GET /api/v1/admin/new", users, raw(answer)}, route{"GET /api/v1/admin/worse", anyone, raw(answer)}, route{"/api/v1/admin/all/", anyone, raw(answer)})
	h := limitBodyTime(checkOrigin(withExchange(srv.mux(table))))
	before, asked := dump(t, s.db), 0
	for i, rt := range table {
		method, path, ok := strings.Cut(rt.pattern, " ")
		if !ok {
			method, path = "GET", rt.pattern
		}
		if !strings.HasPrefix(path, adminPath) {
			continue
		}
		asked++
		path = pathParameter.ReplaceAllString(path, "1")
		if rec := do(h, method, path, "{}", nil); rec.Code != 401 {
			t.Errorf("%s without a session: %d", rt.pattern, rec.Code)
		}
		rec := do(h, method, path, "{}", s.bob)
		if rec.Code != 403 {
			t.Errorf("%s as bob: %d %s", rt.pattern, rec.Code, rec.Body)
		}
		hasCode(t, rec, "onlyAdministrators")
		if i >= n {
			if rec := do(h, method, path, "", s.alice); rec.Body.String() != "open" {
				t.Errorf("%s as alice: %d %s", rt.pattern, rec.Code, rec.Body)
			}
		}
	}
	if after := dump(t, s.db); asked < 10 || after != before {
		t.Errorf("%d routes, changed:\n%s", asked, difference(before, after))
	}
}

func TestUsersAPI(t *testing.T) {
	t.Parallel()
	s := newUserServer(t)
	if u := s.users(); len(u) != 2 || !u["alice"].Admin || !u["alice"].LastAdmin || u["alice"].LastSeenAt == "" || u["bob"].Admin || u["bob"].Locked || u["bob"].InvitedUntil != "" {
		t.Errorf("users = %+v", u)
	}
	if me := decode[auth.User](t, s.call(s.bob, "GET", "/api/v1/auth/me", "", 200)); me.Admin {
		t.Errorf("bob = %+v", me)
	}

	created := decode[createdUser](t, s.call(s.alice, "POST", adminPath+"users", `{"name":"carol","password":"correct horse battery"}`, 201))
	if created.ID != 3 || created.Invitation != nil {
		t.Errorf("created %+v", created)
	}
	carol := s.login("carol")
	for body, want := range map[string]struct {
		status int
		code   string
	}{
		`{"name":"Carol"}`:                                 {409, "userExists"},
		`{"name":"c d"}`:                                   {400, "badUserName"},
		`{"name":"dave","password":"x"}`:                   {400, "passwordTooShort"},
		`{"name":"dave","password":""}`:                    {400, "passwordTooShort"}, // not an invitation by mistake
		`{"name":"dave","password":null`:                   {400, "badRequest"},
		`{"name":"","password":"` + anotherPassword + `"}`: {400, "badUserName"},
	} {
		hasCode(t, s.call(s.alice, "POST", adminPath+"users", body, want.status), want.code)
	}

	s.call(s.alice, "PUT", user(3, "/admin"), `{"admin":true}`, 204)
	s.call(carol, "GET", adminPath+"users", "", 200)
	if u := s.users(); u["alice"].LastAdmin || !u["carol"].Admin {
		t.Errorf("users = %+v", u)
	}
	s.call(s.alice, "PUT", user(3, "/admin"), `{"admin":false}`, 204)
	s.call(carol, "GET", adminPath+"users", "", 403)

	for path, method := range map[string]string{"": "DELETE", "/invitation": "POST", "/password": "POST", "/locked": "PUT", "/admin": "PUT"} {
		hasCode(t, s.call(s.alice, method, user(99, path), `{}`, 404), "noSuchUser")
	}
	for _, c := range []struct{ method, path, body string }{{"DELETE", "", ""}, {"POST", "/password", `{}`}, {"PUT", "/locked", `{"locked":true}`}, {"PUT", "/admin", `{"admin":false}`}} {
		hasCode(t, s.call(s.alice, c.method, user(1, c.path), c.body, 409), "lastAdministrator")
	}
	s.call(s.alice, "GET", "/api/v1/auth/me", "", 200)
}

// TestAdministratorsConfirmAgain is about what would let someone else in for good, or
// cannot be taken back.
func TestAdministratorsConfirmAgain(t *testing.T) {
	t.Parallel()
	s := newUserServer(t)
	need := []struct {
		method, path, body string
		status             int
	}{
		{"POST", adminPath + "users", `{"name":"carol","admin":true}`, 201},
		{"PUT", user(2, "/admin"), `{"admin":true}`, 204},
		{"POST", user(2, "/invitation"), "", 201},
		{"POST", user(2, "/password"), `{"password":"` + anotherPassword + `"}`, 200},
		{"POST", user(2, "/password"), `{}`, 200},
		{"DELETE", user(2, ""), "", 200},
	}
	for _, when := range []string{"never", "long ago"} {
		if when == "never" {
			s.alice = s.login("alice")
		} else {
			s.confirm(s.alice)
			s.confirmedLongAgo()
		}
		before := dump(t, s.db)
		for _, c := range need {
			// Another code than for someone who is no administrator.
			hasCode(t, s.call(s.alice, c.method, c.path, c.body, 403), "confirmFirst")
		}
		if after := dump(t, s.db); after != before {
			t.Errorf("confirmed %s:\n%s", when, difference(before, after))
		}
		// The rest does not need it.
		s.call(s.alice, "PUT", user(2, "/locked"), `{"locked":true}`, 204)
		s.call(s.alice, "PUT", user(2, "/locked"), `{"locked":false}`, 204)
		s.call(s.alice, "PUT", user(2, "/admin"), `{"admin":false}`, 204)
	}
	s.call(s.alice, "POST", adminPath+"users", `{"name":"dave"}`, 201)

	s.call(s.alice, "POST", "/api/v1/auth/confirm", `{"password":"wrong"}`, 400)
	s.call(s.alice, "DELETE", user(2, ""), "", 403)
	s.confirm(s.alice)
	for _, c := range need { // one is enough for all of them
		s.call(s.alice, c.method, c.path, c.body, c.status)
	}
}

// Two administrators take it from each other at the same time.
func TestTwoAdministratorsAtOnce(t *testing.T) {
	t.Parallel()
	s := newUserServer(t)
	for round, c := range []struct{ method, path, body string }{
		{"PUT", "/admin", `{"admin":false}`}, {"PUT", "/locked", `{"locked":true}`}, {"DELETE", "", ""}, {"POST", "/password", `{}`},
	} {
		var cookies [2]*http.Cookie
		var ids [2]int64
		for i := range ids {
			name := fmt.Sprintf("user%d.%d", round, i)
			authtest.AddUser(t, s.db, name)
			cookies[i] = s.login(name)
			ids[i] = decode[auth.User](t, s.call(cookies[i], "GET", "/api/v1/auth/me", "", 200)).ID
			s.confirm(cookies[i])
		}
		if _, err := s.db.Exec(`UPDATE users SET admin = id IN (?, ?)`, ids[0], ids[1]); err != nil {
			t.Fatal(err)
		}
		var answers [2]*httptest.ResponseRecorder
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := range answers {
			wg.Go(func() {
				<-start
				answers[i] = do(s.h, c.method, user(ids[1-i], c.path), c.body, cookies[i])
			})
		}
		close(start)
		wg.Wait()
		slices.SortFunc(answers[:], func(a, b *httptest.ResponseRecorder) int { return a.Code - b.Code })
		// The second one may already be no administrator, or not logged in any more.
		if answers[0].Code >= 300 || !slices.Contains([]int{401, 403, 409}, answers[1].Code) {
			t.Errorf("%s %s: %d %s and %d %s", c.method, c.path, answers[0].Code, answers[0].Body, answers[1].Code, answers[1].Body)
		}
		var left int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM working_admins`).Scan(&left); err != nil || left != 1 {
			t.Errorf("%s %s: %d administrators are left, %v", c.method, c.path, left, err)
		}
	}
}

func TestInvitationsToScrinium(t *testing.T) {
	log := &logBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	s := newUserServer(t)
	var tokens []string
	invited := func(i *userInvitation) string {
		t.Helper()
		if at, err := time.Parse(time.RFC3339, i.ExpiresAt); err != nil || time.Until(at) < 6*24*time.Hour || time.Until(at) > 7*24*time.Hour {
			t.Errorf("ends at %s, %v", i.ExpiresAt, err)
		}
		tokens = append(tokens, tokenOf(t, i))
		return tokens[len(tokens)-1]
	}
	body := func(token, password string) string { return inBody(chosenPassword{token, password}) }

	created := decode[createdUser](t, s.call(s.alice, "POST", adminPath+"users", `{"name":"carol"}`, 201))
	first := invited(created.Invitation)
	if u := s.users()["carol"]; u.InvitedUntil != created.Invitation.ExpiresAt || u.LastSeenAt != "" {
		t.Errorf("carol = %+v", u)
	}
	again := decode[userInvitation](t, s.call(s.alice, "POST", user(created.ID, "/invitation"), "", 201))
	second := invited(&again)
	for _, path := range []string{"/api/v1/invite", "/api/v1/invite/name"} {
		hasCode(t, s.call(nil, "POST", path, body(first, anotherPassword), 404), "inviteOver")
	}
	if got := decode[invitedUser](t, s.call(nil, "POST", "/api/v1/invite/name", body(second, ""), 200)).Name; got != "carol" {
		t.Errorf("for %s", got)
	}
	hasCode(t, s.call(nil, "POST", "/api/v1/invite", body(second, "short"), 400), "passwordTooShort")
	rec := s.call(nil, "POST", "/api/v1/invite", body(second, anotherPassword), 200)
	if u := decode[loginAnswer](t, rec).User; u == nil || u.Name != "carol" || u.Admin {
		t.Errorf("logged in as %s", rec.Body)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatalf("cookies = %v", cookies)
	}
	carol := cookies[0]
	s.call(carol, "POST", "/api/v1/auth/passkeys/options", "", 200) // without asking for the password
	hasCode(t, s.call(nil, "POST", "/api/v1/invite", body(second, anotherPassword), 404), "inviteOver")

	// A reset with an invitation logs out at once.
	reset := decode[passwordResetDone](t, s.call(s.alice, "POST", user(created.ID, "/password"), `{"removePasskeys":true}`, 200))
	s.call(carol, "GET", "/api/v1/auth/me", "", 401)
	third := invited(reset.Invitation)
	hasCode(t, s.call(nil, "POST", "/api/v1/auth/login", `{"name":"carol","password":"`+anotherPassword+`"}`, 401), "wrongLogin")
	s.call(s.alice, "PUT", user(created.ID, "/locked"), `{"locked":true}`, 204)
	hasCode(t, s.call(nil, "POST", "/api/v1/invite", body(third, anotherPassword), 403), "userLocked")
	s.call(s.alice, "DELETE", user(created.ID, ""), "", 200)
	hasCode(t, s.call(nil, "POST", "/api/v1/invite", body(third, anotherPassword), 404), "inviteOver")

	// Five failures until now from this address, one of them at the login.
	fourth := decode[userInvitation](t, s.call(s.alice, "POST", user(2, "/invitation"), "", 201))
	rec = s.call(nil, "POST", "/api/v1/invite", body(invited(&fourth), anotherPassword), 429)
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	s.call(nil, "POST", "/api/v1/auth/login", goodLogin, 429)

	text := log.String()
	if !strings.Contains(text, "failed invitation") || !strings.Contains(text, "/api/v1/invite") {
		t.Errorf("the log has nothing: %s", text)
	}
	for _, secret := range append(tokens, anotherPassword) {
		if strings.Contains(text, secret) {
			t.Errorf("%s is in the log", secret)
		}
	}
	if len(tokens) != 4 {
		t.Errorf("%d tokens", len(tokens))
	}
}

func TestNoInvitationsWithoutAnAddress(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.confirm(s.alice)
	list := decode[userList](t, s.call(s.alice, "GET", adminPath+"users", "", 200))
	if len(list.NoInvitations) != 1 || list.NoInvitations[0].Code != "invitationsNeedAddress" {
		t.Errorf("list = %+v", list)
	}
	before := dump(t, s.db)
	hasCode(t, s.call(s.alice, "POST", adminPath+"users", `{"name":"carol"}`, 409), "invitationsNeedAddress")
	hasCode(t, s.call(s.alice, "POST", user(2, "/invitation"), "", 409), "invitationsNeedAddress")
	hasCode(t, s.call(s.alice, "POST", user(2, "/password"), `{}`, 409), "invitationsNeedAddress")
	if after := dump(t, s.db); after != before {
		t.Error(difference(before, after))
	}
	s.call(s.alice, "POST", user(2, "/password"), `{"password":"`+anotherPassword+`"}`, 200)
}

func TestLockingAPI(t *testing.T) {
	t.Parallel()
	s := newUserServer(t)
	srv := httptest.NewServer(s.h)
	t.Cleanup(srv.Close)
	s.call(s.bob, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/bob"), 204)
	atBobs, atAlices := openPage(t, srv.URL, s.bob), openPage(t, srv.URL, s.alice)
	if got := atBobs() + " " + atAlices(); got != "connected connected" {
		t.Fatal(got)
	}
	s.call(s.alice, "PUT", user(2, "/locked"), `{"locked":true}`, 204)
	if got := atBobs() + " " + atBobs(); got != "session.ended end" {
		t.Errorf("bob's page gets %q", got)
	}
	s.call(s.bob, "GET", "/api/v1/auth/me", "", 401)
	var devices int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM push_devices`).Scan(&devices); err != nil || devices != 0 {
		t.Errorf("%d devices get notifications, %v", devices, err)
	}
	wrong := s.call(nil, "POST", "/api/v1/auth/login", `{"name":"bob","password":"wrong"}`, 401)
	unknown := s.call(nil, "POST", "/api/v1/auth/login", `{"name":"nobody","password":"wrong"}`, 401)
	if wrong.Body.String() != unknown.Body.String() {
		t.Errorf("%s differs from %s", wrong.Body, unknown.Body)
	}
	rec := s.call(nil, "POST", "/api/v1/auth/login", strings.Replace(goodLogin, "alice", "bob", 1), 403)
	hasCode(t, rec, "userLocked")
	if len(rec.Result().Cookies()) != 0 {
		t.Error("it sets a cookie")
	}
	s.call(s.alice, "PUT", user(2, "/locked"), `{"locked":false}`, 204)
	s.login("bob")
}

func TestChangePasswordAPI(t *testing.T) {
	t.Parallel()
	s := newUserServer(t)
	srv := httptest.NewServer(s.h)
	t.Cleanup(srv.Close)
	phone := s.login("bob")
	for _, who := range []*http.Cookie{s.bob, phone} {
		s.call(who, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/"+who.Value), 204)
	}
	here, onPhone := openPage(t, srv.URL, s.bob), openPage(t, srv.URL, phone)
	if got := here() + " " + onPhone(); got != "connected connected" {
		t.Fatal(got)
	}
	change := func(old, next string) string { return inBody(passwordChange{old, next}) }
	hasCode(t, s.call(s.bob, "POST", "/api/v1/password", change("wrong", anotherPassword), 400), "wrongPassword") // not 401, the login is fine
	hasCode(t, s.call(s.bob, "POST", "/api/v1/password", change("correct horse battery", "short"), 400), "passwordTooShort")
	s.call(phone, "GET", "/api/v1/auth/me", "", 200)
	s.call(s.bob, "POST", "/api/v1/password", change("correct horse battery", anotherPassword), 204)
	if got := onPhone() + " " + onPhone() + " " + here(); got != "session.ended end logins.changed" {
		t.Errorf("the pages get %q", got)
	}
	s.call(phone, "GET", "/api/v1/auth/me", "", 401)
	list := decode[notificationSettings](t, s.call(s.bob, "GET", "/api/v1/notifications", "", 200))
	if len(list.Devices) != 1 || !list.Devices[0].Current {
		t.Errorf("devices = %+v", list.Devices)
	}
	s.call(nil, "POST", "/api/v1/auth/login", `{"name":"bob","password":"`+anotherPassword+`"}`, 200)
	s.call(s.alice, "GET", "/api/v1/auth/me", "", 200)
}

// TestDeletingAUserAPI is about what is in memory. For the database, see
// TestDeletingAUserLeavesNothing in package auth.
func TestDeletingAUserAPI(t *testing.T) {
	t.Parallel()
	s, _, bob := newRouteServer(t)
	account := decode[struct{ ID int64 }](t, s.call(s.bob, "POST", "/api/v1/accounts",
		strings.NewReplacer("IMAP.example.test ", "127.0.0.1", "993", "1", "alice@", "bob@").Replace(newAccount), 201)).ID
	if err := s.opts.Sync.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.opts.Sync.Close)
	for deadline := time.Now().Add(10 * time.Second); s.opts.Sync.Status(account).State != mailsync.Retrying; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("status = %+v", s.opts.Sync.Status(account))
		}
	}
	srv := httptest.NewServer(s.h)
	t.Cleanup(srv.Close)
	page := openPage(t, srv.URL, s.bob)
	if got := page(); got != "connected" {
		t.Fatal(got)
	}

	s.confirm(s.alice)
	hasCode(t, s.call(s.alice, "DELETE", user(2, ""), "", 200), "userDeleted")
	for got := page(); got != "session.ended"; got = page() { // after what the sync had to say
		if got == "end" || got == "nothing" {
			t.Fatalf("bob's page gets %q", got)
		}
	}
	if got := page(); got != "end" {
		t.Errorf("then it gets %q", got)
	}
	s.call(s.bob, "GET", "/api/v1/auth/me", "", 401)
	s.call(nil, "POST", "/api/v1/auth/login", strings.Replace(goodLogin, "alice", "bob", 1), 401)
	if st := s.opts.Sync.Status(account); st.State != mailsync.Syncing || st.LastError != nil {
		t.Errorf("the sync is still known: %+v", st)
	}
	if len(s.opts.DAVSync.Statuses(2, calendar.Kind)) != 0 {
		t.Error("the calendar is still synced")
	}
	if _, ok := s.opts.Transfer.Owner(bob["$import"]); ok {
		t.Error("the import is still there")
	}
	if u := s.users(); len(u) != 2 {
		t.Errorf("users = %+v", u)
	}
	// Alice has lost nothing.
	s.call(s.alice, "GET", "/api/v1/auth/me", "", 200)
	if len(s.opts.DAVSync.Statuses(1, calendar.Kind)) != 1 || s.opts.Transfer.Current(1) == nil {
		t.Error("alice's calendar or import is gone")
	}
	hasCode(t, s.call(s.alice, "DELETE", user(2, ""), "", 404), "noSuchUser")

	// What administrators see is what they need, and nothing of what users have.
	var raw struct{ Users []map[string]any }
	if err := json.Unmarshal(s.call(s.alice, "GET", adminPath+"users", "", 200).Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for name := range raw.Users[0] {
		if !slices.Contains([]string{"id", "name", "admin", "locked", "lastSeenAt", "invitedUntil", "lastAdmin", "secondFactor"}, name) {
			t.Errorf("administrators see %s", name)
		}
	}
}
