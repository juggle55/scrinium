import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify, showDialog } from "../actions";
import { api, ApiError, isNotFound, type Calendar, type CalendarEventDetails, type EventRefusal, type SavedEvent } from "../api";
import { say, t } from "../i18n";
import { Failure, Labelled } from "../parts";
import { reloadCalendar } from "../queries";
import { errorBox, field, primaryButton, secondaryButton, warningBox } from "../ui";
import { isDay, today, weekday } from "./dates.ts";
import { inputKeeper, unsavedInput, type FormState, type Input } from "./events.ts";
import { changes, isDirty, monthlyChoices, moveStart, newValues, ownZone, position, toNewEvent, toRule, toValues, type Values } from "./form.ts";
import { formatDay, formatTime, longDay } from "./format.ts";
import { describeReminder, describeRule } from "./words.ts";

type Props = {
  form: FormState;
  timeZone: string;
  /** All of them, also those without the right to write. */
  calendars: Calendar[];
  /** Called with the event as it is now, or without one after giving up. */
  onDone: (event?: CalendarEventDetails) => void;
  /** Opens the form again with the input that was not saved. */
  onRestore: (id: number) => void;
};

/** Creates or changes an event, next to the calendar. */
export default function EventForm(props: Props) {
  const { form, timeZone, calendars } = props;
  const restored = unsavedInput(form.restore);
  const { edit } = form;
  // Loaded once: what changes meanwhile must not change the input. The server
  // notices it when saving.
  const event = useQuery({
    queryKey: ["eventForm", edit?.id, edit?.key, edit?.only],
    queryFn: () => api.calendarEvent(edit!.id, edit!.only ? edit!.key : "", timeZone),
    enabled: !!edit && !restored,
    staleTime: Infinity,
    gcTime: 0,
  });
  const writable = calendars.filter((c) => !c.readOnly);
  const known = restored?.event ?? event.data;
  const heading = !edit ? t.form.create : !known?.repeats ? t.form.change : edit.only ? t.form.changeOne : t.form.changeAll;

  let body: ReactNode = null;
  if (writable.length === 0) {
    body = null; // the calendars are loading
  } else if (restored) {
    body = <Fields {...props} calendars={writable} input={restored} />;
  } else if (!edit) {
    const calendar = writable.find((c) => c.id === lastCalendar) ?? writable.find((c) => !c.hidden) ?? writable[0];
    const values = newValues(form.day ?? today(Date.now(), timeZone), form.minutes ?? 9 * 60, timeZone, calendar.id);
    body = <Fields {...props} calendars={writable} input={{ before: values, values }} />;
  } else if (event.data) {
    const values = toValues(event.data, timeZone);
    body = <Fields {...props} calendars={writable} input={{ before: values, values, event: event.data }} />;
  } else if (event.isError) {
    body = (
      <>
        <p role="alert" className={`${errorBox} mb-4`}>
          {isNotFound(event.error) ? t.event.gone : event.error.message}
        </p>
        <button type="button" onClick={() => props.onDone()} className={secondaryButton}>
          {t.close}
        </button>
      </>
    );
  }
  return (
    <aside
      aria-label={heading}
      className="min-h-0 w-full overflow-y-auto border-zinc-200 p-4 text-sm lg:w-96 lg:shrink-0 lg:border-l dark:border-zinc-800"
    >
      <h2 className="mb-4 text-lg font-semibold">{heading}</h2>
      {body}
    </aside>
  );
}

/** Where the last new event went, until the page is loaded again. */
let lastCalendar: number | undefined;

const reminders = [0, 5, 10, 15, 30, 60, 120, 1440, 2880, 10080].map((minutes) => minutes * 60);
const browserZones = Intl.supportedValuesOf("timeZone");

