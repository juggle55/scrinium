// Groups of contacts, without React.

import type { Address, AddressBook, Contact, ContactGroup } from "../apiTypes.ts";
import { plain } from "./contacts.ts";

/** Tells groups apart. Those that are only a name in their contacts have no id. */
export const groupKey = ({ id, name }: Pick<ContactGroup, "id" | "name">) => (id ? `${id}` : `#${name}`);

/** By name, as the language sorts. */
export const sortGroups = (groups: ContactGroup[], locale: string) =>
  [...groups].sort((a, b) => a.name.localeCompare(b.name, locale, { numeric: true }) || a.id - b.id);

/** From this many on, it matters whether they see each other. */
export const many = 20;

export type People = {
  /** One address of each. */
  people: Address[];
  /** The names of those without one. */
  without: string[];
};

/** Whom a message to a group reaches. */
export function peopleOf(group: ContactGroup, contacts: Contact[]): People {
  const byId = new Map(contacts.map((c) => [c.id, c]));
  const seen = new Set<string>();
  const out: People = { people: [], without: [] };
  const add = (name: string, addr: string) => {
    if (!seen.has(addr.toLowerCase())) {
      seen.add(addr.toLowerCase());
      out.people.push({ name: name === addr ? "" : name, addr });
    }
  };
  for (const id of group.members) {
    const c = byId.get(id);
    if (c?.emails[0]) {
      add(c.name, c.emails[0]);
    } else if (c) {
      out.without.push(c.name);
    }
  }
  group.addresses.forEach((addr) => add("", addr));
  return out;
}

/** Groups where each word that was typed begins a word of the name. */
export function matchGroups(groups: ContactGroup[], typed: string): ContactGroup[] {
  const words = plain(typed).split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return [];
  }
  return groups.filter((g) => {
    const parts = plain(g.name).split(/[^\p{L}\p{N}]+/u);
    return g.members.length + g.addresses.length > 0 && words.every((w) => parts.some((p) => p.startsWith(w)));
  });
}

/** Whether a group can have this contact, or let go of it. */
export function canChange(group: ContactGroup, contact: Pick<Contact, "addressBookId">, books: AddressBook[]): boolean {
  const of = (id: number) => books.find((b) => b.id === id);
  const book = of(contact.addressBookId);
  if (!group.id) {
    return !!book && !book.readOnly; // the name is in the contact
  }
  const around = of(group.addressBookId);
  return !!around && !around.readOnly && !!book && book.owner?.name === around.owner?.name && book.accountId === around.accountId;
}

/** The group after a contact has come or gone. */
export const withMember = (g: ContactGroup, contact: number, member: boolean): ContactGroup => ({
  ...g,
  members: member ? [...g.members.filter((id) => id !== contact), contact] : g.members.filter((id) => id !== contact),
});
