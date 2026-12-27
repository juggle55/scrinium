// The part of the made-up API that has contacts that look the same, see fakeApi.ts.

import type { ContactDetails, ContactGroup, ContactMerger, ContactPair, DuplicateContacts, MergePreview, MergedContact, ServerText, UndoneMerge } from "../apiTypes.ts";

type Surroundings = {
  contacts: ContactDetails[];
  groups: ContactGroup[];
  given: DuplicateContacts[];
  /** What cannot be taken over. */
  dropped: string[];
  /** Merging works only in part. */
  warning?: ServerText;
  /** Tells every page, as the server does. */
  changed: () => void;
  conflict: (current: ContactDetails | null) => unknown;
};

export function fakeDuplicates({ contacts, groups, given, dropped, warning, changed, conflict }: Surroundings) {
  let duplicates = [...given];
  let before: { contacts: ContactDetails[]; groups: ContactGroup[] } | undefined;
  const find = (id: number, etag: string) => contacts.find((c) => c.id === id && c.etag === etag);

  function merged({ keep, keepEtag, remove, removeEtag, take }: ContactMerger): ContactDetails | undefined {
    const [mine, theirs] = [find(keep, keepEtag), find(remove, removeEtag)];
    if (!mine || !theirs) {
      return undefined;
    }
    const both = <T extends { id: string }>(a: T[], b: T[], key: (x: T) => string) => [...a, ...b.filter((x) => !a.some((y) => key(x) === key(y)))];
    const from = (field: keyof ContactMerger["take"]) => (take[field] ? theirs : mine);
    const { name, firstName, lastName, middleName, prefix, suffix } = from("name");
    return {
      ...mine, name, firstName, lastName, middleName, prefix, suffix,
      nickname: from("nickname").nickname || mine.nickname || theirs.nickname, organization: from("organization").organization || mine.organization || theirs.organization, department: from("organization").department,
      title: from("title").title || mine.title || theirs.title, birthday: from("birthday").birthday || mine.birthday || theirs.birthday, note: [mine.note, theirs.note].filter(Boolean).join("\n\n"),
      emails: both(mine.emails, theirs.emails, (e) => e.value), phones: both(mine.phones, theirs.phones, (p) => p.value), websites: both(mine.websites, theirs.websites, (w) => w.value),
      addresses: both(mine.addresses, theirs.addresses, (a) => a.street), hasPhoto: mine.hasPhoto || theirs.hasPhoto,
    };
  }

  return {
    /** The answer of a route, in a box, or undefined if it is not one of these. */
    answer(method: string, path: string, body: unknown): { body: unknown } | undefined {
      if (method === "GET" && path === "/contacts/duplicates") {
        return { body: duplicates.filter((d) => [d.contact, d.other].every((id) => contacts.some((c) => c.id === id))) };
      }
      switch (path) {
        case "/contacts/duplicates/ignore": {
          const { contact, other } = body as ContactPair;
          duplicates = duplicates.filter((d) => d.contact !== contact || d.other !== other);
          return { body: null };
        }
        case "/contacts/merge/preview": {
          const contact = merged(body as ContactMerger);
          return { body: contact ? ({ contact, dropped } satisfies MergePreview) : conflict(null) };
        }
        case "/contacts/merge": {
          const { keep, remove } = body as ContactMerger;
          const contact = merged(body as ContactMerger);
          if (!contact) {
            return { body: conflict(null) };
          }
          before = structuredClone({ contacts, groups });
          contact.etag = `${contact.etag}1`;
          contacts[contacts.findIndex((c) => c.id === keep)] = contact;
          if (!warning) {
            contacts.splice(contacts.findIndex((c) => c.id === remove), 1);
            groups.filter((g) => g.members.includes(remove)).forEach((g) => (g.members = [...g.members.filter((id) => id !== remove && id !== keep), keep]));
          }
          changed();
          return { body: { contact, ...(warning ? { warning } : { undo: "m" }) } satisfies MergedContact };
        }
        case "/contacts/merge/undo":
          contacts.splice(0, contacts.length, ...before!.contacts);
          groups.splice(0, groups.length, ...before!.groups);
          changed();
          return { body: {} satisfies UndoneMerge };
      }
      return undefined;
    },
  };
}
