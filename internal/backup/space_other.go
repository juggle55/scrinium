//go:build !(linux || darwin)

package backup

import "math"

// freeSpace is not known here: Scrinium runs on Linux.
func freeSpace(string) (int64, error) { return math.MaxInt64, nil }
