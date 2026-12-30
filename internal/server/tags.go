package server

import (
	"context"
	"errors"
	"slices"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/mail/tags"
)

// tagSummary is a tag, and how many unread messages have it.
type tagSummary struct {
	tags.Tag
	Unread int `json:"unread"`
}

type tagList struct {
	Tags []tagSummary `json:"tags"`
	// Found are keywords of messages without a tag: other mail programs have set them. Those that the user has deleted
	// before are not among them, if they belong to every mail program.
	Found []string `json:"found"`
}

func (s *server) listTags(ctx context.Context, _ none) (out tagList, err error) {
	list, unwanted, err := s.opts.Tags.List(ctx, userID(ctx))
	if err != nil {
		return out, err
	}
	unread, err := s.opts.Mail.UnreadByKeyword(ctx, userID(ctx))
	if err != nil {
		return out, err
	}
	used, err := s.opts.Mail.KeywordsInUse(ctx, userID(ctx))
	out = tagList{Tags: []tagSummary{}, Found: []string{}}
	for _, t := range list {
		out.Tags = append(out.Tags, tagSummary{t, unread[t.Keyword]})
	}
	for _, k := range used {
		if tags.Valid(k) && !slices.Contains(unwanted, k) && !slices.ContainsFunc(list, func(t tags.Tag) bool { return t.Keyword == k }) {
			out.Found = append(out.Found, k)
		}
	}
	return out, err
}

func (s *server) tagsChanged(ctx context.Context, err error) error {
	if err == nil {
		s.opts.Events.Publish(userID(ctx), events.Event{Type: events.TypeTagsChanged, Data: struct{}{}})
	}
	return err
}

func (s *server) createTag(ctx context.Context, in with[tags.New]) (tags.Tag, error) {
	t, err := s.opts.Tags.Add(ctx, userID(ctx), in.Body)
	return t, s.tagsChanged(ctx, err)
}

func (s *server) updateTag(ctx context.Context, in byIDWith[tags.Look]) error {
	g, err := s.may(ctx, access.Write, access.Tag, in.ID)
	if err == nil {
		err = s.opts.Tags.Change(ctx, g.Owner, in.ID, in.Body)
	}
	return s.tagsChanged(ctx, err)
}

// tagOrder has the ids of tags, the first one first.
type tagOrder struct {
	IDs []int64 `json:"ids"`
}

func (s *server) sortTags(ctx context.Context, in with[tagOrder]) error {
	if len(in.Body.IDs) > tags.Max {
		return errBadRequest
	}
	for i, id := range in.Body.IDs {
		if _, err := s.may(ctx, access.Write, access.Tag, id); err != nil {
			return err
		}
		if slices.Contains(in.Body.IDs[:i], id) {
			return errBadRequest
		}
	}
	return s.tagsChanged(ctx, s.opts.Tags.Sort(ctx, userID(ctx), in.Body.IDs))
}

// tagOf returns a tag of the user by the id from the browser.
func (s *server) tagOf(ctx context.Context, id int64) (tags.Tag, error) {
	g, err := s.may(ctx, access.Read, access.Tag, id)
	if err != nil {
		return tags.Tag{}, err
	}
	return s.opts.Tags.Get(ctx, g.Owner, id)
}

type tagRemoval struct {
	ID int64 `path:"id"`
	// Messages takes it off all messages first.
	Messages bool `query:"messages,omitempty"`
}

// removedTag says how many messages still have the keyword, although it should be gone. Then the tag is still there.
type removedTag struct {
	Left int `json:"left"`
}

// deleteTag removes a tag, and with messages its keyword, too. If that does not work everywhere, for example because an
// account is not reachable, the tag stays, so that the user can try again.
func (s *server) deleteTag(ctx context.Context, in tagRemoval) (out removedTag, err error) {
	t, err := s.tagOf(ctx, in.ID)
	if err != nil {
		return out, err
	}
	if in.Messages {
		ids, err := s.opts.Mail.TaggedWith(ctx, userID(ctx), t.Keyword)
		if err != nil {
			return out, err
		}
		for some := range slices.Chunk(ids, maxActionIDs) {
			results, err := s.act(ctx, actionRequest{IDs: some, Action: mailsync.Untag, keyword: t.Keyword})
			if err != nil {
				return out, err
			}
			for _, r := range results {
				if r.Err != nil && !errors.Is(r.Err, mailsync.ErrGone) {
					out.Left++
				}
			}
		}
	}
	if out.Left > 0 {
		return out, nil
	}
	return out, s.tagsChanged(ctx, s.opts.Tags.Delete(ctx, userID(ctx), t))
}

type messagesWithTag struct {
	ID int64 `path:"id"`
	pageOfMessages
}

// taggedMessages is listMessages for a tag, in all accounts.
func (s *server) taggedMessages(ctx context.Context, in messagesWithTag) (page cache.Page, err error) {
	limit, err := in.limit()
	if err != nil {
		return page, err
	}
	t, err := s.tagOf(ctx, in.ID)
	if err != nil {
		return page, err
	}
	page, err = s.mail(ctx).Tagged(ctx, userID(ctx), t.Keyword, in.Grouped, in.Before, limit)
	s.opts.Sync.ShowPreviews(page.Messages)
	return page, err
}
