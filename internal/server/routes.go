package server

import (
	"net/http"

	"github.com/juggle55/scrinium/internal/phrase"
)

// routes is every route there is, with who may call it. What a handler takes and
// gives is in its signature: `make types` writes the browser's functions from this
// table, and a parameter that does not fit its path stops the start.
//
// After adding one, run `make types`, and add it to the table in routes_test.go with
// a call for each id that it takes.
func (s *server) routes() []route {
	return []route{
		{"GET /healthz", anyone, raw(s.healthz)},
		{"GET /locales/{$}", anyone, answers(s.listLocales)}, // the login page is translated, too
		{"GET /locales/{file}", anyone, raw(s.getLocale)},
		{"GET /api/v1/status", users, answers(s.status)},
		{"GET /api/v1/events", users, raw(s.events)},
		{"POST /api/v1/visibility", users, does(s.setVisibility)},

		{"POST /api/v1/auth/login", anyone, answers(s.login)},
		{"POST /api/v1/auth/passkey/options", anyone, answers(s.askPasskey)},
		{"POST /api/v1/auth/passkey", anyone, answers(s.loginPasskey)},
		{"POST /api/v1/auth/logout", users, does(s.logout)},
		{"GET /api/v1/auth/me", users, answers(s.me)},
		{"GET /api/v1/auth/sessions", users, answers(s.listLogins)},
		{"DELETE /api/v1/auth/sessions", users, does(s.endOtherLogins)},
		{"DELETE /api/v1/auth/sessions/{id}", users, does(s.endLogin)},
		{"POST /api/v1/auth/confirm/options", users, answers(s.askConfirmation)},
		{"POST /api/v1/auth/confirm", users, does(s.confirm)},
		{"GET /api/v1/auth/passkeys", users, answers(s.listPasskeys)},
		{"POST /api/v1/auth/passkeys/options", users, answers(s.askNewPasskey)},
		{"POST /api/v1/auth/passkeys", users, does(s.addPasskey)},
		{"PATCH /api/v1/auth/passkeys/{id}", users, does(s.renamePasskey)},
		{"DELETE /api/v1/auth/passkeys/{id}", users, does(s.deletePasskey)},

		{"POST /api/v1/password", users, does(s.changePassword)},
		{"POST /api/v1/invite", anyone, answers(s.acceptUserInvitation)}, // the token in it says who it is
		{"POST /api/v1/invite/name", anyone, answers(s.readUserInvitation)},

		// Everything under /api/v1/admin/ is only for administrators, see route.caller.
		{"GET /api/v1/admin/users", administrators, answers(s.listUsers)},
		{"POST /api/v1/admin/users", administrators, creates(s.createUser)},
		{"DELETE /api/v1/admin/users/{id}", administrators, answers(s.deleteUser)},
		{"POST /api/v1/admin/users/{id}/invitation", administrators, creates(s.inviteUser)},
		{"POST /api/v1/admin/users/{id}/password", administrators, answers(s.resetPassword)},
		{"PUT /api/v1/admin/users/{id}/locked", administrators, does(s.lockUser)},
		{"PUT /api/v1/admin/users/{id}/admin", administrators, does(s.setAdmin)},
		{"GET /api/v1/admin/backups", administrators, answers(s.getBackups)},

		{"GET /api/v1/users", users, answers(s.listOthers)},
		{"GET /api/v1/shares/{kind}/{id}", users, answers(s.getShares)},
		{"PUT /api/v1/shares/{kind}/{id}/{user}", users, does(s.putShare)},
		{"DELETE /api/v1/shares/{kind}/{id}/{user}", users, does(s.endShare)},
		{"GET /api/v1/shared", users, answers(s.listReceived)},
		{"PATCH /api/v1/shared/{id}", users, does(s.changeReceived)},

		{"GET /api/v1/preferences", users, answers(s.getPreferences)},
		{"PATCH /api/v1/preferences", users, answers(s.updatePreferences)},
		{"GET /api/v1/notifications", users, answers(s.getNotifications)},
		{"PUT /api/v1/notifications/device", users, does(s.registerDevice)},
		{"POST /api/v1/notifications/test", users, does(s.testDevice)},
		{"DELETE /api/v1/notifications/devices/{id}", users, does(s.removeDevice)},
		{"PUT /api/v1/notifications/accounts/{id}", users, does(s.setAccountNotify)},

		{"GET /api/v1/accounts", users, answers(s.listAccounts)},
		{"POST /api/v1/accounts", users, creates(s.createAccount)},
		{"POST /api/v1/accounts/test", users, answers(s.testAccount)},
		{"POST /api/v1/accounts/refresh", users, does(s.refreshAccounts)},
		{"PATCH /api/v1/accounts/{id}", users, answers(s.updateAccount)},
		{"DELETE /api/v1/accounts/{id}", users, does(s.deleteAccount)},
		{"GET /api/v1/accounts/{id}/status", users, answers(s.accountStatus)},
		{"GET /api/v1/accounts/{id}/auth-server", users, answers(s.getAuthServer)},
		{"PUT /api/v1/accounts/{id}/auth-server", users, does(s.setAuthServer)},
		{"POST /api/v1/accounts/{id}/senders", users, creates(s.addSender).upTo(maxSenderJSON)},
		{"PATCH /api/v1/accounts/{id}/senders/{sender}", users, answers(s.updateSender).upTo(maxSenderJSON)},
		{"DELETE /api/v1/accounts/{id}/senders/{sender}", users, does(s.deleteSender)},
		{"GET /api/v1/image-senders", users, answers(s.listImageSenders)},
		{"POST /api/v1/image-senders", users, does(s.addImageSender)},
		{"DELETE /api/v1/image-senders", users, does(s.deleteImageSender)},
		{"GET /api/v1/oauth/providers", users, answers(s.oauthProviders)},
		{"POST /api/v1/oauth/{provider}/start", users, answers(s.startSignIn)},
		{"GET /api/v1/oauth/result", users, answers(s.signInResult)},
		{"GET /api/v1/oauth/callback", anyone, raw(s.finishSignIn)}, // checks the session itself, see oauthCallback

		{"GET /api/v1/mailboxes", users, answers(s.listMailboxes)},
		{"POST /api/v1/accounts/{id}/mailboxes", users, creates(s.createFolder)},
		{"PATCH /api/v1/mailboxes/{id}", users, does(s.renameFolder)},
		{"DELETE /api/v1/mailboxes/{id}", users, answers(s.deleteFolder)},
		{"GET /api/v1/mailboxes/{id}/contents", users, answers(s.getFolderContents)},
		{"POST /api/v1/mailboxes/{id}/empty", users, answers(s.emptyFolder)},
		{"GET /api/v1/messages", users, answers(s.listMessages)},
		{"GET /api/v1/views", users, answers(s.listViews)},
		{"GET /api/v1/views/{view}", users, answers(s.viewMessages)},
		{"GET /api/v1/messages/find", users, answers(s.findMessage)},
		{"GET /api/v1/messages/{id}", users, answers(s.getMessage)},
		{"POST /api/v1/messages/{id}/opened", users, does(s.messageOpened)},
		{"GET /api/v1/messages/{id}/conversation", users, answers(s.getConversation)},
		{"GET /api/v1/messages/{id}/source", users, raw(s.getSource)},
		{"GET /api/v1/messages/{id}/parts/{part}", users, raw(s.getPart)},
		{"GET /api/v1/messages/{id}/images/{n}", users, raw(s.getImage)},
		{"POST /api/v1/messages/{id}/unsubscribe", users, answers(s.unsubscribe)},
		{"POST /api/v1/messages/actions", users, answers(s.messageActions)},
		{"GET /api/v1/later", users, answers(s.listLater)},
		{"POST /api/v1/later", users, answers(s.putAway)},
		{"PUT /api/v1/messages/{id}/await", users, does(s.awaitAnswer)},
		{"DELETE /api/v1/messages/{id}/await", users, does(s.endAwait)},
		{"PUT /api/v1/accounts/{id}/archive", users, does(s.setArchive)},
		{"POST /api/v1/search", users, answers(s.search).upTo(maxSearch).stoppable()},
		{"POST /api/v1/search/texts", users, raw(s.searchTexts).upTo(maxSearch)},
		{"POST /api/v1/search/contacts", users, answers(s.searchContacts).stoppable()},
		{"POST /api/v1/search/tasks", users, answers(s.searchTasks).stoppable()},
		{"POST /api/v1/search/calendar", users, answers(s.searchCalendar).stoppable()},

		{"GET /api/v1/drafts", users, answers(s.listDrafts)},
		{"POST /api/v1/drafts", users, creates(s.createDraft)},
		{"GET /api/v1/drafts/{id}", users, answers(s.getDraft)},
		{"PUT /api/v1/drafts/{id}", users, does(s.updateDraft).upTo(maxDraftJSON).stoppable()},
		{"DELETE /api/v1/drafts/{id}", users, does(s.deleteDraft)},
		{"POST /api/v1/drafts/{id}/closed", users, does(s.closeDraft)},
		{"POST /api/v1/drafts/convert", users, answers(s.convertText).upTo(maxDraftJSON)},
		{"POST /api/v1/uploads", users, raw(s.upload)},
		{"GET /api/v1/templates", users, answers(s.listTemplates)},
		{"POST /api/v1/templates", users, creates(s.createTemplate)},
		{"PUT /api/v1/templates/{id}", users, does(s.updateTemplate)},
		{"DELETE /api/v1/templates/{id}", users, does(s.deleteTemplate)},
		{"GET /api/v1/uploads/{id}", users, raw(s.getUpload)},
		{"DELETE /api/v1/uploads/{id}", users, does(s.deleteUpload)},
		{"POST /api/v1/messages/send", users, accepts(s.sendMessage)},
		{"GET /api/v1/outbox", users, answers(s.listOutbox)},
		{"POST /api/v1/outbox/{id}/retry", users, does(s.retryOutbox)},
		{"PUT /api/v1/outbox/{id}/time", users, does(s.rescheduleOutbox)},
		{"POST /api/v1/outbox/{id}/edit", users, answers(s.editOutbox)},
		{"DELETE /api/v1/outbox/{id}", users, does(s.discardOutbox)},
		{"GET /api/v1/addresses", users, answers(s.suggestAddresses)},

		{"GET /api/v1/calendars", users, answers(s.listCalendars)},
		{"POST /api/v1/calendars", users, does(s.createCalendar)},
		{"POST /api/v1/calendars/refresh", users, does(s.refreshCalendars)},
		{"PATCH /api/v1/calendars/birthdays", users, does(s.updateBirthdays)},
		{"POST /api/v1/calendars/subscriptions", users, does(s.subscribe)},
		{"POST /api/v1/calendars/subscriptions/look", users, answers(s.lookAtAddress)},
		{"PATCH /api/v1/calendars/subscriptions/{id}", users, does(s.updateSubscription)},
		{"DELETE /api/v1/calendars/subscriptions/{id}", users, does(s.endSubscription)},
		{"PATCH /api/v1/calendars/{id}", users, does(s.updateCalendar)},
		{"DELETE /api/v1/calendars/{id}", users, does(s.deleteCalendar)},
		{"GET /api/v1/calendar/events", users, answers(s.listEvents)},
		{"POST /api/v1/calendar/events", users, creates(s.createEvent).upTo(maxEvent)},
		{"POST /api/v1/calendar/events/undo", users, answers(s.undoDeleteEvent).upTo(maxEvent)},
		{"GET /api/v1/calendar/events/{id}", users, answers(s.getEvent)},
		{"PUT /api/v1/calendar/events/{id}", users, answers(s.updateEvent).upTo(maxEvent)},
		{"DELETE /api/v1/calendar/events/{id}", users, answers(s.deleteEvent).upTo(maxEvent)},
		{"POST /api/v1/calendar/events/{id}/answer", users, answers(s.answerEvent).upTo(maxEvent)},
		{"POST /api/v1/calendar/events/{id}/invite", users, answers(s.inviteAgain).upTo(maxEvent)},
		{"GET /api/v1/tasks/lists", users, answers(s.listTaskLists)},
		{"POST /api/v1/tasks/lists", users, does(s.createTaskList)},
		{"GET /api/v1/tasks", users, answers(s.listTasks)},
		{"POST /api/v1/tasks", users, creates(s.createTask).upTo(maxEvent)},
		{"POST /api/v1/tasks/undo", users, answers(s.undoTask)},
		{"GET /api/v1/tasks/{id}", users, answers(s.getTask)},
		{"PUT /api/v1/tasks/{id}", users, answers(s.updateTask).upTo(maxEvent)},
		{"DELETE /api/v1/tasks/{id}", users, answers(s.deleteTask)},
		{"GET /api/v1/messages/{id}/invitation", users, answers(s.getInvitation)},
		{"POST /api/v1/messages/{id}/invitation", users, answers(s.answerInvitation)},
		{"GET /api/v1/dav/account", users, answers(s.getDAVAccount)}, // calendars and contacts
		{"PUT /api/v1/dav/account", users, answers(s.saveDAVAccount)},
		{"DELETE /api/v1/dav/account", users, does(s.deleteDAVAccount)},

		{"GET /api/v1/address-books", users, answers(s.listAddressBooks)},
		{"POST /api/v1/address-books", users, does(s.createAddressBook)},
		{"POST /api/v1/address-books/refresh", users, does(s.refreshAddressBooks)},
		{"PATCH /api/v1/address-books/{id}", users, does(s.updateAddressBook)},
		{"DELETE /api/v1/address-books/{id}", users, does(s.deleteAddressBook)},
		{"GET /api/v1/contacts", users, answers(s.listContacts)},
		{"POST /api/v1/contacts", users, creates(s.createContact).upTo(maxContact)},
		{"POST /api/v1/contacts/undo", users, answers(s.undoDeleteContact).upTo(maxContact)},
		{"GET /api/v1/contacts/{id}", users, answers(s.getContact)},
		{"PUT /api/v1/contacts/{id}", users, answers(s.updateContact).upTo(maxContact)},
		{"DELETE /api/v1/contacts/{id}", users, answers(s.deleteContact).upTo(maxContact)},
		{"GET /api/v1/contacts/{id}/messages", users, answers(s.listContactMessages)},
		{"GET /api/v1/contacts/{id}/photo", users, raw(s.getContactPhoto)},

		{"GET /api/v1/export", users, raw(s.exportEverything)},
		{"GET /api/v1/calendars/{id}/export", users, raw(s.exportCalendar)},
		{"GET /api/v1/address-books/{id}/export", users, raw(s.exportAddressBook)},
		{"GET /api/v1/import", users, answers(s.getImport)},
		{"POST /api/v1/import", users, raw(s.readImport)},
		{"POST /api/v1/import/{id}/preview", users, answers(s.previewImport).upTo(maxTargets)},
		{"POST /api/v1/import/{id}/start", users, answers(s.startImport).upTo(maxTargets)},
		{"POST /api/v1/import/{id}/undo", users, answers(s.undoImport)},
		{"DELETE /api/v1/import/{id}", users, does(s.stopImport)},

		// Everything else is no route, or a page of the frontend.
		{"/api/", users, raw(notFound)},
		{"/", anyone, raw(s.page)},
	}
}

func notFound(w http.ResponseWriter, _ *http.Request, _ none) {
	writeError(w, http.StatusNotFound, phrase.Untranslated("not found"))
}
