// Package push sends notifications to browsers, also while Scrinium is not
// open there. They go through the push service of the browser's maker, which
// cannot read them.
package push

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
	"github.com/juggle55/scrinium/internal/secrets"
)

const (
	maxDevices  = 20 // per user
	maxEndpoint = 2048
	maxName     = 60
	keyContext  = "push:key"
)

// ErrNoDevice means that a device is not registered, or not any more.
var ErrNoDevice = errors.New("no such device")

// Subscription is what a browser gives out for sending to it.
type Subscription struct {
	Endpoint string `json:"endpoint"` // at the push service
	P256DH   string `json:"p256dh"`   // the browser's key
	Auth     string `json:"auth"`     // a secret for the encryption
}

// NewDevice registers the browser that sends it.
type NewDevice struct {
	Subscription Subscription `json:"subscription"`
	Name         string       `json:"name"`
	// Language is the one the interface has there.
	Language string `json:"language"`
	// TimeZone is where the browser is, such as Europe/Berlin.
	TimeZone string `json:"timeZone"`
}

// Device is a browser that gets notifications.
type Device struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	// LastSentAt is when a notification was last sent there, or empty.
	LastSentAt string `json:"lastSentAt"`
	// Current is the browser that asks.
	Current bool `json:"current"`
}

// Store has the devices and the key that signs messages to them.
type Store struct {
	db  *sql.DB
	box *secrets.Box

	mu     sync.Mutex
	signer *signer
}

// NewStore returns a Store. Without a box, there are no notifications.
func NewStore(database *sql.DB, box *secrets.Box) *Store { return &Store{db: database, box: box} }

// getSigner returns the key. A missing one is made, and one that was sealed with
// another secret key is replaced. Nobody can use the devices of that time.
func (s *Store) getSigner(ctx context.Context) (*signer, error) {
	if s.box == nil {
		return nil, secrets.ErrNoKey
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signer != nil {
		return s.signer, nil
	}
	var made *signer
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var sealed []byte
		err := tx.QueryRowContext(ctx, `SELECT key_enc FROM push_key`).Scan(&sealed)
		if err == nil {
			raw, err := s.box.Open(sealed, keyContext)
			if err == nil {
				made, err = parseSigner(raw)
				return err
			}
			if !errors.Is(err, secrets.ErrOtherKey) {
				return err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		if made, err = newSigner(); err != nil {
			return err
		}
		raw, err := made.key.Bytes()
		if err != nil {
			return err
		}
		if sealed, err = s.box.Seal(raw, keyContext); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_devices`); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO push_key (id, key_enc) VALUES (1, ?)`, sealed)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.signer = made
	return made, nil
}

// PublicKey is what a browser needs for registering. It is empty if Scrinium has
// no secret key.
func (s *Store) PublicKey(ctx context.Context) (string, error) {
	signer, err := s.getSigner(ctx)
	if errors.Is(err, secrets.ErrNoKey) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return signer.publicKey()
}

func (sub Subscription) check() (hash []byte, err error) {
	unusable := invalid.New(phrase.PushUnusable.Say())
	u, err := url.Parse(sub.Endpoint)
	if err != nil || len(sub.Endpoint) > maxEndpoint || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, unusable
	}
	key, err := encoding.DecodeString(sub.P256DH)
	if err != nil {
		return nil, unusable
	}
	if _, err := ecdh.P256().NewPublicKey(key); err != nil {
		return nil, unusable
	}
	if auth, err := encoding.DecodeString(sub.Auth); err != nil || len(auth) != 16 {
		return nil, unusable
	}
	sum := sha256.Sum256([]byte(sub.Endpoint))
	return sum[:], nil
}

// Neither another user nor another browser can take over a sealed subscription.
func subscriptionContext(userID int64, hash []byte) string {
	return fmt.Sprintf("push:%d:%x", userID, hash)
}

// Register turns on notifications for the browser with this session, or renews
// what is known about it. contact is Scrinium's own address.
func (s *Store) Register(ctx context.Context, userID, sessionID int64, d NewDevice, contact string) error {
	hash, err := d.Subscription.check()
	if err != nil {
		return err
	}
	if _, err := s.getSigner(ctx); err != nil { // may remove outdated devices
		return err
	}
	text, err := json.Marshal(d.Subscription)
	if err != nil {
		return err
	}
	sealed, err := s.box.Seal(text, subscriptionContext(userID, hash))
	if err != nil {
		return err
	}
	zone := d.TimeZone
	if _, err := time.LoadLocation(zone); err != nil || zone == "Local" {
		zone = "" // the one from before is better than nothing
	}
	name := []rune(quote.Line(d.Name))
	name = name[:min(len(name), maxName)]
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		// The same browser with an earlier login, perhaps of someone else.
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_devices WHERE endpoint_hash = ? AND session_id <> ?`, hash, sessionID); err != nil {
			return err
		}
		var others int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_devices WHERE user_id = ? AND session_id <> ?`, userID, sessionID).Scan(&others); err != nil {
			return err
		}
		if others >= maxDevices {
			return invalid.New(phrase.PushTooMany.Say(fmt.Sprint(maxDevices)))
		}
		// Reminders start with the first device. What was due before is not made
		// up for.
		if _, err := tx.ExecContext(ctx, `UPDATE users SET time_zone = COALESCE(NULLIF(?, ''), time_zone),
			reminders_since = iif(EXISTS (SELECT 1 FROM push_devices WHERE user_id = users.id), reminders_since, ?) WHERE id = ?`,
			zone, time.Now().Unix(), userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (session_id) DO UPDATE SET endpoint_hash = excluded.endpoint_hash, subscription_enc = excluded.subscription_enc,
				contact = excluded.contact, name = excluded.name, language = excluded.language`,
			userID, sessionID, hash, sealed, contact, string(name), d.Language, db.Timestamp(time.Now()))
		return err
	})
}

// A login that has ended may still be in the table for an hour.
const alive = ` FROM push_devices AS d JOIN sessions AS s ON s.id = d.session_id WHERE s.expires_at > ? `

// Devices returns the devices of a user, oldest first.
func (s *Store) Devices(ctx context.Context, userID, sessionID int64) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.name, d.created_at, d.last_sent_at, d.session_id = ?`+alive+`AND d.user_id = ? ORDER BY d.id`,
		sessionID, db.Timestamp(time.Now()), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Name, &d.CreatedAt, &d.LastSentAt, &d.Current); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// Remove turns off notifications for a device.
func (s *Store) Remove(ctx context.Context, userID, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_devices WHERE user_id = ? AND id = ?`, userID, id)
	return err
}

// Silent returns the accounts that do not notify.
func (s *Store) Silent(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM accounts WHERE user_id = ? AND NOT notify ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetNotify decides whether an account notifies.
func (s *Store) SetNotify(ctx context.Context, userID, accountID int64, notify bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE accounts SET notify = ? WHERE id = ? AND user_id = ?`, notify, accountID, userID)
	return err
}

