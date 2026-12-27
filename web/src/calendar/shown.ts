// What the calendar shows and creates: for its page, the column next to it, and today's
// events next to the mail.

import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { calendarsQuery, eventsKey, preferencesQuery } from "../queries";
import { dueDay } from "../tasks/tasks.ts";
import { useOpenTasks } from "../tasks/useTasks.ts";
import { besideForm } from "../place.ts";
import { navigate, usePageState, usePath } from "../router";
import { useScreen } from "../screen";
import { useCollections } from "../useShares";
import { addDays, calendarPath, dayForNew, readCalendar, startOfDay, today, visibleDays, wall, weekStart, type Day } from "./dates.ts";
import type { PageState } from "./events";
import { taskEntry, toEntry } from "./layout.ts";
import type { Draft } from "./move.ts";
import { currentZone } from "./zone.ts";

export const firstWeekday = weekStart(navigator.language);
export { currentZone };

const eventsStaleTime = 5 * 60_000; // changes are announced, see live.ts

/** The events of some days. */
export function eventsQuery(days: Day[], timeZone: string) {
  const from = new Date(startOfDay(days[0], timeZone)).toISOString();
  const to = new Date(startOfDay(addDays(days.at(-1)!, 1), timeZone)).toISOString();
  return {
    queryKey: [...eventsKey, from, to, timeZone],
    queryFn: () => api.listEvents({ from, to, timeZone }),
    staleTime: eventsStaleTime,
  };
}

/** Whether there can be calendars. */
export const useLogin = () => useCollections("calendar");

/** The events of some days, without those of hidden calendars. */
export function useEntries(days: Day[], timeZone: string) {
  const enabled = useLogin();
  const calendars = useQuery({ ...calendarsQuery, enabled });
  const events = useQuery({ ...eventsQuery(days, timeZone), enabled });
  const list = calendars.data?.calendars;
  // Those that are due on these days, unless the user wants them only in their own part.
  const { tasks, lists } = useOpenTasks(!!useQuery(preferencesQuery).data?.tasksInCalendar);
  const due = useMemo(
    () =>
      tasks.flatMap((x) => {
        const day = dueDay(x, timeZone);
        const list = lists.find((l) => l.id === x.listId);
        return day && list && !x.busy && day >= days[0] && day <= days.at(-1)! ? [taskEntry(x, list, day)] : [];
      }),
    [tasks, lists, days, timeZone],
  );
  const entries = useMemo(() => {
    const shown = new Map(list?.filter((c) => !c.hidden).map((c) => [c.id, c]));
    const dates = (events.data?.events ?? []).flatMap((e) => {
      const calendar = shown.get(e.calendarId);
      return calendar ? [toEntry(e, calendar, timeZone)] : [];
    });
    return due.length > 0 ? [...dates, ...due] : dates;
  }, [events.data, list, timeZone, due]);
  return { calendars, events, entries };
}

/** What the address of the calendar shows. */
export function useCalendarPlace(now: number) {
  const path = usePath();
  const narrow = useScreen() === "phone";
  const timeZone = currentZone();
  const present = today(now, timeZone);
  const { view, day, complete } = readCalendar(besideForm(path), present, narrow);
  const days = useMemo(() => visibleDays(view, day, firstWeekday, narrow), [view, day, narrow]);
  return { view, day, days, complete, narrow, timeZone, present };
}

/** Opens the form for a new event. Both are missing if there is no calendar to write into. */
export function useNewEvent(place: ReturnType<typeof useCalendarPlace>) {
  const { view, day, days, present, timeZone } = place;
  const calendars = useQuery({ ...calendarsQuery, enabled: useLogin() }).data?.calendars;
  const { event, form } = usePageState<PageState>() ?? {};
  if (!calendars?.some((c) => !c.readOnly)) {
    return {};
  }
  const createAt = (newDay: Day, minutes: number) => navigate(calendarPath(view, day), { replace: !!(event || form), state: { form: { day: newDay, minutes } } satisfies PageState });
  /** At a time that was pulled. */
  const createDraft = (draft: Draft) => navigate(calendarPath(view, day), { replace: !!(event || form), state: { form: { draft } } satisfies PageState });
  /** On the day that is in view, at the next full hour. */
  const createNext = () => createAt(dayForNew(view, day, days, present), (Math.floor(wall(Date.now(), timeZone).minutes / 60) + 1) * 60);
  return { createAt, createDraft, createNext };
}

/** The time, new with every minute and when someone looks at the page again, such as after the computer slept. */
export function useNow(): number {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    let timer: number;
    const tick = () => {
      window.clearTimeout(timer);
      setNow(Date.now());
      timer = window.setTimeout(tick, 60_000 - (Date.now() % 60_000) + 20);
    };
    tick();
    document.addEventListener("visibilitychange", tick);
    window.addEventListener("focus", tick);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", tick);
      window.removeEventListener("focus", tick);
    };
  }, []);
  return now;
}
