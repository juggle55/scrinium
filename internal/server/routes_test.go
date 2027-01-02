package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
	"github.com/juggle55/scrinium/internal/transfer"
	"github.com/juggle55/scrinium/internal/webauthn"
	"github.com/juggle55/scrinium/internal/webauthn/webauthntest"
)

// routeCall is a request with ids of someone else.
type routeCall struct {
	// path and body have $names for the ids, see things. Those with $own belong to
	// whoever asks.
	path, body string
	// code is what the user reads. It also shows that the request got as far as
	// the check, instead of failing because of a mistake in this table.
	code string
	// status is 404, unless this says otherwise. See exceptions.
	status int
	// writes is set if the request changes something.
	writes bool
}

const (
	inZone = "?timeZone=UTC"
	times  = `"title":"x","times":{"allDay":false,"start":"2026-03-02T09:00","end":"2026-03-02T10:00","timeZone":"UTC"}`

	// Exceptions from 404. Each of them is how the route answers for an id that
	// does not exist, which the test compares:
	//
	// An event or a contact may have been deleted elsewhere while its form was
	// open. The user then decides whether to create it again.
	deletedElsewhere = http.StatusConflict
	// Turning something off that is not there has worked.
	nothingToDo = http.StatusNoContent
	// An import ends by itself after an hour.
	importOver = http.StatusBadRequest
	// Each message of a request has its own result.
	oneByOne = http.StatusOK
	// Before anything is known about an id.
	noAdministrator = http.StatusForbidden
)

// inAMonth is a time that can be chosen.
var inAMonth = time.Now().AddDate(0, 1, 0).UTC().Format(time.RFC3339)

