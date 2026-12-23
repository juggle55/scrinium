// Package contain keeps a bug in one task from ending the whole program.
package contain

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// PanicError is what remains of a panic.
type PanicError struct{ Value any }

func (e *PanicError) Error() string { return fmt.Sprintf("internal error: %v", e.Value) }

// Panics runs f and returns a panic in it as a *PanicError. Use it in every
// goroutine that reads what other servers send: a panic there would end
// Scrinium for all users. It does not reach goroutines that f starts.
func Panics(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			slog.Error("recovered from a panic", "panic", v, "stack", string(debug.Stack()))
			err = &PanicError{v}
		}
	}()
	return f()
}
