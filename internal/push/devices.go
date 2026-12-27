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
	"github.com/juggle55/scrinium/internal/push/queries"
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
	q   *queries.Queries
	box *secrets.Box

	mu     sync.Mutex
	signer *signer
}

// NewStore returns a Store. Without a box, there are no notifications.
func NewStore(database *sql.DB, box *secrets.Box) *Store {
	return &Store{db: database, q: queries.New(database), box: box}
}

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
		q := s.q.WithTx(tx)
		sealed, err := q.SignerKey(ctx)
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
		if err := q.DeleteAllDevices(ctx); err != nil {
			return err
		}
		return q.SetSignerKey(ctx, sealed)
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
		q := s.q.WithTx(tx)
		// The same browser with an earlier login, perhaps of someone else.
		if err := q.DeleteOtherDevice(ctx, queries.DeleteOtherDeviceParams{EndpointHash: hash, SessionID: sessionID}); err != nil {
			return err
		}
		others, err := q.CountOtherDevices(ctx, queries.CountOtherDevicesParams{UserID: userID, SessionID: sessionID})
		if err != nil {
			return err
		}
		if others >= maxDevices {
			return invalid.New(phrase.PushTooMany.Say(fmt.Sprint(maxDevices)))
		}
		if err := q.StartReminders(ctx, queries.StartRemindersParams{TimeZone: zone, Now: time.Now().Unix(), UserID: userID}); err != nil {
			return err
		}
		return q.PutDevice(ctx, queries.PutDeviceParams{
			UserID: userID, SessionID: sessionID, EndpointHash: hash, SubscriptionEnc: sealed, Contact: contact,
			Name: string(name), Language: d.Language, CreatedAt: db.Timestamp(time.Now()),
		})
	})
}

// Devices returns the devices of a user, oldest first.
func (s *Store) Devices(ctx context.Context, userID, sessionID int64) ([]Device, error) {
	rows, err := s.q.Devices(ctx, queries.DevicesParams{SessionID: sessionID, Now: db.Timestamp(time.Now()), UserID: userID})
	if err != nil {
		return nil, err
	}
	list := []Device{}
	for _, d := range rows {
		list = append(list, Device{ID: d.ID, Name: d.Name, CreatedAt: d.CreatedAt, LastSentAt: d.LastSentAt, Current: d.Current})
	}
	return list, nil
}

// Remove turns off notifications for a device.
func (s *Store) Remove(ctx context.Context, userID, id int64) error {
	return s.q.DeleteDevice(ctx, queries.DeleteDeviceParams{UserID: userID, ID: id})
}

// Silent returns the accounts that do not notify.
func (s *Store) Silent(ctx context.Context, userID int64) ([]int64, error) {
	ids, err := s.q.SilentAccounts(ctx, userID)
	if err != nil {
		return nil, err
	}
	return append([]int64{}, ids...), nil // not nil: it becomes [] in JSON
}

// SetNotify decides whether an account notifies.
func (s *Store) SetNotify(ctx context.Context, userID, accountID int64, notify bool) error {
	return s.q.SetNotify(ctx, queries.SetNotifyParams{Notify: notify, ID: accountID, UserID: userID})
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
func (s *Store) targetIDs(ctx context.Context, userID, accountID int64) ([]int64, error) {
	return s.q.DevicesToNotify(ctx, queries.DevicesToNotifyParams{Now: db.Timestamp(time.Now()), UserID: userID, AccountID: accountID})
}

// others returns who else wants to hear of new mail in an account that is shared with them.
func (s *Store) others(ctx context.Context, accountID int64) ([]int64, error) {
	return s.q.OthersToNotify(ctx, accountID)
}

// deviceOf returns the device of a session, or ErrNoDevice.
func (s *Store) deviceOf(ctx context.Context, userID, sessionID int64) (id int64, err error) {
	id, err = s.q.DeviceOf(ctx, queries.DeviceOfParams{UserID: userID, SessionID: sessionID})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoDevice
	}
	return id, err
}

// target loads a device right before sending: its user may have logged out.
func (s *Store) target(ctx context.Context, id int64) (t target, err error) {
	d, err := s.q.Target(ctx, queries.TargetParams{Now: db.Timestamp(time.Now()), ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoDevice
	}
	if err != nil {
		return t, err
	}
	t = target{contact: d.Contact, language: d.Language, detail: d.NotifyDetail, unread: int(d.Unread)}
	text, err := s.box.Open(d.SubscriptionEnc, subscriptionContext(d.UserID, d.EndpointHash))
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

// Unread is the number for the icon of the browser with this session. It is nil if the user wants none.
func (s *Store) Unread(ctx context.Context, userID, sessionID int64) (*int, error) {
	id, err := s.deviceOf(ctx, userID, sessionID)
	if errors.Is(err, ErrNoDevice) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t, err := s.target(ctx, id)
	if errors.Is(err, ErrNoDevice) || t.unread < 0 {
		return nil, nil
	}
	return &t.unread, err
}

func (s *Store) forget(ctx context.Context, t target) error {
	hash := sha256.Sum256([]byte(t.endpoint.String()))
	return s.q.ForgetSubscription(ctx, queries.ForgetSubscriptionParams{ID: t.id, EndpointHash: hash[:]})
}

func (s *Store) sent(ctx context.Context, id int64) error {
	return s.q.SetLastSent(ctx, queries.SetLastSentParams{LastSentAt: db.Timestamp(time.Now()), ID: id})
}
