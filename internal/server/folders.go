package server

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/shares"
)

// This file changes the folders themselves. Only their owner does that, also if someone else
// may change everything in them. Marking all of one as read is for everyone who may read it.

// folderPlace is the name of a folder, and what it is inside of.
type folderPlace struct {
	Name string `json:"name"`
	// ParentID is another folder of the account, or 0 for the top. Without it, a folder stays
	// where it is.
	ParentID *int64 `json:"parentId,omitempty"`
}

type createdFolder struct {
	ID int64 `json:"id"`
	// Role is what the folder is for, if its name says so.
	Role cache.Role `json:"role"`
}

// mayParent asks about the folder that another one should be inside of.
func (s *server) mayParent(ctx context.Context, id *int64) error {
	if id == nil || *id == 0 {
		return nil
	}
	_, err := s.may(ctx, access.Write, access.Mailbox, *id)
	return err
}

func (s *server) createFolder(ctx context.Context, in byIDWith[folderPlace]) (out createdFolder, err error) {
	account, err := s.may(ctx, access.Write, access.Mail, in.ID)
	if err != nil {
		return out, err
	}
	if err := s.mayParent(ctx, in.Body.ParentID); err != nil {
		return out, err
	}
	parent := int64(0)
	if in.Body.ParentID != nil {
		parent = *in.Body.ParentID
	}
	out.ID, out.Role, err = s.opts.Sync.CreateFolder(ctx, account.Owner, in.ID, parent, in.Body.Name)
	return out, folderError(err)
}

// renamedFolder says what did not follow.
type renamedFolder struct {
	Warning phrase.Text `json:"warning,omitempty"`
}

// renameFolder gives a folder another name or another place.
func (s *server) renameFolder(ctx context.Context, in byIDWith[folderPlace]) (out renamedFolder, err error) {
	folder, err := s.may(ctx, access.Write, access.Mailbox, in.ID)
	if err != nil {
		return out, err
	}
	if err := s.mayParent(ctx, in.Body.ParentID); err != nil {
		return out, err
	}
	accountID, before, err := s.opts.Mail.Folder(ctx, folder.Owner, in.ID)
	if err != nil {
		return out, folderError(err)
	}
	if err := s.opts.Sync.RenameFolder(ctx, folder.Owner, in.ID, in.Body.ParentID, in.Body.Name); err != nil {
		return out, folderError(err)
	}
	out.Warning = s.rulesFollow(ctx, folder.Owner, in.ID, accountID, before)
	return out, nil
}

// folderContents is what the user has to know before a folder is deleted or emptied.
type folderContents struct {
	// Messages are those in the folder and in the folders inside.
	Messages int `json:"messages"`
	// Inside are the names of the folders inside.
	Inside []string `json:"inside"`
	// SharedWith are the names of those who lose the folder, or one inside.
	SharedWith []string `json:"sharedWith"`
	// KeepsMessages means that the server has them elsewhere, too, as Gmail does.
	KeepsMessages bool `json:"keepsMessages"`
	// UIDValidity and UIDNext go back with the request to empty it.
	UIDValidity int64 `json:"uidValidity"`
	UIDNext     int64 `json:"uidNext"`
}

func (s *server) getFolderContents(ctx context.Context, in byID) (out folderContents, err error) {
	g, err := s.may(ctx, access.Read, access.Mailbox, in.ID)
	if err != nil {
		return out, err
	}
	c, err := s.opts.Sync.FolderContents(ctx, g.Owner, in.ID)
	if err != nil {
		return out, folderError(err)
	}
	accountID, folder, err := s.opts.Mail.Folder(ctx, g.Owner, in.ID)
	if err != nil {
		return out, err
	}
	known, err := s.opts.Mail.FolderIDs(ctx, accountID)
	if err != nil {
		return out, err
	}
	ids := []int64{in.ID}
	for _, name := range c.Inside {
		if id := known[folder.Name+folder.Delimiter+name]; id != 0 {
			ids = append(ids, id)
		}
	}
	shared, err := s.opts.Shares.OfFolders(ctx, g.Owner, ids)
	return folderContents{
		Messages: c.Messages, Inside: c.Inside, SharedWith: shared, KeepsMessages: c.KeepsMessages, UIDValidity: int64(c.UIDValidity), UIDNext: int64(c.UIDNext),
	}, err
}

// folderProgress says how many messages are left. The browser asks again until there are none.
type folderProgress struct {
	Left int `json:"left"`
}

type folderToDelete struct {
	ID int64 `path:"id"`
	// WithMessages is needed for a folder that is not empty.
	WithMessages bool `query:"withMessages,omitempty"`
}

func (s *server) deleteFolder(ctx context.Context, in folderToDelete) (out folderProgress, err error) {
	folder, err := s.may(ctx, access.Write, access.Mailbox, in.ID)
	if err != nil {
		return out, err
	}
	out.Left, err = s.opts.Sync.DeleteFolder(ctx, folder.Owner, in.ID, !in.WithMessages)
	if err == nil && !in.WithMessages && out.Left > 0 {
		return out, refuse(http.StatusConflict, phrase.FolderNotEmpty.Say())
	}
	return out, folderError(err)
}

// folderToEmpty says which messages the user has agreed to delete: those from before the
// question.
type folderToEmpty struct {
	UIDValidity int64 `json:"uidValidity"`
	UIDNext     int64 `json:"uidNext"`
	// AllowExpunge confirms the code othersDeleted.
	AllowExpunge bool `json:"allowExpunge,omitempty"`
}

