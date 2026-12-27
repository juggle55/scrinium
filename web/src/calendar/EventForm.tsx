import { useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { possibleSenders, senderLabel } from "../accounts.ts";
import { notify, showDialog } from "../actions";
import { api, ApiError, isNotFound, type Calendar, type CalendarEventDetails, type EventRefusal, type SavedEvent } from "../api";
import Decision, { Comparison, type Attempt, type Compared } from "../Decision";
import { Panel } from "../frame/Panel";
import { language, say, t } from "../i18n";
import { Failure } from "../parts";
import { accountsQuery, outboxQuery, reloadCalendar } from "../queries";
import { queryClient } from "../session";
import { useKeyboard } from "../screen";
import { sameOwner } from "../shared.ts";
import { collectionLabel } from "../sharing";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { Check, Field, Input, Select, TextArea } from "../ui/Field";
import { useUnsaved } from "../unsaved";
import { isDay, today, weekday } from "./dates.ts";
import { takePeople, addPeople } from "../people.ts";
import { eventKeeper, type FormState, type Input as Entered } from "./events.ts";
import { changes, concernsOthers, draftValues, isDirty, monthlyChoices, moveStart, newValues, ownZone, position, toNewEvent, toRule, toValues, type RepeatValues, type Values } from "./form.ts";
import { formatDay, formatTime, longDay } from "./format.ts";
import Participants from "./Participants";
import { describeReminder, describeRule, nthWeekday, sayRule } from "./words.ts";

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
  const restored = eventKeeper.get(form.restore);
  const { edit } = form;
  // Loaded once: what changes meanwhile must not change the input. The server
  // notices it when saving.
  const event = useQuery({
    queryKey: ["eventForm", edit?.id, edit?.key, edit?.only, edit?.following],
    queryFn: () => api.getEvent(edit!.id, { key: edit!.only || edit!.following ? edit!.key : "", timeZone, following: edit!.following }),
    enabled: !!edit && !restored,
    staleTime: Infinity,
    gcTime: 0,
  });
  // The bar on top asks the form, which knows whether something would be lost.
  const close = useRef(() => props.onDone());
  const covered = useKeyboard();
  useEffect(() => {
    if (covered > 0) {
      document.activeElement?.scrollIntoView({ block: "nearest" });
    }
  }, [covered]);
  const writable = calendars.filter((c) => !c.readOnly);
  const known = restored?.event ?? event.data;
  const heading = !edit ? t.form.create : !known?.repeats ? t.form.change : edit.only ? t.form.changeOne : edit.following ? t.form.changeFollowing : t.form.changeAll;

  let body: ReactNode = null;
  if (writable.length === 0) {
    body = null; // the calendars are loading
  } else if (restored) {
    body = <Fields {...props} close={close} calendars={restored.event ? sameOwner(writable, restored.event.calendarId) : writable} input={restored} />;
  } else if (!edit) {
    const calendar = calendarForNew(writable)!;
    const fresh = newValues(form.day ?? today(Date.now(), timeZone), form.minutes ?? 9 * 60, timeZone, calendar.id);
    const values = form.draft ? draftValues(fresh, form.draft) : fresh;
    body = <Fields {...props} close={close} calendars={writable} input={{ before: values, values }} />;
  } else if (event.data) {
    const values = toValues(event.data, timeZone);
    body = <Fields {...props} close={close} calendars={sameOwner(writable, event.data.calendarId)} input={{ before: values, values, event: event.data }} />;
  } else if (event.isError) {
    body = (
      <p role="alert" className={`${errorBox} m-5`}>
        {isNotFound(event.error) ? t.event.gone : event.error.message}
      </p>
    );
  }
  return (
    <Panel label={heading} named heads back={t.calendar.back} onClose={() => close.current()} covered={covered}>
      {body}
    </Panel>
  );
}

/** Where the last new event went, until the page is loaded again. */
let lastCalendar: number | undefined;

/** Where a new event goes, unless the user chooses another one. Undefined if there is no calendar to write into. */
export function calendarForNew(calendars: Calendar[]): Calendar | undefined {
  const writable = calendars.filter((c) => !c.readOnly);
  return writable.find((c) => c.id === lastCalendar) ?? writable.find((c) => !c.hidden) ?? writable[0];
}

export const reminders = [0, 5, 10, 15, 30, 60, 120, 1440, 2880, 10080].map((minutes) => minutes * 60);
const browserZones = Intl.supportedValuesOf("timeZone");

