package dav

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	xmlHeader  = `<?xml version="1.0" encoding="utf-8"?>`
	namespaces = `xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:R="urn:ietf:params:xml:ns:carddav" xmlns:A="http://apple.com/ns/ical/"`
)

// Response is what a multistatus answer says about one address.
type Response struct {
	// Path on the server, escaped, as it is used in requests. If it is another server than
	// that of the address, this is the whole address.
	Path string
	// Status is 0 unless the address as a whole has one, such as 404.
	Status int
	Prop   Prop
}

// Prop holds the properties that the server has. Those it refused or does not
// know are nil.
type Prop struct {
	ResourceType *struct {
		Collection  *struct{} `xml:"DAV: collection"`
		Calendar    *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
		AddressBook *struct{} `xml:"urn:ietf:params:xml:ns:carddav addressbook"`
	} `xml:"DAV: resourcetype"`
	DisplayName   *string `xml:"DAV: displayname"`
	CalendarColor *string `xml:"http://apple.com/ns/ical/ calendar-color"`
	Components    *struct {
		Comp []struct {
			Name string `xml:"name,attr"`
		} `xml:"urn:ietf:params:xml:ns:caldav comp"`
	} `xml:"urn:ietf:params:xml:ns:caldav supported-calendar-component-set"`
	Privileges *struct {
		Privilege []struct {
			All          *struct{} `xml:"DAV: all"`
			Write        *struct{} `xml:"DAV: write"`
			WriteContent *struct{} `xml:"DAV: write-content"`
		} `xml:"DAV: privilege"`
	} `xml:"DAV: current-user-privilege-set"`
	SyncToken        *string `xml:"DAV: sync-token"`
	ETag             *string `xml:"DAV: getetag"`
	CalendarData     *string `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
	AddressData      *string `xml:"urn:ietf:params:xml:ns:carddav address-data"`
	Principal        *hrefs  `xml:"DAV: current-user-principal"`
	CalendarHomes    *hrefs  `xml:"urn:ietf:params:xml:ns:caldav calendar-home-set"`
	AddressBookHomes *hrefs  `xml:"urn:ietf:params:xml:ns:carddav addressbook-home-set"`
}

type hrefs struct {
	Href []string `xml:"DAV: href"`
}

func (p *Prop) add(q Prop) {
	keep(&p.ResourceType, q.ResourceType)
	keep(&p.DisplayName, q.DisplayName)
	keep(&p.CalendarColor, q.CalendarColor)
	keep(&p.Components, q.Components)
	keep(&p.Privileges, q.Privileges)
	keep(&p.SyncToken, q.SyncToken)
	keep(&p.ETag, q.ETag)
	keep(&p.CalendarData, q.CalendarData)
	keep(&p.Principal, q.Principal)
	keep(&p.AddressData, q.AddressData)
	keep(&p.CalendarHomes, q.CalendarHomes)
	keep(&p.AddressBookHomes, q.AddressBookHomes)
}

func keep[T any](to **T, from *T) {
	if from != nil {
		*to = from
	}
}

// parse reads a multistatus answer. Addresses in it are checked like redirects.
func (c *Client) parse(a *answer) ([]Response, string, error) {
	var m struct {
		XMLName  xml.Name `xml:"DAV: multistatus"`
		Response []struct {
			Href     []string `xml:"DAV: href"`
			Status   string   `xml:"DAV: status"`
			Propstat []struct {
				Status string `xml:"DAV: status"`
				Prop   Prop   `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
		SyncToken string `xml:"DAV: sync-token"`
	}
	// encoding/xml neither loads anything from outside nor expands entities
	// that the document defines.
	if err := xml.Unmarshal(a.body, &m); err != nil {
		return nil, "", notDAV(errors.New("invalid multistatus answer")) // err may quote contents
	}
	var out []Response
	for _, r := range m.Response {
		var prop Prop
		for _, ps := range r.Propstat {
			// Each group of properties has a status of its own.
			if status(ps.Status) == http.StatusOK {
				prop.add(ps.Prop)
			}
		}
		for _, h := range []*hrefs{prop.Principal, prop.CalendarHomes, prop.AddressBookHomes} {
			for i := 0; h != nil && i < len(h.Href); i++ {
				u, err := c.resolve(a.url, h.Href[i])
				if err != nil {
					return nil, "", err
				}
				h.Href[i] = c.place(u)
			}
		}
		for _, href := range r.Href { // several share one status
			u, err := c.resolve(a.url, href)
			if err != nil {
				return nil, "", err
			}
			out = append(out, Response{Path: c.place(u), Status: status(r.Status), Prop: prop})
		}
	}
	return out, strings.TrimSpace(m.SyncToken), nil
}

// status reads a line like "HTTP/1.1 200 OK", or returns 0.
func status(line string) int {
	if f := strings.Fields(line); len(f) >= 2 {
		n, _ := strconv.Atoi(f[1])
		return n
	}
	return 0
}

// PathKey makes different spellings of a path equal, such as %40 and @.
func PathKey(path string) string {
	if plain, err := url.PathUnescape(path); err == nil {
		return plain
	}
	return path
}
