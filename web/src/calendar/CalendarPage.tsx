import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { contactPath } from "../contacts/edit.ts";
import { MenuButton } from "../frame/MenuButton";
import { say, t } from "../i18n";
import { Marked } from "../parts";
import { layoutOf } from "../place.ts";
import { calendarsQuery, davAccountQuery, receivedQuery } from "../queries";
import { navigate, usePageState } from "../router";
import { useScreen } from "../screen";
import { openTask } from "../tasks/useTasks.ts";
import { areaPath } from "../settings/areas.ts";
import { useShortcuts } from "../shortcuts";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { FloatingButton } from "../ui/FloatingButton";
import { CalendarBar } from "./Bar";
import { calendarPath, move, visibleDays, wall, type Day, type View } from "./dates.ts";
import EventDetails from "./EventDetails";
import EventForm, { calendarForNew } from "./EventForm";
import { type PageState } from "./events.ts";
import { formatWhen } from "./format.ts";
import type { Entry } from "./layout.ts";
import { draftOf, drawnEntry, moved, type Pull, type Spot } from "./move.ts";
import { moveEvent } from "./moveEvent";
import List from "./List";
import Month from "./Month";
import { eventsQuery, firstWeekday, useCalendarPlace, useEntries, useLogin, useNewEvent, useNow } from "./shown";
import TimeGrid from "./TimeGrid";
import { useSwipe } from "./useSwipe";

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
  /** An event is being pulled somewhere, perhaps by a finger, or not any more. Missing while the last one is stored. */
  onPull?: (entry: Entry, pull?: Pull, finger?: boolean) => void;
  onDrop?: (entry: Entry, pull: Pull) => void;
  /**
   * The time of a new event is being pulled from one place to another, or not any more. Without a second place, it
   * has the usual length. Missing if there is no calendar to write into.
   */
  onDraw?: (from?: Spot, to?: Spot, finger?: boolean) => void;
  /** It was let go there. */
  onDrawn?: (from: Spot, to?: Spot) => void;
};

type Props = { /** The form for a message, in the place of an event. */ writing?: ReactNode };

export default function CalendarPage({ writing }: Props) {
  const now = useNow();
  const place = useCalendarPlace(now);
  const { view, day, complete } = place;
  useEffect(() => {
    if (!complete && !writing) {
      navigate(calendarPath(view, day), { replace: true });
    }
  }, [complete, !writing, view, day]);

  const account = useQuery(davAccountQuery);
  const usable = useLogin();
  const shares = useQuery(receivedQuery);
  const others = useQuery(calendarsQuery);
  // Not before it is known that nobody shares a calendar either.
  if (!usable && (account.isError || (account.data && !shares.isPending && !others.isPending))) {
    return writing || (
      <Alone>
        {account.isError ? (
          <p className={errorBox}>{t.calendar.failed({ reason: account.error.message })}</p>
        ) : account.data?.configured ? (
          <>
            <p className="text-muted">{t.calendar.logIn}</p>
            <Button kind="main" onClick={() => navigate(areaPath("calendar"))}>
              {t.openSettings}
            </Button>
          </>
        ) : (
          <p className="text-muted">
            <Marked text={t.calendar.notSetUp} />
          </p>
        )}
      </Alone>
    );
  }
  return <Calendar place={place} now={now} writing={writing} />;
}

/** The page without a calendar. */
const Alone = ({ children }: { children: ReactNode }) => (
  <div className="min-h-0 flex-1 overflow-y-auto bg-surface-list">
    <header data-bar className="box-content flex h-15 items-center gap-1 border-b border-line px-3.5 max-md:bg-surface-side md:px-6">
      <MenuButton />
      <h1 className="truncate text-18 font-bold md:text-20">{t.calendar.title}</h1>
    </header>
    <div className="space-y-4 p-6 text-center text-14">{children}</div>
  </div>
);

