package send

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	connectTimeout = time.Minute
	attemptTimeout = 20 * time.Minute // for everything, also with slow uploads
)

// failure is why a message was not sent, with a text for the user.
type failure struct {
	state   State // where the message goes
	message phrase.Text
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
func explain(err error) phrase.Text {
	var f *failure
	var connErr *connect.Error
	switch {
	case errors.As(err, &f):
		return f.message
	case errors.As(err, &connErr):
		return connErr.Message
	case accounts.Explain(err) != nil:
		return accounts.Explain(err)
	default:
		return phrase.Interrupted.Say()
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
		if errors.As(err, &connErr) && (connErr.Kind == connect.Login || connErr.Kind == connect.SignIn) {
			// Trying again and again could lock the account.
			return &failure{Failed, connErr.Message, err}
		}
		return err
	}
	defer client.Close()
	defer context.AfterFunc(ctx, func() { client.Close() })()

	if err := client.Mail(m.sender, &smtp.MailOptions{Size: int64(len(m.raw))}); err != nil {
		text := phrase.MessageRefused.Say()
		if refusesSender(err) || isRefusal(err, 550, 553) {
			text = phrase.SenderRefused.Say(m.sender)
		}
		return refusal(server, text, err)
	}
	var refused []string
	var worst error
	for _, r := range m.recipients {
		err := client.Rcpt(r, nil)
		var smtpErr *smtp.SMTPError
		if err != nil && !errors.As(err, &smtpErr) {
			return err
		}
		if refusesSender(err) {
			return refusal(server, phrase.SenderRefused.Say(m.sender), err)
		}
		if err != nil {
			refused = append(refused, r)
			if worst == nil || smtpErr.Code >= 500 {
				worst = err
			}
		}
	}
	if len(refused) > 0 {
		text := phrase.RecipientsRefused.Say(strings.Join(refused, ", "))
		if len(m.recipients) > len(refused) {
			text = phrase.Join(text, phrase.NobodyReceived.Say())
		}
		return refusal(server, text, worst)
	}

	data, err := client.Data()
	if err != nil {
		return refusal(server, phrase.MessageRefused.Say(), err)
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
		if refusesSender(err) {
			return refusal(server, phrase.SenderRefused.Say(m.sender), err)
		} else if errors.As(err, &smtpErr) {
			return refusal(server, phrase.MessageRefused.Say(), err)
		}
		return &failure{Unclear, phrase.Unconfirmed.Say(), err}
	}
	client.CommandTimeout = 5 * time.Second
	client.Quit() //nolint:errcheck // the message is accepted
	return nil
}

func isRefusal(err error, codes ...int) bool {
	var smtpErr *smtp.SMTPError
	return errors.As(err, &smtpErr) && slices.Contains(codes, smtpErr.Code)
}

// refusesSender recognizes servers that do not accept the address to send
// from. That can happen at any point: Microsoft has a code of its own, and
// Postfix by default waits for the first recipient.
func refusesSender(err error) bool {
	var smtpErr *smtp.SMTPError
	if !errors.As(err, &smtpErr) || smtpErr.Code < 500 {
		return false
	}
	text := strings.ToLower(smtpErr.Message)
	return smtpErr.EnhancedCode == smtp.EnhancedCode{5, 7, 60} || strings.Contains(text, "sendasdenied") ||
		strings.Contains(text, "send as this sender") || strings.Contains(text, "sender address rejected")
}

func refusal(server connect.Server, text phrase.Text, err error) error {
	var smtpErr *smtp.SMTPError
	if !errors.As(err, &smtpErr) {
		return err
	}
	f := &failure{Queued, phrase.Join(text, server.Quote(smtpErr.Message)), nil}
	if smtpErr.Code >= 500 {
		f.state = Failed
	}
	return f
}
