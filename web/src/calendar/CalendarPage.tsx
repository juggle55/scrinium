import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type CalendarEvent } from "../api";
import { MenuButton } from "../Drawer";
import { say, t } from "../i18n";
import { Icon, Marked } from "../parts";
import { calendarsQuery, davAccountQuery, eventsKey } from "../queries";
import { navigate, usePageState } from "../router";
import { useShortcuts } from "../shortcuts";
import { errorBox, primaryButton, warningBox } from "../ui";
import { addDays, isDay, move, startOfDay, today, visibleDays, wall, weekNumber, weekStart, type Day, type View } from "./dates.ts";
import EventDetails from "./EventDetails";
import EventForm from "./EventForm";
import { type PageState } from "./events.ts";
import { formatDay, formatDays, longDay } from "./format.ts";
import { toEntry, type Entry } from "./layout.ts";
import List from "./List";
import Month from "./Month";
import TimeGrid from "./TimeGrid";

/** What every view gets. */
export type ViewProps = {
  days: Day[];
  entries: Entry[];
  today: Day;
  now: number;
  timeZone: string;
  /** The key of the open event. */
  selected?: string;
  onOpen: (entry: Entry) => void;
  onDay: (day: Day) => void;
  /** Creates an event. Missing if there is no calendar to write into. */
  onNew?: (day: Day, minutes: number) => void;
};

const views: View[] = ["month", "week", "day", "list"];
const firstWeekday = weekStart(navigator.language);
const eventsStaleTime = 5 * 60_000; // changes are announced, see live.ts

const address = (view: View, day: Day) => `/calendar/${view}/${day}`;

export default function CalendarPage({ path }: { path: string }) {
  const now = useNow();
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const narrow = useNarrow();
  const present = today(now, timeZone);
  const match = /^\/calendar\/(month|week|day|list)\/([\d-]+)\/?$/.exec(path);
  const valid = match && isDay(match[2]);
  const view = valid ? (match[1] as View) : narrow ? "list" : "week";
  const day = valid ? match[2] : present;
  useEffect(() => {
    if (!valid) {
      navigate(address(view, day), { replace: true });
    }
  }, [valid, view, day]);

  const account = useQuery(davAccountQuery);
  const usable = account.data?.configured && account.data.username;
  if (account.isError || (account.data && !usable)) {
    return (
      <Frame title={t.calendar.title}>
        <div className="space-y-4 p-6 text-center text-sm">
          {account.isError ? (
            <p className={errorBox}>{t.calendar.failed({ reason: account.error.message })}</p>
          ) : account.data?.configured ? (
            <>
              <p className="text-zinc-500">{t.calendar.logIn}</p>
              <button type="button" onClick={() => navigate("/settings")} className={primaryButton}>
                {t.openSettings}
              </button>
            </>
          ) : (
            <p className="text-zinc-500">
              <Marked text={t.calendar.notSetUp} />
            </p>
          )}
        </div>
      </Frame>
    );
  }
  return <Calendar {...{ view, day, narrow, now, timeZone, present }} ready={!!usable} />;
}

type CalendarProps = {
  view: View;
  day: Day;
  narrow: boolean;
  now: number;
  timeZone: string;
  present: Day;
  ready: boolean;
};

