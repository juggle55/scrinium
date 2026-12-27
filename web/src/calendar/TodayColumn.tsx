import { useMemo } from "react";
import { contactPath } from "../contacts/edit.ts";
import { t } from "../i18n";
import { navigate } from "../router";
import { openTask } from "../tasks/useTasks.ts";
import { errorText } from "../ui/classes";
import { Dot } from "../ui/Dot";
import { IconButton } from "../ui/IconButton";
import { filled } from "../themes/data.ts";
import { calendarPath, daysFrom, today, type Day } from "./dates.ts";
import type { PageState } from "./events";
import { describe, eventTitle, formatDay, formatTimeOn } from "./format.ts";
import type { Entry } from "./layout.ts";
import { currentZone, useEntries, useLogin, useNow } from "./shown";
import { eventsToday } from "./today.ts";
import { hideToday, useTodayHidden } from "./todayHidden";

/** Today's events next to an open message, unless they are hidden or there is no calendar. */
export function TodayColumn() {
  const login = useLogin();
  return useTodayHidden() || !login ? null : <Events />;
}

function Events() {
  const now = useNow();
  const timeZone = currentZone();
  const present = today(now, timeZone);
  const days = useMemo(() => daysFrom(present, 2), [present]);
  const { events, calendars, entries } = useEntries(days, timeZone);
  const { events: list, left, next } = eventsToday(entries, now, timeZone);
  const error = events.error ?? calendars.error;
  const loaded = events.data && calendars.data;
  const row = (entry: Entry, day: Day, over: boolean) => (
    <li key={entry.key}>
      <Row entry={entry} over={over} time={formatTimeOn(entry, day, timeZone)} label={describe(entry, timeZone)} onOpen={() => open(entry, day)} />
    </li>
  );
  return (
    <aside data-bar data-today aria-label={t.calendar.todayEvents} className="box-border flex w-70 shrink-0 flex-col border-l border-line bg-surface-side">
      <header className="box-content flex h-15 shrink-0 items-center border-b border-line pr-2 pl-4.5">
        <h2 className="min-w-0 flex-1 truncate text-15 font-bold">{formatDay(present, { weekday: "long", day: "numeric", month: "long" })}</h2>
        <IconButton icon="close" iconSize={18} tone="plain" label={t.calendar.hideToday} onClick={() => hideToday(true)} />
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-2 py-2.5">
        <ul>{list.map(({ entry, over }) => row(entry, present, over))}</ul>
        {!loaded && error && <p className={`px-2.5 py-2 text-13 ${errorText}`}>{t.calendar.eventsFailed({ reason: error.message })}</p>}
        {loaded && !left && (
          <>
            <p className="px-2.5 py-3 text-14 text-muted">{t.calendar.nothingLeft}</p>
            {next && (
              <section aria-label={t.calendar.tomorrow}>
                <h3 className="px-2.5 pt-1.5 pb-1 text-13 font-semibold text-muted">{t.calendar.tomorrow}</h3>
                <ul>{row(next, days[1], false)}</ul>
              </section>
            )}
          </>
        )}
      </div>
    </aside>
  );
}

/** In the week, as from the search. Going back leads to the message. */
const open = ({ event, task }: Entry, day: Day) => task ? openTask("today", task.id, { back: true }) : event.birthday ? navigate(contactPath(event.birthday.contactId)) : navigate(calendarPath("week", day), { state: event.busy ? null : ({ event: { id: event.eventId, key: event.key } } satisfies PageState) });

/** All of it is plain text: it comes from whoever has sent the event. */
function Row({ entry, over, time, label, onOpen }: { entry: Entry; over: boolean; time: string; label: string; onOpen: () => void }) {
  const { event, calendar } = entry;
  return (
    <button
      type="button"
      data-event={entry.key}
      data-over={over || undefined}
      aria-label={label}
      title={label}
      onClick={onOpen}
      className={`flex min-h-11 w-full items-start gap-2.5 rounded-row px-2.5 py-2 text-left hover:bg-selected/50 focus-visible:-outline-offset-2 ${over ? "text-muted" : ""}`}
    >
      <Dot color={filled(calendar.color).backgroundColor} size={10} className="mt-1.25" />
      <span className="min-w-0 flex-1">
        <span className={`line-clamp-2 text-14 break-words ${over ? "" : "font-semibold"} ${event.cancelled || event.declined ? "line-through" : ""}`}>{eventTitle(entry)}</span>
        <span className="block truncate text-13 text-muted">
          {time}
          {event.location && ` · ${event.location}`}
        </span>
      </span>
    </button>
  );
}