// routes has every route of the API. Those without calls take no id. A route
// that takes one needs a call for each place where an id can be.
var routes = map[string][]routeCall{
	"POST /api/v1/auth/login":  nil,
	"GET /api/v1/auth/me":      nil,
	"POST /api/v1/auth/logout": nil,
	"GET /api/v1/status":       nil,

	"POST /api/v1/auth/login/code":            nil, // the ticket says who it is
	"GET /api/v1/auth/second-factor":          nil,
	"POST /api/v1/auth/second-factor":         nil,
	"DELETE /api/v1/auth/second-factor":       nil,
	"POST /api/v1/auth/second-factor/options": nil,
	"POST /api/v1/auth/second-factor/codes":   nil,

	"POST /api/v1/auth/passkey":          nil, // the passkey says who it is
	"POST /api/v1/auth/passkey/options":  nil,
	"POST /api/v1/auth/confirm":          nil,
	"POST /api/v1/auth/confirm/options":  nil,
	"GET /api/v1/auth/passkeys":          nil,
	"POST /api/v1/auth/passkeys":         nil,
	"POST /api/v1/auth/passkeys/options": nil,
	"PATCH /api/v1/auth/passkeys/{id}":   {{path: "/api/v1/auth/passkeys/$passkey", body: `{"name":"x"}`, code: "noSuchPasskey", writes: true}},
	"DELETE /api/v1/auth/passkeys/{id}":  {{path: "/api/v1/auth/passkeys/$passkey", code: "noSuchPasskey", writes: true}},
	"GET /api/v1/auth/sessions":          nil,
	"DELETE /api/v1/auth/sessions":       nil,
	"DELETE /api/v1/auth/sessions/{id}":  {{path: "/api/v1/auth/sessions/$login", code: "noSuchLogin", writes: true}},

	"POST /api/v1/password":    nil,
	"POST /api/v1/setup":       nil, // there is nobody yet, see TestSetup
	"POST /api/v1/invite":      nil, // the token says who it is
	"POST /api/v1/invite/name": nil,

	// The ids are those of users. What administrators do with them is in users_test.go.
	"GET /api/v1/admin/users":                  nil,
	"GET /api/v1/admin/backups":                nil,
	"POST /api/v1/admin/users":                 nil,
	"DELETE /api/v1/admin/users/{id}":          {{path: "/api/v1/admin/users/$user", code: "onlyAdministrators", status: noAdministrator, writes: true}},
	"POST /api/v1/admin/users/{id}/invitation": {{path: "/api/v1/admin/users/$user/invitation", code: "onlyAdministrators", status: noAdministrator, writes: true}},
	"POST /api/v1/admin/users/{id}/password":   {{path: "/api/v1/admin/users/$user/password", body: `{}`, code: "onlyAdministrators", status: noAdministrator, writes: true}},
	"PUT /api/v1/admin/users/{id}/locked":      {{path: "/api/v1/admin/users/$user/locked", body: `{"locked":true}`, code: "onlyAdministrators", status: noAdministrator, writes: true}},
	"PUT /api/v1/admin/users/{id}/admin":       {{path: "/api/v1/admin/users/$user/admin", body: `{"admin":false}`, code: "onlyAdministrators", status: noAdministrator, writes: true}},

	// What is shared with whom is in shares_test.go.
	"GET /api/v1/users": nil,
	"GET /api/v1/shares/{kind}/{id}": {
		{path: "/api/v1/shares/account/$account", code: "noAccount"},
		{path: "/api/v1/shares/mailbox/$mailbox", code: "noFolder"},
		{path: "/api/v1/shares/calendar/$calendar", code: "noCalendar"},
		{path: "/api/v1/shares/addressbook/$book", code: "noCalendar"},
	},
	"PUT /api/v1/shares/{kind}/{id}/{user}": {
		{path: "/api/v1/shares/account/$account/$ownUser", body: `{"permission":"write"}`, code: "noAccount", writes: true},
		{path: "/api/v1/shares/mailbox/$mailbox/$ownUser", body: `{"permission":"write"}`, code: "noFolder", writes: true},
		{path: "/api/v1/shares/calendar/$calendar/$ownUser", body: `{"permission":"write"}`, code: "noCalendar", writes: true},
		{path: "/api/v1/shares/addressbook/$book/$ownUser", body: `{"permission":"write"}`, code: "noCalendar", writes: true},
	},
	"DELETE /api/v1/shares/{kind}/{id}/{user}": {{path: "/api/v1/shares/mailbox/$mailbox/$ownUser", code: "noFolder", writes: true}},
	"GET /api/v1/shares/ended":                 nil,
	"DELETE /api/v1/shares/ended/{id}":         {{path: "/api/v1/shares/ended/$ended", code: "noShare", writes: true}},
	"GET /api/v1/shared":                       nil,
	"PATCH /api/v1/shared/{id}":                {{path: "/api/v1/shared/$received", body: `{"hidden":true}`, code: "noShare", writes: true}},

	"GET /api/v1/accounts":  nil,
	"POST /api/v1/accounts": nil,
	"POST /api/v1/accounts/test": {
		{path: "/api/v1/accounts/test", body: `{"accountId":$account,"mail":{"email":"alice@example.test","username":"alice","imapHost":"imap.example.test","imapPort":993,"imapSecurity":"tls",
			"smtpHost":"smtp.example.test","smtpPort":587,"smtpSecurity":"starttls"}}`, code: "noAccount", writes: true}, // it uses the password
		{path: "/api/v1/accounts/test", body: `{"accountId":$davAccount,"dav":{"builtin":true,"username":"alice"}}`, code: "noAccount", writes: true},
	},
	"POST /api/v1/accounts/calendar-server": nil, // asks strangers, and nobody here
	"POST /api/v1/accounts/mail-server":     nil,
	"POST /api/v1/accounts/refresh":         nil, // all of the user
	"PATCH /api/v1/accounts/{id}":           {{path: "/api/v1/accounts/$account", body: `{"name":"x"}`, code: "noAccount", writes: true}},
	"DELETE /api/v1/accounts/{id}":          {{path: "/api/v1/accounts/$account", code: "noAccount", writes: true}},
	"PUT /api/v1/accounts/order": {
		{path: "/api/v1/accounts/order", body: `{"ids":[$account]}`, code: "noAccount", writes: true},
		{path: "/api/v1/accounts/order", body: `{"ids":[$ownAccount,$account]}`, code: "noAccount", writes: true},
	},
	"PUT /api/v1/accounts/{id}/pace":    {{path: "/api/v1/accounts/$account/pace", body: `{"syncFoldersMinutes":15}`, code: "noAccount", writes: true}},
	"GET /api/v1/accounts/{id}/picture": {{path: "/api/v1/accounts/$account/picture", code: "noAccount"}},
	"GET /api/v1/accounts/{id}/status": {
		{path: "/api/v1/accounts/$account/status", code: "noAccount"},
	},
	"PUT /api/v1/accounts/{id}/archive": {
		{path: "/api/v1/accounts/$account/archive", body: `{}`, code: "noAccount", writes: true},
		{path: "/api/v1/accounts/$account/archive", body: `{"mailboxId":$mailbox}`, code: "noAccount", writes: true},
		{path: "/api/v1/accounts/$ownAccount/archive", body: `{"mailboxId":$mailbox}`, code: "noFolder", writes: true},
	},
	"GET /api/v1/accounts/{id}/rules":       {{path: "/api/v1/accounts/$account/rules", code: "noAccount"}},
	"PUT /api/v1/accounts/{id}/rules":       {{path: "/api/v1/accounts/$account/rules", body: `{"version":"","rules":[],"reply":{}}`, code: "noAccount", writes: true}},
	"GET /api/v1/accounts/{id}/auth-server": {{path: "/api/v1/accounts/$account/auth-server", code: "noAccount"}},
	"PUT /api/v1/accounts/{id}/auth-server": {{path: "/api/v1/accounts/$account/auth-server", body: `{"server":""}`, code: "noAccount", writes: true}},
	"POST /api/v1/accounts/{id}/senders":    {{path: "/api/v1/accounts/$account/senders", body: `{"address":"x@x.test"}`, code: "noAccount", writes: true}},
	"PATCH /api/v1/accounts/{id}/senders/{sender}": {
		{path: "/api/v1/accounts/$account/senders/$sender", body: `{"name":"x"}`, code: "noAccount", writes: true},
		{path: "/api/v1/accounts/$ownAccount/senders/$sender", body: `{"name":"x"}`, code: "noSuchSender", writes: true},
	},
	"DELETE /api/v1/accounts/{id}/senders/{sender}": {
		{path: "/api/v1/accounts/$account/senders/$sender", code: "noAccount", writes: true},
		{path: "/api/v1/accounts/$ownAccount/senders/$sender", code: "noSuchSender", writes: true},
	},
	"GET /api/v1/oauth/providers":         nil,
	"POST /api/v1/oauth/{provider}/start": {{path: "/api/v1/oauth/$provider/start", body: `{"accountId":$account}`, code: "noAccount", writes: true}},
	"GET /api/v1/oauth/result":            nil,
	"POST /api/v1/oauth/code":             nil, // only the session that started
	"GET /api/v1/oauth/callback":          nil, // the state in it only counts for the session that started

	"GET /api/v1/mailboxes": nil,
	"POST /api/v1/accounts/{id}/mailboxes": {
		{path: "/api/v1/accounts/$account/mailboxes", body: `{"name":"x"}`, code: "noAccount", writes: true},
		{path: "/api/v1/accounts/$ownAccount/mailboxes", body: `{"name":"x","parentId":$mailbox}`, code: "noFolder", writes: true},
	},
	"PATCH /api/v1/mailboxes/{id}": {
		{path: "/api/v1/mailboxes/$mailbox", body: `{"name":"x"}`, code: "noFolder", writes: true},
		{path: "/api/v1/mailboxes/$ownMailbox", body: `{"name":"x","parentId":$mailbox}`, code: "noFolder", writes: true},
	},
	"DELETE /api/v1/mailboxes/{id}": {
		{path: "/api/v1/mailboxes/$mailbox", code: "noFolder", writes: true},
		{path: "/api/v1/mailboxes/$mailbox?withMessages=1", code: "noFolder", writes: true},
	},
	"GET /api/v1/mailboxes/{id}/contents": {{path: "/api/v1/mailboxes/$mailbox/contents", code: "noFolder"}},
	"POST /api/v1/mailboxes/{id}/empty":   {{path: "/api/v1/mailboxes/$mailbox/empty", body: `{"uidValidity":1,"uidNext":9}`, code: "noFolder", writes: true}},
	"POST /api/v1/mailboxes/{id}/seen":    {{path: "/api/v1/mailboxes/$mailbox/seen", body: `{"uidValidity":0,"uidNext":0}`, code: "noFolder", writes: true}},
	"POST /api/v1/mailboxes/{id}/unseen":  {{path: "/api/v1/mailboxes/$mailbox/unseen", body: `{"uidValidity":1,"uids":[1]}`, code: "noFolder", writes: true}},
	"GET /api/v1/messages":                {{path: "/api/v1/messages?mailbox=$mailbox", code: "noFolder"}},
	"GET /api/v1/messages/find":           nil, // only one's own, see TestFindMessage
	"GET /api/v1/messages/{id}": {
		{path: "/api/v1/messages/$message", code: "noMessage"},
	},
	"POST /api/v1/messages/{id}/opened":      {{path: "/api/v1/messages/$message/opened", code: "noMessage", writes: true}},
	"GET /api/v1/messages/{id}/conversation": {{path: "/api/v1/messages/$message/conversation", code: "noMessage"}},
	"GET /api/v1/messages/{id}/source":       {{path: "/api/v1/messages/$message/source", code: "noMessage"}},
	"GET /api/v1/messages/{id}/invitation":   {{path: "/api/v1/messages/$message/invitation" + inZone, code: "noMessage"}},
	"POST /api/v1/messages/{id}/invitation":  {{path: "/api/v1/messages/$message/invitation" + inZone, body: `{"decision":"accepted","calendarId":$ownCalendar}`, code: "noMessage", writes: true}},
	"POST /api/v1/messages/{id}/unsubscribe": {{path: "/api/v1/messages/$message/unsubscribe", body: `{"way":"oneClick"}`, code: "noMessage", writes: true}},
	"GET /api/v1/messages/{id}/parts/{part}": {{path: "/api/v1/messages/$message/parts/1", code: "noMessage"}},
	"GET /api/v1/messages/{id}/images/{n}":   {{path: "/api/v1/messages/$message/images/0", code: "noMessage"}},
	"POST /api/v1/messages/actions": {
		{path: "/api/v1/messages/actions", body: `{"ids":[$message],"action":"seen"}`, code: "gone", status: oneByOne, writes: true},
		{path: "/api/v1/messages/actions", body: `{"ids":[$message],"action":"trash"}`, code: "gone", status: oneByOne, writes: true},
		{path: "/api/v1/messages/actions", body: `{"ids":[$message],"action":"notJunk"}`, code: "gone", status: oneByOne, writes: true},
		{path: "/api/v1/messages/actions", body: `{"ids":[$message],"action":"move","mailboxId":$ownMailbox}`, code: "gone", status: oneByOne, writes: true},
		{path: "/api/v1/messages/actions", body: `{"ids":[$ownMessage],"action":"move","mailboxId":$mailbox}`, code: "noFolder", writes: true},
	},
	"GET /api/v1/later":                  nil,
	"POST /api/v1/later":                 {{path: "/api/v1/later", body: `{"ids":[$message],"at":"` + inAMonth + `"}`, code: "gone", status: oneByOne, writes: true}},
	"PUT /api/v1/messages/{id}/await":    {{path: "/api/v1/messages/$message/await", body: `{"at":"` + inAMonth + `"}`, code: "noMessage", writes: true}},
	"DELETE /api/v1/messages/{id}/await": {{path: "/api/v1/messages/$message/await", code: "noMessage", writes: true}},
	"GET /api/v1/views":                  nil,
	"GET /api/v1/views/{view}":           {{path: "/api/v1/views/inbox?account=$account", code: "noAccount"}},
	"POST /api/v1/search": {
		{path: "/api/v1/search", body: `{"query":"x","mailboxId":$mailbox}`, code: "noFolder"},
		{path: "/api/v1/search", body: `{"query":"nothing","keep":[$message]}`, status: oneByOne},
		{path: "/api/v1/search", body: `{"query":"x","view":"inbox","accountId":$account}`, code: "noAccount"},
	},
	"POST /api/v1/search/texts": {{path: "/api/v1/search/texts", body: `{"query":"secret","mailboxId":$mailbox}`, code: "noFolder"}},

	"POST /api/v1/messages/send": {{path: "/api/v1/messages/send", body: `{"draftId":$draft}`, code: "noDraft", writes: true}},
	"GET /api/v1/drafts":         nil,
	"POST /api/v1/drafts": {
		{path: "/api/v1/drafts", body: `{"mode":"reply","messageId":$message}`, code: "noMessage", writes: true},
		{path: "/api/v1/drafts", body: `{"mode":"forward","messageId":$message}`, code: "noMessage", writes: true},
		{path: "/api/v1/drafts", body: `{"mode":"continue","messageId":$message}`, code: "noMessage", writes: true},
	}, // for the account, see TestSomeoneElsesSender
	"GET /api/v1/drafts/{id}":         {{path: "/api/v1/drafts/$draft", code: "noDraft"}},
	"PUT /api/v1/drafts/{id}":         {{path: "/api/v1/drafts/$draft", body: `{"subject":"x"}`, code: "noDraft", writes: true}}, // for the sender, see TestSomeoneElsesSender
	"DELETE /api/v1/drafts/{id}":      {{path: "/api/v1/drafts/$draft", code: "noDraft", writes: true}},
	"POST /api/v1/drafts/{id}/closed": {{path: "/api/v1/drafts/$draft/closed", code: "noDraft", writes: true}},
	"POST /api/v1/drafts/convert":     nil,
	"POST /api/v1/uploads":            {{path: "/api/v1/uploads", body: "--b\r\nContent-Disposition: form-data; name=\"draftId\"\r\n\r\n$draft\r\n--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"x\"\r\n\r\nx\r\n--b--\r\n", code: "noDraft", writes: true}},
	"GET /api/v1/keys":                nil,
	"POST /api/v1/keys":               nil,
	"POST /api/v1/keys/import":        nil,
	"POST /api/v1/keys/unlock":        nil,
	"POST /api/v1/keys/lock":          nil,
	"GET /api/v1/keys/{id}/backup":    {{path: "/api/v1/keys/$ownKey/backup", code: "noSuchKey"}},
	"DELETE /api/v1/keys/{id}":        {{path: "/api/v1/keys/$ownKey", code: "noSuchKey", writes: true}},
	"POST /api/v1/keys/others":        {{path: "/api/v1/keys/others", body: `{"messageId":$message,"part":"2"}`, code: "noMessage", writes: true}},
	"POST /api/v1/keys/others/search": nil,
	"PATCH /api/v1/keys/others/{id}":  {{path: "/api/v1/keys/others/$otherKey", body: `{"verified":true}`, code: "noSuchKey", writes: true}},
	"DELETE /api/v1/keys/others/{id}": {{path: "/api/v1/keys/others/$otherKey", code: "noSuchKey", writes: true}},

	"GET /api/v1/tags":  nil,
	"POST /api/v1/tags": nil,
	"PUT /api/v1/tags/order": {
		{path: "/api/v1/tags/order", body: `{"ids":[$tag]}`, code: "noTag", writes: true},
		{path: "/api/v1/tags/order", body: `{"ids":[$ownTag,$tag]}`, code: "noTag", writes: true},
	},
	"PUT /api/v1/tags/{id}":            {{path: "/api/v1/tags/$tag", body: `{"name":"x","color":"#000000"}`, code: "noTag", writes: true}},
	"DELETE /api/v1/tags/{id}":         {{path: "/api/v1/tags/$tag?messages=1", code: "noTag", writes: true}},
	"GET /api/v1/tags/{id}/messages":   {{path: "/api/v1/tags/$tag/messages", code: "noTag"}},
	"GET /api/v1/templates":            nil,
	"POST /api/v1/templates":           nil,
	"PUT /api/v1/templates/{id}":       {{path: "/api/v1/templates/$template", body: `{"name":"x"}`, code: "noTemplate", writes: true}},
	"DELETE /api/v1/templates/{id}":    {{path: "/api/v1/templates/$template", code: "noTemplate", writes: true}},
	"GET /api/v1/uploads/{id}":         {{path: "/api/v1/uploads/$upload", code: "noDraft"}},
	"DELETE /api/v1/uploads/{id}":      {{path: "/api/v1/uploads/$upload", code: "noDraft", writes: true}},
	"GET /api/v1/outbox":               nil,
	"POST /api/v1/outbox/{id}/retry":   {{path: "/api/v1/outbox/$outgoing/retry", code: "noDraft", writes: true}},
	"PUT /api/v1/outbox/{id}/time":     {{path: "/api/v1/outbox/$outgoing/time", body: `{"at":"2126-01-01T08:00:00Z"}`, code: "noDraft", writes: true}},
	"POST /api/v1/outbox/{id}/edit":    {{path: "/api/v1/outbox/$outgoing/edit", code: "noDraft", writes: true}},
	"DELETE /api/v1/outbox/{id}":       {{path: "/api/v1/outbox/$outgoing", code: "noDraft", writes: true}},
	"GET /api/v1/addresses":            nil,
	"GET /api/v1/image-senders":        nil,
	"POST /api/v1/image-senders":       nil,
	"DELETE /api/v1/image-senders":     nil,
	"GET /api/v1/preferences":          nil,
	"PATCH /api/v1/preferences":        nil,
	"GET /api/v1/events":               nil,
	"POST /api/v1/visibility":          nil, // a window has a name, which counts for the user who asks
	"GET /api/v1/notifications":        nil,
	"PUT /api/v1/notifications/device": nil, // the one of the session
	"POST /api/v1/notifications/test":  nil, // the same

	"POST /api/v1/notifications/messages": {
		{path: "/api/v1/notifications/messages", body: `{"messages":[$ownMessage],"mailbox":$mailbox,"action":"seen"}`, code: "noFolder", writes: true},
		{path: "/api/v1/notifications/messages", body: `{"messages":[$message],"mailbox":$ownMailbox,"action":"seen"}`, status: oneByOne, writes: true},
	},
	"POST /api/v1/notifications/again":          nil, // finds only one's own, see TestReminderAgain
	"DELETE /api/v1/notifications/devices/{id}": {{path: "/api/v1/notifications/devices/$device", status: nothingToDo, writes: true}},
	"PUT /api/v1/notifications/accounts/{id}":   {{path: "/api/v1/notifications/accounts/$account", body: `{"notify":false}`, status: nothingToDo, writes: true}},

	"POST /api/v1/search/calendar": nil,
	"GET /api/v1/calendars":        nil,
	"POST /api/v1/calendars":       {{path: "/api/v1/calendars", body: `{"accountId":$davAccount,"name":"x","color":"#112233"}`, code: "noAccount", writes: true}},
	"PATCH /api/v1/calendars/{id}": {
		{path: "/api/v1/calendars/$calendar", body: `{"hidden":true}`, code: "noCalendar", writes: true},
		{path: "/api/v1/calendars/$calendar", body: `{"name":"x"}`, code: "noCalendar", writes: true},
	},
	"PATCH /api/v1/calendars/birthdays":           nil,
	"POST /api/v1/calendars/subscriptions":        nil,
	"POST /api/v1/calendars/subscriptions/look":   nil,
	"PATCH /api/v1/calendars/subscriptions/{id}":  {{path: "/api/v1/calendars/subscriptions/$calendar", body: `{"name":"x"}`, code: "noCalendar", writes: true}},
	"DELETE /api/v1/calendars/subscriptions/{id}": {{path: "/api/v1/calendars/subscriptions/$calendar", code: "noCalendar", writes: true}},

	"DELETE /api/v1/calendars/{id}":     {{path: "/api/v1/calendars/$calendar", body: `{"name":"Work"}`, code: "noCalendar", writes: true}},
	"POST /api/v1/calendars/refresh":    nil,
	"GET /api/v1/calendars/{id}/export": {{path: "/api/v1/calendars/$calendar/export", code: "noCalendar"}},
	"GET /api/v1/calendar/events":       nil,
	"POST /api/v1/calendar/events":      {{path: "/api/v1/calendar/events" + inZone, body: `{"calendarId":$calendar,` + times + `}`, code: "noCalendar", writes: true}},
	"POST /api/v1/calendar/events/undo": {{path: "/api/v1/calendar/events/undo" + inZone, body: `{"undo":"$eventUndo"}`, code: "eventUndoTooLate", status: deletedElsewhere, writes: true}},
	"GET /api/v1/calendar/events/{id}": {
		{path: "/api/v1/calendar/events/$event" + inZone, code: "noEvent"},
		{path: "/api/v1/calendar/events/$event" + inZone + "&following=1", code: "noEvent"},
	},
	"PUT /api/v1/calendar/events/{id}": {
		{path: "/api/v1/calendar/events/$event" + inZone, body: `{"etag":"$eventVersion",` + times + `}`, code: "eventGone", status: deletedElsewhere, writes: true},
		{path: "/api/v1/calendar/events/$event" + inZone, body: `{"etag":"$eventVersion","following":true,` + times + `}`, code: "eventGone", status: deletedElsewhere, writes: true},
		{path: "/api/v1/calendar/events/$ownEvent" + inZone, body: `{"etag":"$ownEventVersion","calendarId":$calendar,` + times + `}`, code: "noCalendar", writes: true},
	},
	"DELETE /api/v1/calendar/events/{id}":      {{path: "/api/v1/calendar/events/$event" + inZone, body: `{"etag":"$eventVersion"}`, code: "eventGone", status: deletedElsewhere, writes: true}},
	"POST /api/v1/calendar/events/{id}/answer": {{path: "/api/v1/calendar/events/$event/answer" + inZone, body: `{"etag":"$eventVersion","decision":"accepted"}`, code: "eventGone", status: deletedElsewhere, writes: true}},
	"POST /api/v1/calendar/events/{id}/invite": {{path: "/api/v1/calendar/events/$event/invite" + inZone, body: `{"etag":"$eventVersion","all":true}`, code: "eventGone", status: deletedElsewhere, writes: true}},

	"GET /api/v1/tasks/lists":   nil,
	"POST /api/v1/tasks/lists":  {{path: "/api/v1/tasks/lists", body: `{"accountId":$davAccount,"name":"x","color":"#112233"}`, code: "noAccount", writes: true}},
	"GET /api/v1/tasks":         nil,
	"POST /api/v1/search/tasks": nil,
	"POST /api/v1/tasks": {
		{path: "/api/v1/tasks" + inZone, body: `{"listId":$calendar,"title":"x"}`, code: "noCalendar", writes: true},
		{path: "/api/v1/tasks" + inZone, body: `{"listId":$ownCalendar,"parentId":$task,"title":"x"}`, code: "noTask", writes: true},
	},
	"POST /api/v1/tasks/undo": {{path: "/api/v1/tasks/undo" + inZone, body: `{"undo":"$taskUndo"}`, code: "eventUndoTooLate", status: deletedElsewhere, writes: true}},
	"GET /api/v1/tasks/{id}":  {{path: "/api/v1/tasks/$task" + inZone, code: "noTask"}},
	"PUT /api/v1/tasks/{id}": {
		{path: "/api/v1/tasks/$task" + inZone, body: `{"etag":"$taskVersion","done":true}`, code: "taskGone", status: deletedElsewhere, writes: true},
		{path: "/api/v1/tasks/$ownTask" + inZone, body: `{"etag":"$ownTaskVersion","listId":$calendar}`, code: "noCalendar", writes: true},
		{path: "/api/v1/tasks/$ownTask" + inZone, body: `{"etag":"$ownTaskVersion","parentId":$task}`, code: "noTask", writes: true},
	},
	"DELETE /api/v1/tasks/{id}": {{path: "/api/v1/tasks/$task" + inZone, body: `{"etag":"$taskVersion"}`, code: "taskGone", status: deletedElsewhere, writes: true}},

	"POST /api/v1/search/contacts": nil,
	"GET /api/v1/address-books":    nil,
	"POST /api/v1/address-books":   {{path: "/api/v1/address-books", body: `{"accountId":$davAccount,"name":"x"}`, code: "noAccount", writes: true}},
	"PATCH /api/v1/address-books/{id}": {
		{path: "/api/v1/address-books/$book", body: `{"hidden":true}`, code: "noAddressBook", writes: true},
		{path: "/api/v1/address-books/$book", body: `{"name":"x"}`, code: "noAddressBook", writes: true},
	},
	"DELETE /api/v1/address-books/{id}":     {{path: "/api/v1/address-books/$book", body: `{"name":"Friends"}`, code: "noAddressBook", writes: true}},
	"POST /api/v1/address-books/refresh":    nil,
	"GET /api/v1/address-books/{id}/export": {{path: "/api/v1/address-books/$book/export", code: "noCalendar"}},
	"GET /api/v1/contacts":                  nil,
	"POST /api/v1/contacts":                 {{path: "/api/v1/contacts", body: `{"addressBookId":$book,"firstName":"x"}`, code: "noAddressBook", writes: true}},
	"POST /api/v1/contacts/undo":            {{path: "/api/v1/contacts/undo", body: `{"undo":"$contactUndo"}`, code: "eventUndoTooLate", status: deletedElsewhere, writes: true}},
	"GET /api/v1/contacts/{id}":             {{path: "/api/v1/contacts/$contact", code: "noContact"}},
	"GET /api/v1/contacts/{id}/messages":    {{path: "/api/v1/contacts/$contact/messages", code: "noContact"}},
	"GET /api/v1/contacts/{id}/photo":       {{path: "/api/v1/contacts/$contact/photo", code: "noContact"}},
	"PUT /api/v1/contacts/{id}": {
		{path: "/api/v1/contacts/$contact", body: `{"etag":"$contactVersion","firstName":"x"}`, code: "contactGone", status: deletedElsewhere, writes: true},
		{path: "/api/v1/contacts/$ownContact", body: `{"etag":"$ownContactVersion","addressBookId":$book,"firstName":"x"}`, code: "noAddressBook", writes: true},
	},
	"PUT /api/v1/contacts/{id}/category": {{path: "/api/v1/contacts/$contact/category", body: `{"name":"x","member":true}`, code: "contactGone", status: deletedElsewhere, writes: true}},
	"GET /api/v1/contacts/duplicates":    nil,
	"POST /api/v1/contacts/duplicates/ignore": {
		{path: "/api/v1/contacts/duplicates/ignore", body: `{"contact":$contact,"other":$ownContact}`, code: "noContact", writes: true},
		{path: "/api/v1/contacts/duplicates/ignore", body: `{"contact":$ownContact,"other":$contact}`, code: "noContact", writes: true},
	},
	"POST /api/v1/contacts/merge": {
		{path: "/api/v1/contacts/merge", body: `{"keep":$contact,"keepEtag":"$contactVersion","remove":$ownContact,"removeEtag":"$ownContactVersion"}`, code: "noContact", writes: true},
		{path: "/api/v1/contacts/merge", body: `{"keep":$ownContact,"keepEtag":"$ownContactVersion","remove":$contact,"removeEtag":"$contactVersion"}`, code: "noContact", writes: true},
	},
	"POST /api/v1/contacts/merge/preview": {
		{path: "/api/v1/contacts/merge/preview", body: `{"keep":$contact,"keepEtag":"$contactVersion","remove":$ownContact,"removeEtag":"$ownContactVersion"}`, code: "noContact"},
		{path: "/api/v1/contacts/merge/preview", body: `{"keep":$ownContact,"keepEtag":"$ownContactVersion","remove":$contact,"removeEtag":"$contactVersion"}`, code: "noContact"},
	},
	"POST /api/v1/contacts/merge/undo": {{path: "/api/v1/contacts/merge/undo", body: `{"undo":"$mergeUndo"}`, code: "eventUndoTooLate", status: deletedElsewhere, writes: true}},
	"GET /api/v1/contact-groups":       nil,
	"POST /api/v1/contact-groups": {
		{path: "/api/v1/contact-groups", body: `{"addressBookId":$book,"name":"x"}`, code: "noAddressBook", writes: true},
		{path: "/api/v1/contact-groups", body: `{"addressBookId":$ownBook,"name":"x","members":[$contact]}`, code: "noContact", writes: true},
	},
	"POST /api/v1/contact-groups/undo": {{path: "/api/v1/contact-groups/undo", body: `{"undo":"$groupUndo"}`, code: "eventUndoTooLate", status: deletedElsewhere, writes: true}},
	"PUT /api/v1/contact-groups/{id}": {
		{path: "/api/v1/contact-groups/$group", body: `{"name":"x"}`, code: "noGroup", writes: true},
		{path: "/api/v1/contact-groups/$ownGroup", body: `{"add":[$contact]}`, code: "noContact", writes: true},
		{path: "/api/v1/contact-groups/$ownGroup", body: `{"remove":[$contact]}`, code: "noContact", writes: true},
	},
	"DELETE /api/v1/contact-groups/{id}": {{path: "/api/v1/contact-groups/$group", code: "noGroup", writes: true}},
	"DELETE /api/v1/contacts/{id}":       {{path: "/api/v1/contacts/$contact", body: `{"etag":"$contactVersion"}`, code: "contactGone", status: deletedElsewhere, writes: true}},

	"GET /api/v1/export":  nil,
	"GET /api/v1/import":  nil,
	"POST /api/v1/import": nil,
	"POST /api/v1/import/{id}/preview": {
		{path: "/api/v1/import/$import/preview", body: `{"targets":[{"collectionId":$ownCalendar}]}`, code: "importGone", status: importOver},
		{path: "/api/v1/import/$ownImport/preview", body: `{"targets":[{"collectionId":$calendar}]}`, code: "noCalendar"},
		{path: "/api/v1/import/$ownImport/preview", body: `{"targets":[{"newName":"x","accountId":$davAccount}]}`, code: "noAccount"},
	},
	"POST /api/v1/import/{id}/start": {
		{path: "/api/v1/import/$import/start", body: `{"targets":[{"collectionId":$ownCalendar}]}`, code: "importGone", status: importOver, writes: true},
		{path: "/api/v1/import/$ownImport/start", body: `{"targets":[{"collectionId":$calendar}]}`, code: "noCalendar", writes: true},
		{path: "/api/v1/import/$ownImport/start", body: `{"targets":[{"newName":"x","accountId":$davAccount}]}`, code: "noAccount", writes: true},
	},
	"POST /api/v1/import/{id}/undo": {{path: "/api/v1/import/$import/undo", code: "importGone", status: importOver, writes: true}},
	"DELETE /api/v1/import/{id}":    {{path: "/api/v1/import/$import", status: nothingToDo, writes: true}},
}