function Fields({ form, timeZone, calendars, onDone, onRestore, input }: Props & { input: Input }) {
  // The first values stay, even if the page draws this again with others.
  const [first] = useState(input);
  const [v, setValues] = useState(input.values);
  const [keep] = useState(inputKeeper);
  const set = (patch: Partial<Values>) => setValues((old) => ({ ...old, ...patch }));
  const { edit } = form;

  const latest = useRef(v);
  latest.current = v;
  const left = useRef(false); // on purpose
  const leave = (event?: CalendarEventDetails) => {
    left.current = true;
    onDone(event);
  };

  type Attempt = { etag?: string; dropMisfits?: boolean; anew?: boolean };
  const save = useMutation({
    mutationFn: ({ etag = first.event?.etag, dropMisfits = false, anew = false }: Attempt): Promise<SavedEvent> =>
      edit && !anew
        ? api.updateEvent(edit.id, { ...changes(first.before, v), etag, key: edit.key, only: edit.only, dropMisfits }, timeZone)
        : api.createEvent(toNewEvent(v), timeZone),
    onSuccess: ({ event, warning }) => {
      if (!edit) {
        lastCalendar = event.calendarId;
      }
      reloadCalendar();
      leave(event);
      notify(warning ? say(warning) : edit ? t.form.saved : t.form.created, !!warning);
    },
  });
  const pending = useRef(false);
  pending.current = save.isPending;

  // Whatever leads away from the form, the input can be brought back.
  const restoreRef = useRef(onRestore);
  restoreRef.current = onRestore;
  useEffect(() => {
    left.current = false;
    const warn = (e: BeforeUnloadEvent) => {
      if (isDirty(first.before, latest.current)) {
        e.preventDefault();
      }
    };
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("beforeunload", warn);
      if (!left.current && !pending.current && isDirty(first.before, latest.current)) {
        const id = keep({ ...first, values: latest.current });
        notify(t.form.discarded, true, () => restoreRef.current(id), t.form.keepEditing);
      }
    };
  }, [first, keep]);

  const cancel = () => {
    if (!isDirty(first.before, v)) {
      leave();
      return;
    }
    showDialog({ kind: "confirm", title: t.form.discard, text: t.form.discardText, button: t.form.discardButton, run: () => leave() });
  };
  const refusal = save.error instanceof ApiError ? save.error.refusal : undefined;
  const people = first.event && (first.event.organizer || first.event.attendees.length > 0);
  const repeatable = !edit?.only;

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (save.isPending) {
          return;
        }
        if (edit && !isDirty(first.before, v)) {
          leave();
          return;
        }
        save.mutate({});
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.defaultPrevented) {
          e.preventDefault();
          cancel();
        } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          e.currentTarget.requestSubmit();
        }
      }}
    >
      <Labelled label={t.form.title}>
        <input autoFocus maxLength={250} value={v.title} onChange={(e) => set({ title: e.target.value })} className={field} />
      </Labelled>
      <label className="flex items-center gap-2 font-medium">
        <input type="checkbox" checked={v.allDay} onChange={(e) => set({ allDay: e.target.checked })} />
        {t.form.allDay}
      </label>
      <DayAndTime
        label={t.form.start}
        timeLabel={t.form.startTime}
        day={v.startDay}
        time={v.startTime}
        allDay={v.allDay}
        onChange={(day, time) => setValues((old) => moveStart(old, day, time))}
      />
      <DayAndTime
        label={t.form.end}
        timeLabel={t.form.endTime}
        day={v.endDay}
        time={v.endTime}
        min={v.startDay}
        allDay={v.allDay}
        onChange={(endDay, endTime) => isDay(endDay) && endTime && set({ endDay, endTime })}
      />
      {!v.allDay && <TimeZone value={v.timeZone} known={[first.before.timeZone, timeZone]} onChange={(zone) => set({ timeZone: zone })} />}
      {repeatable && <Repetition v={v} set={set} rule={first.event?.recurrence ?? ""} keep={first.before.unit === "keep"} timeZone={timeZone} />}
      <Labelled label={t.form.reminder}>
        <select
          value={v.reminder}
          onChange={(e) => set({ reminder: /^-?\d+$/.test(e.target.value) ? Number(e.target.value) : (e.target.value as "none" | "keep") })}
          className={field}
        >
          {first.before.reminder === "keep" ? (
            <option value="keep">{t.form.keepReminder}</option>
          ) : (
            <>
              <option value="none">{t.form.noReminder}</option>
              {[...new Set([...reminders, ...(typeof first.before.reminder === "number" ? [first.before.reminder] : [])])]
                .sort((a, b) => a - b)
                .map((seconds) => (
                  <option key={seconds} value={seconds}>
                    {describeReminder(seconds)}
                  </option>
                ))}
            </>
          )}
        </select>
      </Labelled>
      <Labelled label={t.event.calendar}>
        <select value={v.calendarId} disabled={edit?.only} onChange={(e) => set({ calendarId: Number(e.target.value) })} className={field}>
          {calendars.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </Labelled>
      <Labelled label={t.event.place}>
        <input maxLength={250} value={v.location} onChange={(e) => set({ location: e.target.value })} className={field} />
      </Labelled>
      <Labelled label={t.event.description}>
        <textarea rows={4} value={v.description} onChange={(e) => set({ description: e.target.value })} className={field} />
      </Labelled>
      {people && <p className="text-zinc-500">{t.form.noInvitations}</p>}

      {refusal ? (
        <Decision
          refusal={refusal}
          before={first.before}
          mine={v}
          calendars={calendars}
          timeZone={timeZone}
          busy={save.isPending}
          onKeep={() => {
            reloadCalendar();
            leave(refusal.current ?? undefined);
          }}
          onSave={(attempt) => save.mutate({ ...save.variables, ...attempt })}
        />
      ) : (
        save.isError && <Failure>{save.error.message}</Failure>
      )}
      <div className="sticky -bottom-4 -mx-4 -mb-4 flex justify-end gap-2 border-t border-zinc-200 bg-white p-4 dark:border-zinc-800 dark:bg-zinc-950">
        <button type="button" onClick={cancel} className={secondaryButton}>
          {t.cancel}
        </button>
        <button type="submit" disabled={save.isPending || !!refusal} className={primaryButton}>
          {save.isPending ? t.form.saving : t.form.save}
        </button>
      </div>
    </form>
  );
}

