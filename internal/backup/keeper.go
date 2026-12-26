package backup

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	hour  = 3 // of the night, when nobody waits for anything
	every = 10 * time.Minute
	// retry is how long to wait after one has failed.
	retry = time.Hour
)

// Keeper makes a backup every night, and deletes the oldest ones. A nil one makes none.
type Keeper struct {
	database, dir string
	keep          int
	now           func() time.Time

	mu       sync.Mutex
	failed   phrase.Text // of the last try
	failedAt time.Time
}

// NewKeeper keeps the last backups of the database in dir.
func NewKeeper(database, dir string, keep int) *Keeper {
	return &Keeper{database: database, dir: dir, keep: keep, now: time.Now}
}

// State is what administrators see of the backups.
type State struct {
	// Enabled is whether Scrinium makes backups by itself.
	Enabled bool `json:"enabled"`
	// LastAt is empty if there is none.
	LastAt string `json:"lastAt,omitempty"`
	Size   int64  `json:"size"` // of the last one, in bytes
	// Error is why the last try has failed. It is missing if it has not.
	Error phrase.Text `json:"error,omitempty"`
}

// State reads the directory, so it also knows the backups from before the start.
func (k *Keeper) State() State {
	if k == nil {
		return State{}
	}
	out := State{Enabled: true}
	k.mu.Lock()
	out.Error = k.failed
	k.mu.Unlock()
	names, err := k.names(k.now())
	if err != nil && out.Error == nil {
		out.Error = explain(err)
	}
	if len(names) > 0 {
		if info, err := os.Stat(filepath.Join(k.dir, names[len(names)-1])); err == nil {
			out.LastAt, out.Size = info.ModTime().UTC().Format(time.RFC3339), info.Size()
		}
	}
	return out
}

// Run works until ctx ends.
func (k *Keeper) Run(ctx context.Context) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		k.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// look makes a backup if one is due, also one for a night that was missed.
func (k *Keeper) look(ctx context.Context) {
	now := k.now()
	k.mu.Lock()
	failedAt := k.failedAt
	k.mu.Unlock()
	if !failedAt.IsZero() && now.Sub(failedAt).Abs() < retry {
		return
	}
	made, err := k.makeDue(ctx, now)
	if ctx.Err() != nil {
		return // stopped, the next start makes up for it
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err != nil {
		k.failed, k.failedAt = explain(err), now
		slog.Error("backup failed", "err", err)
		return
	}
	k.failed, k.failedAt = nil, time.Time{}
	if made != "" {
		slog.Info("backup made", "file", made)
	}
}

func (k *Keeper) makeDue(ctx context.Context, now time.Time) (made string, err error) {
	names, err := k.names(now)
	if err != nil {
		return "", err
	}
	due := now
	if now.Hour() < hour {
		due = now.AddDate(0, 0, -1)
	}
	if len(names) > 0 && names[len(names)-1] >= nameFor(due) {
		return "", nil
	}
	name := nameFor(now)
	if _, err := Make(ctx, k.database, filepath.Join(k.dir, name), now); err != nil {
		return "", err
	}
	// Only now, so that there is never one less.
	names = append(names, name)
	var failed error
	for _, old := range names[:max(0, len(names)-k.keep)] {
		failed = errors.Join(failed, os.Remove(filepath.Join(k.dir, old)))
	}
	return name, errors.Join(failed, k.deletePartial())
}

func nameFor(day time.Time) string { return "scrinium-" + day.Format(time.DateOnly) + ".db" }

var ownName = regexp.MustCompile(`^scrinium-(\d{4}-\d{2}-\d{2})\.db$`)

// isOwn is whether a name is exactly one that nameFor makes. Nothing else is touched.
func isOwn(name string) bool {
	m := ownName.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	_, err := time.Parse(time.DateOnly, m[1])
	return err == nil
}

// names returns the backups in the directory, the oldest first. Those with a date that is still
// to come are from a time when the clock was wrong. They stay, but do not stand for a night.
func (k *Keeper) names(now time.Time) ([]string, error) {
	return k.list(func(name string) bool { return isOwn(name) && name <= nameFor(now) })
}

func (k *Keeper) list(want func(name string) bool) (names []string, err error) {
	entries, err := os.ReadDir(k.dir) // sorted, and so are the dates
	for _, e := range entries {
		if e.Type().IsRegular() && want(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, err
}

// deletePartial removes what is left of backups that were interrupted on other days.
func (k *Keeper) deletePartial() error {
	names, err := k.list(func(name string) bool {
		base, found := strings.CutSuffix(name, partial)
		return found && isOwn(base)
	})
	for _, name := range names {
		err = errors.Join(err, os.Remove(filepath.Join(k.dir, name)))
	}
	return err
}

// explain says to administrators what they can do. The log has the details.
func explain(err error) phrase.Text {
	switch {
	case errors.Is(err, ErrNoRoom):
		return phrase.BackupNoRoom.Say()
	case errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist):
		return phrase.BackupNotWritable.Say()
	case errors.Is(err, ErrDamaged):
		return phrase.BackupDamaged.Say()
	}
	return phrase.BackupFailed.Say()
}
