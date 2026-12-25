import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender } from "../accounts.ts";
import { api, isNotFound, type Attendee, type Calendar, type CalendarEventDetails } from "../api";
import { notify, showDialog } from "../actions";
import AnswerButtons, { AnswerFrom, type Answer } from "../AnswerButtons";
import { fullDateTime } from "../format";
import { language, say, t } from "../i18n";
import { Failure } from "../parts";
import { accountsQuery, eventKey, notificationsQuery, outboxQuery, preferencesQuery, reloadCalendar } from "../queries";
import { queryClient } from "../session";
import { errorBox, errorText, secondaryButton, warningBox } from "../ui";
import { chooseScope, removeEvent, type Scope } from "./events.ts";
import { formatDay, formatWhen, longDay } from "./format.ts";
import { toEntry } from "./layout.ts";
import { colors, describeReminder, describeRule, findLinks } from "./words.ts";

type Props = {
  id: number;
  /** Which one of a series, see CalendarEvent.key. */
  occurrence: string;
  timeZone: string;
  calendars: Calendar[];
  onClose: () => void;
  /** Opens the form for the event, or for some of a series. */
  onEdit: (scope: Scope) => void;
};

/** Whether Scrinium reminds the user, too. */
function RemindsHere() {
  const wanted = useQuery(preferencesQuery).data?.reminders;
  const devices = useQuery(notificationsQuery).data?.devices;
  if (wanted === undefined || !devices) {
    return null;
  }
  return <span className="text-zinc-500">{wanted && devices.length > 0 ? t.event.reminds : t.event.noReminders}</span>;
}

/** Everything about an event. Texts come from whoever sent it, so they are never HTML. */
export default function EventDetails({ id, occurrence, timeZone, calendars, onClose, onEdit }: Props) {
  const event = useQuery({
    queryKey: [...eventKey, id, occurrence, timeZone],
    queryFn: () => api.getEvent(id, { key: occurrence, timeZone }),
  });
  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    panel.current?.focus({ preventScroll: true });
  }, []);
  const remove = useMutation({
    mutationFn: ({ event, scope }: { event: CalendarEventDetails; scope: Scope }) => removeEvent(event, scope, timeZone, onClose),
  });
  const calendar = calendars.find((c) => c.id === event.data?.calendarId);
  const gone = isNotFound(event.error);
  return (
    <aside
      ref={panel}
      tabIndex={-1}
      aria-label={t.event.label}
      className="min-h-0 w-full overflow-y-auto border-zinc-200 p-4 text-sm outline-none lg:w-96 lg:shrink-0 lg:border-l dark:border-zinc-800"
    >
      <div className="flex justify-end gap-2">
        {event.data && calendar && !calendar.readOnly && !gone && (
          <>
            <button
              type="button"
              disabled={remove.isPending}
              onClick={() => chooseScope(t.form.removeWhich, event.data, (scope) => remove.mutate({ event: event.data, scope }))}
              className={secondaryButton}
            >
              {t.form.remove}
            </button>
            <button type="button" onClick={() => chooseScope(t.form.editWhich, event.data, onEdit)} className={secondaryButton}>
              {t.form.edit}
            </button>
          </>
        )}
        <button type="button" aria-keyshortcuts="Escape" onClick={onClose} className={secondaryButton}>
          {t.close}
        </button>
      </div>
      {gone ? (
        <p className="p-6 text-center text-zinc-500">{t.event.gone}</p>
      ) : event.data && calendar ? (
        <Content event={event.data} calendar={calendar} timeZone={timeZone} />
      ) : event.isError ? (
        <p role="alert" className={`${errorBox} mt-4`}>
          {event.error.message}
        </p>
      ) : null}
    </aside>
  );
}