// TestEveryRouteIsInTheTable compares the table with that of the server.
func TestEveryRouteIsInTheTable(t *testing.T) {
	t.Parallel()
	known := map[string]bool{}
	for _, rt := range newServer(Options{}).routes() {
		pattern := rt.pattern
		method, path, _ := strings.Cut(pattern, " ")
		if !strings.HasPrefix(path, "/api/v1/") {
			continue
		}
		known[pattern] = true
		calls, listed := routes[pattern]
		switch {
		case !listed:
			t.Errorf("%s is new: add it to the table, with a call for each id that it takes", pattern)
		case strings.Contains(path, "{") && len(calls) == 0:
			t.Errorf("%s takes an id, but has no calls", pattern)
		}
		for _, c := range calls {
			// The path of a call has to belong to its route.
			called, _, _ := strings.Cut(c.path, "?")
			if ok := regexp.MustCompile("^" + regexp.MustCompile(`\\\{\w+\\\}`).ReplaceAllString(regexp.QuoteMeta(path), `[^/]+`) + "$").MatchString(called); !ok {
				t.Errorf("%s has a call of %s", pattern, c.path)
			}
			if method == "GET" && c.writes {
				t.Errorf("%s changes something", pattern)
			}
		}
	}
	for pattern := range routes {
		if !known[pattern] {
			t.Errorf("%s does not exist any more", pattern)
		}
	}
}

