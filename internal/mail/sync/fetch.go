package mailsync

import (
	"bufio"
	"bytes"
	"net/textproto"
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

var roleAttrs = map[imap.MailboxAttr]cache.Role{
	imap.MailboxAttrSent:    cache.Sent,
	imap.MailboxAttrDrafts:  cache.Drafts,
	imap.MailboxAttrTrash:   cache.Trash,
	imap.MailboxAttrJunk:    cache.Junk,
	imap.MailboxAttrArchive: cache.Archive,
}

// roleNames are common folder names in all languages, for servers without
// SPECIAL-USE.
var roleNames = locale.Cached(func(set *locale.Set) map[string]cache.Role {
	roles := map[string]cache.Role{}
	for _, r := range set.Recognize() {
		for _, role := range []cache.Role{cache.Sent, cache.Drafts, cache.Trash, cache.Junk, cache.Archive} {
			for _, name := range r.Folders[string(role)] {
				if name = strings.ToLower(name); roles[name] == "" {
					roles[name] = role
				}
			}
		}
	}
	return roles
})

func (c *conn) listFolders() ([]cache.Folder, error) {
	var options *imap.ListOptions
	if caps := c.Caps(); caps.Has(imap.CapSpecialUse) && caps.Has(imap.CapListExtended) {
		options = &imap.ListOptions{ReturnSpecialUse: true}
	}
	list, err := c.List("", "*", options).Collect()
	if err != nil {
		return nil, err
	}
	folders := toFolders(list)
	// Gmail has no folder for archived messages: they are only left in "All
	// Mail". Elsewhere such a folder may be a view that accepts no messages.
	if c.Caps().Has("X-GM-EXT-1") && !slices.ContainsFunc(folders, func(f cache.Folder) bool { return f.Role == cache.Archive }) {
		useAllMail(folders, list)
	}
	return folders, nil
}

func useAllMail(folders []cache.Folder, list []*imap.ListData) {
	for _, d := range list {
		if slices.Contains(d.Attrs, imap.MailboxAttrAll) {
			if i := slices.IndexFunc(folders, func(f cache.Folder) bool { return f.Name == d.Mailbox && f.Role == "" }); i >= 0 {
				folders[i].Role = cache.Archive
				return
			}
		}
	}
}

func toFolders(list []*imap.ListData) []cache.Folder {
	var folders []cache.Folder
	taken := map[cache.Role]bool{}
	for _, d := range list {
		f := cache.Folder{Name: d.Mailbox}
		if d.Delim != 0 {
			f.Delimiter = string(d.Delim)
		}
		if strings.EqualFold(f.Name, "INBOX") {
			f.Name, f.Role = "INBOX", cache.Inbox // the one name that ignores case
		} else if slices.Contains(d.Attrs, imap.MailboxAttrNoSelect) || slices.Contains(d.Attrs, imap.MailboxAttrNonExistent) {
			continue // only a parent of other folders
		}
		for _, attr := range d.Attrs {
			if role := roleAttrs[attr]; role != "" && f.Role == "" && !taken[role] {
				f.Role = role
			}
		}
		taken[f.Role] = true
		folders = append(folders, f)
	}
	if !taken[cache.Inbox] { // it always exists, even if a server hides it
		folders = append(folders, cache.Folder{Name: "INBOX", Role: cache.Inbox})
	}
	for i := range folders {
		f := &folders[i]
		if f.Role != "" {
			continue
		}
		if role := roleByName(f.Name, f.Delimiter); role != "" && !taken[role] {
			f.Role, taken[role] = role, true
		}
	}
	return folders
}

// roleByName returns what a folder is for if only its name says so. That counts only at the
// top or directly below the inbox: "Projects/Archive" is an ordinary folder.
func roleByName(name, delimiter string) cache.Role {
	return roleNames()[strings.ToLower(name[len(belowInbox(name, delimiter)):])]
}

// belowInbox returns the "INBOX." that a name begins with, or "".
func belowInbox(name, delimiter string) string {
	if delimiter != "" && len(name) > 6 && strings.EqualFold(name[:6], "INBOX"+delimiter) {
		return name[:6]
	}
	return ""
}

// header has what is not part of the envelope.
var header = &imap.FetchItemBodySection{
	Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"References", "Auto-Submitted", "Precedence"}, Peek: true,
}

func (c *conn) fetchEnvelopes(set imap.NumSet) ([]cache.Envelope, error) {
	messages, err := c.Fetch(set, &imap.FetchOptions{
		UID: true, Flags: true, InternalDate: true, RFC822Size: true, Envelope: true, ModSeq: c.condStore,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
		BodySection:   []*imap.FetchItemBodySection{header},
	}).Collect()
	if err != nil {
		return nil, err
	}
	out := make([]cache.Envelope, 0, len(messages))
	for _, m := range messages {
		if m.UID != 0 && m.Envelope != nil { // otherwise it is only a flag update
			out = append(out, toEnvelope(m))
		}
	}
	return out, nil
}

