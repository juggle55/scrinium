package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/rules"
	"github.com/juggle55/scrinium/internal/phrase"
)

const maxRulesJSON = 1 << 20

// getRules asks the mail server for the rules of an account. Looking is only for those who may
// change them, because rules say a lot about their owner.
func (s *server) getRules(ctx context.Context, in byID) (rules.Page, error) {
	g, err := s.may(ctx, access.Write, access.Mail, in.ID)
	if err != nil {
		return rules.Page{}, err
	}
	return s.opts.Rules.Load(ctx, g.Owner, in.ID)
}

// putRules replaces the rules of an account and its holiday reply.
func (s *server) putRules(ctx context.Context, in byIDWith[rules.Change]) (rules.Page, error) {
	g, err := s.may(ctx, access.Write, access.Mail, in.ID)
	if err != nil {
		return rules.Page{}, err
	}
	page, err := s.opts.Rules.Save(ctx, g.Owner, in.ID, in.Body)
	return page, rulesError(err)
}

func rulesError(err error) error {
	var other *rules.OtherError
	switch {
	case errors.Is(err, rules.ErrChanged):
		return refuse(http.StatusConflict, phrase.RulesChanged.Say())
	case errors.Is(err, rules.ErrByHand):
		return refuse(http.StatusConflict, phrase.RulesByHand.Say())
	case errors.As(err, &other):
		return refuse(http.StatusConflict, phrase.RulesOther.Say(other.Name))
	}
	return err
}

// rulesFollow changes the rules that use a folder after it was renamed. If that fails, the folder has
// its new name anyway, so that it is only a warning.
func (s *server) rulesFollow(ctx context.Context, owner, mailboxID, accountID int64, before cache.Folder) phrase.Text {
	_, now, err := s.opts.Mail.Folder(ctx, owner, mailboxID)
	if err == nil {
		err = s.opts.Rules.FolderRenamed(ctx, owner, accountID, before, now.Name)
	}
	if err != nil {
		slog.Warn("cannot change the rules for a folder", "account", accountID, "err", err)
		return phrase.RulesNotFollowed.Say()
	}
	return nil
}
