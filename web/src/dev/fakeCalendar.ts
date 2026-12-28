// The part of the made-up API that has calendars and events, see fakeApi.ts.

import type {
  AnsweredInvitation, BirthdaySettings, BirthdaysChange, Calendar, CalendarAddress, CalendarEventDetails, CalendarPeriod, CalendarPreview, Calendars, ContactDetails,
  DAVAccountStatus, NewCalendar, EventAnswer, EventChange, EventRefusal, EventRemoval, EventTimes, NewEvent, NewSubscription, RemovedEvent, SavedEvent, SubscriptionChange,
} from "../apiTypes.ts";
import { addDays, startOfDay, wall } from "../calendar/dates.ts";
import { palette } from "../themes/data.ts";
import { day, more, now, refused, text } from "./fakeData.ts";

const zone = "Europe/Berlin";
/** What a clock on the wall says there, such as 2026-12-24T17:00. */
const local = (iso: string) => {
  const { day, minutes } = wall(Date.parse(iso), zone);
  return `${day}T${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
};
export const moment = (text: string, zone: string) => new Date(startOfDay(text.slice(0, 10), zone) + (Number(text.slice(11, 13)) * 60 + Number(text.slice(14, 16))) * 60_000).toISOString();

type Surroundings = {
  long: boolean;
  /** The ids of the events there are, or all. */
  some?: number[];
  hidden: number[];
  onlyToRead: boolean;
  birthdays: Partial<BirthdaySettings>;
  subscribed?: "works" | "fails";
  /** There is an account with calendars. Otherwise, there is only what others share. */
  login: boolean;
  /** The account of the first, second and third one. */
  accountOf: (i: number) => number;
  statuses: () => DAVAccountStatus[];
  /** The calendars that others share, with their events. */
  shared: boolean;
  received: () => Calendar[];
  /** They can be changed as calendars are. */
  taskLists: Calendar[];
  /** Of the user. */
  address: string;
  /** For their birthdays. */
  contacts: ContactDetails[];
  changed: () => void;
};

export function fakeCalendar({ long, some, hidden: hiddenCalendars, onlyToRead, birthdays, subscribed, login, accountOf, statuses, shared, received, taskLists, address, contacts, changed }: Surroundings) {
  const word = long ? more.word : "";
  const calendars: Calendar[] = more.calendars.map((name, i) => ({
    id: i + 1, accountId: accountOf(i), name: long && i === 0 ? `${name} ${word}` : name, color: palette[i], readOnly: onlyToRead || i === 2, serverReadOnly: onlyToRead || i === 2, hidden: hiddenCalendars.includes(i + 1), unreadable: 0, invitations: i === 0,
  }));
  const born: BirthdaySettings = { shown: false, hidden: false, remind: "", ...birthdays };
  const feeds: Calendar[] = [];
  const feed = (name: string, color: string): Calendar => ({ id: 60 + feeds.length, accountId: null, name, color, readOnly: true, serverReadOnly: true, hidden: false, unreadable: 0, invitations: false, subscription: { host: "holidays.example.org", remind: false, lastSuccess: new Date(now).toISOString() } });
  if (subscribed) {
    feeds.push(feed(long ? `School holidays ${word}` : "School holidays", palette[4]));
  }
  if (subscribed === "fails") {
    Object.assign(feeds[0], { unreadable: 2, subscription: { ...feeds[0].subscription, lastSuccess: new Date(now - 3 * day).toISOString(), lastError: [{ code: "feedNoAnswer", values: { host: "holidays.example.org" }, text: "holidays.example.org does not answer." }] } });
  }
  const events: CalendarEventDetails[] = more.events.filter((e) => some?.includes(e.eventId) ?? true).flatMap(({ weeks = 0, reminders = [], organizer, attendees = [], mine, ...e }) => {
    const allDay = !e.start.includes("T");
    const person = (name: string, addr: string, status: string) => ({ name, addr, status, optional: false, comment: "", told: "" as const });
    return Array.from({ length: 2 * weeks + 1 }, (_, i): CalendarEventDetails => {
      const at = (iso: string) => (allDay ? iso : new Date(Date.parse(iso) + (i - weeks) * 7 * day).toISOString());
      const [start, end] = [at(e.start), at(e.end)];
      return {
        location: "", description: "", cancelled: false, ...e, title: long && e.eventId === 1 ? `${e.title} ${word}` : e.title, start, end, key: weeks ? start : "", allDay, repeats: weeks > 0, declined: false, incomplete: false,
        url: "", timeZone: allDay ? "" : zone, recurrence: weeks ? "FREQ=WEEKLY" : "", organizer: organizer ? person(...organizer, "") : null, attendees: attendees.map((a) => person(...a)),
        reminders: reminders.map((secondsBefore) => ({ secondsBefore })), times: { allDay, start: allDay ? start : local(start), end: allDay ? end : local(end), timeZone: allDay ? "" : zone },
        etag: "1", mine: mine ? { address: address, senderId: 10, status: mine } : null, fixed: !!organizer, senderId: 0, canFollow: weeks > 0 && i > 0, unsent: 0,
      };
    });
  });
  if (shared) {
    const at = (id: number, calendarId: number, title: string, start: string, end: string, change: Partial<CalendarEventDetails> = {}): CalendarEventDetails => ({
      ...events[0], eventId: id, calendarId, title, start, end, key: "", repeats: false, recurrence: "", location: "", description: "", attendees: [], organizer: null, mine: null, senderId: 0, reminders: [], canFollow: false,
      times: { allDay: false, start: local(start), end: local(end), timeZone: zone }, ...change,
    });
    const tom = { name: "Tom", addr: "tom@example.org", status: "accepted", optional: false, comment: "", told: "" as const };
    events.push(
      at(801, 81, "Rehearsal", "2026-12-24T09:00:00Z", "2026-12-24T10:00:00Z", { reminders: [{ secondsBefore: 900 }] }),
      at(802, 81, "Board meeting", "2026-12-24T11:00:00Z", "2026-12-24T12:00:00Z", { organizer: { ...tom, name: "Anna", addr: "anna@example.org" }, attendees: [tom] }),
      at(821, 82, "", "2026-12-24T13:00:00Z", "2026-12-24T14:00:00Z", { busy: true, key: "2026-12-24T13:00:00Z" }),
      at(822, 82, "Surgery hours", "2026-12-24T15:00:00Z", "2026-12-24T16:00:00Z"),
    );
  }
  let removed: CalendarEventDetails[] = [];
  const found = (id: number, key: string | null) => events.find((e) => e.eventId === id && (!key || e.key === key));
  /** Takes over what the form has sent. */
  function change(e: CalendarEventDetails, { title, location, description, times, reminder, calendarId }: Partial<NewEvent>) {
    Object.assign(e, title != null && { title }, location != null && { location }, description != null && { description }, calendarId && { calendarId }, reminder && { reminders: reminder.secondsBefore === null ? [] : [{ secondsBefore: reminder.secondsBefore }] });
    if (times) {
      Object.assign(e, { times, allDay: times.allDay, timeZone: times.timeZone, start: times.allDay ? times.start : moment(times.start, times.timeZone), end: times.allDay ? times.end : moment(times.end, times.timeZone) });
    }
    changed();
    return { event: e } satisfies SavedEvent;
  }
  const visible = (e: { calendarId: number }) => (e.calendarId < 80 ? login : received().some((c) => c.id === e.calendarId && !c.hidden));
  /** The answer of a route, or undefined if there is none. */
  function answer(method: string, path: string, query: URLSearchParams, body: unknown): unknown {
    const id = Number(/^\/[\w-]+\/(\d+)/.exec(path)?.[1]);
    switch (`${method} ${path.replace(/\/\d+(?=\/|$)/g, "/#")}`) {
      case "GET /calendars": return { calendars: [...(login ? calendars : []), ...feeds, ...(born.shown ? [{ id: 0, accountId: null, name: "", color: palette[3], readOnly: true, serverReadOnly: true, hidden: born.hidden, unreadable: 0, invitations: false, birthdays: true }] : []), ...received()], birthdays: { ...born }, statuses: statuses() } satisfies Calendars;
      case "POST /calendars": {
        const { accountId, name, color } = body as NewCalendar;
        calendars.push({ id: 40 + calendars.length, accountId, name, color, readOnly: false, serverReadOnly: false, hidden: false, unreadable: 0, invitations: false });
        return null;
      }
      case "PATCH /calendars/#": Object.assign([...calendars, ...feeds, ...taskLists].find((c) => c.id === id)!, body); return null;
      case "DELETE /calendars/#": taskLists.splice(taskLists.findIndex((c) => c.id === id), 1); return null;
      case "PATCH /calendars/birthdays": Object.assign(born, body as Partial<BirthdaysChange>); changed(); return null;
      case "POST /calendars/subscriptions/look":
        if (!(body as CalendarAddress).address.startsWith("https://")) {
          return refused(400, { error: text("feedAddress", "Enter an address that begins with https:// or webcal://.") });
        }
        return { name: "School holidays", color: "", host: "holidays.example.org", events: 12, leftOut: 1 } satisfies CalendarPreview;
      case "POST /calendars/subscriptions": {
        const { name, color } = body as NewSubscription;
        feeds.push(feed(name, color));
        return null;
      }
      case "PATCH /calendars/subscriptions/#": {
        const c = feeds.find((f) => f.id === Number(path.split("/").at(-1)))!;
        const { remind, ...look } = body as Partial<SubscriptionChange>;
        Object.assign(c, look, { subscription: { ...c.subscription!, ...(remind != null && { remind }) } });
        return null;
      }
      case "DELETE /calendars/subscriptions/#": feeds.splice(feeds.findIndex((f) => f.id === Number(path.split("/").at(-1))), 1); return null;
      case "GET /calendar/events": {
        const [from, to] = [query.get("from")!, query.get("to")!].map((t) => Date.parse(t));
        const asked = query.get("timeZone")!;
        const inside = (e: CalendarEventDetails) => (e.allDay ? startOfDay(e.start, asked) < to && startOfDay(e.end, asked) > from : Date.parse(e.start) < to && Date.parse(e.end) > from);
        const found: CalendarPeriod["events"] = events.filter((e) => inside(e) && visible(e));
        const wholeDay = { eventId: 0, allDay: true, location: "", cancelled: false, declined: false, incomplete: false };
        if (feeds.length > 0) {
          found.push({ ...wholeDay, eventId: 950, calendarId: feeds[0].id, key: "", title: "Winter break", start: "2026-12-23", end: "2027-01-07", repeats: false });
        }
        for (const c of born.shown ? contacts : []) {
          const [year, date] = c.birthday.startsWith("--") ? [0, c.birthday.slice(2)] : [Number(c.birthday.slice(0, 4)), c.birthday.slice(5)];
          for (const y of c.birthday ? [2026, 2027] : []) {
            const start = `${y}-${date}`;
            if (startOfDay(start, asked) < to && startOfDay(addDays(start, 1), asked) > from) {
              found.push({ ...wholeDay, calendarId: 0, key: `${c.id}:${start}`, title: c.name, start, end: addDays(start, 1), repeats: true, birthday: { contactId: c.id, age: year ? y - year : 0 } });
            }
          }
        }
        return { events: found, truncated: false } satisfies CalendarPeriod;
      }
      case "POST /calendar/events": {
        const e: CalendarEventDetails = { ...events[0], eventId: 1000 + events.length, key: "", repeats: false, recurrence: "", organizer: null, attendees: [], mine: null, url: "", cancelled: false, canFollow: false };
        events.push(e);
        return change(e, body as NewEvent);
      }
      case "GET /calendar/events/#": return found(Number(path.split("/").at(-1)), query.get("key"));
      case "PUT /calendar/events/#": {
        const { etag, key, only, following, notify, times } = body as EventChange;
        const e = found(Number(path.split("/").at(-1)), only || following ? key : null) ?? found(Number(path.split("/").at(-1)), null);
        if (e?.etag !== etag) {
          return refused(409, { error: text("eventConflict", "Someone else has changed it."), reason: e ? "changed" : "deleted", current: e ?? null } satisfies EventRefusal);
        }
        const others = e.senderId ? e.attendees.filter((a) => a.addr !== e.organizer?.addr) : [];
        if (times && !notify && others.length > 0) {
          return refused(409, { error: text("eventConflict", "The participants have to know."), reason: "notify", current: null, notices: others.map(({ name, addr }) => ({ name, addr, kind: "update" })) } satisfies EventRefusal);
        }
        if (times && !times.allDay && !only) {
          // The others of the series go as far as this one.
          const by = (start: keyof Pick<EventTimes, "start" | "end">) => Date.parse(moment(times[start], times.timeZone)) - Date.parse(e[start]);
          const [first, last] = [by("start"), by("end")];
          events.filter((x) => x !== e && x.eventId === e.eventId && x.start > e.start).forEach((x) => {
            const [start, end] = [new Date(Date.parse(x.start) + first).toISOString(), new Date(Date.parse(x.end) + last).toISOString()];
            Object.assign(x, { start, end, key: start, times: { ...times, start: local(start), end: local(end) } });
          });
        }
        events.forEach((x) => x.eventId === e.eventId && (x.etag = String(Number(etag) + 1)));
        const saved = change(e, body as EventChange);
        if (e.repeats && !only) {
          e.key = e.start;
        }
        return saved;
      }
      case "DELETE /calendar/events/#": {
        const { key, only } = body as EventRemoval;
        removed = events.filter((e) => e.eventId === Number(path.split("/").at(-1)) && (!only || e.key === key));
        removed.forEach((e) => events.splice(events.indexOf(e), 1));
        changed();
        return { undo: "1" } satisfies RemovedEvent;
      }
      case "POST /calendar/events/undo": events.push(...removed); return { event: removed[0] } satisfies SavedEvent;
      case "POST /calendar/events/#/answer": {
        const e = events.find((x) => x.eventId === Number(path.split("/")[3]))!;
        Object.assign(e, { mine: { ...e.mine!, status: (body as EventAnswer).decision } });
        changed();
        return { undo: "" } satisfies AnsweredInvitation;
      }
    }
    return undefined;
  }
  return { calendars, events, answer };
}
