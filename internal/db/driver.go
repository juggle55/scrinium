package db

// modernc.org/sqlite is a pure-Go SQLite: no cgo, so the binary is fully
// static and runs in a distroless image. It registers itself as "sqlite".
import _ "modernc.org/sqlite"

const driverName = "sqlite"

// dsn builds the connection string. Pragmas are applied to every connection:
//   - WAL lets readers continue while the sync engine writes.
//   - foreign_keys enforces the ON DELETE CASCADE rules in the schema.
//   - busy_timeout waits instead of failing when the database is locked.
//   - synchronous=NORMAL is safe with WAL and much faster than FULL.
//   - recursive_triggers makes INSERT OR REPLACE tell the search index which
//     rows it removed.
//   - journal_size_limit gives the space of the -wal file back after a large change.
//     Without it, the file stays as large as it has ever been.
//   - _txlock=immediate takes the write lock at BEGIN, avoiding upgrade deadlocks.
func dsn(path string) string {
	return "file:" + path +
		"?_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(1)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=recursive_triggers(1)" +
		"&_pragma=journal_size_limit(16777216)" +
		"&_txlock=immediate"
}
