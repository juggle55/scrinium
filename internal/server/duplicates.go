package server

import (
	"context"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Nothing here is for what others share: merging would take a contact away from its owner.

func (s *server) listDuplicates(ctx context.Context, _ none) ([]contacts.Duplicate, error) {
	return s.opts.Contacts.Duplicates(ctx, userID(ctx))
}

// contactPair is two contacts that are not the same.
type contactPair struct {
	Contact int64 `json:"contact"`
	Other   int64 `json:"other"`
}

func (s *server) mayMerge(ctx context.Context, ids ...int64) (g access.Grant, err error) {
	for _, id := range ids {
		if g, err = s.may(ctx, access.Write, access.Contact, id); err != nil {
			return g, err
		}
	}
	return g, nil
}

func (s *server) notDuplicates(ctx context.Context, in with[contactPair]) error {
	g, err := s.mayMerge(ctx, in.Body.Contact, in.Body.Other)
	if err == nil {
		err = s.opts.ContactsEditor.NotTheSame(ctx, g.Owner, in.Body.Contact, in.Body.Other)
	}
	return groupError(err)
}

// previewMerge says what one contact would be made of two, without changing anything.
func (s *server) previewMerge(ctx context.Context, in with[contacts.Merger]) (p contacts.MergePreview, err error) {
	g, err := s.mayMerge(ctx, in.Body.Keep, in.Body.Remove)
	if err == nil {
		p, err = s.opts.ContactsEditor.PreviewMerge(ctx, g.Owner, in.Body)
	}
	return p, contactError(err)
}

func (s *server) mergeContacts(ctx context.Context, in with[contacts.Merger]) (merged contacts.Merged, err error) {
	g, err := s.mayMerge(ctx, in.Body.Keep, in.Body.Remove)
	if err == nil {
		merged, err = s.opts.ContactsEditor.Merge(ctx, g.Owner, in.Body)
	}
	return merged, contactError(err)
}

// undoneMerge says if something is not as before.
type undoneMerge struct {
	Warning phrase.Text `json:"warning,omitempty"`
}

func (s *server) undoMerge(ctx context.Context, in with[removedContact]) (out undoneMerge, err error) {
	out.Warning, err = s.opts.ContactsEditor.UndoMerge(ctx, userID(ctx), in.Body.Undo)
	return out, contactError(err)
}