function Calendar({ view, day, narrow, now, timeZone, present, ready }: CalendarProps) {
  const queryClient = useQueryClient();
  const range = useCallback(
    (d: Day) => {
      const days = visibleDays(view, d, firstWeekday, narrow);
      const from = new Date(startOfDay(days[0], timeZone)).toISOString();
      const to = new Date(startOfDay(addDays(days.at(-1)!, 1), timeZone)).toISOString();
      return {
        days,
        query: {
          queryKey: [...eventsKey, from, to, timeZone],
          queryFn: () => api.calendarEvents(from, to, timeZone),
          staleTime: eventsStaleTime,
        },
      };
    },
    [view, narrow, timeZone],
  );
  const { days, query } = useMemo(() => range(day), [range, day]);
  const calendars = useQuery({ ...calendarsQuery, enabled: ready });
  const events = useQuery({ ...query, enabled: ready });
  const loaded = events.isSuccess;
  useEffect(() => {
    if (loaded) {
      void queryClient.prefetchQuery(range(move(view, day, 1, narrow)).query);
      void queryClient.prefetchQuery(range(move(view, day, -1, narrow)).query);
    }
  }, [loaded, queryClient, range, view, day, narrow]);

  const list = calendars.data?.calendars;
  const entries = useMemo(() => {
    const shown = new Map(list?.filter((c) => !c.hidden).map((c) => [c.id, c]));
    return (events.data?.events ?? []).flatMap((e: CalendarEvent) => {
      const calendar = shown.get(e.calendarId);
      return calendar ? [toEntry(e, calendar, timeZone)] : [];
    });
  }, [events.data, list, timeZone]);

  const { event: open, form } = usePageState<PageState>() ?? {};
  const selected = open && `${open.id}:${open.key}`;
  const close = () => {
    if (open) {
      window.history.back();
    }
  };
  // Closing leads back to the event, for the keyboard.
  const lastOpen = useRef(selected);
  useEffect(() => {
    if (lastOpen.current && !selected) {
      document.querySelector<HTMLElement>(`[data-event="${CSS.escape(lastOpen.current)}"]`)?.focus({ preventScroll: true });
    }
    lastOpen.current = selected;
  }, [selected]);

  const canWrite = list?.some((c) => !c.readOnly);
  const show = (state: PageState, replace = false, at: Day = day) => navigate(address(view, at), { replace, state });
  const createAt = (newDay: Day, minutes: number) => show({ form: { day: newDay, minutes } }, !!(open || form));
  /** Today if it is visible, otherwise on the first day, at the next full hour. */
  const createNext = () => createAt(days.includes(present) ? present : day, (Math.floor(wall(Date.now(), timeZone).minutes / 60) + 1) * 60);

  const go = (nextView: View, nextDay: Day) => navigate(address(nextView, nextDay));
  const step = (direction: 1 | -1) => go(view, move(view, day, direction, narrow));
  useShortcuts({
    t: () => go(view, present),
    j: () => step(1),
    k: () => step(-1),
    m: () => go("month", day),
    w: () => go("week", day),
    d: () => go("day", day),
    l: () => go("list", day),
    ...(canWrite && !form && { c: createNext }),
    ...(open && { Escape: close }),
  });

  const period = view === "week" && narrow ? "threeDays" : view;
  const status = calendars.data?.status;
  const loading = !events.data ? !events.isError : status?.state === "syncing";
  const props: ViewProps = {
    days,
    entries,
    today: present,
    now,
    timeZone,
    selected,
    onOpen: (entry) => {
      const event = { id: entry.event.eventId, key: entry.event.key };
      if (selected !== entry.key) {
        show({ event }, !!(open || form));
      }
    },
    onDay: (d) => go("day", d),
    onNew: canWrite ? createAt : undefined,
  };
  return (
    <Frame
      title={title(view, day, days)}
      detail={
        loading
          ? t.loading
          : [
              (view === "week" || view === "day") && t.calendar.week({ n: String(weekNumber(days)) }),
              events.data && entries.length === 0 && t.calendar.nothing,
            ]
              .filter(Boolean)
              .join(" · ")
      }
      controls={
        <>
          <div className="flex gap-1">
            <IconButton label={t.calendar.previous[period]} shortcut="k" onClick={() => step(-1)} path="M15 5l-7 7 7 7" />
            <button type="button" aria-keyshortcuts="t" onClick={() => go(view, present)} className={smallButton}>
              {t.calendar.today}
            </button>
            <IconButton label={t.calendar.next[period]} shortcut="j" onClick={() => step(1)} path="M9 5l7 7-7 7" />
          </div>
          <input
            key={day}
            type="date"
            aria-label={t.calendar.goTo}
            defaultValue={day}
            // While typing, the browser reports years such as 0002.
            onChange={(e) => isDay(e.target.value) && go(view, e.target.value)}
            className="w-36 rounded-md border border-zinc-300 bg-white px-2 py-1 text-base md:text-sm dark:border-zinc-700 dark:bg-zinc-900 dark:[color-scheme:dark]"
          />
          {canWrite && (
            <button type="button" aria-keyshortcuts="c" onClick={createNext} className="rounded-md bg-brand px-2.5 py-1 font-medium text-white">
              {t.form.create}
            </button>
          )}
          <nav aria-label={t.calendar.view} className="flex rounded-md border border-zinc-300 dark:border-zinc-700">
            {views.map((v) => (
              <button
                key={v}
                type="button"
                aria-current={v === view ? "page" : undefined}
                aria-keyshortcuts={v[0]}
                onClick={() => go(v, day)}
                className={`px-2.5 py-1 first:rounded-l-md last:rounded-r-md ${
                  v === view ? "bg-brand text-white" : "hover:bg-zinc-100 dark:hover:bg-zinc-800"
                }`}
              >
                {t.calendar.views[v]}
              </button>
            ))}
          </nav>
        </>
      }
    >
      {(events.isError || calendars.isError) && (
        <p role="alert" className={`${errorBox} m-3`}>
          {t.calendar.eventsFailed({ reason: (events.error ?? calendars.error)?.message ?? "" })}
        </p>
      )}
      {status?.lastError && (
        <p role="status" className={`${warningBox} m-3 py-2`}>
          {say(status.lastError)} {t.calendar.outdated}{" "}
          {status.state === "stopped" && (
            <button type="button" onClick={() => navigate("/settings")} className="underline">
              {t.openSettings}
            </button>
          )}
        </p>
      )}
      {events.data?.truncated && (
        <p role="status" className={`${warningBox} m-3 py-2`}>
          {t.calendar.truncated}
        </p>
      )}
      <div className="flex min-h-0 flex-1">
        <div className={`flex min-h-0 min-w-0 flex-1 flex-col ${open || form ? "max-lg:hidden" : ""}`}>
          {view === "month" ? (
            // On phones, days are too small to hit a free place.
            <Month {...props} onNew={narrow ? undefined : props.onNew} month={day.slice(0, 7)} />
          ) : view === "list" ? (
            <List {...props} loading={loading} />
          ) : (
            <TimeGrid {...props} />
          )}
        </div>
        {open && (
          <EventDetails
            key={selected}
            id={open.id}
            occurrence={open.key}
            timeZone={timeZone}
            calendars={list ?? []}
            onClose={close}
            onEdit={(scope) => show({ form: { edit: { ...open, ...scope } } }, true)}
          />
        )}
        {form && (
          <EventForm
            key={JSON.stringify(form)}
            form={form}
            timeZone={timeZone}
            calendars={list ?? []}
            onDone={(event) => {
              if (event) {
                const start = event.allDay ? event.start : wall(Date.parse(event.start), timeZone).day;
                const visible = !!form.edit || days.includes(start);
                show({ event: { id: event.eventId, key: event.key } }, true, visible ? day : start);
              } else if (form.edit) {
                show({ event: { id: form.edit.id, key: form.edit.key } }, true);
              } else {
                window.history.back();
              }
            }}
            onRestore={(restore) => show({ form: { ...form, restore } })}
          />
        )}
      </div>
    </Frame>
  );
}

