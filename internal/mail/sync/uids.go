package mailsync

import (
	"errors"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// maxUIDs is more than any folder has. A server that names more is broken.
const maxUIDs = 5_000_000

var errInvalidUIDs = errors.New("the server sent an invalid list of messages")

// searchUIDs returns the messages of the open folder that match.
func searchUIDs(c *imapclient.Client, criteria *imap.SearchCriteria) ([]imap.UID, error) {
	data, err := c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, err
	}
	return listUIDs(data.All)
}

// searchMessageID returns the messages of the open folder with a Message-ID.
func searchMessageID(c *imapclient.Client, id string) ([]imap.UID, error) {
	return searchUIDs(c, &imap.SearchCriteria{
		Header: []imap.SearchCriteriaHeaderField{{Key: "Message-Id", Value: id}},
	})
}

// listUIDs returns the numbers in a set that a server sent. Never use go-imap's
// AllUIDs or Nums for that: the first panics if there is a 0, and a few bytes
// like 1:4294967295 make both fill the memory.
func listUIDs(set imap.NumSet) ([]imap.UID, error) {
	if set == nil {
		return nil, nil // nothing found
	}
	ranges, ok := set.(imap.UIDSet)
	if !ok {
		return nil, errInvalidUIDs
	}
	total := uint64(0)
	for _, r := range ranges {
		if r.Start == 0 || r.Stop < r.Start {
			return nil, errInvalidUIDs
		}
		total += uint64(r.Stop-r.Start) + 1
	}
	if total > maxUIDs {
		return nil, errInvalidUIDs
	}
	out := make([]imap.UID, 0, total)
	for _, r := range ranges {
		for uid := uint64(r.Start); uid <= uint64(r.Stop); uid++ {
			out = append(out, imap.UID(uid))
		}
	}
	return out, nil
}
