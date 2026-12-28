package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/unsubscribe"
	"github.com/juggle55/scrinium/internal/phrase"
)

// newsletter says how one can be ended. The user reads that before anything happens.
type newsletter struct {
	// OneClick means that Scrinium can tell the server Host, without a page.
	OneClick bool `json:"oneClick"`
	// Obstacle says why there is no one click, although the message offers it.
	Obstacle oneClickObstacle `json:"obstacle,omitempty"`
	// Host is the server of the page and of one click. ASCII is the same if it has letters
	// that can look like others.
	Host  string `json:"host"`
	ASCII string `json:"ascii,omitempty"`
	// Page is for a person, in a tab of its own.
	Page string `json:"page"`
	// Mail is the address for a message.
	Mail string `json:"mail"`
	// Done is what the user has done about it before.
	Done *accounts.Unsubscribed `json:"done,omitempty"`
}

type oneClickObstacle string

const (
	senderNotReal oneClickObstacle = "notReal"
	listNotSigned oneClickObstacle = "notSigned"
)

// waysToEnd returns how the user can end a newsletter. Nothing is offered in the junk
// folder, because an answer tells spammers that somebody reads there, and nothing for what
// others share, because their subscriptions are theirs.
func (s *server) waysToEnd(ctx context.Context, g access.Grant, l cache.Location, m *mime.Message) (ways mime.Unsubscribe, err error) {
	if g.Shared || l.Role == cache.Junk {
		return ways, nil
	}
	account, err := s.opts.Accounts.Get(ctx, g.Owner, l.AccountID)
	return m.Unsubscribe(account.AuthServer()), err
}

func (s *server) describeNewsletter(ctx context.Context, g access.Grant, l cache.Location, m *mime.Message) (*newsletter, error) {
	ways, err := s.waysToEnd(ctx, g, l, m)
	if err != nil || ways.None() {
		return nil, err
	}
	out := newsletter{OneClick: ways.OneClick != nil}
	switch {
	case ways.NotReal:
		out.Obstacle = senderNotReal
	case ways.NotSigned:
		out.Obstacle = listNotSigned
	}
	if ways.Page != nil {
		out.Page = ways.Page.String()
		out.Host, out.ASCII = mime.HostNames(ways.Page)
	}
	if ways.Mail != nil {
		out.Mail = ways.Mail.To
	}
	out.Done, err = s.opts.Accounts.Unsubscribed(ctx, userID(ctx), m.List())
	return &out, err
}

type unsubscribeRequest struct {
	Way accounts.UnsubscribeWay `json:"way"`
}

type unsubscribeAnswer struct {
	// DraftID is the message to send, if that is the way.
	DraftID int64 `json:"draftId,omitempty"`
}

// unsubscribe ends a newsletter in the way that the user has chosen. Where to is only in the
// message, never in the request. For a page, it only notes that the user has opened it.
func (s *server) unsubscribe(ctx context.Context, in byIDWith[unsubscribeRequest]) (out unsubscribeAnswer, err error) {
	g, l, m, err := s.openMessage(ctx, s.may, in.ID)
	if err != nil {
		return out, messageError(err)
	}
	ways, err := s.waysToEnd(ctx, g, l, m)
	if err != nil {
		return out, err
	}
	none := invalid.New(phrase.NoWayToEnd.Say())
	switch in.Body.Way {
	case accounts.OneClick:
		if ways.OneClick == nil {
			return out, none
		}
		host, _ := mime.HostNames(ways.OneClick)
		if err := s.opts.Unsubscribe.Post(ctx, userID(ctx), ways.OneClick); err != nil {
			return out, notEnded(host, err)
		}
		slog.Info("unsubscribed from a newsletter", "host", host)
	case accounts.ByMail:
		if ways.Mail == nil {
			return out, none
		}
		list, err := s.opts.Accounts.List(ctx, userID(ctx))
		if err != nil {
			return out, err
		}
		// It counts when it is sent.
		d, err := s.opts.Send.CreateUnsubscribing(ctx, userID(ctx), answerFrom(list, l.AccountID, m).ID, *ways.Mail, m.List())
		return unsubscribeAnswer{DraftID: d.ID}, err
	case accounts.ByPage:
		if ways.Page == nil {
			return out, none
		}
	default:
		return out, errBadRequest
	}
	return out, s.opts.Accounts.SetUnsubscribed(context.WithoutCancel(ctx), userID(ctx), m.List(), in.Body.Way)
}

// notEnded explains why one click did not work. The log gets the host, but not the address: it
// can say who the user is.
func notEnded(host string, err error) error {
	var refused *unsubscribe.RefusedError
	if errors.Is(err, unsubscribe.ErrTooMany) {
		return refuse(http.StatusTooManyRequests, phrase.EndTooMany.Say())
	}
	slog.Warn("cannot unsubscribe from a newsletter", "host", host, "err", err)
	if errors.As(err, &refused) {
		return refuse(http.StatusBadGateway, phrase.EndRefused.Say(host, strconv.Itoa(refused.Status)))
	}
	return refuse(http.StatusBadGateway, phrase.EndNoAnswer.Say(host))
}