type DayAndTimeProps = {
  label: string;
  timeLabel: string;
  day: string;
  time: string;
  min?: string;
  allDay: boolean;
  onChange: (day: string, time: string) => void;
};

function DayAndTime({ label, timeLabel, day, time, min, allDay, onChange }: DayAndTimeProps) {
  return (
    <div className="flex items-end gap-2">
      <div className="min-w-0 flex-1">
        <Labelled label={label}>
          <DateInput value={day} min={min} onChange={(d) => onChange(d, time)} />
        </Labelled>
      </div>
      {!allDay && (
        <input
          type="time"
          required
          aria-label={timeLabel}
          value={time}
          onChange={(e) => onChange(day, e.target.value)}
          className={`${field} !w-32 dark:[color-scheme:dark]`}
        />
      )}
    </div>
  );
}

/** Keeps what the user is typing until it is a date: browsers report years such as 0002. */
function DateInput({ value, min, label, onChange }: { value: string; min?: string; label?: string; onChange: (day: string) => void }) {
  const [typed, setTyped] = useState(value);
  const shown = useRef(value);
  if (shown.current !== value) {
    shown.current = value;
    setTyped(value);
  }
  return (
    <input
      type="date"
      required
      aria-label={label}
      min={min}
      value={typed}
      onChange={(e) => {
        setTyped(e.target.value);
        if (isDay(e.target.value)) {
          shown.current = e.target.value;
          onChange(e.target.value);
        }
      }}
      className={`${field} dark:[color-scheme:dark]`}
    />
  );
}

function TimeZone({ value, known, onChange }: { value: string; known: string[]; onChange: (zone: string) => void }) {
  const zones = useMemo(() => [...new Set([...known, "UTC", ...browserZones])], [known.join()]);
  const label = (zone: string) => (zone === ownZone ? t.form.ownZone : zone === "" ? t.form.noZone : zone.replaceAll("_", " "));
  return (
    <Labelled label={t.form.timeZone}>
      <select value={value} onChange={(e) => onChange(e.target.value)} className={field}>
        {zones.map((zone) => (
          <option key={zone} value={zone}>
            {label(zone)}
          </option>
        ))}
      </select>
    </Labelled>
  );
}

type RepetitionProps = { v: Values; set: (patch: Partial<Values>) => void; rule: string; keep: boolean; timeZone: string };