func (s *server) emptyFolder(ctx context.Context, in byIDWith[folderToEmpty]) (out folderProgress, err error) {
	folder, err := s.may(ctx, access.Write, access.Mailbox, in.ID)
	if err != nil {
		return out, err
	}
	validity, next := in.Body.UIDValidity, in.Body.UIDNext
	if validity < 0 || validity > math.MaxUint32 || next < 0 || next > math.MaxUint32 {
		return out, errBadRequest
	}
	out.Left, err = s.opts.Sync.EmptyFolder(ctx, folder.Owner, in.ID, uint32(validity), uint32(next), in.Body.AllowExpunge)
	return out, folderError(err)
}

// folderLimit says which messages of a folder are meant: those from before the user asked. The
// first request goes without it, and the next ones say what the answer said.
type folderLimit struct {
	UIDValidity int64 `json:"uidValidity"`
	UIDNext     int64 `json:"uidNext"`
}

// folderMarked is a part of the messages that were marked as read. The browser asks again until
// none is left.
type folderMarked struct {
	UIDValidity int64 `json:"uidValidity"`
	UIDNext     int64 `json:"uidNext"`
	// UIDs are those that were unread. They go back to take it back.
	UIDs []int64 `json:"uids"`
	Left int     `json:"left"`
}

// folderUnmark takes back one part.
type folderUnmark struct {
	UIDValidity int64   `json:"uidValidity"`
	UIDs        []int64 `json:"uids"`
}

const maxUnmarkJSON = 32 << 10 // mailsync.SeenPart numbers of ten digits

func isUID(n int64) bool { return n >= 0 && n <= math.MaxUint32 }

// markFolder marks everything in a folder as read. Who may only read it does that for
// themselves, and the mail server hears nothing of it.
func (s *server) markFolder(ctx context.Context, in byIDWith[folderLimit]) (out folderMarked, err error) {
	g, err := s.mayShared(ctx, access.Read, access.Mailbox, in.ID)
	if err != nil {
		return out, err
	}
	if !isUID(in.Body.UIDValidity) || !isUID(in.Body.UIDNext) {
		return out, errBadRequest
	}
	limit := mailsync.Limit{UIDValidity: uint32(in.Body.UIDValidity), UIDNext: uint32(in.Body.UIDNext)}
	mark := s.opts.Sync.MarkFolder
	if g.Level < access.Write {
		mark = s.opts.Sync.MarkFolderHere
	}
	marked, err := mark(ctx, g.Owner, userID(ctx), in.ID, limit)
	if err != nil {
		return out, folderError(forReader(g, err))
	}
	if g.Shared && g.Level == access.Write && len(marked.UIDs) > 0 {
		s.record(ctx, g.Owner, shares.Target{Kind: shares.Mailbox, ID: in.ID}, shares.Seen, len(marked.UIDs))
	}
	out = folderMarked{UIDValidity: int64(marked.UIDValidity), UIDNext: int64(marked.UIDNext), UIDs: make([]int64, len(marked.UIDs)), Left: marked.Left}
	for i, uid := range marked.UIDs {
		out.UIDs[i] = int64(uid)
	}
	return out, nil
}

// unmarkFolder takes back a part of markFolder.
func (s *server) unmarkFolder(ctx context.Context, in byIDWith[folderUnmark]) error {
	g, err := s.mayShared(ctx, access.Read, access.Mailbox, in.ID)
	if err != nil {
		return err
	}
	if !isUID(in.Body.UIDValidity) || len(in.Body.UIDs) == 0 || len(in.Body.UIDs) > mailsync.SeenPart {
		return errBadRequest
	}
	uids := make([]uint32, len(in.Body.UIDs))
	for i, uid := range in.Body.UIDs {
		if uid == 0 || !isUID(uid) {
			return errBadRequest
		}
		uids[i] = uint32(uid)
	}
	if g.Level < access.Write {
		return folderError(s.opts.Sync.UnmarkFolderHere(ctx, g.Owner, userID(ctx), in.ID, uint32(in.Body.UIDValidity), uids))
	}
	if err := s.opts.Sync.UnmarkFolder(ctx, g.Owner, in.ID, uint32(in.Body.UIDValidity), uids); err != nil {
		return folderError(forReader(g, err))
	}
	if g.Shared {
		s.record(ctx, g.Owner, shares.Target{Kind: shares.Mailbox, ID: in.ID}, shares.Unseen, len(uids))
	}
	return nil
}

// folderError explains why a folder was not changed. What the server says about it is for the
// user: it alone knows which names it allows.
func folderError(err error) error {
	var others *mailsync.ErrOthersDeleted
	reasons := map[error]phrase.Text{
		mailsync.ErrFolderName:   phrase.FolderName.Say(),
		mailsync.ErrFolderExists: phrase.FolderExists.Say(),
		mailsync.ErrFolderPlace:  phrase.FolderPlace.Say(),
		mailsync.ErrNameHasRole:  phrase.FolderNameRole.Say(),
		mailsync.ErrRoleInside:   phrase.FolderRoleIn.Say(),
		mailsync.ErrHasRole:      phrase.FolderFixed.Say(),
		mailsync.ErrNotToEmpty:   phrase.NotToEmpty.Say(),
	}
	for reason, text := range reasons {
		if errors.Is(err, reason) {
			return invalid.New(text)
		}
	}
	switch {
	case err == nil, errors.Is(err, cache.ErrNoFolder), errors.Is(err, accounts.ErrReadOnly):
		return err
	case errors.Is(err, mailsync.ErrOtherAccount):
		return cache.ErrNoFolder
	case errors.Is(err, mailsync.ErrGone): // the folder was made anew
		return cache.ErrNoFolder
	case errors.As(err, &others):
		return refuse(http.StatusConflict, phrase.OthersDeleted.Say(strconv.Itoa(others.Count)))
	}
	text, _ := explainAction(err)
	return refuse(http.StatusBadGateway, text)
}
