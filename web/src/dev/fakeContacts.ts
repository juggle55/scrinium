// The part of the made-up API that has contacts, see fakeApi.ts.

import type {
  DAVAccountStatus, AddressBook, AddressBooks, Contact, ContactChange, ContactDetails, ContactEntry, ContactKind, ContactMessage, ContactRefusal, ContactRemoval, FoundContacts, PostalAddress,
  RemovedContact, SavedContact, SearchRequest,
} from "../apiTypes.ts";
import { more, refused } from "./fakeData.ts";

type Surroundings = {
  long: boolean;
  /** Those with a photo. */
  photos: number[];
  /** So many more. */
  many: number;
  readOnlyBooks: number[];
  /** There is an account with contacts. Otherwise, there is only what others share. */
  login: boolean;
  /** The second one belongs to another account of the user, 91 instead of 90. */
  ownServer: boolean;
  statuses: () => DAVAccountStatus[];
  /** The address books that others share. */
  received: () => AddressBook[];
  /** The latest messages from a contact and to them, as the server finds them. */
  messagesWith: (c: ContactDetails) => ContactMessage[];
  changed: () => void;
};

export function fakeContacts({ long, photos, many, readOnlyBooks, login, ownServer, statuses, received, messagesWith, changed }: Surroundings) {
  const word = long ? more.word : "";
  let lastEntry = 0;
  const entries = (list: [ContactKind, string][]): ContactEntry[] => list.map(([kind, value]) => ({ id: `e${++lastEntry}`, kind, label: "", value, preferred: false }));
  const nameOf = (c: Pick<ContactDetails, "firstName" | "lastName" | "organization">) => [c.firstName, c.lastName].filter(Boolean).join(" ") || c.organization;
  const contacts: ContactDetails[] = more.contacts.map(({ emails, phones, book = 1, street = "", code = "", city = "", country = "", website, ...c }, i) => {
    const wordy = long && i === 0;
    const fields = { firstName: "", lastName: "", middleName: "", prefix: "", suffix: "", nickname: "", organization: "", department: "", title: "", birthday: "", note: "", ...c, ...(wordy && { lastName: `${c.lastName} ${word}`, organization: word, note: word }) };
    return {
      ...fields, id: i + 1, addressBookId: book, etag: "1", hasPhoto: photos.includes(i + 1), name: nameOf(fields),
      emails: entries(wordy ? [["home", `anna.${word.toLowerCase()}@example.org`], ...emails] : emails), phones: entries(phones), websites: entries(website ? [["", website + (wordy ? `/${word}` : "")]] : []),
      addresses: street ? [{ id: `e${++lastEntry}`, kind: "home", label: "", street: wordy ? `${word} 4` : street, code, city, region: "", country, preferred: false }] : [],
    };
  });
  for (let i = 0; i < many; i++) {
    const { from } = more.newsletter;
    contacts.push({ ...contacts[9], id: 100 + i, addressBookId: 1, firstName: String(i + 1).padStart(4, "0"), lastName: from, name: `${from} ${String(i + 1).padStart(4, "0")}` });
  }
  /** As in the list, with less. */
  const listed = ({ emails, phones, id, addressBookId, name, firstName, lastName, nickname, organization, hasPhoto }: ContactDetails): Contact => ({
    id, addressBookId, name, firstName, lastName, nickname, organization, hasPhoto, emails: emails.map((e) => e.value), phones: phones.map((e) => e.value),
  });
  const addressBooks = more.addressBooks.map((name, i) => ({ id: i + 1, accountId: ownServer && i === 1 ? 91 : 90, name: long && i === 0 ? `${name} ${word}` : name, readOnly: readOnlyBooks.includes(i + 1), serverReadOnly: false, hidden: false, contacts: 0, unreadable: 0 }));
  let removedContact: ContactDetails | undefined;
  /** Takes over what the form has sent. */
  function changeContact(c: ContactDetails, change: Partial<ContactChange>): SavedContact {
    const { emails = [], phones = [], websites = [], addresses = [], addressBookId, etag: _, photo, ...rest } = change;
    Object.assign(c, rest, photo !== undefined && { hasPhoto: photo !== "" }, addressBookId && { addressBookId });
    const merge = <T extends { id: string }>(list: T[], changes: (Partial<T> & { id: string; remove: boolean })[]) => [
      ...list.flatMap((e) => {
        const now = changes.find((x) => x.id === e.id);
        return now?.remove ? [] : [{ ...e, ...now }];
      }),
      ...changes.filter((x) => !x.id).map((x) => ({ ...x, id: `e${++lastEntry}` }) as unknown as T),
    ];
    c.emails = merge<ContactEntry>(c.emails, emails);
    c.phones = merge<ContactEntry>(c.phones, phones);
    c.websites = merge<ContactEntry>(c.websites, websites);
    c.addresses = merge<PostalAddress>(c.addresses, addresses);
    c.name = nameOf(c);
    c.etag = String(Number(c.etag) + 1);
    changed();
    return { contact: c };
  }
  /** What the server says if a contact is not as it was when the form was opened. */
  const conflict = (current: ContactDetails | null) => refused(409, { error: [{ code: "contactConflict", text: "Someone else has changed it." }], reason: current ? "changed" : "deleted", current } satisfies ContactRefusal);
  const visible = (c: ContactDetails) => (c.addressBookId < 80 ? login : received().some((b) => b.id === c.addressBookId && !b.hidden));
  /** The answer of a route, or undefined if there is none. */
  function answer(method: string, path: string, query: URLSearchParams, body: unknown): unknown {
    const id = Number(/^\/[\w-]+\/(\d+)/.exec(path)?.[1]);
    switch (`${method} ${path.replace(/\/\d+(?=\/|$)/g, "/#")}`) {
      case "GET /addresses": return contacts.filter((c) => c.name.toLowerCase().includes(query.get("q")!.toLowerCase())).flatMap((c) => c.emails.map((e) => ({ name: c.name, addr: e.value })));
      case "POST /search/contacts": return { contacts: contacts.filter((c) => c.name.toLowerCase().includes((body as SearchRequest).query.toLowerCase())).map(listed), more: false, skipped: false } satisfies FoundContacts;
      case "GET /address-books": return { addressBooks: [...(login ? addressBooks : []), ...received()].map((b) => ({ ...b, contacts: contacts.filter((c) => c.addressBookId === b.id).length })), statuses: statuses() } satisfies AddressBooks;
      case "PATCH /address-books/#": Object.assign(addressBooks.find((b) => b.id === Number(path.split("/").at(-1)))!, body); return null;
      case "GET /contacts": return contacts.filter((c) => visible(c)).map(listed);
      case "POST /contacts": {
        const c: ContactDetails = { ...contacts[9], id: 1000 + contacts.length, etag: "0", firstName: "", lastName: "", emails: [], phones: [] };
        contacts.push(c);
        return changeContact(c, body as ContactChange);
      }
      case "GET /contacts/#": return contacts.find((c) => c.id === id);
      case "GET /contacts/#/messages": return contacts.some((c) => c.id === id) ? messagesWith(contacts.find((c) => c.id === id)!) : undefined;
      case "PUT /contacts/#": {
        const c = contacts.find((x) => x.id === id);
        const change = body as ContactChange;
        if (!c || change.etag !== c.etag) {
          return conflict(c ?? null);
        }
        if (change.addressBookId && change.addressBookId !== c.addressBookId) {
          c.id += 500; // there it is another one
        }
        return changeContact(c, change);
      }
      case "DELETE /contacts/#": {
        const at = contacts.findIndex((c) => c.id === id);
        if (at < 0 || (body as ContactRemoval).etag !== contacts[at].etag) {
          return conflict(contacts[at] ?? null);
        }
        [removedContact] = contacts.splice(at, 1);
        changed();
        return { undo: "1" } satisfies RemovedContact;
      }
      case "POST /contacts/undo":
        contacts.push(removedContact!);
        return changeContact(removedContact!, {});
    }
    return undefined;
  }
  return { contacts, addressBooks, entries, conflict, answer };
}
