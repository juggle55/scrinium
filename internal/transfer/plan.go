package transfer

import (
	"context"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Target is where the entries of one source go: into a collection, into a new
// one with a name, or nowhere.
type Target struct {
	CollectionID int64  `json:"collectionId"`
	NewName      string `json:"newName"`
	AccountID    int64  `json:"accountId"` // of the new one
	Color        string `json:"color"`     // #rrggbb, for a new calendar
}

func (t Target) nowhere() bool { return t.CollectionID == 0 && t.NewName == "" }

// Preview says what would happen to the entries of one source.
type Preview struct {
	New  int `json:"new"`
	Same int `json:"same"` // there already, and the same
	// Different are there already, but not the same.
	Different int `json:"different"`
	// Elsewhere are in another calendar or address book of the same account.
	Elsewhere int `json:"elsewhere"`
	// Twice are more than once in the files.
	Twice int `json:"twice"`
	// Examples are titles of those that differ.
	Examples []string `json:"examples"`
}

const maxExamples = 5

// step is what to do with one entry.
type step struct {
	entry *contentline.Entry
	known *davstore.Known // to replace, or nil
	text  string
}

// inCalendars is whether something is an event or a task.
func inCalendars(kind *davstore.Kind) bool { return kind == calendar.Kind || kind == calendar.TaskKind }

func printOf(kind *davstore.Kind, data string) (contentline.Print, bool) {
	if inCalendars(kind) {
		return ics.Print(data)
	}
	return vcard.Print(data)
}

// plan compares the entries of all sources with what the user has. Each account is on its own: what one has does not
// keep it out of another one, so that a file can bring everything from one provider to the next.
func (s *Service) plan(ctx context.Context, userID int64, sources []source, targets []Target) (previews []Preview, steps [][]step, err error) {
	if len(targets) != len(sources) {
		return nil, nil, invalid.New(phrase.ImportNoTarget.Say())
	}
	known := map[*davstore.Kind]map[string][]davstore.Known{}
	type place struct {
		account int64
		kind    *davstore.Kind
		uid     string
	}
	taken := map[place]bool{} // by entries of the files
	previews, steps = make([]Preview, len(sources)), make([][]step, len(sources))
	for i, source := range sources {
		target, kind := targets[i], source.kind
		previews[i].Examples = []string{}
		if target.nowhere() {
			continue
		}
		account := target.AccountID
		if target.CollectionID != 0 {
			to, err := s.kinds[kind].editor.Target(ctx, userID, target.CollectionID)
			if err != nil {
				return nil, nil, err
			}
			account = to.AccountID
		}
		if known[kind] == nil {
			if known[kind], err = s.store.Known(ctx, userID, kind); err != nil {
				return nil, nil, err
			}
		}
		c := comparison{s, userID, kind, account, target.CollectionID, known[kind], nil, map[int64]bool{}}
		for j := range source.Entries {
			entry := &source.Entries[j]
			here := place{account, kind, entry.UID}
			if taken[here] {
				previews[i].Twice++
				continue
			}
			taken[here] = true
			found, elsewhere, err := c.find(ctx, entry)
			if err != nil {
				return nil, nil, err
			}
			switch {
			case found == nil && elsewhere:
				previews[i].Elsewhere++
			case found == nil:
				previews[i].New++
				steps[i] = append(steps[i], step{entry, nil, entry.Text})
			default:
				same, text, err := c.compare(ctx, entry, *found)
				if err != nil {
					return nil, nil, err
				}
				if same {
					previews[i].Same++
					continue
				}
				if previews[i].Different++; len(previews[i].Examples) < maxExamples {
					previews[i].Examples = append(previews[i].Examples, entry.Title)
				}
				steps[i] = append(steps[i], step{entry, found, text})
			}
		}
	}
	return previews, steps, nil
}

// comparison looks for the entries of a file in one collection.
type comparison struct {
	s          *Service
	userID     int64
	kind       *davstore.Kind
	account    int64
	collection int64 // 0 for a new one
	known      map[string][]davstore.Known
	people     map[string]person // by vcard.Traits, see find
	used       map[int64]bool    // objects that belong to an entry already
}

type person struct {
	uid string
	davstore.Known
}

func (c *comparison) find(ctx context.Context, entry *contentline.Entry) (found *davstore.Known, elsewhere bool, err error) {
	for _, k := range c.known[entry.UID] {
		if k.CollectionID == c.collection {
			c.used[k.ID] = true
			return &k, false, nil
		}
		elsewhere = elsewhere || k.AccountID == c.account
	}
	if elsewhere || !entry.Invented || c.collection == 0 || inCalendars(c.kind) {
		return nil, elsewhere, nil
	}
	if c.people == nil {
		c.people = map[string]person{}
		byID := map[int64]person{}
		for uid, list := range c.known {
			for _, k := range list {
				byID[k.ID] = person{uid, k}
			}
		}
		if err := c.s.store.Each(ctx, c.collection, func(id int64, data string) error {
			if p, ok := byID[id]; ok {
				for _, trait := range vcard.Traits(data) {
					c.people[trait] = p
				}
			}
			return nil
		}); err != nil {
			return nil, false, err
		}
	}
	for _, trait := range vcard.Traits(entry.Text) {
		if p, ok := c.people[trait]; ok && !c.used[p.ID] {
			c.used[p.ID] = true
			return &p.Known, false, nil
		}
	}
	return nil, false, nil
}

// compare returns the text that would replace what is there.
func (c *comparison) compare(ctx context.Context, entry *contentline.Entry, k davstore.Known) (same bool, text string, err error) {
	data, err := c.s.store.Data(ctx, c.userID, k.ID)
	if err != nil {
		return false, "", err
	}
	want, text := entry.Print, entry.Text
	if entry.Invented && !inCalendars(c.kind) {
		// It is the person that has been found, whatever its UID is.
		if card, err := vcard.Parse(data); err == nil && card.UID != "" && card.UID != entry.UID {
			text = vcard.WithUID(text, card.UID)
			want, _ = vcard.Print(text)
		}
	}
	is, ok := printOf(c.kind, data)
	return ok && is == want, text, nil
}
