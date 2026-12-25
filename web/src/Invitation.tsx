import { useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify } from "./actions";
import AnswerButtons, { type Answer } from "./AnswerButtons";
import { api, type Calendar, type CalendarEvent, type CalendarEventDetails, type Invitation as Data } from "./api";
import { People, person, Text } from "./calendar/EventDetails";
import { restoreEvent } from "./calendar/events.ts";
import { formatDay, formatWhen, longDay } from "./calendar/format.ts";
import { toEntry } from "./calendar/layout.ts";
import { describeRule } from "./calendar/words.ts";
import { possibleSenders, senderLabel } from "./accounts.ts";
import { language, say, t } from "./i18n";
import { Failure } from "./parts";
import { accountsQuery, calendarsQuery, invitationQuery, outboxQuery, reloadCalendar } from "./queries";
import { queryClient } from "./session";
import { errorBox, field, primaryButton, secondaryButton, warningBox } from "./ui";

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const when = (e: CalendarEvent) => formatWhen(toEntry(e, {} as Calendar, timeZone), timeZone);

/** The invitation in a message, compared with the calendar. Nothing happens without a click. */
export default function Invitation({ messageId }: { messageId: number }) {
  const query = useQuery(invitationQuery(messageId, timeZone));
  return (
    <section
      aria-label={t.invitation.label}
      className="m-4 mb-0 shrink-0 space-y-3 rounded-md border border-zinc-300 p-4 text-sm md:mx-6 md:max-h-[65%] md:overflow-y-auto dark:border-zinc-700"
    >
      {query.isPending && <p className="text-zinc-500">{t.loading}</p>}
      {query.isError && <p className={errorBox}>{query.error.message}</p>}
      {/* A new version starts over: what was chosen belongs to the old one. */}
      {query.data && <Content key={query.data.version + query.data.state} messageId={messageId} v={query.data} />}
    </section>
  );
}