// target is a device with everything that sending needs.
type target struct {
	id        int64
	endpoint  *url.URL
	key, auth []byte
	contact   string
	language  string // of the user, otherwise of the browser
	detail    string
	unread    int // for the icon, or -1
}

// targetIDs returns the devices to notify of an account, or of nothing
// particular with accountID 0.
func (s *Store) targetIDs(ctx context.Context, userID, accountID int64) (ids []int64, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id`+alive+`AND d.user_id = ? AND (? = 0 OR EXISTS (
		SELECT 1 FROM accounts WHERE id = ? AND user_id = d.user_id AND enabled AND notify)) ORDER BY d.id`,
		db.Timestamp(time.Now()), userID, accountID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// deviceOf returns the device of a session, or ErrNoDevice.
func (s *Store) deviceOf(ctx context.Context, userID, sessionID int64) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id FROM push_devices WHERE user_id = ? AND session_id = ?`, userID, sessionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoDevice
	}
	return id, err
}

// target loads a device right before sending: its user may have logged out.
func (s *Store) target(ctx context.Context, id int64) (t target, err error) {
	var userID int64
	var hash, sealed []byte
	err = s.db.QueryRowContext(ctx, `SELECT d.user_id, d.endpoint_hash, d.subscription_enc, d.contact,
		(SELECT COALESCE(NULLIF(language, ''), d.language) FROM users WHERE id = d.user_id),
		(SELECT notify_detail FROM users WHERE id = d.user_id),
		(SELECT iif(unread_badge, (SELECT COUNT(*) FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
			WHERE a.user_id = users.id AND a.enabled AND a.notify AND b.role = 'inbox' AND NOT m.seen), -1) FROM users WHERE id = d.user_id)`+alive+`AND d.id = ?`, db.Timestamp(time.Now()), id).
		Scan(&userID, &hash, &sealed, &t.contact, &t.language, &t.detail, &t.unread)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoDevice
	}
	if err != nil {
		return t, err
	}
	text, err := s.box.Open(sealed, subscriptionContext(userID, hash))
	if err != nil {
		return t, err
	}
	var sub Subscription
	if err := json.Unmarshal(text, &sub); err != nil {
		return t, err
	}
	t.id = id
	if t.endpoint, err = url.Parse(sub.Endpoint); err != nil {
		return t, errors.New("invalid endpoint") // the error would contain it
	}
	if t.key, err = encoding.DecodeString(sub.P256DH); err != nil {
		return t, err
	}
	t.auth, err = encoding.DecodeString(sub.Auth)
	return t, err
}

func (s *Store) forget(ctx context.Context, t target) error {
	// Not if the browser has renewed its subscription meanwhile.
	hash := sha256.Sum256([]byte(t.endpoint.String()))
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_devices WHERE id = ? AND endpoint_hash = ?`, t.id, hash[:])
	return err
}

func (s *Store) sent(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE push_devices SET last_sent_at = ? WHERE id = ?`, db.Timestamp(time.Now()), id)
	return err
}