function Repetition({ v, set, rule, keep, timeZone }: RepetitionProps) {
  const day = weekday(v.startDay) - 1;
  // 2024-01-01 was a Monday.
  const dayName = (i: number, style: "long" | "short") => formatDay(`2024-01-0${i + 1}`, { weekday: style });
  const number = (text: string) => Math.min(999, Math.max(1, Math.floor(Number(text)) || 1));
  return (
    <fieldset className="space-y-3">
      <Labelled label={t.form.repeat}>
        <select value={v.unit} onChange={(e) => set({ unit: e.target.value as Values["unit"] })} className={field}>
          {keep && <option value="keep">{t.form.keepRepeat(describeRule(rule, timeZone, (d) => formatDay(d, longDay)))}</option>}
          {(["", "day", "week", "month", "year"] as const).map((unit) => (
            <option key={unit} value={unit}>
              {t.form.units[unit]}
            </option>
          ))}
        </select>
      </Labelled>
      {v.unit !== "" && v.unit !== "keep" && (
        <div className="space-y-3 border-l-2 border-zinc-200 pl-3 dark:border-zinc-700">
          <label className="flex items-center gap-2 font-medium">
            {t.form.every}
            <input
              type="number"
              min={1}
              max={999}
              value={v.interval}
              onChange={(e) => set({ interval: number(e.target.value) })}
              className={`${field} !mt-0 !w-20`}
            />
            {t.form.unitsAfter[v.unit]}
          </label>
          {v.unit === "week" && (
            <div role="group" aria-label={t.form.onDays} className="flex flex-wrap gap-1">
              {[0, 1, 2, 3, 4, 5, 6].map((i) => {
                const chosen = v.weekdays.includes(i);
                return (
                  <button
                    key={i}
                    type="button"
                    aria-label={dayName(i, "long")}
                    aria-pressed={chosen}
                    onClick={() => {
                      const weekdays = chosen ? v.weekdays.filter((d) => d !== i) : [...v.weekdays, i];
                      set({ weekdays: weekdays.length > 0 ? weekdays : [day] });
                    }}
                    className="min-w-10 rounded-md border border-zinc-300 px-1.5 py-1.5 text-xs aria-pressed:border-brand aria-pressed:bg-brand aria-pressed:text-white dark:border-zinc-700"
                  >
                    {dayName(i, "short")}
                  </button>
                );
              })}
            </div>
          )}
          {v.unit === "month" && (
            <select
              aria-label={t.form.monthly}
              value={v.monthly}
              onChange={(e) => set({ monthly: e.target.value as Values["monthly"] })}
              className={`${field} !mt-0`}
            >
              {monthlyChoices(v.startDay).map((choice) => (
                <option key={choice} value={choice}>
                  {choice === "date"
                    ? t.form.sameDate(Number(v.startDay.slice(8)))
                    : t.form.sameWeekday(choice === "lastWeekday" ? -1 : (position(v.startDay) as 1 | 2 | 3 | 4), day)}
                </option>
              ))}
            </select>
          )}
          <Labelled label={t.form.ends}>
            <select value={v.ends} onChange={(e) => set({ ends: e.target.value as Values["ends"] })} className={field}>
              {(["never", "until", "count"] as const).map((kind) => (
                <option key={kind} value={kind}>
                  {t.form.endKinds[kind]}
                </option>
              ))}
            </select>
          </Labelled>
          {v.ends === "until" && <DateInput label={t.form.lastDay} min={v.startDay} value={v.until} onChange={(until) => set({ until })} />}
          {v.ends === "count" && (
            <input
              type="number"
              min={1}
              max={999}
              aria-label={t.form.times}
              value={v.count}
              onChange={(e) => set({ count: number(e.target.value) })}
              className={field}
            />
          )}
          <p className="text-zinc-500">{t.event.rule(toRule(v, (d) => formatDay(d, longDay)))}</p>
        </div>
      )}
    </fieldset>
  );
}

type DecisionProps = {
  refusal: EventRefusal;
  before: Values;
  mine: Values;
  calendars: Calendar[];
  timeZone: string;
  busy: boolean;
  onKeep: () => void;
  onSave: (attempt: { etag?: string; dropMisfits?: boolean; anew?: boolean }) => void;
};