function Content({ event: e, calendar, timeZone }: { event: CalendarEventDetails; calendar: Calendar; timeZone: string }) {
  const own = ownTime(e, timeZone);
  return (
    <div className="space-y-4">
      <h2 className={`text-lg font-semibold break-words ${e.cancelled ? "line-through" : ""}`}>{e.title || t.event.noTitle}</h2>
      {e.cancelled && <p className={`font-medium ${errorText}`}>{t.event.cancelled}</p>}
      <dl className="space-y-3">
        <Row label={t.event.when}>
          {formatWhen(toEntry(e, calendar, timeZone), timeZone)}
          {own && <span className="block text-zinc-500">{own}</span>}
        </Row>
        {e.repeats && (
          <Row label={t.event.repeats}>
            {describeRule(e.recurrence, timeZone, (day) => formatDay(day, longDay))}
            {e.incomplete && (
              <span className="block text-zinc-500">{t.event.incomplete}</span>
            )}
          </Row>
        )}
        <Row label={t.event.calendar}>
          <span className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: colors(calendar.color).backgroundColor }} />
            <span className="min-w-0 break-words">{calendar.name}</span>
          </span>
        </Row>
        {e.location && (
          <Row label={t.event.place}>
            <Text text={e.location} />
          </Row>
        )}
        {e.url && (
          <Row label={t.event.link}>
            <Text text={e.url} />
          </Row>
        )}
        {e.description.trim() && (
          <Row label={t.event.description}>
            <Text text={e.description} />
          </Row>
        )}
        {e.organizer && <Row label={t.event.organizer}>{person(e.organizer)}</Row>}
        {e.attendees.length > 0 && (
          <Row label={t.event.participants}>
            <People list={e.attendees} />
          </Row>
        )}
        {e.reminders.length > 0 && (
          <Row label={t.event.reminders}>
            <ul>
              {e.reminders.map((r, i) => (
                <li key={i}>{r.at ? fullDateTime(r.at) : describeReminder(r.secondsBefore)}</li>
              ))}
            </ul>
            {!e.cancelled && !e.declined && !calendar.hidden && <RemindsHere />}
          </Row>
        )}
      </dl>
      {!calendar.readOnly && !!e.senderId && e.attendees.length > 1 && <Invites key={`${e.etag} invites`} event={e} timeZone={timeZone} />}
      {!calendar.readOnly && !e.cancelled && <MyAnswer key={e.etag} event={e} timeZone={timeZone} />}
    </div>
  );
}

const answerOrder = ["accepted", "tentative", "delegated", "needs-action", "declined"];

/** Participants with their answers: first who comes. */
export function People({ list }: { list: Attendee[] }) {
  const place = (a: Attendee) => (answerOrder.indexOf(a.status) + answerOrder.length) % answerOrder.length;
  const sorted = [...list].sort((a, b) => place(a) - place(b));
  return (
    <ul className="space-y-1">
      {sorted.map((a, i) => (
        <li key={i} className="break-words">
          {person(a)}
          <span className="text-zinc-500">
            {" · "}
            {(t.event.answers as Record<string, string>)[a.status] ?? t.event.noAnswer}
            {a.optional && `, ${t.event.optional}`}
            {(a.told === "old" || a.told === "nothing") && `, ${t.notices.told[a.told]}`}
          </span>
          {a.comment && <span className="block text-zinc-500">{t.notices.quoted({ text: a.comment })}</span>}
        </li>
      ))}
    </ul>
  );
}

