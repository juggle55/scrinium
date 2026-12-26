package server

import (
	"context"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/mail/templates"
)

func (s *server) listTemplates(ctx context.Context, _ none) ([]templates.Template, error) {
	return s.opts.Templates.List(ctx, userID(ctx))
}

// newTemplate is what the user has written in the settings, or in a message.
type newTemplate struct {
	templates.Content
	// FromMessage leaves out the signature and what is quoted.
	FromMessage bool `json:"fromMessage,omitempty"`
}

func (s *server) createTemplate(ctx context.Context, in with[newTemplate]) (templates.Template, error) {
	c := in.Body.Content
	if in.Body.FromMessage {
		c = templates.FromMessage(c)
	}
	return s.opts.Templates.Add(ctx, userID(ctx), c)
}

func (s *server) updateTemplate(ctx context.Context, in byIDWith[templates.Content]) error {
	g, err := s.may(ctx, access.Write, access.Template, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Templates.Change(ctx, g.Owner, in.ID, in.Body)
}

func (s *server) deleteTemplate(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Template, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Templates.Delete(ctx, g.Owner, in.ID)
}