/** What to do if the event is no longer as it was when the form was opened. */
function Decision({ refusal, before, mine, calendars, timeZone, busy, onKeep, onSave }: DecisionProps) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    box.current?.scrollIntoView({ block: "nearest" });
  }, [refusal]);
  const { current } = refusal;
  const button = (label: string, attempt: Parameters<typeof onSave>[0]) => (
    <button type="button" disabled={busy} onClick={() => onSave(attempt)} className={primaryButton}>
      {label}
    </button>
  );
  return (
    <div ref={box} role="alert" className={`${warningBox} scroll-mb-24 space-y-3`}>
      <p className="font-medium">{say(refusal.error)}</p>
      {refusal.reason === "misfits" && (
        <>
          <p>{t.form.misfits}</p>
          {button(t.form.saveAnyway, { dropMisfits: true })}
        </>
      )}
      {refusal.reason === "deleted" && (
        <>
          <p>{t.form.goneText}</p>
          {button(t.form.createAgain, { anew: true })}
        </>
      )}
      {refusal.reason === "changed" && current && (
        <>
          <p>{t.form.conflict}</p>
          <Comparison before={before} mine={mine} current={current} calendars={calendars} timeZone={timeZone} />
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={onKeep} className={secondaryButton}>
              {t.form.keepOther}
            </button>
            {button(t.form.overwrite, { etag: current.etag })}
          </div>
        </>
      )}
    </div>
  );
}

type ComparisonProps = Pick<DecisionProps, "before" | "mine" | "calendars" | "timeZone"> & { current: CalendarEventDetails };

/** Everything that either side has changed. */
function Comparison({ before, mine, current, calendars, timeZone }: ComparisonProps) {
  const theirs = toValues(current, timeZone);
  const rows: [label: string, show: (v: Values, rule: string) => string][] = [
    [t.form.title, (v) => v.title],
    [t.event.when, (v) => whenText(v)],
    [
      t.event.repeats,
      (v, rule) =>
        v.unit === ""
          ? t.form.units[""]
          : v.unit === "keep"
            ? describeRule(rule, timeZone, (d) => formatDay(d, longDay))
            : t.event.rule(toRule(v, (d) => formatDay(d, longDay))),
    ],
    [t.form.reminder, (v) => (v.reminder === "none" ? t.form.noReminder : v.reminder === "keep" ? t.form.keepReminder : describeReminder(v.reminder))],
    [t.event.calendar, (v) => calendars.find((c) => c.id === v.calendarId)?.name ?? ""],
    [t.event.place, (v) => v.location],
    [t.event.description, (v) => v.description.trim()],
  ];
  return (
    <dl className="space-y-2">
      {rows.map(([label, show]) => {
        const [old, there, own] = [show(before, ""), show(theirs, current.recurrence), show(mine, "")];
        const after = own !== old ? own : there;
        if (there === old && after === there) {
          return null;
        }
        return (
          <div key={label}>
            <dt className="font-medium">{label}</dt>
            <dd className="grid grid-cols-[auto_1fr] gap-x-2">
              <span>{t.form.there}:</span>
              <span className="min-w-0 break-words whitespace-pre-wrap">{there || t.form.nothing}</span>
              <span>{t.form.yours}:</span>
              <span className="min-w-0 break-words whitespace-pre-wrap">{after || t.form.nothing}</span>
            </dd>
          </div>
        );
      })}
    </dl>
  );
}

function whenText(v: Values): string {
  const day = (d: string) => formatDay(d, { weekday: "short", day: "numeric", month: "long", year: "numeric" });
  const time = (d: string, clock: string) => formatTime(`${d}T${clock}:00Z`, "UTC");
  if (v.allDay) {
    return v.startDay === v.endDay ? day(v.startDay) : `${day(v.startDay)} – ${day(v.endDay)}`;
  }
  const end = v.startDay === v.endDay ? time(v.endDay, v.endTime) : `${day(v.endDay)}, ${time(v.endDay, v.endTime)}`;
  const zone = v.timeZone && v.timeZone !== ownZone ? ` (${v.timeZone.replaceAll("_", " ")})` : "";
  return `${day(v.startDay)}, ${time(v.startDay, v.startTime)} – ${end}${zone}`;
}
