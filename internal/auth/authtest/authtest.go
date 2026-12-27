// Package authtest makes users for tests.
package authtest

import (
	"context"
	"database/sql"
	"testing"
)

// Password is that of every user made here.
const Password = "correct horse battery"

// hash is of Password. Hashing takes long on purpose, but how long is a part of each hash, so that
// this one is checked at once. What users choose never gets one like it.
const hash = "$argon2id$v=19$m=8,t=1,p=1$b25seSBmb3IgdGVzdHMhIQ$l5+1v/4SETBXwhzMuDaUgrpTJehVByjAENvbYqo9g44"

// AddUser creates a user, as auth.Service does. The first one is an administrator.
func AddUser(t testing.TB, db *sql.DB, name string) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), `INSERT INTO users (id, name, password_hash, admin) VALUES (
		1 + max(COALESCE((SELECT MAX(id) FROM users), 0), COALESCE((SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'last_user_id'), 0)),
		?, ?, NOT EXISTS (SELECT 1 FROM users))`, name, hash); err != nil {
		t.Fatal(err)
	}
}