/** Tells participants what they do not know yet, or everything once more. */
function Invites({ event: e, timeZone }: { event: CalendarEventDetails; timeZone: string }) {
  const send = useMutation({
    mutationFn: (all: boolean) => api.inviteAgain(e.eventId, { etag: e.etag, all }, { timeZone, language }),
    onSuccess: ({ warning }) => notify(warning ? say(warning) : t.notices.sent, !!warning),
    onSettled: () => {
      reloadCalendar();
      void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    },
  });
  const accounts = useQuery(accountsQuery).data;
  if (accounts?.find((a) => a.senders.some((s) => s.id === e.senderId))?.readOnly) {
    return e.unsent > 0 ? (
      <p className={warningBox}>
        {t.notices.unsent({ n: e.unsent })} {t.notices.onlySilent}
      </p>
    ) : null;
  }
  const again = () =>
    showDialog({ kind: "confirm", title: t.notices.again, text: t.notices.againText({ n: e.attendees.length - 1 }), button: t.notices.again, run: () => send.mutate(true) });
  return (
    <div className="space-y-2">
      {e.unsent > 0 ? (
        <div className={`space-y-2 ${warningBox}`}>
          <p>{t.notices.unsent({ n: e.unsent })}</p>
          <button type="button" disabled={send.isPending} onClick={() => send.mutate(false)} className={secondaryButton}>
            {t.notices.sendNow}
          </button>
        </div>
      ) : (
        <button type="button" disabled={send.isPending} onClick={again} className="text-xs text-zinc-500 underline">
          {t.notices.again}
        </button>
      )}
      {send.isError && <Failure>{send.error.message}</Failure>}
    </div>
  );
}

/** Changes the answer to an invitation. */
function MyAnswer({ event: e, timeZone }: { event: CalendarEventDetails; timeZone: string }) {
  const accounts = useQuery(accountsQuery).data;
  // Only matters if the answer cannot come from the address that was invited.
  const [chosen, setChosen] = useState<number>();
  const senderId = chosen ?? accounts?.find((a) => a.id === defaultSender(accounts))?.senders.find((s) => s.default)?.id ?? 0;
  const save = useMutation({
    mutationFn: ({ answer, only }: { answer: Answer; only: boolean }) =>
      api.answerEvent(e.eventId, { ...answer, etag: e.etag, key: e.key, only, senderId, language }, { timeZone }),
    onSuccess: ({ warning }, { answer }) => notify(warning ? say(warning) : t.invitation.done[answer.decision], !!warning),
    onSettled: () => {
      reloadCalendar();
      void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    },
  });
  if (!e.mine || !e.organizer) {
    return null;
  }
  return (
    <section aria-label={t.invitation.yourAnswer} className="space-y-2 border-t border-zinc-200 pt-4 dark:border-zinc-800">
      <h3 className="text-xs font-medium text-zinc-500">{t.invitation.yourAnswer}</h3>
      {!e.mine.senderId && <AnswerFrom reason={t.invitation.cannotSend({ address: e.mine.address })} accounts={accounts} value={senderId} onChange={setChosen} />}
      <AnswerButtons
        status={e.mine.status}
        stored
        disabled={save.isPending}
        to={e.organizer.addr}
        from={e.mine.senderId ? t.invitation.from({ from: e.mine.address }) : ""}
        onAnswer={(answer) => chooseScope(t.invitation.answerWhich, { repeats: e.repeats, canFollow: false }, ({ only }) => save.mutate({ answer, only }))}
      />
      {save.isError && <Failure>{save.error.message}</Failure>}
    </section>
  );
}

export const person = (p: Attendee) => (p.name && p.addr && p.name !== p.addr ? `${p.name} (${p.addr})` : p.name || p.addr || t.event.unknownPerson);

/** The event in its own time zone, if the clock shows something else there. */
function ownTime(e: CalendarEventDetails, timeZone: string): string {
  if (e.allDay || !e.timeZone || e.timeZone === timeZone) {
    return "";
  }
  try {
    const entry = toEntry(e, {} as Calendar, e.timeZone);
    const there = formatWhen(entry, e.timeZone);
    return there === formatWhen(entry, timeZone) ? "" : `${there}, ${e.timeZone.replaceAll("_", " ")}`;
  } catch {
    return ""; // a zone the browser does not know
  }
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs font-medium text-zinc-500">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}

/** Plain text with links. */
export function Text({ text }: { text: string }) {
  return (
    <p className="break-words whitespace-pre-wrap">
      {findLinks(text).map((part, i) =>
        part.href ? (
          <a
            key={i}
            href={part.href}
            target="_blank"
            rel="noopener noreferrer"
            className="text-brand underline dark:text-sky-300"
          >
            {part.text}
          </a>
        ) : (
          part.text
        ),
      )}
    </p>
  );
}
