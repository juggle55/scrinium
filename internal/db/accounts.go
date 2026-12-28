package db

import (
	"context"
	"database/sql"
	"fmt"
)

// The queries here are not in a .sql file for sqlc: they are about a schema that exists only in the
// middle of an update.

// sealLogins seals the secrets that 0044 has moved from accounts and dav_accounts to logins. The texts
// are those that Scrinium has used until then, and from then on, see accounts.sealContext.
func sealLogins(ctx context.Context, tx *sql.Tx, key *keyring) error {
	type login struct {
		id       int64
		sealed   []byte
		from, to string
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.id, l.secret_enc, l.account_id, a.user_id, COALESCE(l.oauth_provider, ''), m.account_id IS NOT NULL
		FROM logins AS l JOIN accounts AS a ON a.id = l.account_id LEFT JOIN mail_settings AS m ON m.login_id = l.id WHERE l.secret_enc IS NOT NULL ORDER BY l.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var list []login
	for rows.Next() {
		var l login
		var account, user int64
		var provider string
		var mail bool
		if err := rows.Scan(&l.id, &l.sealed, &account, &user, &provider, &mail); err != nil {
			return err
		}
		switch l.to = fmt.Sprintf("login:%d:password", l.id); {
		case !mail:
			l.from = fmt.Sprintf("dav:%d:password", user)
		case provider != "":
			l.from, l.to = fmt.Sprintf("account:%d:oauth:%s", account, provider), fmt.Sprintf("login:%d:oauth:%s", l.id, provider)
		default:
			l.from = fmt.Sprintf("account:%d:secret", account)
		}
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, l := range list {
		next, err := key.move(l.sealed, l.from, l.to)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE logins SET secret_enc = ? WHERE id = ?`, next, l.id); err != nil {
			return err
		}
	}
	return nil
}
