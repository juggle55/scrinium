import { useEffect, useRef, type ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, type AddressBook, isBadRequest, type CalendarEvent, type Contact } from "./api";
import { formatWhen } from "./calendar/format.ts";
import { toEntry } from "./calendar/layout.ts";
import { filled } from "./themes/data.ts";
import Avatar from "./contacts/Avatar";
import { secondLine } from "./contacts/contacts.ts";
import { contactPath } from "./contacts/edit";
import { t } from "./i18n";
import { addressBooksQuery, calendarsQuery, foundContactsKey, foundEventsKey } from "./queries";
import { collectionLabel } from "./sharing";
import { useCollections } from "./useShares";
import { navigate } from "./router";
import { errorText } from "./ui/classes";
import { PersonRow } from "./ui/PersonRow";

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const best = 3; // how many the page with everything shows

export type Elsewhere = "contacts" | "calendar";

/** What contacts and the calendar have for a query. */
export function useFound(query: string, enabled: boolean) {
  const [people, dates] = [useCollections("addressbook"), useCollections("calendar")];
  const login = people || dates;
  const options = { enabled: enabled && login && query !== "", placeholderData: keepPreviousData, retry: false };
  const contacts = useQuery({
    ...options,
    queryKey: [...foundContactsKey, query],
    queryFn: ({ signal }) => api.searchContacts({ query, timeZone }, signal),
  });
  const events = useQuery({
    ...options,
    queryKey: [...foundEventsKey, query],
    queryFn: ({ signal }) => api.searchCalendar({ query, timeZone }, signal),
  });
  return { login, contacts, events };
}

type Results = ReturnType<typeof useFound>;

/** The best contacts and events, above the messages. */
export function Best({ found, onAll }: { found: Results; onAll: (only: Elsewhere) => void }) {
  if (!found.login) {
    return null;
  }
  const contacts = found.contacts.data?.contacts ?? [];
  const events = found.events.data?.events ?? [];
  return (
    <>
      <Section title={t.pages.contacts} count={contacts.length} more={found.contacts.data?.more} error={found.contacts.error} onAll={() => onAll("contacts")}>
        <Contacts list={contacts.slice(0, best)} />
      </Section>
      <Section title={t.pages.calendar} count={events.length} more={found.events.data?.more} error={found.events.error} onAll={() => onAll("calendar")}>
        <Events list={events.slice(0, best)} />
      </Section>
      {contacts.length + events.length > 0 && <h2 className="px-4 pt-2 pb-1 text-12 font-medium text-muted">{t.searching.messages}</h2>}
    </>
  );
}

type SectionProps = { title: string; count: number; more?: boolean; error: Error | null; onAll: () => void; children: ReactNode };

function Section({ title, count, more, error, onAll, children }: SectionProps) {
  // The list of messages already says what is wrong with the query.
  const failed = error && !isBadRequest(error);
  if (count === 0 && !failed) {
    return null;
  }
  return (
    <section aria-label={title} className="border-b border-line pb-1">
      <div className="flex items-baseline justify-between px-4 pt-2 text-12 text-muted">
        <h2 className="font-medium">{title}</h2>
        {count > best && (
          <button type="button" onClick={onAll} className="font-medium text-accent hover:underline">
            {(more ? t.searching.showMore : t.searching.showAll)({ n: count })}
          </button>
        )}
      </div>
      {failed ? <p className={`px-4 py-2 text-14 ${errorText}`}>{t.searching.failed({ reason: error.message })}</p> : children}
    </section>
  );
}

/** Everything that contacts or the calendar have. */
export function AllFound({ only, found }: { only: Elsewhere; found: Results }) {
  const { data, error, isPending } = found[only === "contacts" ? "contacts" : "events"];
  const list = useRef<HTMLDivElement>(null);
  const loaded = !!data;
  useEffect(() => {
    if (loaded) {
      list.current?.scrollTo(0, (window.history.state as { scroll?: number } | null)?.scroll ?? 0);
    }
  }, [loaded]);
  const text = (s: string) => <p className="p-6 text-center text-14 text-muted">{s}</p>;
  if (!found.login) {
    return text(t.searching.noLogin);
  }
  if (error) {
    return <p className={`p-6 text-center text-14 ${errorText}`}>{isBadRequest(error) ? error.message : t.searching.failed({ reason: error.message })}</p>;
  }
  if (isPending || !data) {
    return null;
  }
  const count = "contacts" in data ? data.contacts.length : data.events.length;
  if (count === 0) {
    return text(data.skipped ? t.searching.onlyMessages : t.searching.nothingFound);
  }
  return (
    <div ref={list} data-found tabIndex={0} role="region" aria-label={only === "contacts" ? t.pages.contacts : t.pages.calendar} className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto max-w-3xl py-2">
        {"contacts" in data ? <Contacts list={data.contacts} /> : <Events list={data.events} />}
        {data.more && text(t.searching.stopped.limit)}
      </div>
    </div>
  );
}

const nameOf = (book?: AddressBook) => book && collectionLabel(book);

const row = "flex min-h-14 w-full items-center gap-3 px-4 py-1.5 text-left text-14 hover:bg-selected/50";

/** Going back leads to the same place in the results. */
function leaveTo(path: string, state: unknown) {
  const scroll = document.querySelector("[data-found]")?.scrollTop;
  window.history.replaceState({ ...window.history.state, scroll }, "");
  navigate(path, { state });
}

function Contacts({ list }: { list: Contact[] }) {
  const books = useQuery(addressBooksQuery).data?.addressBooks;
  return (
    <ul className="md:mx-2">
      {list.map((c) => (
        <li key={c.id}>
          <PersonRow
            name={c.name || t.contacts.noName}
            detail={[secondLine(c), books && books.length > 1 && nameOf(books.find((b) => b.id === c.addressBookId))].filter(Boolean).join(" · ")}
            onOpen={() => leaveTo(contactPath(c.id), { back: true })}
          >
            <Avatar contact={c} address={c.emails[0]} size={40} />
          </PersonRow>
        </li>
      ))}
    </ul>
  );
}

function Events({ list }: { list: CalendarEvent[] }) {
  const calendars = useQuery(calendarsQuery).data?.calendars;
  return (
    <ul>
      {list.map((e) => {
        const calendar = calendars?.find((c) => c.id === e.calendarId);
        const entry = calendar && toEntry(e, calendar, timeZone);
        return (
          <li key={`${e.eventId}:${e.key}`}>
            <button
              type="button"
              disabled={!entry}
              onClick={() => entry && leaveTo(`/calendar/week/${entry.start.day}`, { event: { id: e.eventId, key: e.key } })}
              className={row}
            >
              <span className="h-9 w-1 shrink-0 rounded-full" style={{ backgroundColor: calendar && filled(calendar.color).backgroundColor }} />
              <span className="min-w-0 flex-1">
                <span className={`block truncate font-medium ${e.cancelled ? "line-through" : ""}`}>{e.title || t.event.noTitle}</span>
                <span className="block truncate text-12 text-muted">
                  {entry && [formatWhen(entry, timeZone), e.repeats && t.searching.repeats, e.location, calendar?.owner?.name].filter(Boolean).join(" · ")}
                </span>
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
