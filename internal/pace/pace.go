// Package pace has the list of how often Scrinium can look at a server.
package pace

import "slices"

// Choices are the minutes between two rounds that a user can choose. The database has the same list, see
// migration 0046.
func Choices() []int { return []int{1, 2, 5, 15, 30, 60} }

// Known reports whether something is one of them.
func Known(minutes int) bool { return slices.Contains(Choices(), minutes) }
