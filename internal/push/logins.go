package push

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

// NewLogin tells the other devices of a user that someone has logged in with a
// browser that they have not used before. It does not block.
func (s *Service) NewLogin(userID, sessionID int64, userAgent string) {
	s.warn(userID, "a new login", fmt.Sprintf("login-%d", sessionID), func(n phrase.Notification) (title, text string) {
		return n.NewLogin(deviceName(userAgent))
	})
}

// WrongCodes tells all devices of a user that someone has entered the right password, but not the
// code after it. It does not block.
func (s *Service) WrongCodes(userID int64) {
	s.warn(userID, "wrong codes", "codes", phrase.Notification.WrongCodes)
}

// warn sends something about the security of a user, which leads to the settings for it.
func (s *Service) warn(userID int64, what, tag string, say func(phrase.Notification) (title, text string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.start(what, func() error {
		devices, err := s.store.targetIDs(s.ctx, userID, 0)
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, id := range devices {
			s.start("sending", func() error {
				return s.deliver(id, time.Time{}, func(t target) notification {
					n := notification{Path: "/settings/security", Tag: tag, Language: t.language}
					n.Title, n.Body = say(phrase.NotificationIn(t.language))
					return n
				})
			})
		}
		return nil
	})
}

type known struct {
	name    string
	pattern *regexp.Regexp
}

// The same as in web/src/deviceName.ts, except that only the browser itself knows
// whether a Mac is an iPad.
var (
	browsers = []known{
		{"Edge", regexp.MustCompile(`Edg(e|A|iOS)?/`)},
		{"Opera", regexp.MustCompile(`OPR/`)},
		{"Samsung Internet", regexp.MustCompile(`SamsungBrowser/`)},
		{"Firefox", regexp.MustCompile(`Firefox/|FxiOS/`)},
		{"Chrome", regexp.MustCompile(`Chrom(e|ium)/|CriOS/`)},
		{"Safari", regexp.MustCompile(`Safari/`)},
	}
	systems = []known{
		{"iPhone", regexp.MustCompile(`iPhone`)},
		{"iPad", regexp.MustCompile(`iPad`)},
		{"Android", regexp.MustCompile(`Android`)},
		{"Mac", regexp.MustCompile(`Macintosh`)},
		{"Windows", regexp.MustCompile(`Windows`)},
		{"ChromeOS", regexp.MustCompile(`CrOS`)},
		{"Linux", regexp.MustCompile(`Linux`)},
	}
)

// deviceName is empty for a browser that nobody knows. Nothing of what it says
// about itself is passed on as it is.
func deviceName(userAgent string) string {
	var parts []string
	for _, list := range [][]known{browsers, systems} {
		for _, k := range list {
			if k.pattern.MatchString(userAgent) {
				parts = append(parts, k.name)
				break
			}
		}
	}
	return strings.Join(parts, ", ")
}
