// Package invalid has the error for input that the user has to correct.
package invalid

import "github.com/juggle55/scrinium/internal/phrase"

// Error is about what the user entered. The reason is for them.
type Error struct{ Reason phrase.Text }

func (e *Error) Error() string { return e.Reason.String() }

// New returns an *Error.
func New(reason phrase.Text) error { return &Error{reason} }