// things are ids of a user by the names that routes uses.
type things map[string]string

// with adds the ids of who asks.
func (x things) with(own things) things {
	all := things{}
	for name, id := range x {
		all[name] = id
	}
	for name, id := range own {
		all["$own"+strings.ToUpper(name[1:2])+name[2:]] = id
	}
	return all
}

// missing are ids that never existed.
func (x things) missing() things {
	out := things{}
	for name, id := range x {
		switch name {
		case "$provider":
			out[name] = id
		default:
			out[name] = "987654321"
		}
	}
	return out
}

// inJSON is what goes between the quotation marks of a string.
func inJSON(text string) string {
	quoted, _ := json.Marshal(text) // cannot fail for a string
	return string(quoted[1 : len(quoted)-1])
}

func (x things) fill(text string) string {
	return regexp.MustCompile(`\$\w+`).ReplaceAllStringFunc(text, func(name string) string {
		id, ok := x[name]
		if !ok {
			panic("no " + name)
		}
		return id
	})
}

// newRouteServer has two users, each with one of everything. Nothing happens in
// the background any more.
func newRouteServer(t *testing.T) (s *accountServer, alice, bob things) {
	t.Helper()
	s = newAccountServer(t, testBox(t))
	provider := oauthtest.Start(t, "google", gmailAlice).Provider
	s.opts.Accounts = accounts.NewStore(s.db, testBox(t), provider)
	s.opts.Providers, s.opts.PublicURL = []*oauth.Provider{provider}, "https://example.com"
	s.opts = withMail(s.opts)
	sim := davtest.NewSim(t)
	for _, name := range []string{"alice", "bob"} {
		sim.Set(name, "a", "Work")
		sim.SetBook(name, "b", "Friends")
	}
	s.withCalendar(testBox(t), sim.URL)
	s.sim = sim

	fill := func(who *http.Cookie, name string) things {
		x := things{"$provider": provider.ID}
		put := func(key string, id any) { x["$"+key] = fmt.Sprint(id) }
		put("user", decode[auth.User](t, s.call(who, "GET", "/api/v1/auth/me", "", 200)).ID)
		account, inbox := s.addMail(who, name+"-secret", 2)
		put("account", account)
		put("mailbox", inbox)
		var message int64
		if err := s.db.QueryRow(`SELECT MAX(id) FROM messages WHERE mailbox_id = ?`, inbox).Scan(&message); err != nil {
			t.Fatal(err)
		}
		put("message", message)

		put("sender", decode[accounts.Sender](t, s.call(who, "POST", fmt.Sprintf("/api/v1/accounts/%d/senders", account), fmt.Sprintf(`{"address":"%s-secret@x.test"}`, name), 201)).ID)
		draft := func() int64 {
			d := decode[send.Draft](t, s.call(who, "POST", "/api/v1/drafts", fmt.Sprintf(`{"accountId":%d}`, account), 201))
			s.call(who, "PUT", fmt.Sprint("/api/v1/drafts/", d.ID), fmt.Sprintf(`{"senderId":%d,"to":"x@x.test","subject":"%s-secret","text":"x"}`, d.SenderID, name), 204)
			return d.ID
		}
		put("outgoing", decode[sendResponse](t, s.call(who, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, draft()), 202)).OutboxID)
		d := draft()
		put("draft", d)
		put("template", decode[templates.Template](t, s.call(who, "POST", "/api/v1/templates", fmt.Sprintf(`{"name":"%s-secret"}`, name), 201)).ID)
		keys := decode[keyList](t, s.call(who, "POST", "/api/v1/keys", `{"addresses":["alice@example.test"],"passphrase":"correct horse battery"}`, 200))
		keys = decode[keyList](t, s.call(who, "POST", "/api/v1/keys/others", inBody(newOtherKeys{Key: keys.Own[0].Public}), 200))
		put("ownKey", keys.Own[0].ID)
		put("otherKey", keys.Others[0].ID)
		put("tag", decode[tags.Tag](t, s.call(who, "POST", "/api/v1/tags", fmt.Sprintf(`{"name":"%s-secret","color":"#112233"}`, name), 201)).ID)
		put("upload", decode[send.Upload](t, s.upload(who, d, "a.txt", 10, 201)).ID)

		s.call(who, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/"+name), 204)
		var device int64
		if err := s.db.QueryRow(`SELECT MAX(id) FROM push_devices`).Scan(&device); err != nil {
			t.Fatal(err)
		}
		put("device", device)
		put("login", decode[[]auth.Login](t, s.call(who, "GET", "/api/v1/auth/sessions", "", 200))[0].ID)
		s.addPasskey(who, webauthntest.New(t, webauthn.ES256), name+"-secret")
		put("passkey", decode[passkeySettings](t, s.call(who, "GET", "/api/v1/auth/passkeys", "", 200)).Passkeys[0].ID)

		s.connect(who, name, davPassword, 200)
		put("davAccount", s.davAccount(who).ID)
		work := s.waitCalendars(who, davstore.Idle, "Work").Calendars[0].ID
		book := s.waitAddressBooks(who, davstore.Idle, 0).AddressBooks[0].ID
		put("calendar", work)
		put("book", book)
		event := func() calendar.EventDetails {
			return decode[calendar.Saved](t, s.call(who, "POST", "/api/v1/calendar/events"+inZone, fmt.Sprintf(`{"calendarId":%d,%s}`, work, times), 201)).Event
		}
		e, gone := event(), event()
		put("event", e.EventID)
		put("eventVersion", inJSON(e.ETag))
		put("eventUndo", decode[removedEvent](t, s.call(who, "DELETE", fmt.Sprintf("/api/v1/calendar/events/%d%s", gone.EventID, inZone), fmt.Sprintf(`{"etag":%q}`, gone.ETag), 200)).Undo)
		task := func() calendar.TaskDetails {
			return decode[calendar.SavedTask](t, s.call(who, "POST", "/api/v1/tasks"+inZone, fmt.Sprintf(`{"listId":%d,"title":"%s-secret"}`, work, name), 201)).Task
		}
		todo, over := task(), task()
		put("task", todo.ID)
		put("taskVersion", inJSON(todo.ETag))
		put("taskUndo", decode[removedTask](t, s.call(who, "DELETE", fmt.Sprintf("/api/v1/tasks/%d%s", over.ID, inZone), fmt.Sprintf(`{"etag":%q}`, over.ETag), 200)).Undo)
		contact := func() contacts.Details {
			return decode[contacts.Saved](t, s.call(who, "POST", "/api/v1/contacts", fmt.Sprintf(`{"addressBookId":%d,"firstName":"%s-secret"}`, book, name), 201)).Contact
		}
		c, removed := contact(), contact()
		put("contact", c.ID)
		put("contactVersion", inJSON(c.ETag))
		put("contactUndo", decode[removedContact](t, s.call(who, "DELETE", fmt.Sprint("/api/v1/contacts/", removed.ID), fmt.Sprintf(`{"etag":%q}`, removed.ETag), 200)).Undo)
		group := func() int64 {
			return decode[createdGroup](t, s.call(who, "POST", "/api/v1/contact-groups", fmt.Sprintf(`{"addressBookId":%d,"name":"%s-secret","members":[%d]}`, book, name, c.ID), 201)).ID
		}
		into, from := contact(), contact()
		put("mergeUndo", decode[contacts.Merged](t, s.call(who, "POST", "/api/v1/contacts/merge", fmt.Sprintf(`{"keep":%d,"keepEtag":%q,"remove":%d,"removeEtag":%q}`, into.ID, into.ETag, from.ID, from.ETag), 200)).Undo)
		put("group", group())
		put("groupUndo", decode[removedContact](t, s.call(who, "DELETE", fmt.Sprint("/api/v1/contact-groups/", group()), "", 200)).Undo)
		put("import", decode[transfer.Import](t, s.uploadImport(who, 201, davtest.Event("i", "20260105T090000Z", "Imported"))).ID)
		return x
	}
	alice, bob = fill(s.alice, "alice"), fill(s.bob, "bob")
	// Something that a third user shares with each of them.
	for _, statement := range []string{
		`INSERT INTO users (id, name, password_hash) VALUES (3, 'carol', '')`,
		`INSERT INTO accounts (id, user_id, name, color) VALUES (999, 3, 'carol-secret', ''); INSERT INTO logins (id, account_id, username) VALUES (999, 999, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (999, 999, 'carol@x.test', '', '')`,
		`INSERT INTO shares (id, owner_id, grantee_id, kind, account_id, permission, created_at) VALUES (31, 3, 1, 'account', 999, 'read', 1767225600000), (32, 3, 2, 'account', 999, 'read', 1767225600000)`,
		`INSERT INTO ended_shares (id, owner_id, account_id, grantee_id, folder, since, at) SELECT 40 + user_id, user_id, MIN(id), 3, 'secret', 1767225600000, 1767225600000 FROM accounts WHERE user_id < 3 GROUP BY user_id`,
	} {
		if _, err := s.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	alice["$received"], bob["$received"] = "31", "32"
	alice["$ended"], bob["$ended"] = "41", "42"
	s.waitCalendars(s.alice, davstore.Idle, "Work")
	s.waitCalendars(s.bob, davstore.Idle, "Work")
	s.opts.DAVSync.Close()
	return s, alice, bob
}

// request makes a call as someone.
func (s *accountServer) request(who *http.Cookie, pattern string, c routeCall, ids things) *httptest.ResponseRecorder {
	method, _, _ := strings.Cut(pattern, " ")
	r := httptest.NewRequest(method, ids.fill(c.path), strings.NewReader(ids.fill(c.body)))
	r.Header.Set("Origin", "https://"+r.Host)
	if strings.HasPrefix(c.body, "--b\r\n") {
		r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	}
	r.AddCookie(who)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, r)
	return rec
}