function Content({ messageId, v }: { messageId: number; v: Data }) {
  const calendars = useQuery(calendarsQuery).data;
  const accounts = useQuery(accountsQuery).data;
  const [chosen, setCalendarId] = useState<number>();
  const calendarId = chosen ?? v.calendarId;
  const [senderId, setSenderId] = useState(v.senderId);
  const [despite, setDespite] = useState(false);
  const save = useMutation({
    mutationFn: (answer: Answer & { participant?: string }) =>
      api.answerInvitation(messageId, { participant: "", ...answer, version: v.version, calendarId, senderId, despite, language }, { timeZone }),
    onSuccess: ({ undo, warning }, { decision }) => {
      if (warning) {
        notify(say(warning), true);
      } else {
        notify(t.invitation.done[decision], false, undo && decision === "remove" ? () => void restoreEvent(undo, timeZone) : undefined);
      }
    },
    onSettled: () => {
      reloadCalendar(); // also this box
      void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    },
  });

  const e = v.event;
  if (!e) {
    return <p>{t.invitation.unreadable}</p>;
  }
  const senders = possibleSenders(accounts, senderId);
  const usable = calendars?.status ? calendars.calendars.filter((c) => !c.readOnly) : [];
  const reply = v.kind === "reply" ? v.answerer : null;
  const active = v.state === "new" || v.state === "same" || v.state === "newer";
  const inCalendar = !!v.version; // also if this occurrence is not
  const hasPlace = inCalendar ? !v.readOnly : usable.length > 0;
  const blocked = save.isPending || (v.doubt === "organizer" && !despite);
  const from = v.mine ? t.invitation.from({ from: v.mine.address }) : "";

  return (
    <>
      <div>
        <p className="text-xs font-medium text-zinc-500">{heading(v)}</p>
        {reply && (
          <p className="mb-1 font-medium break-words">
            {person(reply)}: {(t.event.answers as Record<string, string>)[reply.status] ?? t.event.noAnswer}
          </p>
        )}
        <h3 className={`text-base font-semibold break-words ${v.kind === "cancel" && v.state !== "others" ? "line-through" : ""}`}>{e.title || t.event.noTitle}</h3>
        {v.changes.includes("title") && v.stored && <Before>{v.stored.title || t.event.noTitle}</Before>}
      </div>
      <dl className="grid gap-x-3 gap-y-1 sm:grid-cols-[auto_1fr]">
        {!v.noTime && (
          <Line label={t.event.when}>
            {when(e)}
            {v.changes.includes("time") && v.stored && <Before>{when(v.stored)}</Before>}
          </Line>
        )}
        {(e.recurrence || v.changes.includes("repeat")) && v.count === 0 && (
          <Line label={t.event.repeats}>
            {e.recurrence ? describeRule(e.recurrence, timeZone, (day) => formatDay(day, longDay)) : t.invitation.once}
            {v.changes.includes("repeat") && v.stored && (
              <Before>{v.stored.recurrence ? describeRule(v.stored.recurrence, timeZone, (day) => formatDay(day, longDay)) : t.invitation.once}</Before>
            )}
          </Line>
        )}
        {(e.location || v.changes.includes("location")) && (
          <Line label={t.event.place}>
            {e.location && <Text text={e.location} />}
            {v.changes.includes("location") && v.stored?.location && <Before>{v.stored.location}</Before>}
          </Line>
        )}
        {e.url && (
          <Line label={t.event.link}>
            <Text text={e.url} />
          </Line>
        )}
        {e.organizer && <Line label={t.event.organizer}>{person(e.organizer)}</Line>}
        {!reply && e.attendees.length > 0 && (
          <Line label={t.event.participants}>
            {e.attendees.length > 3 ? (
              <details>
                <summary className="cursor-pointer">{t.invitation.people({ n: e.attendees.length })}</summary>
                <People list={e.attendees} />
              </details>
            ) : (
              <People list={e.attendees} />
            )}
          </Line>
        )}
        {v.comment.trim() && (
          <Line label={t.invitation.commentLabel}>
            <Text text={v.comment} />
          </Line>
        )}
        {v.meanwhile.length > 0 && (
          <Line label={t.invitation.meanwhile}>
            <ul>
              {v.meanwhile.map((o) => (
                <li key={`${o.eventId}:${o.key}`} className="break-words">
                  {o.title || t.event.noTitle} <span className="text-zinc-500">({when(o)})</span>
                </li>
              ))}
            </ul>
          </Line>
        )}
      </dl>
      {v.changes.includes("description") && <p>{t.invitation.newDescription}</p>}
      {v.count > 0 && v.kind !== "reply" && <p className="text-zinc-500">{t.invitation.someOnly({ n: v.count })}</p>}
      {v.dropped > 0 && <p className={warningBox}>{t.invitation.dropped({ n: v.dropped })}</p>}

      {v.doubt === "sender" && <p className="text-zinc-500">{reply ? t.invitation.otherAnswerer({ from: v.from, named: reply.addr }) : t.invitation.otherSender({ from: v.from })}</p>}
      {v.doubt === "organizer" && (
        <div role="alert" className={`space-y-2 ${warningBox}`}>
          <p className="break-words">{t.invitation.otherOrganizer({ from: v.from, before: organizerOf(v.stored), now: organizerOf(e) })}</p>
          {active && hasPlace && (
            <label className="flex items-start gap-2">
              <input type="checkbox" className="mt-1" checked={despite} onChange={(x) => setDespite(x.target.checked)} />
              {t.invitation.despite}
            </label>
          )}
        </div>
      )}
      <State v={v} />
      {reply && (v.state === "new" || v.state === "newer") && hasPlace && (
        <Enter v={v} disabled={save.isPending} onEnter={(participant) => save.mutate({ decision: "enter", keep: true, comment: "", participant })} />
      )}

      {active && !hasPlace && calendars && <p className="text-zinc-500">{inCalendar ? t.invitation.readOnly : t.invitation.noCalendar}</p>}
      {active && hasPlace && v.kind === "request" && (
        <>
          {!inCalendar && usable.length > 1 && (
            <label className="flex items-center gap-2">
              <span className="shrink-0 text-zinc-500">{t.event.calendar}</span>
              <select className={`${field} !mt-0 max-w-60`} value={calendarId} onChange={(x) => setCalendarId(Number(x.target.value))}>
                {usable.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          {v.canAnswer ? (
            <>
              {!v.mine && (
                <div className="space-y-2">
                  <p>{t.invitation.notInvited}</p>
                  <label className="flex items-center gap-2">
                    <span className="shrink-0 text-zinc-500">{t.compose.from}</span>
                    <select className={`${field} !mt-0`} value={senderId} onChange={(x) => setSenderId(Number(x.target.value))}>
                      {senders.map((s) => (
                        <option key={s.id} value={s.id}>
                          {senderLabel(s)}
                        </option>
                      ))}
                    </select>
                  </label>
                </div>
              )}
              <AnswerButtons
                status={v.rescheduled ? undefined : v.mine?.status}
                stored={!!v.stored}
                disabled={blocked}
                to={organizerOf(e)}
                from={from}
                onAnswer={(answer) => save.mutate(answer)}
              />
            </>
          ) : (
            <p className="text-zinc-500">{t.invitation.noOrganizer}</p>
          )}
          {v.state === "newer" && v.stored && !v.rescheduled && (
            <button type="button" disabled={blocked} onClick={() => save.mutate({ decision: "update", keep: true, comment: "" })} className={secondaryButton}>
              {t.invitation.update}
            </button>
          )}
        </>
      )}
      {active && hasPlace && v.kind === "cancel" && (
        <button type="button" disabled={blocked} onClick={() => save.mutate({ decision: "remove", keep: false, comment: "" })} className={primaryButton}>
          {t.invitation.remove}
        </button>
      )}
      {save.isError && <Failure>{save.error.message}</Failure>}
    </>
  );
}

const organizerOf = (e: CalendarEventDetails | null) => e?.organizer?.addr || t.event.unknownPerson;

function heading(v: Data): string {
  if (v.kind === "request" && v.state === "newer" && v.stored) {
    return t.invitation.headings.change;
  }
  return t.invitation.headings[v.kind];
}

/** Enters an answer into the event. The user says who it is from if that is not clear. */
function Enter({ v, disabled, onEnter }: { v: Data; disabled: boolean; onEnter: (participant: string) => void }) {
  const guest = v.answerer?.participant ?? "";
  const [participant, setParticipant] = useState(guest);
  const unclear = guest === "" || guest.toLowerCase() !== v.answerer?.addr.toLowerCase();
  const others = v.stored?.attendees.filter((a) => a.addr && a.addr !== v.stored?.organizer?.addr) ?? [];
  return (
    <div className="space-y-2">
      {guest === "" && <p>{t.invitation.uninvited}</p>}
      {unclear && (
        <label className="flex items-center gap-2">
          <span className="shrink-0 text-zinc-500">{t.invitation.countsFor}</span>
          <select className={`${field} !mt-0`} value={participant} onChange={(x) => setParticipant(x.target.value)}>
            <option value="">{t.invitation.asNew({ address: v.answerer?.addr ?? "" })}</option>
            {others.map((a) => (
              <option key={a.addr} value={a.addr}>
                {person(a)}
              </option>
            ))}
          </select>
        </label>
      )}
      <button type="button" disabled={disabled} onClick={() => onEnter(participant)} className={primaryButton}>
        {participant === "" ? t.invitation.enterNew : t.invitation.enter}
      </button>
    </div>
  );
}

/** Why there is nothing to do, or what was done already. */
function State({ v }: { v: Data }) {
  if (v.kind === "other" || v.kind === "counter") {
    return <p className="text-zinc-500">{v.kind === "counter" ? t.invitation.counter : t.invitation.unsupported}</p>;
  }
  if (v.kind === "reply") {
    const text = { same: t.invitation.entered, outdated: t.invitation.oldAnswer, gone: t.invitation.states.gone }[v.state as string];
    return text ? <p className="text-zinc-500">{text}</p> : null;
  }
  if (v.state === "new" || v.state === "nothing") {
    return null;
  }
  if (v.state === "same") {
    return v.stored ? <p className="text-zinc-500">{t.invitation.inCalendar}</p> : null;
  }
  if (v.state === "newer") {
    return v.rescheduled ? <p>{t.invitation.rescheduled}</p> : null;
  }
  return <p className="text-zinc-500">{t.invitation.states[v.state]}</p>;
}

function Before({ children }: { children: string }) {
  return (
    <span className="block text-zinc-500">
      {t.invitation.before} <s>{children}</s>
    </span>
  );
}

function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-zinc-500">{label}</dt>
      <dd className="min-w-0 break-words max-sm:mb-1">{children}</dd>
    </>
  );
}