const smallButton =
  "rounded-md border border-zinc-300 px-2.5 py-1 hover:bg-zinc-100 dark:border-zinc-700 dark:hover:bg-zinc-800";

function IconButton(props: { label: string; shortcut: string; path: string; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={props.label}
      title={props.label}
      aria-keyshortcuts={props.shortcut}
      onClick={props.onClick}
      className={`${smallButton} px-1.5`}
    >
      <Icon path={props.path} className="h-4 w-4" />
    </button>
  );
}

type FrameProps = { title: string; detail?: string; controls?: ReactNode; children: ReactNode };

function Frame({ title, detail, controls, children }: FrameProps) {
  return (
    <>
      <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-zinc-200 px-4 py-2 text-sm md:px-6 dark:border-zinc-800">
        <div className="flex min-w-fit flex-1 items-center gap-2 max-md:min-w-0 max-md:basis-full">
          <MenuButton />
          <h1 className="truncate font-semibold">{title}</h1>
          <span role="status" className="shrink-0 text-xs text-zinc-500">
            {detail}
          </span>
        </div>
        {controls}
      </header>
      {children}
    </>
  );
}

function title(view: View, day: Day, days: Day[]): string {
  switch (view) {
    case "month":
      return formatDay(day, { month: "long", year: "numeric" });
    case "day":
      return formatDay(day, longDay);
    default:
      return formatDays(days[0], days.at(-1)!, { day: "numeric", month: "short", year: "numeric" });
  }
}

/** The time, new with every minute and when the page becomes visible again. */
function useNow(): number {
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
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", tick);
    };
  }, []);
  return now;
}

/** Narrower than Tailwind's "md", like the drawer of the sidebar. */
const narrowQuery = window.matchMedia("(width < 48rem)");

function useNarrow(): boolean {
  return useSyncExternalStore(
    (listener) => {
      narrowQuery.addEventListener("change", listener);
      return () => narrowQuery.removeEventListener("change", listener);
    },
    () => narrowQuery.matches,
  );
}
