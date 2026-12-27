import { useMemo, useState } from "react";
import { t } from "../i18n";
import { closeDrawer, navigate, usePageState } from "../router";
import { Button } from "../ui/Button";
import { SmallMonth } from "../ui/SmallMonth";
import { calendarPath, daysFrom, firstOfMonth, ownDays, visibleDays, type Day } from "./dates.ts";
import type { PageState } from "./events";
import { firstWeekday, useCalendarPlace, useEntries, useLogin, useNewEvent, useNow } from "./shown";

/** Above the small month, where the mail has "New message". */
export function NewEventButton({ className }: { className?: string }) {
  const { createNext } = useNewEvent(useCalendarPlace(useNow()));
  const { form } = usePageState<PageState>() ?? {};
  return createNext ? (
    <Button kind="main" icon="add" aria-keyshortcuts="c" disabled={!!form && !form.edit} onClick={createNext} className={`text-15 ${className}`}>
      {t.form.create}
    </Button>
  ) : null;
}

/** Leads to a day in the view that is open. Its own arrows do not move the view. */
export function JumpMonth() {
  const { view, day, days, timeZone, present } = useCalendarPlace(useNow());
  const [month, setMonth] = useState(firstOfMonth(day));
  const [followed, setFollowed] = useState(day);
  if (followed !== day) {
    // The view has moved, so the month goes along.
    setFollowed(day);
    setMonth(firstOfMonth(day));
  }
  const shown = useMemo(() => visibleDays("month", month, firstWeekday, false), [month]);
  const { events, entries, calendars } = useEntries(shown, timeZone);
  const loaded = events.isSuccess && calendars.isSuccess;
  const counts = useMemo(() => {
    const found = new Map<Day, number>();
    for (const { firstDay, lastDay, task } of entries) {
      if (task) {
        continue; // the label speaks of events
      }
      const first = firstDay < shown[0] ? shown[0] : firstDay;
      for (const d of daysFrom(first, shown.length)) {
        if (d > lastDay || d > shown.at(-1)!) {
          break;
        }
        found.set(d, (found.get(d) ?? 0) + 1);
      }
    }
    return found;
  }, [entries, shown]);
  if (!useLogin()) {
    return null;
  }
  return (
    <SmallMonth
      month={month}
      onMonth={setMonth}
      day={day}
      today={present}
      inView={ownDays(view, day, days)}
      events={loaded ? counts : undefined}
      firstWeekday={firstWeekday}
      onSelect={(d) => {
        const path = calendarPath(view, d);
        if (path === window.location.pathname) {
          closeDrawer(); // it is there already
        } else {
          navigate(path);
        }
      }}
    />
  );
}
