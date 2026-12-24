package contain

import (
	"errors"
	"testing"
)

func TestPanics(t *testing.T) {
	var list []int
	var panicked *PanicError
	if err := Panics(func() error { list[0]++; return nil }); !errors.As(err, &panicked) {
		t.Errorf("err = %v", err)
	}
	want := errors.New("ordinary")
	if err := Panics(func() error { return want }); err != want {
		t.Errorf("err = %v", err)
	}
	if err := Panics(func() error { return nil }); err != nil {
		t.Errorf("err = %v", err)
	}
}