func toEnvelope(m *imapclient.FetchMessageBuffer) cache.Envelope {
	e := cache.Envelope{
		UID: uint32(m.UID), ModSeq: m.ModSeq, MessageID: m.Envelope.MessageID, Subject: mime.FixText(m.Envelope.Subject),
		To: toAddresses(m.Envelope.To), Cc: toAddresses(m.Envelope.Cc),
		SentAt: m.Envelope.Date, ReceivedAt: m.InternalDate, Size: m.RFC822Size,
		Flags: toFlags(m.Flags), HasAttachments: hasAttachments(m.BodyStructure), Invitation: findInvitation(m.BodyStructure),
	}
	if from := toAddresses(m.Envelope.From); len(from) > 0 {
		e.From = from[0]
	}
	if len(m.Envelope.InReplyTo) > 0 {
		e.InReplyTo = m.Envelope.InReplyTo[0]
	}
	fields := m.FindBodySection(header)
	e.ThreadKey = threadKey(string(fields), e.InReplyTo, e.MessageID) // no other field has ids
	e.Automatic = automatic(readFields(fields), m.BodyStructure)
	return e
}

// readFields never fails: what cannot be read is missing.
func readFields(raw []byte) textproto.MIMEHeader {
	fields, _ := textproto.NewReader(bufio.NewReader(bytes.NewReader(append(slices.Clone(raw), "\r\n\r\n"...)))).ReadMIMEHeader()
	return fields
}

// automatic tells whether a program has written a message by itself: a holiday reply (RFC 3834), a
// report about delivery, or a newsletter. Mailing lists with "Precedence: list" pass on what people write.
func automatic(fields textproto.MIMEHeader, bs imap.BodyStructure) bool {
	submitted, _, _ := strings.Cut(fields.Get("Auto-Submitted"), ";")
	if submitted = strings.TrimSpace(submitted); submitted != "" && !strings.EqualFold(submitted, "no") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(fields.Get("Precedence"))) {
	case "bulk", "junk", "auto_reply":
		return true
	}
	parts, ok := bs.(*imap.BodyStructureMultiPart)
	return ok && strings.EqualFold(parts.Subtype, "report")
}

var messageID = regexp.MustCompile(`<([^<>\s]+)>`)

// threadKey is the Message-ID of the message that started the conversation.
func threadKey(references, inReplyTo, own string) string {
	if m := messageID.FindStringSubmatch(references); m != nil {
		return m[1]
	}
	if inReplyTo != "" {
		return inReplyTo
	}
	return own
}

func toAddresses(list []imap.Address) []cache.Address {
	var out []cache.Address
	for _, a := range list {
		if a.IsGroupStart() || a.IsGroupEnd() {
			continue
		}
		out = append(out, cache.Address{Name: mime.FixText(a.Name), Addr: a.Addr()})
	}
	return out
}

// toFlags sorts the flags, so that they can be compared as text.
func toFlags(flags []imap.Flag) cache.Flags {
	out := cache.Flags{}
	for _, f := range flags {
		if !strings.EqualFold(string(f), `\Recent`) { // belongs to the session, not the message
			out = append(out, string(f))
		}
	}
	slices.Sort(out)
	return out
}

func hasAttachments(bs imap.BodyStructure) bool {
	found := false
	if bs == nil {
		return false
	}
	bs.Walk(func(_ []int, part imap.BodyStructure) bool {
		if p, ok := part.(*imap.BodyStructureSinglePart); ok {
			d := p.Disposition()
			inline := d != nil && strings.EqualFold(d.Value, "inline")
			// Images shown inside the text have an id or are marked inline.
			found = found || d != nil && strings.EqualFold(d.Value, "attachment") ||
				p.Filename() != "" && !inline && p.ID == ""
		}
		return !found
	})
	return found
}

// maxInvitation is how large a calendar object may be for a notification.
const maxInvitation = 1 << 20

// findInvitation returns where the first calendar object with a method is. The
// place is empty, but not nil, if it is the whole message.
func findInvitation(bs imap.BodyStructure) (part []int) {
	if bs == nil {
		return nil
	}
	bs.Walk(func(path []int, b imap.BodyStructure) bool {
		p, ok := b.(*imap.BodyStructureSinglePart)
		if ok && part == nil && p.MediaType() == "text/calendar" && p.Size <= maxInvitation && len(path) > 0 {
			for name := range p.Params {
				if strings.EqualFold(name, "method") {
					part = slices.Clone(path)
					if bs == b {
						part = []int{}
					}
				}
			}
		}
		return part == nil && (!ok || p.MessageRFC822 == nil)
	})
	return part
}

// fetchFlags returns flags that may have changed since mark.
func (c *conn) fetchFlags(sel *imap.SelectData, mark cache.Bookmark) ([]cache.FlagUpdate, error) {
	options := &imap.FetchOptions{UID: true, Flags: true}
	var set imap.NumSet
	if sel.HighestModSeq != 0 && mark.HighestModSeq != 0 {
		options.ModSeq, options.ChangedSince = true, mark.HighestModSeq
		set = imap.UIDSet{{Start: 1, Stop: 0}}
	} else {
		set = imap.SeqSet{{Start: max(sel.NumMessages, refreshFlags) - refreshFlags + 1, Stop: sel.NumMessages}}
	}
	messages, err := c.Fetch(set, options).Collect()
	if err != nil {
		return nil, err
	}
	var out []cache.FlagUpdate
	for _, m := range messages {
		if m.UID != 0 {
			out = append(out, cache.FlagUpdate{UID: uint32(m.UID), ModSeq: m.ModSeq, Flags: toFlags(m.Flags)})
		}
	}
	return out, nil
}
