//go:build !(linux || darwin)

package db

import "os"

// flock does nothing here: Scrinium runs on Linux, and this is only for trying it
// elsewhere. unused still finds a running one.
func flock(*os.File, bool) error { return nil }
