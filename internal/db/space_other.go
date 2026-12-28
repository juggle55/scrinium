//go:build !(linux || darwin)

package db

import "math"

// FreeSpace is not known here: Scrinium runs on Linux.
func FreeSpace(string) (int64, error) { return math.MaxInt64, nil }
