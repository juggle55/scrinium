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
}
