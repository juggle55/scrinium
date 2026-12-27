package invalid

import (
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

// MaxAhead is how far away something can be that Scrinium has to do.
const MaxAhead = 366 * 24 * time.Hour

// CheckAhead refuses a time for something that Scrinium has to do later, if it is over or too far away.
func CheckAhead(at time.Time) error {
	// A clock may be a little behind, and dialogs take time.
	if left := time.Until(at); left < -5*time.Minute || left > MaxAhead {
		return New(phrase.BadSendTime.Say())
	}
	return nil
}
