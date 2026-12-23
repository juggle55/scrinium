package send

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/secrets"
)

const (
	connectTimeout = time.Minute
	attemptTimeout = 20 * time.Minute // for everything, also with slow uploads
)

var errNoKey = secrets.ErrNoKey

// failure is why a message was not sent, with a text for the user.
type failure struct {
	state   State // where the message goes
	message string
	err     error
}

// Error is for the log, so it leaves out the message, which names recipients.
func (f *failure) Error() string {
	if f.err != nil {
		return f.err.Error()
	}
	return "refused by the server"
}
func (f *failure) Unwrap() error { return f.err }

// explain returns a text for the user.
func explain(err error) string {
	var f *failure
	var connErr *connect.Error
	switch {
	case errors.As(err, &f):
		return f.message
	case errors.As(err, &connErr):
		return connErr.Message
	case errors.Is(err, accounts.ErrPasswordNeeded):
		return "The stored password cannot be read. Edit the account and enter it again."
	case errors.Is(err, secrets.ErrNoKey):
		return "Scrinium has no secret key, so it cannot read the password."
	default:
		return "The connection was interrupted."
	}
}

// transmit hands a message to the server. Either all recipients get it or
// none: with a part of them, nobody could tell later who has it.
func (s *Service) transmit(ctx context.Context, server connect.Server, m message) error {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	dialCtx, cancelDial := context.WithTimeout(ctx, connectTimeout)
	defer cancelDial()
	client, err := connect.SMTP(dialCtx, server)
	if err != nil {
		var connErr *connect.Error
		if errors.As(err, &connErr) && connErr.Kind == connect.Login {
			// Trying again and again could lock the account.
			return &failure{Failed, connErr.Message, err}
		}
		return err
	}
	defer client.Close()
	defer context.AfterFunc(ctx, func() { client.Close() })()

	if err := client.Mail(m.sender, &smtp.MailOptions{Size: int64(len(m.raw))}); err != nil {
		return refusal(server, "The server refuses to send this message.", err)
	}
	var refused []string
	var worst error
	for _, r := range m.recipients {
		err := client.Rcpt(r, nil)
		var smtpErr *smtp.SMTPError
		if err != nil && !errors.As(err, &smtpErr) {
			return err
		}
		if err != nil {
			refused = append(refused, r)
			if worst == nil || smtpErr.Code >= 500 {
				worst = err
			}
		}
	}
	if len(refused) > 0 {
		text := "The server does not accept the recipient " + strings.Join(refused, ", ") + "."
		if len(m.recipients) > len(refused) {
			text += " Nobody has received the message."
		}
		return refusal(server, text, worst)
	}

	data, err := client.Data()
	if err != nil {
		return refusal(server, "The server refuses to send this message.", err)
	}
	if _, err := data.Write(m.raw); err != nil {
		return err // incomplete, so the server drops it
	}
	// From here on, only an answer tells whether the server has the message.
	if err := s.changeOne(context.WithoutCancel(ctx), `UPDATE outbox SET state = 'sending' WHERE id = ?`, m.id); err != nil {
		return fmt.Errorf("cannot update the outbox: %w", err)
	}
	if err := data.Close(); err != nil {
		var smtpErr *smtp.SMTPError
		if errors.As(err, &smtpErr) {
			return refusal(server, "The server refuses to send this message.", err)
		}
		return &failure{Unclear, "The connection broke before the server confirmed the message. It may have been sent.", err}
	}
	client.CommandTimeout = 5 * time.Second
	client.Quit() //nolint:errcheck // the message is accepted
	return nil
}

func refusal(server connect.Server, text string, err error) error {
	var smtpErr *smtp.SMTPError
	if !errors.As(err, &smtpErr) {
		return err
	}
	f := &failure{Queued, text + server.Quote(smtpErr.Message), nil}
	if smtpErr.Code >= 500 {
		f.state = Failed
	}
	return f
}