// eachCall runs f for all calls of all routes.
func eachCall(t *testing.T, f func(t *testing.T, pattern string, c routeCall)) {
	for pattern, calls := range routes {
		for i, c := range calls {
			t.Run(fmt.Sprintf("%s %d", pattern, i), func(t *testing.T) { f(t, pattern, c) })
		}
	}
}

// refused checks the answer to a call with an id that is not allowed.
func (c routeCall) refused(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	want := c.status
	if want == 0 {
		want = http.StatusNotFound
	}
	if rec.Code != want || c.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+c.code+`"`) {
		t.Errorf("%s %s: %d %s, want %d %s", c.path, c.body, rec.Code, rec.Body, want, c.code)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("%s: %s", c.path, rec.Body)
	}
}

var idInAnswer = regexp.MustCompile(`"id":\d+`)

// TestRoutesWithIDsOfSomeoneElse is the test that nobody reaches what belongs to
// someone else: bob calls every route with the ids of alice. Then he becomes an
// administrator, which must not change anything.
func TestRoutesWithIDsOfSomeoneElse(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	ofAlice, cancel := s.opts.Events.Subscribe(1)
	defer cancel()
	asSomeone := func(t *testing.T, isAdmin bool) {
		if err := s.opts.Auth.SetAdmin(t.Context(), 2, isAdmin); err != nil {
			t.Fatal(err)
		}
		before := dump(t, s.db)
		eachCall(t, func(t *testing.T, pattern string, c routeCall) {
			if isAdmin && strings.Contains(pattern, adminPath) {
				return // that is what he may do now
			}
			got := s.request(s.bob, pattern, c, alice.with(bob))
			c.refused(t, got)
			// Not even whether it exists.
			never := s.request(s.bob, pattern, c, alice.missing().with(bob))
			if a, b := idInAnswer.ReplaceAllString(got.Body.String(), ""), idInAnswer.ReplaceAllString(never.Body.String(), ""); got.Code != never.Code || a != b {
				t.Errorf("%s: %d %s, but %d %s for what never existed", c.path, got.Code, a, never.Code, b)
			}
			if after := dump(t, s.db); after != before {
				t.Errorf("%s has changed the database:\n%s", c.path, difference(before, after))
				before = after
			}
		})
	}
	t.Run("user", func(t *testing.T) { asSomeone(t, false) })
	t.Run("administrator", func(t *testing.T) { asSomeone(t, true) })
	select {
	case e := <-ofAlice:
		t.Errorf("alice's browsers got %+v", e)
	default:
	}
	// Not in the database.
	for name, x := range map[string]things{"alice": alice, "bob": bob} {
		who := map[string]*http.Cookie{"alice": s.alice, "bob": s.bob}[name]
		if i := decode[currentImport](t, s.call(who, "GET", "/api/v1/import", "", 200)).Import; i == nil || i.ID != x["$import"] || i.State != transfer.Ready {
			t.Errorf("import of %s: %+v", name, i)
		}
	}
}

