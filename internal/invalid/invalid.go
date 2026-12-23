// Package invalid has the error for input that the user has to correct.
package invalid

// Error is about what the user entered. The reason is a sentence for them.
type Error struct{ Reason string }

func (e *Error) Error() string { return e.Reason }

// New returns an *Error.
func New(reason string) error { return &Error{reason} }
