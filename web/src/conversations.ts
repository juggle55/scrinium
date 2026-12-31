// Lists with one entry for messages that belong together.

import type { ConversationMessage, ConversationPerson, Message } from "./api.ts";
import type { Target } from "./actions.ts";

/** A line in a list: a message, or the newest one of a conversation. */
export type Entry = Message & {
  /** What actions concern: the messages in this folder, or those that a search has found. */
  members: Target[];
};

/** The entries of a list so far, by what makes them one. */
export type Known = Map<string, Entry>;

/**
 * Groups the results of a search, too, whose conversations have no members. What belongs to an entry of known is added to
 * that one, and is not in the result.
 */
export function toEntries(messages: Message[], grouped: boolean, known: Known = new Map()): Entry[] {
  const entries: Entry[] = [];
  for (const m of messages) {
    const { conversation: c, accountId, mailboxId } = m;
    // Of a list, pages that were loaded at different times can overlap.
    const key = grouped ? c && `${c.id} ${c.members.length > 0 ? mailboxId : ""}` : `one ${m.id}`;
    const before = key && known.get(key);
    if (before) {
      const more = !grouped || c!.members.length > 0 ? [] : [m];
      before.members.push(...more.filter((x) => !before.members.some((y) => y.id === x.id)));
      continue;
    }
    const entry = { ...m, members: grouped && c && c.members.length > 0 ? c.members.map((x) => ({ ...x, accountId, mailboxId })) : [m as Target] };
    entries.push(entry);
    if (key) {
      known.set(key, entry);
    }
  }
  return entries;
}

/** Leaves out what is gone, and sums up the rest. */
export function summarize(entries: Entry[], change: (members: Target[]) => Target[]): Entry[] {
  return entries.flatMap((e) => {
    const members = change(e.members);
    return members.length === 0 ? [] : [{ ...e, members, seen: members.every((m) => m.seen), flagged: members.some((m) => m.flagged), keywords: [...new Set(members.flatMap((m) => m.keywords ?? []))] }];
  });
}

export const isIn = (id: number | undefined) => (e: Entry) => e.members.some((m) => m.id === id);

/** Who has written, oldest first and shortened: "Ada … Bob, me". */
export function peopleText(people: ConversationPerson[], me: string): string {
  if (people.length === 1) {
    return people[0].me ? me : people[0].name;
  }
  const names = people.map((p) => (p.me ? me : shortName(p.name)));
  return names.length > 3 ? `${names[0]} … ${names.slice(-2).join(", ")}` : names.join(", ");
}

/** The first name, or what comes before the @. */
export function shortName(name: string): string {
  const [last, first] = name.split(", ");
  return (first ?? last).split(/[\s@]/)[0] || name;
}

/** Where to begin reading: the message that was asked for, or in a list the first unread one. */
export function startAt(list: ConversationMessage[], id: number): number {
  const newest = list[list.length - 1];
  return (newest?.id === id && list.find((m) => !m.seen)?.id) || id;
}

/** Which read messages in the middle of a long conversation to leave out at first. */
export function middle(list: ConversationMessage[], isOpen: (id: number) => boolean): Set<number> {
  const hidden = list.slice(1, -3).filter((m) => !isOpen(m.id));
  return new Set(hidden.length >= 4 ? hidden.map((m) => m.id) : []);
}
