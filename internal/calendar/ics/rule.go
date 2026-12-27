package ics

import (
	"strconv"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// rule is an RRULE. It is ignored if it cannot be calculated in a reasonable
// time, or not at all; only the first occurrence is shown then.
type rule struct {
	opt      rrule.ROption
	ignored  bool
	hasUntil bool // else opt.Until is only a technical limit
}

const (
	maxInterval = 10_000
	maxList     = 400 // values in one part of a rule
	maxTimes    = 100 // times per day
)

// parseRule reads a rule for wall times. rrule-go calculates it, but some rules
// would keep it busy forever, so they are sorted out here.
func parseRule(value string, start moment) *rule {
	r := &rule{ignored: true}
	var parts []string
	var until time.Time
	times, freq := 1, ""
	for part := range strings.SplitSeq(strings.ToUpper(strings.TrimSpace(value)), ";") {
		name, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		n := strings.Count(v, ",") + 1
		if n > maxList {
			return r
		}
		switch name {
		case "FREQ":
			freq = v
		case "UNTIL":
			var ok bool
			if until, ok = parseUntil(v, start); !ok {
				return r
			}
			continue
		case "INTERVAL":
			if i, err := strconv.Atoi(v); err != nil || i < 1 || i > maxInterval {
				return r
			}
		case "BYHOUR", "BYMINUTE", "BYSECOND":
			if times *= n; times > maxTimes {
				return r
			}
			// With an interval that never meets them, the search has no end.
			if freq == "HOURLY" || strings.Contains(strings.ToUpper(value), "FREQ=HOURLY") {
				return r
			}
		case "COUNT", "BYDAY", "BYMONTHDAY", "BYYEARDAY", "BYWEEKNO", "BYMONTH", "BYSETPOS", "WKST":
		case "":
			continue // a semicolon at the end
		case "RSCALE":
			if v != "GREGORIAN" {
				return r
			}
			continue
		default:
			if strings.HasPrefix(name, "X-") {
				continue
			}
			return r
		}
		parts = append(parts, name+"="+v)
	}
	switch freq {
	case "HOURLY", "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
	default: // every minute or second is no appointment
		return r
	}
	opt, err := rrule.StrToROption(strings.Join(parts, ";"))
	if err != nil {
		return r
	}
	if r.hasUntil = !until.IsZero(); !r.hasUntil {
		// Otherwise rrule-go stops after 290 years, but Outlook describes time
		// zones from 1601 on.
		until = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	}
	opt.Dtstart, opt.Until = start.wall, until
	if _, err := rrule.NewRRule(*opt); err != nil {
		return r
	}
	r.opt = *opt
	// Rules without any date, such as every 30 February, take the longest. Find
	// out once, instead of with every question.
	if _, ok := r.iterator()(); !ok {
		return r
	}
	r.ignored = false
	return r
}

// parseUntil returns the last wall time that belongs to the rule.
func parseUntil(v string, start moment) (time.Time, bool) {
	if t, err := time.Parse(dateFormat, v); err == nil {
		// Not allowed for events with a time, but common. It includes the day.
		return t.Add(24*time.Hour - time.Second), true
	}
	t, err := time.Parse(wallFormat, strings.TrimSuffix(v, "Z"))
	if err != nil {
		return t, false
	}
	if strings.HasSuffix(v, "Z") && start.zone != nil {
		t = start.zone.toWall(t)
	}
	return t, true
}

func (r *rule) iterator() rrule.Next { return iterate(r.opt) }

// iteratorFrom may leave out what comes before a wall time. A rule for every
// day or week without a number of times is the same if it starts some whole
// periods later, so there is no need to calculate all the years before.
func (r *rule) iteratorFrom(from time.Time) rrule.Next {
	opt := r.opt
	period := map[rrule.Frequency]time.Duration{rrule.HOURLY: time.Hour, rrule.DAILY: day, rrule.WEEKLY: 7 * day}[opt.Freq] * time.Duration(max(opt.Interval, 1))
	// The first period may begin before the start, so one stays.
	if skip := from.Sub(opt.Dtstart)/max(period, 1) - 1; period > 0 && opt.Count == 0 && skip > 0 {
		opt.Dtstart = opt.Dtstart.Add(skip * period)
	}
	return iterate(opt)
}

// iterate contains the crashes of rrule-go on what does not exist, such as the tenth Friday of a
// month, or in the year 0. There is no date then.
func iterate(opt rrule.ROption) (next rrule.Next) {
	none := func() (time.Time, bool) { return time.Time{}, false }
	defer func() {
		if recover() != nil {
			next = none
		}
	}()
	set, err := rrule.NewRRule(opt)
	if err != nil {
		return none
	}
	dates := set.Iterator()
	return func() (t time.Time, ok bool) {
		defer func() {
			if recover() != nil {
				t, ok = none()
			}
		}()
		return dates()
	}
}
