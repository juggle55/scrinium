import { useEffect, useRef, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, isNotFound, type Attendee, type Calendar, type CalendarEventDetails } from "../api";
import { eventKey } from "../live";
import { errorBox, secondaryButton } from "../ui";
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
};

/** Everything about an event. Texts come from whoever sent it, so they are never HTML. */
export default function EventDetails({ id, occurrence, timeZone, calendars, onClose }: Props) {
  const event = useQuery({
    queryKey: [...eventKey, id, occurrence, timeZone],
    queryFn: () => api.calendarEvent(id, occurrence, timeZone),
  });
  const panel = useRef<HTMLElement>(null);
  useEffect(() => panel.current?.focus({ preventScroll: true }), []);
  const calendar = calendars.find((c) => c.id === event.data?.calendarId);
  const gone = isNotFound(event.error);
  return (
    <aside
      ref={panel}
      tabIndex={-1}
      aria-label="Event"
      className="min-h-0 w-full overflow-y-auto border-zinc-200 p-4 text-sm outline-none lg:w-96 lg:shrink-0 lg:border-l dark:border-zinc-800"
    >
      <div className="flex justify-end">
        <button type="button" aria-keyshortcuts="Escape" onClick={onClose} className={secondaryButton}>
          Close
        </button>
      </div>
      {gone ? (
        <p className="p-6 text-center text-zinc-500">This event does not exist any more.</p>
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
      <h2 className={`text-lg font-semibold break-words ${e.cancelled ? "line-through" : ""}`}>{e.title || "(no title)"}</h2>
      {e.cancelled && <p className="font-medium text-red-700 dark:text-red-300">Cancelled</p>}
      <dl className="space-y-3">
        <Row label="When">
          {formatWhen(toEntry(e, calendar, timeZone), timeZone)}
          {own && <span className="block text-zinc-500">{own}</span>}
        </Row>
        {e.repeats && (
          <Row label="Repeats">
            {describeRule(e.recurrence, timeZone, (day) => formatDay(day, longDay))}
            {e.incomplete && (
              <span className="block text-zinc-500">
                Scrinium cannot calculate this repetition and only shows the first date.
              </span>
            )}
          </Row>
        )}
        <Row label="Calendar">
          <span className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: colors(calendar.color).backgroundColor }} />
            <span className="min-w-0 break-words">{calendar.name}</span>
          </span>
        </Row>
        {e.location && (
          <Row label="Place">
            <Text text={e.location} />
          </Row>
        )}
        {e.url && (
          <Row label="Link">
            <Text text={e.url} />
          </Row>
        )}
        {e.description.trim() && (
          <Row label="Description">
            <Text text={e.description} />
          </Row>
        )}
        {e.organizer && <Row label="Organizer">{person(e.organizer)}</Row>}
        {e.attendees.length > 0 && (
          <Row label="Participants">
            <ul className="space-y-1">
              {e.attendees.map((a, i) => (
                <li key={i} className="break-words">
                  {person(a)}
                  <span className="text-zinc-500">
                    {" · "}
                    {answers[a.status] ?? "no answer yet"}
                    {a.optional && ", optional"}
                  </span>
                </li>
              ))}
            </ul>
          </Row>
        )}
        {e.reminders.length > 0 && (
          <Row label="Reminders">
            <ul>
              {e.reminders.map((r, i) => (
                <li key={i}>{r.at ? new Date(r.at).toLocaleString() : describeReminder(r.secondsBefore)}</li>
              ))}
            </ul>
            <span className="text-zinc-500">On your phone or in your calendar program. Scrinium does not remind you.</span>
          </Row>
        )}
      </dl>
    </div>
  );
}

const answers: Record<string, string> = {
  accepted: "accepted",
  declined: "declined",
  tentative: "maybe",
  delegated: "sent someone else",
};

const person = (p: Attendee) => (p.name && p.addr && p.name !== p.addr ? `${p.name} (${p.addr})` : p.name || p.addr || "Unknown");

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

function Text({ text }: { text: string }) {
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