function Calendar({ place, now, writing }: Props & { place: ReturnType<typeof useCalendarPlace>; now: number }) {
  const { view, day, days, narrow, timeZone, present } = place;
  const queryClient = useQueryClient();
  const { beside } = layoutOf(useScreen(), "calendar");
  const { calendars, events, entries } = useEntries(days, timeZone);
  const loaded = events.isSuccess;
  const daysOf = useCallback((d: Day) => visibleDays(view, d, firstWeekday, narrow), [view, narrow]);
  useEffect(() => {
    if (loaded) {
      void queryClient.prefetchQuery(eventsQuery(daysOf(move(view, day, 1, narrow)), timeZone));
      void queryClient.prefetchQuery(eventsQuery(daysOf(move(view, day, -1, narrow)), timeZone));
    }
  }, [loaded, queryClient, daysOf, view, day, narrow, timeZone]);

  const list = calendars.data?.calendars;
  const { event: open, form } = usePageState<PageState>() ?? {};
  const opened = !!(open || form || writing);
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

  const { createAt, createDraft, createNext } = useNewEvent(place);
  const show = (state: PageState, replace = false, at: Day = day) => navigate(calendarPath(view, at), { replace, state });
  const go = (nextView: View, nextDay: Day) => navigate(calendarPath(nextView, nextDay));
  const step = (direction: 1 | -1) => go(view, move(view, day, direction, narrow));
  const shortcuts = {
    t: () => go(view, present),
    j: () => step(1),
    k: () => step(-1),
    m: () => go("month", day),
    w: () => go("week", day),
    d: () => go("day", day),
    l: () => go("list", day),
    ...(createNext && !form && { c: createNext }),
    ...(open && { Escape: close }),
  };
  // While someone writes, a key next to a field must not close anything.
  useShortcuts(writing ? {} : shortcuts);
  // The month and the list are too long to swipe through them by mistake.
  const surface = useRef<HTMLDivElement>(null);
  useSwipe(surface, narrow && (view === "day" || view === "week") ? step : undefined);

  const status = calendars.data?.status;
  const loading = !events.data ? !events.isError : status?.state === "syncing";
  // Where an event would go. It stays there until the server has answered and the list is new.
  const [target, setTarget] = useState<{ entry: Entry; stored: boolean; finger?: boolean }>();
  const shown = useMemo(
    () => (!target ? entries : target.entry.drawn ? [...entries, target.entry] : entries.map((e) => (e.key === target.entry.key ? target.entry : e))),
    [entries, target],
  );
  const draft = (from: Spot, to?: Spot) => draftOf(days, from, to, view === "month", timeZone);
  const onDraw = (from?: Spot, to?: Spot, finger?: boolean) => {
    const calendar = calendarForNew(list ?? []);
    const entry = from && calendar && drawnEntry(draft(from, to), calendar, timeZone);
    // The pointer moves more often than the time.
    setTarget((now) => (entry && now && now.entry.event.start === entry.event.start && now.entry.event.end === entry.event.end ? now : entry && { entry, stored: false, finger }));
  };
  const onPull = (entry: Entry, pull?: Pull, finger?: boolean) => setTarget(pull && { entry: moved(entry, pull, timeZone), stored: false, finger });
  const onDrop = async (entry: Entry, pull: Pull) => {
    setTarget({ entry: moved(entry, pull, timeZone), stored: true });
    const event = await moveEvent(entry.event, pull, timeZone);
    setTarget(undefined);
    if (event && selected === entry.key) {
      show({ event: { id: event.eventId, key: event.key } }, true);
    }
  };
  const props: ViewProps = {
    days,
    entries: shown,
    today: present,
    now,
    timeZone,
    selected,
    onOpen: (entry) => {
      if (entry.task) {
        openTask("today", entry.task.id, { back: true });
        return;
      }
      if (entry.event.birthday) {
        navigate(contactPath(entry.event.birthday.contactId));
        return;
      }
      const event = { id: entry.event.eventId, key: entry.event.key };
      if (selected !== entry.key && !entry.event.busy) {
        show({ event }, opened);
      }
    },
    onDay: (d) => go("day", d),
    onNew: createAt,
    ...(!target?.stored && { onPull, onDrop: (entry, pull) => void onDrop(entry, pull) }),
    ...(!target?.stored && createDraft && { onDraw, onDrawn: (from, to) => createDraft(draft(from, to)) }),
  };
  const panel = writing || (open ? (
    <EventDetails
      key={selected}
      id={open.id}
      occurrence={open.key}
      timeZone={timeZone}
      calendars={list ?? []}
      onClose={close}
      onEdit={(scope) => show({ form: { edit: { ...open, ...scope } } }, true)}
    />
  ) : (
    form && (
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
    )
  ));
  // On phones, what is open has a bar of its own and takes the whole page.
  const covered = opened && narrow;
  return (
    <>
      <div className={covered ? "hidden" : "contents"}>
        <CalendarBar
          {...{ view, day, days }}
          note={loading ? t.loading : events.data && entries.length === 0 ? t.calendar.nothing : undefined}
          onStep={step}
          onToday={() => go(view, present)}
          onView={(v) => go(v, day)}
          onDay={(d) => go(view, d)}
          onNew={form ? undefined : createNext}
        />
        {(events.isError || calendars.isError) && (
          <p role="alert" className={`${errorBox} m-3`}>
            {t.calendar.eventsFailed({ reason: (events.error ?? calendars.error)?.message ?? "" })}
          </p>
        )}
        {status?.lastError && (
          <p role="status" className={`${warningBox} m-3 py-2`}>
            {say(status.lastError)} {t.calendar.outdated}{" "}
            {status.state === "stopped" && (
              <button type="button" onClick={() => navigate(areaPath("calendar"))} className="underline">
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
      </div>
      <div className="flex min-h-0 flex-1">
        <div ref={surface} data-view={view} data-lifted={target?.finger || undefined} className={`relative min-h-0 min-w-0 flex-1 flex-col bg-surface-list ${opened && !beside ? "hidden" : "flex"}`}>
          {view === "month" ? (
            // On phones, days are too small to hit a free place.
            <Month {...props} onNew={narrow ? undefined : props.onNew} month={day.slice(0, 7)} />
          ) : view === "list" ? (
            <List {...props} loading={loading} />
          ) : (
            <TimeGrid {...props} />
          )}
          {target?.finger && (
            // The finger is on what the event says.
            <p aria-hidden data-target className="pointer-events-none absolute inset-x-4 top-2 z-30 mx-auto w-fit rounded-control border border-line-strong bg-surface-raised px-3 py-1.5 text-center text-14 font-medium shadow-float">
              {formatWhen(target.entry, timeZone, true)}
            </p>
          )}
          {narrow && createNext && (
            <FloatingButton icon="add" data-floating aria-keyshortcuts="c" onClick={createNext}>
              {t.form.create}
            </FloatingButton>
          )}
        </div>
        {panel}
      </div>
    </>
  );
}