// TestEveryHandlerAsks calls every route with the user's own ids, while access
// knows nobody. A handler that forgot to ask, and only relies on a query for the
// user's own, would go on.
func TestEveryHandlerAsks(t *testing.T) {
	t.Parallel()
	s, alice, _ := newRouteServer(t)
	empty, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { empty.Close() })
	strict := newServer(s.opts)
	strict.access = access.New(empty, func(string) (int64, bool) { return 0, false })
	s.h = strict.handler()
	before := dump(t, s.db)
	eachCall(t, func(t *testing.T, pattern string, c routeCall) {
		if strings.Contains(pattern, adminPath) {
			return // access knows nothing about administrators
		}
		if strings.Contains(c.path+c.body, "$own") && c.status != importOver {
			c.code = "" // the other id may be refused first
		}
		if strings.HasSuffix(pattern, "/undo") && !strings.Contains(pattern, "/import/") {
			return // the key is a secret that only the user got, not an id
		}
		if strings.Contains(c.body, "$ownMailbox") {
			c.status = 0 // the folder comes before the messages
		}
		if strings.Contains(c.path, "$ownImport") {
			c.status, c.code = importOver, "importGone"
		}
		if strings.Contains(c.path, "$ownEvent") || strings.Contains(c.path, "$ownTask") || strings.Contains(c.path, "$ownContact") {
			c.status = deletedElsewhere
		}
		c.refused(t, s.request(s.alice, pattern, c, alice.with(alice)))
		if after := dump(t, s.db); after != before {
			t.Errorf("%s has changed the database:\n%s", c.path, difference(before, after))
			before = after
		}
	})
}

