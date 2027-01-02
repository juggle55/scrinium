package send

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/mail/send/queries"
)

// What the copies of drafts needed before 0055 has divided the table: the queries of that time.
const (
	toCopyBefore = `SELECT drafts.id FROM drafts JOIN accounts AS a ON a.id = drafts.account_id JOIN mail_settings AS s ON s.account_id = a.id
		WHERE a.enabled AND NOT a.read_only AND s.save_drafts AND edited = 1 AND superseded_by = 0 AND version <> copied AND notice <> 'copyUnknown'
			AND NOT EXISTS (SELECT 1 FROM outbox WHERE draft_id = drafts.id)`
	toDeleteBefore = `SELECT c.id FROM draft_copies AS c JOIN accounts AS a ON a.id = c.account_id JOIN mail_settings AS s ON s.account_id = a.id
		LEFT JOIN drafts AS d ON d.id = c.draft_id LEFT JOIN mail_settings AS n ON n.account_id = d.account_id
		WHERE a.enabled AND NOT a.read_only AND (d.id IS NULL OR d.edited = 0
			OR NOT s.save_drafts AND (NOT c.adopted OR d.version <> d.copied)
			OR n.account_id <> a.id AND NOT n.save_drafts
			OR c.uid <> 0 AND EXISTS (SELECT 1 FROM draft_copies AS x WHERE x.draft_id = d.id AND x.account_id = n.account_id AND x.uid <> 0
				AND (x.id > c.id OR n.account_id <> a.id)))`
	toCompareBefore = `SELECT drafts.id FROM drafts JOIN accounts AS a ON a.id = drafts.account_id JOIN mail_settings AS s ON s.account_id = a.id
		WHERE a.id = 1 AND a.enabled AND NOT a.read_only AND s.save_drafts AND superseded_by = 0 AND message_id <> '' AND notice <> 'copyUnknown'
			AND NOT EXISTS (SELECT 1 FROM outbox WHERE draft_id = drafts.id)
			AND NOT EXISTS (SELECT 1 FROM draft_copies AS c JOIN mailboxes AS b ON b.account_id = c.account_id AND b.name = c.mailbox AND b.uidvalidity = c.uidvalidity
				LEFT JOIN messages AS m ON m.mailbox_id = b.id AND m.uid = c.uid
				WHERE c.draft_id = drafts.id AND c.uid <> 0 AND iif(m.id IS NULL, COALESCE(b.uidnext, 0) <= c.uid, (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'))
			AND (EXISTS (SELECT 1 FROM draft_copies AS c WHERE c.draft_id = drafts.id AND c.uid <> 0)
				OR EXISTS (SELECT 1 FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
					WHERE m.message_id = drafts.message_id AND b.account_id = a.id AND b.role = 'drafts' AND (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'))`
)

// An update uploads no copy of a draft a second time, and deletes none that would have stayed.
func TestCopiesAfterAnUpdate(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 53)
	draft := func(id, edited, version, copied int, messageID, notice string, by int) string {
		return fmt.Sprintf(`INSERT INTO drafts (id, user_id, account_id, subject, edited, created_at, updated_at, message_id, version, copied, notice, superseded_by)
			VALUES (%d, 1, 1, 's', %d, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '%s', %d, %d, '%s', %d)`, id, edited, messageID, version, copied, notice, by)
	}
	copied := func(id int, draft string, uid int) string {
		return fmt.Sprintf(`INSERT INTO draft_copies (id, account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid) VALUES (%d, 1, %s, 'm', 'd', iif(%d = 0, '', 'Drafts'), iif(%[3]d = 0, 0, 9), %[3]d)`, id, draft, uid)
	}
	dbtest.Exec(t, path,
		`DELETE FROM draft_copies`, `UPDATE mail_settings SET save_drafts = 1`, `UPDATE accounts SET enabled = 1, read_only = 0`, `DELETE FROM drafts WHERE id < 30 AND id NOT IN (SELECT draft_id FROM outbox WHERE draft_id IS NOT NULL)`,
		`INSERT INTO mailboxes (id, account_id, name, delimiter, role, uidvalidity, uidnext) VALUES (19, 1, 'Drafts', '/', 'drafts', 9, 50)`,
		`INSERT INTO messages (mailbox_id, uid, received_at, flags, conversation) VALUES (19, 31, '2026-12-01T10:00:00Z', '\Draft', 1), (19, 32, '2026-12-01T10:00:00Z', '\Draft', 1), (19, 41, '2026-12-01T10:00:00Z', '\Draft', 1)`,
		draft(30, 0, 3, 2, "a@x", "", 0), copied(300, "30", 30), // emptied
		draft(31, 1, 5, 5, "b@x", "", 0), copied(310, "31", 31), // as on the server
		draft(32, 1, 6, 5, "c@x", "", 0), copied(320, "32", 32), // changed since
		draft(33, 1, 1, -1, "d@x", "", 0), copied(330, "33", 0), // being stored right now
		draft(34, 1, 2, -1, "", "", 31), // has a newer version elsewhere
		draft(35, 1, 2, 1, "e@x", "copyUnknown", 0), copied(350, "35", 0),
		draft(36, 1, 4, 4, "f@x", "", 0), copied(360, "36", 40), copied(361, "36", 41), // the old copy was not deleted yet
		copied(370, "NULL", 42),          // discarded
		draft(38, 1, 1, -1, "", "", 0),   // never stored
		draft(39, 1, 2, 2, "g@x", "", 0), // deleted elsewhere
		copied(390, "39", 43),
	)
	ids := func(list []int64, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(list)
		return fmt.Sprint(list)
	}
	const toCopy, toDelete, toCompare = "[32 33 38]", "[300 360 370]", "[30 39]"

	before, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{toCopyBefore: toCopy, toDeleteBefore: toDelete, toCompareBefore: toCompare} {
		var list []int64
		for _, row := range dbtest.Rows(t, before, query) {
			var id int64
			fmt.Sscanf(row["id"], "int64 %d", &id) //nolint:errcheck
			list = append(list, id)
		}
		if got := ids(list, nil); got != want {
			t.Errorf("before the update %s, want %s for\n%.120s", got, want, query)
		}
	}
	before.Close()

	database, err := db.Open(t.Context(), path, db.WithKey(dbtest.Box()))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	q, ctx := queries.New(database), context.Background()
	drafts, err := q.DraftsToCopy(ctx)
	var list []int64
	for _, d := range drafts {
		list = append(list, d.ID)
	}
	if got := ids(list, err); got != toCopy {
		t.Errorf("drafts to copy: %s, were %s", got, toCopy)
	}
	copies, err := q.CopiesToDelete(ctx)
	list = nil
	for _, c := range copies {
		list = append(list, c.ID)
	}
	if got := ids(list, err); got != toDelete {
		t.Errorf("copies to delete: %s, were %s", got, toDelete)
	}
	if got := ids(q.DraftsToCompare(ctx, 1)); got != toCompare {
		t.Errorf("drafts to compare: %s, were %s", got, toCompare)
	}
}
