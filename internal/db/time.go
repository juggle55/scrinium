package db

import (
	"database/sql"
	"database/sql/driver"
	"time"
)

// Time is a time as the database has it: Unix milliseconds. It is a type of its own, so that nobody takes seconds or a text for it.
// sqlc uses it for all columns with a time, see sqlc.yaml.
type Time int64

// At returns a time for the database, which has no fractions of a millisecond.
func At(t time.Time) Time { return Time(t.UnixMilli()) }

// Time is always in UTC.
func (t Time) Time() time.Time { return time.UnixMilli(int64(t)).UTC() }

// String is what the browser gets, with three digits after the second.
func (t Time) String() string { return t.Time().Format("2006-01-02T15:04:05.000Z") }

// Seconds is the same without fractions. The times of messages have none, as in IMAP.
func (t Time) Seconds() string { return t.Time().Format(time.RFC3339) }

// MaybeTime is for a column that can have none (NULL).
type MaybeTime struct {
	Time
	Valid bool
}

// Maybe returns a time for the database, or none for the zero value.
func Maybe(t time.Time) MaybeTime {
	if t.IsZero() {
		return MaybeTime{}
	}
	return MaybeTime{At(t), true}
}

// Some is a time that there is.
func (t Time) Some() MaybeTime { return MaybeTime{t, true} }

// OrNone is for expressions of SQL that have 0 if there is none, because sqlc needs a number there.
func OrNone(n int64) MaybeTime { return MaybeTime{Time(n), n != 0} }

// Get returns the zero value if there is none.
func (m MaybeTime) Get() time.Time {
	if !m.Valid {
		return time.Time{}
	}
	return m.Time.Time()
}

// String is empty if there is none.
func (m MaybeTime) String() string {
	if !m.Valid {
		return ""
	}
	return m.Time.String()
}

// Seconds is empty if there is none.
func (m MaybeTime) Seconds() string {
	if !m.Valid {
		return ""
	}
	return m.Time.Seconds()
}

// Scan reads a column.
func (m *MaybeTime) Scan(value any) error {
	var n sql.NullInt64
	err := n.Scan(value)
	*m = MaybeTime{Time(n.Int64), n.Valid}
	return err
}

// Value is what is stored.
func (m MaybeTime) Value() (driver.Value, error) {
	if !m.Valid {
		return nil, nil
	}
	return int64(m.Time), nil
}