function Fields({ form, timeZone, calendars, onDone, onRestore, input, close }: Props & { input: Entered; /** What the button on top does. */ close: RefObject<() => void> }) {
  // The first values stay, even if the page draws this again with others.
  const [first] = useState(input);
  const [v, setValues] = useState(input.values);
  const set = (patch: Partial<Values>) => setValues((old) => ({ ...old, ...patch }));
  const { edit } = form;
  // What is typed counts, even if the user saves at once.
  const [typed, setTyped] = useState("");
  const [tried, setTried] = useState(false); // to save something that is not an address
  const left = takePeople(typed, true);
  /** Nobody invites in the name of someone else. */
  const owner = calendars.find((c) => c.id === v.calendarId)?.owner;
  const values = owner ? { ...v, people: [] } : left.people.length > 0 ? { ...v, people: addPeople(v.people, left.people) } : v;
  const accounts = useQuery(accountsQuery).data;
  const senders = possibleSenders(accounts, v.senderId);
  // The address from before may be one of a read-only account by now.
  const senderId = (senders.find((s) => s.id === v.senderId) ?? senders.find((s) => s.default) ?? senders[0])?.id ?? 0;
  /** Someone else invites to it. Without an address, nobody knows who. */
  const foreign = !!first.event?.organizer?.addr && !first.event.senderId;
  const known = !!first.event?.attendees.some((a) => a.told === "current" || a.told === "old" || (a.told === "" && a.addr !== first.event?.organizer?.addr));

  const save = useMutation({
    mutationFn: ({ etag = first.event?.etag, dropMisfits = false, anew = false, notify = "" }: Attempt): Promise<SavedEvent> =>
      edit && !anew
        ? api.updateEvent(edit.id, { ...changes(first.before, values), senderId, etag, key: edit.key, only: edit.only, following: !!edit.following, dropMisfits, notify }, { timeZone, language })
        : api.createEvent({ ...toNewEvent(values), senderId, notify }, { timeZone, language }),
    onError: (err, attempt) => {
      const { notices, onlySilent } = (err instanceof ApiError ? (err.refusal as EventRefusal | undefined) : undefined) ?? {};
      if (notices) {
        const again = (notify: Attempt["notify"]) => () => save.mutate({ ...attempt, notify });
        showDialog({ kind: "notices", notices, removing: false, onSend: onlySilent ? undefined : again("send"), onSilent: again("silent") });
      }
    },
    onSuccess: ({ event, warning }, { notify: told }) => {
      if (!edit) {
        lastCalendar = event.calendarId;
      }
      reloadCalendar();
      done(event);
      void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
      notify(warning ? say(warning) : told === "send" ? t.notices.savedAndSent : edit ? t.form.saved : t.form.created, !!warning);
    },
  });
  const { leave, cancel } = useUnsaved({
    keeper: eventKeeper,
    input: { ...first, values },
    dirty: isDirty(first.before, values),
    saving: save.isPending,
    texts: t.form,
    onRestore,
  });
  useEffect(() => {
    close.current = () => cancel(onDone);
  });
  const done = (event?: CalendarEventDetails) => {
    leave();
    onDone(event);
  };
  const refused = save.error instanceof ApiError ? (save.error.refusal as EventRefusal | undefined) : undefined;
  const refusal = refused?.reason === "notify" ? undefined : refused; // a dialog asks
  const repeatable = !edit?.only;

  return (
    <form
      className="flex min-h-0 flex-1 flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (save.isPending) {
          return;
        }
        setTried(true);
        if (left.rest && !owner) {
          return; // the form says that it is not an address
        }
        if (edit && !isDirty(first.before, values)) {
          done();
          return;
        }
        save.mutate({});
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.defaultPrevented) {
          e.preventDefault();
          cancel(onDone);
        } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          e.currentTarget.requestSubmit();
        }
      }}
    >
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
        {foreign && <p className={warningBox}>{t.form.foreign({ organizer: first.event?.organizer?.addr ?? "" })}</p>}
        <fieldset disabled={foreign} hidden={foreign} className="space-y-4">
          <Field label={t.form.title}>
            <Input autoFocus maxLength={250} value={v.title} onChange={(e) => set({ title: e.target.value })} />
          </Field>
          <Check checked={v.allDay} onChange={(e) => set({ allDay: e.target.checked })}>
            {t.form.allDay}
          </Check>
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
          {owner ? (
            <p className="text-muted">{t.form.noGuests({ owner: owner.name })}</p>
          ) : edit?.only ? (
            v.people.length > 0 && <p className="text-muted">{t.form.peopleOfSeries}</p>
          ) : (
            <>
              <Participants people={v.people} typed={typed} onTyped={setTyped} onChange={(people) => set({ people })} />
              {tried && left.rest && <Failure>{t.form.notAnAddress({ text: left.rest })}</Failure>}
              {values.people.length > 0 &&
                (known || senders.length < 2 ? (
                  <p className="break-words text-muted">{t.form.invitesFrom({ address: first.event?.organizer?.addr || senders.find((s) => s.id === senderId)?.address || "" })}</p>
                ) : (
                  <Field label={t.form.inviteFrom}>
                    <Select value={senderId} onChange={(e) => set({ senderId: Number(e.target.value) })}>
                      {senders.map((s) => (
                        <option key={s.id} value={s.id}>
                          {senderLabel(s)}
                        </option>
                      ))}
                    </Select>
                  </Field>
                ))}
            </>
          )}
        </fieldset>
        <Field label={t.form.reminder}>
          <Select
            value={v.reminder}
            onChange={(e) => set({ reminder: /^-?\d+$/.test(e.target.value) ? Number(e.target.value) : (e.target.value as "none" | "keep") })}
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
          </Select>
        </Field>
        <Field label={t.event.calendar}>
          <Select value={v.calendarId} disabled={edit?.only} onChange={(e) => set({ calendarId: Number(e.target.value) })}>
            {calendars.map((c) => (
              <option key={c.id} value={c.id}>
                {collectionLabel(c)}
              </option>
            ))}
          </Select>
        </Field>
        <fieldset disabled={foreign} hidden={foreign} className="space-y-4">
          <Field label={t.event.place}>
            <Input maxLength={250} value={v.location} onChange={(e) => set({ location: e.target.value })} />
          </Field>
          <Field label={t.event.description}>
            <TextArea rows={4} value={v.description} onChange={(e) => set({ description: e.target.value })} />
          </Field>
        </fieldset>

        {refusal ? (
          <Decision
            refusal={refusal}
            goneText={t.form.goneText}
            busy={save.isPending}
            onKeep={() => {
              reloadCalendar();
              done(refusal.current ?? undefined);
            }}
            onSave={(attempt) => save.mutate({ ...save.variables, ...attempt })}
          >
            {refusal.current && <Comparison fields={compare({ before: first.before, mine: values, current: refusal.current, calendars, timeZone })} />}
          </Decision>
        ) : (
          save.isError && refused?.reason !== "notify" && <Failure>{save.error.message}</Failure>
        )}
      </div>
      <div data-buttons className="flex shrink-0 justify-end gap-2 border-t border-line px-5 py-3">
        <Button onClick={() => cancel(onDone)}>{t.cancel}</Button>
        <Button kind="main" type="submit" disabled={save.isPending || !!refusal}>
          {save.isPending ? t.form.saving : !foreign && concernsOthers(first.before, values) ? t.form.saveAndSend : t.form.save}
        </Button>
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
        <Field label={label}>
          <DateInput value={day} min={min} onChange={(d) => onChange(d, time)} />
        </Field>
      </div>
      {!allDay && (
        <Input
          type="time"
          required
          aria-label={timeLabel}
          value={time}
          onChange={(e) => onChange(day, e.target.value)}
          className="!w-32"
        />
      )}
    </div>
  );
}

