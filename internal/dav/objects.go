package dav

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Item is an object in a collection.
type Item struct {
	Path string
	ETag string // empty if the server does not tell
	// Data is only set by Multiget.
	Data string
	Gone bool
}

// maxPages limits how often a server may send only a part of the changes.
const maxPages = 1000

// Changes returns what is new, changed or gone since the token (RFC 6578), and
// the next token. Without a token, it returns all objects.
//
// It asks twice if there is something new, because RustiCal 0.20.3 reads the objects and the token
// in two steps: what is stored in between is not in the answer, but the token says that it was, and no
// later answer would have it. The second answer has all that the first token stands for. What is
// even newer comes once more with the next token.
func (c *Client) Changes(ctx context.Context, collection, token string) (items []Item, next string, err error) {
	items, next, err = c.changes(ctx, collection, token)
	if err == nil && next != token {
		items, _, err = c.changes(ctx, collection, token)
	}
	return items, next, err
}

func (c *Client) changes(ctx context.Context, collection, token string) (items []Item, next string, err error) {
	for range maxPages {
		body := xmlHeader + `<D:sync-collection ` + namespaces + `><D:sync-token>` + escape(token) +
			`</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
		responses, next, err := c.Report(ctx, collection, 0, body)
		if err != nil {
			return nil, "", err
		}
		more := false
		for _, r := range responses {
			if same(r.Path, collection) {
				more = more || r.Status == http.StatusInsufficientStorage
				continue
			}
			items = appendItem(items, r)
		}
		if next == "" {
			return nil, "", notDAV(errors.New("no sync token in the answer"))
		}
		if !more || next == token {
			return items, next, nil
		}
		token = next
	}
	return nil, "", notDAV(errors.New("changes without end"))
}

// List returns all objects, for servers without sync tokens.
func (c *Client) List(ctx context.Context, collection string) ([]Item, error) {
	responses, err := c.Propfind(ctx, collection, 1, `<D:getetag/>`)
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, r := range responses {
		if !same(r.Path, collection) {
			items = appendItem(items, r)
		}
	}
	return items, nil
}

// Multiget loads objects of a collection with their data. The answer may leave
// some out, and spell paths in another way, see PathKey.
func (c *Client) Multiget(ctx context.Context, content *Content, collection string, paths []string) ([]Item, error) {
	var b strings.Builder
	b.WriteString(xmlHeader + `<` + content.multiget + ` ` + namespaces + `><D:prop><D:getetag/><` + content.data + `/></D:prop>`)
	for _, p := range paths {
		if u, err := url.Parse(p); err == nil && u.IsAbs() {
			p = u.EscapedPath() // it is the server that gets this request
		}
		b.WriteString(`<D:href>` + escape(p) + `</D:href>`)
	}
	b.WriteString(`</` + content.multiget + `>`)
	responses, _, err := c.Report(ctx, collection, 1, b.String())
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, r := range responses {
		items = appendItem(items, r)
	}
	return items, nil
}

func appendItem(items []Item, r Response) []Item {
	if strings.HasSuffix(r.Path, "/") {
		return items // a collection
	}
	item := Item{Path: r.Path, Gone: r.Status == http.StatusNotFound || r.Status == http.StatusGone}
	if r.Prop.ETag != nil {
		item.ETag = *r.Prop.ETag
	}
	if r.Prop.CalendarData != nil {
		item.Data = *r.Prop.CalendarData
	} else if r.Prop.AddressData != nil {
		item.Data = *r.Prop.AddressData
	}
	return append(items, item)
}

func same(a, b string) bool {
	return strings.TrimSuffix(PathKey(a), "/") == strings.TrimSuffix(PathKey(b), "/")
}

func escape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s)) //nolint:errcheck // a Buffer has no errors
	return b.String()
}
