package dav

import (
	"context"
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// Content is what a collection holds, and the words that CalDAV and CardDAV
// have for it.
type Content struct {
	wellKnown  string // where to look first (RFC 6764)
	home       string // the property with the place of the collections
	homes      func(Prop) *hrefs
	properties string // of a collection, besides those that all have
	is         func(Prop) bool
	multiget   string
	data       string
}

var (
	// Calendars for events and tasks (RFC 4791).
	Calendars = &Content{
		wellKnown: "/.well-known/caldav", home: "C:calendar-home-set", homes: func(p Prop) *hrefs { return p.CalendarHomes },
		properties: `<A:calendar-color/><C:supported-calendar-component-set/>`, is: func(p Prop) bool { return p.holds("VEVENT") || p.holds("VTODO") },
		multiget: "C:calendar-multiget", data: "C:calendar-data",
	}
	// AddressBooks for contacts (RFC 6352).
	AddressBooks = &Content{
		wellKnown: "/.well-known/carddav", home: "R:addressbook-home-set", homes: func(p Prop) *hrefs { return p.AddressBookHomes },
		is:       func(p Prop) bool { return p.ResourceType != nil && p.ResourceType.AddressBook != nil },
		multiget: "R:addressbook-multiget", data: "R:address-data",
	}
)

// Collection is a calendar or an address book on the server.
type Collection struct {
	Path     string
	Name     string
	Color    string // #rrggbb or #rrggbbaa, empty if the server has none
	ReadOnly bool
	// Events and Tasks say what a calendar can hold. Address books have neither.
	Events, Tasks bool
	// SyncToken changes with the content. It is empty if the server has none, and without States.
	SyncToken string
}

// Homes logs in and returns where the user's calendars or address books are.
// The way there is the one of RFC 6764: first find the user, then their homes.
// Servers may have a different user for each content, so this goes on until one
// has a home. The result is empty if the server knows the user, but has no such
// collections.
func (c *Client) Homes(ctx context.Context, content *Content) ([]string, error) {
	// An address with a path is more precise than the well-known one, which may
	// belong to something else on the same host.
	starts := []string{content.wellKnown, c.base.String()}
	if strings.Trim(c.base.Path, "/") != "" {
		starts[0], starts[1] = starts[1], starts[0]
	}
	for _, other := range []*Content{Calendars, AddressBooks} {
		if other != content {
			starts = append(starts, other.wellKnown)
		}
	}
	var first, broken, foreign error
	asked, known := map[string]bool{}, false
	for _, start := range starts {
		principal, err := c.principal(ctx, start)
		if err == nil {
			if asked[principal] {
				continue
			}
			asked[principal] = true
			var homes []string
			if homes, err = c.homes(ctx, principal, content); len(homes) > 0 {
				return homes, nil
			}
		}
		if err == nil {
			known = true
			continue
		}
		var e *Error
		if errors.As(err, &e) && (e.Kind == Login || e.Kind == Unreachable) {
			return nil, err
		}
		if first == nil {
			first = err
		}
		if foreign == nil && e != nil && e.Origin != "" {
			foreign = err
		}
		if broken == nil && !isMissing(err) {
			broken = err
		}
	}
	switch {
	case foreign != nil: // the user can help
		return nil, foreign
	case known && broken == nil:
		return []string{}, nil
	case known:
		return nil, broken
	case isMissing(first):
		// At these addresses, a missing page says that this is no DAV server.
		return nil, notDAV(first)
	}
	return nil, first
}

// isMissing reports whether err means that there is no DAV server at an
// address, and not that one is in trouble.
func isMissing(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Kind == NotDAV || e.Kind == Status && e.Status >= 400 && e.Status < 500)
}

// principal returns the address that stands for the user.
func (c *Client) principal(ctx context.Context, start string) (string, error) {
	found, err := c.Propfind(ctx, start, 0, `<D:current-user-principal/>`)
	if err != nil {
		return "", err
	}
	for _, r := range found {
		if p := r.Prop.Principal; p != nil && len(p.Href) > 0 {
			return p.Href[0], nil
		}
	}
	return "", notDAV(errors.New("no principal"))
}

func (c *Client) homes(ctx context.Context, principal string, content *Content) (homes []string, err error) {
	found, err := c.Propfind(ctx, principal, 0, `<`+content.home+`/>`)
	for _, r := range found {
		if h := content.homes(r.Prop); h != nil {
			homes = append(homes, h.Href...)
		}
	}
	return homes, err
}

// Collections returns what is in the homes.
func (c *Client) Collections(ctx context.Context, content *Content, homes []string) ([]Collection, error) {
	return c.collections(ctx, content, homes, "")
}

// States does this with the SyncToken of each. That can take a server long, see Patient, so it is
// not for anything that someone waits for.
func (c *Client) States(ctx context.Context, content *Content, homes []string) ([]Collection, error) {
	return c.collections(ctx, content, homes, `<D:sync-token/>`)
}

func (c *Client) collections(ctx context.Context, content *Content, homes []string, more string) ([]Collection, error) {
	out, seen := []Collection{}, map[string]bool{}
	for _, home := range homes {
		list, err := c.Propfind(ctx, home, 1, `<D:resourcetype/><D:displayname/>`+content.properties+`<D:current-user-privilege-set/>`+more)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if content.is(r.Prop) && !seen[r.Path] {
				seen[r.Path] = true
				token := ""
				if r.Prop.SyncToken != nil {
					token = *r.Prop.SyncToken
				}
				out = append(out, Collection{Path: r.Path, Name: r.name(), Color: r.Prop.color(), ReadOnly: r.Prop.readOnly(),
					Events: r.Prop.holds("VEVENT"), Tasks: r.Prop.holds("VTODO"), SyncToken: token})
			}
		}
	}
	return out, nil
}

// holds says whether it is a calendar for this component, such as VEVENT. One that does not
// say what it holds accepts everything.
func (p Prop) holds(component string) bool {
	if p.ResourceType == nil || p.ResourceType.Calendar == nil {
		return false
	}
	if p.Components == nil || len(p.Components.Comp) == 0 {
		return true
	}
	for _, comp := range p.Components.Comp {
		if strings.EqualFold(comp.Name, component) {
			return true
		}
	}
	return false
}

// readOnly is only true if the server says so.
func (p Prop) readOnly() bool {
	if p.Privileges == nil {
		return false
	}
	for _, v := range p.Privileges.Privilege {
		if v.All != nil || v.Write != nil || v.WriteContent != nil {
			return false
		}
	}
	return true
}

var validColor = regexp.MustCompile(`^#([0-9a-f]{6}|[0-9a-f]{8})$`)

func (p Prop) color() string {
	if p.CalendarColor == nil {
		return ""
	}
	color := strings.ToLower(strings.TrimSpace(*p.CalendarColor))
	if !validColor.MatchString(color) {
		return ""
	}
	return color
}

const maxName = 200

// name returns one short line, taken from the address if there is no other.
func (r Response) name() string {
	var name string
	if r.Prop.DisplayName != nil {
		name = *r.Prop.DisplayName
	}
	name = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, name)), " ")
	if name == "" {
		name = path.Base(r.Path)
		if plain, err := url.PathUnescape(name); err == nil {
			name = plain
		}
	}
	if runes := []rune(name); len(runes) > maxName {
		name = string(runes[:maxName])
	}
	return name
}