/** Keeps what the user is typing until it is a date: browsers report years such as 0002. */
export function DateInput({ value, min, label, onChange }: { value: string; min?: string; label?: string; onChange: (day: string) => void }) {
  const [typed, setTyped] = useState(value);
  const shown = useRef(value);
  if (shown.current !== value) {
    shown.current = value;
    setTyped(value);
  }
  return (
    <Input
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
    />
  );
}

export function TimeZone({ value, known, onChange }: { value: string; known: string[]; onChange: (zone: string) => void }) {
  const zones = useMemo(() => [...new Set([...known, "UTC", ...browserZones])], [known.join()]);
  const label = (zone: string) => (zone === ownZone ? t.form.ownZone : zone === "" ? t.form.noZone : zone.replaceAll("_", " "));
  return (
    <Field label={t.form.timeZone}>
      <Select value={value} onChange={(e) => onChange(e.target.value)}>
        {zones.map((zone) => (
          <option key={zone} value={zone}>
            {label(zone)}
          </option>
        ))}
      </Select>
    </Field>
  );
}

type RepetitionProps = { v: RepeatValues; set: (patch: Partial<RepeatValues>) => void; rule: string; keep: boolean; timeZone: string };

export function Repetition({ v, set, rule, keep, timeZone }: RepetitionProps) {
  const day = weekday(v.startDay) - 1;
  // 2024-01-01 was a Monday.
  const dayName = (i: number, style: "long" | "short") => formatDay(`2024-01-0${i + 1}`, { weekday: style });
  const number = (text: string) => Math.min(999, Math.max(1, Math.floor(Number(text)) || 1));
  return (
    <fieldset className="space-y-3">
      <Field label={t.form.repeat}>
        <Select value={v.unit} onChange={(e) => set({ unit: e.target.value as Values["unit"] })}>
          {keep && <option value="keep">{t.form.keepRepeat({ rule: describeRule(rule, timeZone, (d) => formatDay(d, longDay)) })}</option>}
          {(["", "day", "week", "month", "year"] as const).map((unit) => (
            <option key={unit} value={unit}>
              {t.form.units[unit || "none"]}
            </option>
          ))}
        </Select>
      </Field>
      {v.unit !== "" && v.unit !== "keep" && (
        <div className="space-y-3 border-l-2 border-line pl-3">
          <label className="flex items-center gap-2 font-medium">
            {t.form.every}
            <Input
              type="number"
              min={1}
              max={999}
              value={v.interval}
              onChange={(e) => set({ interval: number(e.target.value) })}
              className="!w-20"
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
                    className="h-11 min-w-11 flex-1 rounded-control border border-line-strong px-1 text-13 max-md:h-12 aria-pressed:border-accent aria-pressed:bg-accent aria-pressed:text-on-accent"
                  >
                    {dayName(i, "short")}
                  </button>
                );
              })}
            </div>
          )}
          {v.unit === "month" && (
            <Select
              aria-label={t.form.monthly}
              value={v.monthly}
              onChange={(e) => set({ monthly: e.target.value as Values["monthly"] })}
            >
              {monthlyChoices(v.startDay).map((choice) => (
                <option key={choice} value={choice}>
                  {choice === "date"
                    ? t.form.sameDate({ day: String(Number(v.startDay.slice(8))) })
                    : t.form.sameWeekday({ weekday: nthWeekday(choice === "lastWeekday" ? -1 : (position(v.startDay) as 1 | 2 | 3 | 4), day) })}
                </option>
              ))}
            </Select>
          )}
          <Field label={t.form.ends}>
            <Select value={v.ends} onChange={(e) => set({ ends: e.target.value as Values["ends"] })}>
              {(["never", "until", "count"] as const).map((kind) => (
                <option key={kind} value={kind}>
                  {t.form.endKinds[kind]}
                </option>
              ))}
            </Select>
          </Field>
          {v.ends === "until" && <DateInput label={t.form.lastDay} min={v.startDay} value={v.until} onChange={(until) => set({ until })} />}
          {v.ends === "count" && (
            <Input
              type="number"
              min={1}
              max={999}
              aria-label={t.form.times}
              value={v.count}
              onChange={(e) => set({ count: number(e.target.value) })}
            />
          )}
          <p className="text-muted">{sayRule(toRule(v, (d) => formatDay(d, longDay)))}</p>
        </div>
      )}
    </fieldset>
  );
}