// dump writes down all tables. The indexes for searching are in there as the
// tables that they consist of.
func dump(t *testing.T, database *sql.DB) string {
	t.Helper()
	query := func(q string, see func(values []any)) {
		rows, err := database.QueryContext(context.Background(), q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		defer rows.Close()
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			values, dest := make([]any, len(columns)), make([]any, len(columns))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			see(values)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	var tables []string
	query(`SELECT name FROM sqlite_master WHERE type = 'table' AND sql NOT LIKE 'CREATE VIRTUAL%' ORDER BY name`, func(v []any) {
		tables = append(tables, v[0].(string))
	})
	var out bytes.Buffer
	for _, table := range tables {
		query(`SELECT * FROM "`+table+`"`, func(values []any) {
			out.WriteString(table)
			for _, v := range values {
				if b, ok := v.([]byte); ok && len(b) > 40 {
					sum := sha256.Sum256(b)
					v = hex.EncodeToString(sum[:8])
				}
				fmt.Fprintf(&out, " | %v", v)
			}
			out.WriteString("\n")
		})
	}
	return out.String()
}

func difference(before, after string) string {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	var out []string
	for _, line := range a {
		if !slices.Contains(b, line) {
			out = append(out, "- "+line)
		}
	}
	for _, line := range b {
		if !slices.Contains(a, line) {
			out = append(out, "+ "+line)
		}
	}
	return strings.Join(out, "\n")
}

// TestSomeoneElsesSender is about ids that are left out if they do not count,
// because the user may have removed the address meanwhile.
func TestSomeoneElsesSender(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	ids := alice.with(bob)
	d := decode[send.Draft](t, s.call(s.bob, "POST", "/api/v1/drafts", ids.fill(`{"accountId":$account}`), 201))
	if d.AccountID != 0 || d.SenderID != 0 {
		t.Errorf("new draft: %+v", d)
	}
	d = decode[send.Draft](t, s.call(s.bob, "POST", "/api/v1/drafts", ids.fill(`{"accountId":$ownAccount,"senderId":$sender}`), 201))
	if d.AccountID == 0 || fmt.Sprint(d.SenderID) == ids.fill("$sender") {
		t.Errorf("new draft from an address of someone else: %+v", d)
	}
	path := ids.fill("/api/v1/drafts/$ownDraft")
	s.call(s.bob, "PUT", path, ids.fill(`{"senderId":$sender,"accountId":$account,"to":"x@x.test"}`), 204)
	if d := decode[send.Draft](t, s.call(s.bob, "GET", path, "", 200)); d.AccountID != 0 || d.SenderID != 0 || d.To != "x@x.test" {
		t.Errorf("changed draft: %+v", d)
	}
	s.call(s.bob, "POST", "/api/v1/messages/send", ids.fill(`{"draftId":$ownDraft}`), 400)

	// Someone has to invite the participants.
	rec := s.request(s.bob, "POST /", routeCall{path: "/api/v1/calendar/events" + inZone,
		body: `{"calendarId":$ownCalendar,"senderId":$sender,"attendees":[{"addr":"x@x.test"}],` + times + `}`}, ids)
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "alice") {
		t.Errorf("event: %d %s", rec.Code, rec.Body)
	}
}

// TestLiveUpdatesReachOnlyTheOwner changes something of each kind.
func TestLiveUpdatesReachOnlyTheOwner(t *testing.T) {
	t.Parallel()
	s, alice, _ := newRouteServer(t)
	ofAlice, cancelAlice := s.opts.Events.Subscribe(1)
	defer cancelAlice()
	ofBob, cancelBob := s.opts.Events.Subscribe(2)
	defer cancelBob()
	for _, c := range []struct {
		want               events.Type
		method, path, body string
		status             int
	}{
		{events.TypeMailboxChanged, "PUT", "/api/v1/accounts/$account/archive", `{"mailboxId":$archive}`, 204},
		{events.TypeOutboxChanged, "POST", "/api/v1/outbox/$outgoing/retry", "", 204},
		{events.TypeCalendarStatus, "PATCH", "/api/v1/calendars/$calendar", `{"hidden":true}`, 204},
		{events.TypeContactsStatus, "PATCH", "/api/v1/address-books/$book", `{"hidden":true}`, 204},
		{events.TypeAccountsChanged, "PUT", "/api/v1/accounts/$account/pace", `{"syncFoldersMinutes":30}`, 204},
		{events.TypePreferencesChanged, "PATCH", "/api/v1/preferences", `{"colorMode":"dark"}`, 200},
		{events.TypeImportChanged, "DELETE", "/api/v1/import/$import", "", 204},
	} {
		var archive int64
		if err := s.db.QueryRow(`SELECT id FROM mailboxes WHERE role = 'archive' AND account_id = ?`, alice["$account"]).Scan(&archive); err != nil {
			t.Fatal(err)
		}
		alice["$archive"] = fmt.Sprint(archive)
		s.call(s.alice, c.method, alice.fill(c.path), alice.fill(c.body), c.status)
		select {
		case e := <-ofAlice:
			if e.Type != c.want {
				t.Errorf("%s: alice got %+v, want %s", c.path, e, c.want)
			}
		default:
			t.Errorf("%s: alice got nothing", c.path)
		}
		select {
		case e := <-ofBob:
			t.Errorf("%s: bob got %+v", c.path, e)
		default:
		}
	}
}
