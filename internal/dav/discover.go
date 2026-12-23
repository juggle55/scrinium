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

// Collection is a calendar on the server.
type Collection struct {
	Path     string
	Name     string
	Color    string // #rrggbb or #rrggbbaa, empty if the server has none
	ReadOnly bool
	// SyncToken changes with the content. It is empty if the server has none.
	SyncToken string
}

// Homes logs in and returns where the user's calendars are. The way there is
// the one of RFC 6764 and RFC 4791: first find the user, then their homes.
func (c *Client) Homes(ctx context.Context) ([]string, error) {
	principal, err := c.principal(ctx)
	if err != nil {
		return nil, err
	}
	found, err := c.Propfind(ctx, principal, 0, `<C:calendar-home-set/>`)
	if err != nil {
		return nil, err
	}
	var homes []string
	for _, r := range found {
		if r.Prop.Homes != nil {
			homes = append(homes, r.Prop.Homes.Href...)
		}
	}
	if len(homes) == 0 {
		return nil, notDAV(errors.New("no calendar home set"))
	}
	return homes, nil
}

// Calendars returns the calendars for events.
func (c *Client) Calendars(ctx context.Context, homes []string) ([]Collection, error) {
	out, seen := []Collection{}, map[string]bool{}
	for _, home := range homes {
		list, err := c.Propfind(ctx, home, 1, `<D:resourcetype/><D:displayname/><A:calendar-color/>`+
			`<C:supported-calendar-component-set/><D:current-user-privilege-set/><D:sync-token/>`)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.Prop.isEventCalendar() && !seen[r.Path] {
				seen[r.Path] = true
				token := ""
				if r.Prop.SyncToken != nil {
					token = *r.Prop.SyncToken
				}
				out = append(out, Collection{r.Path, r.name(), r.Prop.color(), r.Prop.readOnly(), token})
			}
		}
	}
	return out, nil
}

// principal returns the address that stands for the user.
func (c *Client) principal(ctx context.Context) (string, error) {
	// An address with a path is more precise than the well-known one, which may
	// belong to something else on the same host.
	starts := []string{"/.well-known/caldav", c.base.String()}
	if strings.Trim(c.base.Path, "/") != "" {
		starts[0], starts[1] = starts[1], starts[0]
	}
	var first error
	for _, start := range starts {
		found, err := c.Propfind(ctx, start, 0, `<D:current-user-principal/>`)
		if err == nil {
			for _, r := range found {
				if p := r.Prop.Principal; p != nil && len(p.Href) > 0 {
					return p.Href[0], nil
				}
			}
			err = notDAV(errors.New("no principal"))
		}
		var e *Error
		if errors.As(err, &e) && (e.Kind == Login || e.Kind == Unreachable) {
			return "", err
		}
		if first == nil {
			first = err
		}
	}
	// At these addresses, a missing page says that this is no CalDAV server.
	var e *Error
	if errors.As(first, &e) && e.Kind == Status && e.Status >= 400 && e.Status < 500 {
		return "", notDAV(first)
	}
	return "", first
}

// isEventCalendar leaves out address books, task lists and the like. A
// calendar that does not say what it holds accepts everything.
func (p Prop) isEventCalendar() bool {
	if p.ResourceType == nil || p.ResourceType.Calendar == nil {
		return false
	}
	if p.Components == nil || len(p.Components.Comp) == 0 {
		return true
	}
	for _, comp := range p.Components.Comp {
		if strings.EqualFold(comp.Name, "VEVENT") {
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
