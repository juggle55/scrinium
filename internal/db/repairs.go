package db

// repair is something that a migration changes because it does not fit a new rule. It is
// counted before, for the log, so that nothing changes silently.
type repair struct {
	what, count string
	rows        int
}

// repairs belong to the migrations with these versions. The queries are not in a .sql file
// for sqlc: they are about a schema that exists only in the middle of an update.
var repairs = map[int][]repair{
	42: {
		{what: "folders with an unknown purpose, which are ordinary ones now", count: `SELECT COUNT(*) FROM mailboxes WHERE role NOT IN ('inbox', 'sent', 'drafts', 'trash', 'junk', 'archive', 'later')`},
	},
	43: {
		{what: "users with an unknown order of contacts, who have the usual one now", count: `SELECT COUNT(*) FROM users WHERE contact_order NOT IN ('last', 'first')`},
		{what: "users with an unknown choice for notifications, which say as little as possible now", count: `SELECT COUNT(*) FROM users WHERE notify_detail NOT IN ('subject', 'sender', 'none')`},
		{what: "users with neither light nor dark, who have what their device says now", count: `SELECT COUNT(*) FROM users WHERE color_mode NOT IN ('system', 'light', 'dark')`},
		{what: "drafts with an unknown notice, which have none now", count: `SELECT COUNT(*) FROM drafts WHERE notice NOT IN ('', 'changedElsewhere', 'changedTwice', 'notOnServer', 'copyRefused', 'copyUnknown')`},
		{what: "drafts with two times to remind, of which the exact one stays", count: `SELECT COUNT(*) FROM drafts WHERE remind_after <> 0 AND remind_at <> ''`},
		{what: "messages that were put away in an unknown state, which come back when they are due", count: `SELECT COUNT(*) FROM later WHERE state NOT IN ('away', 'returning', 'back')`},
		{what: "unsent messages whose error has moved to another column", count: `SELECT COUNT(*) FROM outbox WHERE error <> '' AND error_text = ''`},
	},
	44: {
		{what: "accounts that sign in with a provider nobody knows, whose password has to be entered", count: `SELECT COUNT(*) FROM accounts WHERE auth_method = 'xoauth2' AND oauth_provider IS NULL`},
		{what: "accounts with an unknown encryption for the server of rules, which have the usual one now", count: `SELECT COUNT(*) FROM accounts WHERE sieve_security NOT IN ('', 'tls', 'starttls', 'none')`},
		{what: "accounts without a colour, which have the usual one now", count: `SELECT COUNT(*) FROM accounts WHERE COALESCE(color, '') = ''`},
	},
}