type ComparisonProps = { before: Values; mine: Values; current: CalendarEventDetails; calendars: Calendar[]; timeZone: string };

/** Everything that either side has changed. */
function compare({ before, mine, current, calendars, timeZone }: ComparisonProps): Compared[] {
  const theirs = toValues(current, timeZone);
  const rows: [label: string, show: (v: Values, rule: string) => string][] = [
    [t.form.title, (v) => v.title],
    [t.event.when, (v) => whenText(v)],
    [
      t.event.repeats,
      (v, rule) =>
        v.unit === ""
          ? t.form.units.none
          : v.unit === "keep"
            ? describeRule(rule, timeZone, (d) => formatDay(d, longDay))
            : sayRule(toRule(v, (d) => formatDay(d, longDay))),
    ],
    [t.form.reminder, (v) => (v.reminder === "none" ? t.form.noReminder : v.reminder === "keep" ? t.form.keepReminder : describeReminder(v.reminder))],
    [t.event.calendar, (v) => calendars.find((c) => c.id === v.calendarId)?.name ?? ""],
    [t.event.place, (v) => v.location],
    [t.event.description, (v) => v.description.trim()],
    [t.event.participants, (v) => v.people.map((p) => p.name || p.addr).join(", ")],
  ];
  return rows.map(([label, show]) => {
    const [old, there, own] = [show(before, ""), show(theirs, current.recurrence), show(mine, "")];
    return { label, before: old, there, after: own !== old ? own : there };
  });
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
