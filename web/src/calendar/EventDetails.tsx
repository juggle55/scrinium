import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender } from "../accounts.ts";
import { api, isNotFound, type Attendee, type Calendar, type CalendarEventDetails } from "../api";
import { notify, showDialog } from "../actions";
import AnswerButtons, { AnswerFrom, type Answer } from "../AnswerButtons";
import { fullDateTime } from "../format";
import { Panel } from "../frame/Panel";
import { language, say, t } from "../i18n";
import { Failure, Lock } from "../parts";
import { announced, mailAccountsQuery, eventKey, notificationsQuery, outboxQuery, preferencesQuery, receivedQuery, reloadCalendar } from "../queries";
import { queryClient } from "../session";
import { useScreen } from "../screen";
import { useCollectionLabel } from "../davStatus";
import { Button } from "../ui/Button";
import { errorBox, errorText, warningBox } from "../ui/classes";
import { Dot } from "../ui/Dot";
import { IconButton } from "../ui/IconButton";
import { chooseScope, removeEvent, type Scope } from "./events.ts";
import { formatDay, formatWhen, longDay } from "./format.ts";
import { toEntry } from "./layout.ts";
import { describeReminder, describeRule, findLinks } from "./words.ts";
import { filled } from "../themes/data.ts";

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

/** Whether Scrinium reminds the user, too. For a calendar of someone else, that depends on the share. */
function RemindsHere({ share }: { share?: number }) {
  const received = useQuery({ ...receivedQuery, enabled: share !== undefined }).data?.find((s) => s.id === share);
  const wanted = useQuery(preferencesQuery).data?.reminders;
  const devices = useQuery(notificationsQuery).data?.devices;
  if (wanted === undefined || !devices) {
    return null;
  }
  if (share !== undefined && !received?.remind) {
    return <span className="text-muted">{t.event.noSharedReminders}</span>;
  }
  return <span className="text-muted">{wanted && devices.length > 0 ? t.event.reminds : t.event.noReminders}</span>;
}

/** Everything about an event. Texts come from whoever sent it, so they are never HTML. */
export default function EventDetails({ id, occurrence, timeZone, calendars, onClose, onEdit }: Props) {
  const event = useQuery({
    ...announced,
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
  // A change would send messages in the owner's name.
  const othersInvite = !!calendar?.owner && !!event.data && (!!event.data.organizer || event.data.attendees.length > 0);
  return (
    <Panel
      ref={panel}
      label={t.event.label}
      back={t.calendar.back}
      shortcut="Escape"
      onClose={onClose}
      heads={!event.data || !calendar || gone}
      actions={
        event.data &&
        calendar &&
        !calendar.readOnly &&
        !othersInvite &&
        !gone && (
          <>
            <IconButton icon="drafts" label={t.form.change} onClick={() => chooseScope(t.form.editWhich, event.data, onEdit)} />
            <IconButton
              icon="trash"
              tone="danger"
              label={t.form.remove}
              disabled={remove.isPending}
              onClick={() => chooseScope(t.form.removeWhich, event.data, (scope) => remove.mutate({ event: event.data, scope }))}
            />
          </>
        )
      }
    >
      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5">
        {gone ? (
          <p className="p-6 text-center text-muted">{t.event.gone}</p>
        ) : event.data && calendar ? (
          <Content event={event.data} calendar={calendar} timeZone={timeZone} />
        ) : event.isError ? (
          <p role="alert" className={errorBox}>
            {event.error.message}
          </p>
        ) : null}
      </div>
    </Panel>
  );
}

function Content({ event: e, calendar, timeZone }: { event: CalendarEventDetails; calendar: Calendar; timeZone: string }) {
  const label = useCollectionLabel();
  const own = ownTime(e, timeZone);
  // Phones show nothing else, so it is the heading of the page there.
  const Title = useScreen() === "phone" ? "h1" : "h2";
  return (
    <div className="space-y-4">
      <Title className={`text-20 font-bold break-words max-md:text-22 ${e.cancelled ? "line-through" : ""}`}>{e.title || t.event.noTitle}</Title>
      {e.cancelled && <p className={`font-medium ${errorText}`}>{t.event.cancelled}</p>}
      <dl className="space-y-3">
        <Row label={t.event.when}>
          {formatWhen(toEntry(e, calendar, timeZone), timeZone)}
          {own && <span className="block text-muted">{own}</span>}
        </Row>
        {e.repeats && (
          <Row label={t.event.repeats}>
            {describeRule(e.recurrence, timeZone, (day) => formatDay(day, longDay))}
            {e.incomplete && (
              <span className="block text-muted">{t.event.incomplete}</span>
            )}
          </Row>
        )}
        <Row label={t.event.calendar}>
          <span className="flex items-center gap-2">
            <Dot color={filled(calendar.color).backgroundColor} size={10} />
            <span className="min-w-0 break-words">{label(calendar)}</span>
            {calendar.readOnly && <Lock label={t.collections.readOnly} />}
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
            {!e.cancelled && !e.declined && !calendar.hidden && <RemindsHere share={calendar.owner?.shareId} />}
          </Row>
        )}
      </dl>
      {calendar.owner && !calendar.readOnly && (e.organizer || e.attendees.length > 0) && <p className="text-muted">{t.event.onlyOwner({ owner: calendar.owner.name })}</p>}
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
          <span className="text-muted">
            {" · "}
            {(t.event.answers as Record<string, string>)[a.status] ?? t.event.noAnswer}
            {a.optional && `, ${t.event.optional}`}
            {(a.told === "old" || a.told === "nothing") && `, ${t.notices.told[a.told]}`}
          </span>
          {a.comment && <span className="block text-muted">{t.notices.quoted({ text: a.comment })}</span>}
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
  const accounts = useQuery(mailAccountsQuery).data;
  if (accounts?.find((a) => a.mail.senders.some((s) => s.id === e.senderId))?.readOnly) {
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
          <Button disabled={send.isPending} onClick={() => send.mutate(false)}>
            {t.notices.sendNow}
          </Button>
        </div>
      ) : (
        <button type="button" disabled={send.isPending} onClick={again} className="min-h-11 text-13 text-muted underline max-md:min-h-12">
          {t.notices.again}
        </button>
      )}
      {send.isError && <Failure>{send.error.message}</Failure>}
    </div>
  );
}

/** Changes the answer to an invitation. */
function MyAnswer({ event: e, timeZone }: { event: CalendarEventDetails; timeZone: string }) {
  const accounts = useQuery(mailAccountsQuery).data;
  // Only matters if the answer cannot come from the address that was invited.
  const [chosen, setChosen] = useState<number>();
  const senderId = chosen ?? accounts?.find((a) => a.id === defaultSender(accounts))?.mail.senders.find((s) => s.default)?.id ?? 0;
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
    <section aria-label={t.invitation.yourAnswer} className="space-y-2 border-t border-line pt-4">
      <h3 className="text-12 font-medium text-muted">{t.invitation.yourAnswer}</h3>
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
      <dt className="text-12 font-medium text-muted">{label}</dt>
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
            className="text-accent underline"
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
