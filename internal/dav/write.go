package dav

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
)

// strong turns the ETag of a version into the form that If-Match accepts. A
// proxy that compresses answers makes them weak, but passes them on as strong.
func strong(etag string) string { return strings.TrimPrefix(strings.TrimSpace(etag), "W/") }

// SameETag reports whether both stand for the same version. An empty one stands
// for none.
func SameETag(a, b string) bool { return a != "" && strong(a) == strong(b) }

// NewPath returns an unused address, for a collection or an object without a
// UID. RustiCal never gives the address of a collection free again, so they are
// random.
func NewPath(collection, ending string) string {
	return strings.TrimSuffix(collection, "/") + "/" + strings.ToLower(rand.Text()) + ending
}

// MakeCalendar creates a calendar for one component: VEVENT, or VTODO for a list of tasks.
func (c *Client) MakeCalendar(ctx context.Context, path, name, color, component string) error {
	body := xmlHeader + `<C:mkcalendar ` + namespaces + `><D:set><D:prop>` + look(&name, &color) +
		`<C:supported-calendar-component-set><C:comp name="` + component + `"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`
	_, err := c.do(ctx, "MKCALENDAR", path, http.Header{"Content-Type": {"application/xml; charset=utf-8"}}, []byte(body))
	return err
}

// MakeAddressBook creates an address book (RFC 5689 and 6352).
func (c *Client) MakeAddressBook(ctx context.Context, path, name string) error {
	body := xmlHeader + `<D:mkcol ` + namespaces + `><D:set><D:prop><D:resourcetype><D:collection/><R:addressbook/></D:resourcetype>` + look(&name, nil) +
		`</D:prop></D:set></D:mkcol>`
	_, err := c.do(ctx, "MKCOL", path, http.Header{"Content-Type": {"application/xml; charset=utf-8"}}, []byte(body))
	return err
}

// ErrRefused means that a server does not store the new name or colour.
var ErrRefused = errors.New("the server refuses the properties")

// SetLook changes the name and the colour of a calendar, or the name of an
// address book. Nil stays as it is.
func (c *Client) SetLook(ctx context.Context, path string, name, color *string) error {
	found, _, err := c.multistatus(ctx, "PROPPATCH", path, 0,
		xmlHeader+`<D:propertyupdate `+namespaces+`><D:set><D:prop>`+look(name, color)+`</D:prop></D:set></D:propertyupdate>`)
	if err != nil {
		return err
	}
	for _, r := range found { // each property has a status of its own
		if (name == nil || r.Prop.DisplayName != nil) && (color == nil || r.Prop.CalendarColor != nil) {
			return nil
		}
	}
	return ErrRefused
}

// DeleteCollection removes a calendar or an address book with everything in it.
func (c *Client) DeleteCollection(ctx context.Context, path string) error {
	_, err := c.do(ctx, "DELETE", path, nil, nil)
	return err
}

func look(name, color *string) (out string) {
	if name != nil {
		out += `<D:displayname>` + escape(*name) + `</D:displayname>`
	}
	if color != nil {
		out += `<A:calendar-color>` + escape(*color) + `</A:calendar-color>`
	}
	return out
}
