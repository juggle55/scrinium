// What the form for contacts works with, without React.

import type {
  ContactChange, ContactDetails, ContactEntry, ContactEntryChange, ContactKind, NewContact, PostalAddress, PostalAddressChange,
} from "../apiTypes.ts";

/** One line of the form. The key only matters to React. */
export type EntryValue = { key: number; id: string; value: string; kind: ContactKind; label: string };
export type AddressValue = Omit<EntryValue, "value"> & Pick<PostalAddress, "street" | "city" | "region" | "code" | "country">;

export type Lists = { emails: EntryValue[]; phones: EntryValue[]; websites: EntryValue[]; addresses: AddressValue[] };

/** The form as the user sees it. */
export type Values = Record<TextField, string> &
  Lists & {
    addressBookId: number;
    /** Numbers as the user types them. The year may be empty. */
    birthDay: string;
    birthMonth: string;
    birthYear: string;
    hasPhoto: boolean;
    /** A new one, a JPEG in base64. Empty removes the one that is there, and null leaves it. */
    photo: string | null;
  };

export const textFields = [
  "firstName", "lastName", "middleName", "prefix", "suffix", "nickname", "organization", "department", "title", "note",
] as const;
export type TextField = (typeof textFields)[number];

/** The kinds to choose from. */
export const kinds = {
  emails: ["", "home", "work", "other"],
  phones: ["", "mobile", "home", "work", "main", "fax", "pager", "other"],
  websites: ["", "home", "work", "other"],
  addresses: ["", "home", "work", "other"],
} as const satisfies Record<keyof Lists, ContactKind[]>;

let lastKey = 0;
export const newEntry = (kind: ContactKind = "", value = ""): EntryValue => ({ key: ++lastKey, id: "", value, kind, label: "" });
export const newAddress = (): AddressValue => ({
  key: ++lastKey, id: "", kind: "home", label: "", street: "", city: "", region: "", code: "", country: "",
});

/** An empty form, with one line for an email address and a phone number. */
export function newValues(addressBookId: number, prefill: { firstName?: string; lastName?: string; email?: string } = {}): Values {
  return {
    ...(Object.fromEntries(textFields.map((f) => [f, ""])) as Record<TextField, string>),
    firstName: prefill.firstName ?? "",
    lastName: prefill.lastName ?? "",
    addressBookId,
    birthDay: "",
    birthMonth: "",
    birthYear: "",
    hasPhoto: false,
    photo: null,
    emails: [newEntry("", prefill.email)],
    phones: [newEntry("mobile")],
    websites: [],
    addresses: [],
  };
}

export function toValues(c: ContactDetails): Values {
  const [, year = "", month = "", day = ""] = /^(\d{4}|-)-(\d\d)-(\d\d)$/.exec(c.birthday) ?? [];
  const entries = (list: ContactEntry[]) => list.map(({ id, value, kind, label }) => ({ key: ++lastKey, id, value, kind, label }));
  return {
    ...(Object.fromEntries(textFields.map((f) => [f, c[f]])) as Record<TextField, string>),
    addressBookId: c.addressBookId,
    birthDay: day && String(Number(day)),
    birthMonth: month && String(Number(month)),
    birthYear: year === "-" ? "" : year,
    hasPhoto: c.hasPhoto,
    photo: null,
    emails: entries(c.emails),
    phones: entries(c.phones),
    websites: entries(c.websites),
    addresses: c.addresses.map(({ preferred: _, ...a }) => ({ key: ++lastKey, ...a })),
  };
}

/** 1990-12-10, --12-10 without a year, or empty. What is no date goes to the server, which explains it. */
export function toBirthday(v: Pick<Values, "birthDay" | "birthMonth" | "birthYear">): string {
  if (!v.birthDay.trim() && !v.birthMonth && !v.birthYear.trim()) {
    return "";
  }
  const two = (s: string) => s.trim().padStart(2, "0");
  return `${v.birthYear.trim() || "-"}-${two(v.birthMonth)}-${two(v.birthDay)}`;
}

const addressFields = ["street", "city", "region", "code", "country"] as const;

/** What differs between two lists. Lines that nobody has filled in do not count. */
function listChanges<T extends EntryValue | AddressValue>(before: T[], now: T[], content: (entry: T) => string[]): (Omit<T, "key"> & { remove: boolean })[] {
  const isEmpty = (e: T) => content(e).every((s) => !s.trim());
  const same = (a: T, b: T) => a.kind === b.kind && a.label === b.label && content(a).join("\n").trim() === content(b).join("\n").trim();
  const strip = ({ key: _, ...e }: T, remove: boolean) => ({ ...e, remove }) as Omit<T, "key"> & { remove: boolean };
  const left = new Map(now.filter((e) => e.id).map((e) => [e.id, e]));
  return [
    ...before.flatMap((old) => {
      const entry = old.id ? left.get(old.id) : undefined;
      if (!old.id || (entry && same(old, entry))) {
        return [];
      }
      return [strip(entry ?? old, !entry || isEmpty(entry))];
    }),
    ...now.filter((e) => !e.id && !isEmpty(e)).map((e) => strip(e, false)),
  ];
}

const entryContent = (e: EntryValue) => [e.value];
const addressContent = (a: AddressValue) => addressFields.map((f) => a[f]);

/** Only what differs, so that everything else of the contact stays as it is. */
export function changes(before: Values, now: Values): Partial<ContactChange> {
  const out: Partial<ContactChange> = {};
  for (const field of textFields) {
    if (before[field].trim() !== now[field].trim()) {
      out[field] = now[field];
    }
  }
  if (toBirthday(before) !== toBirthday(now)) {
    out.birthday = toBirthday(now);
  }
  if (before.photo !== now.photo) {
    out.photo = now.photo;
  }
  if (before.addressBookId !== now.addressBookId) {
    out.addressBookId = now.addressBookId;
  }
  for (const list of ["emails", "phones", "websites"] as const) {
    const changed: ContactEntryChange[] = listChanges(before[list], now[list], entryContent);
    if (changed.length > 0) {
      out[list] = changed;
    }
  }
  const addresses: PostalAddressChange[] = listChanges(before.addresses, now.addresses, addressContent);
  if (addresses.length > 0) {
    out.addresses = addresses;
  }
  return out;
}

/** Everything, for a new contact. */
export function toNewContact(v: Values): Partial<NewContact> {
  const fresh = <T extends { id: string }>(list: T[]) => list.map((e) => ({ ...e, id: "" }));
  const all = { ...v, emails: fresh(v.emails), phones: fresh(v.phones), websites: fresh(v.websites), addresses: fresh(v.addresses) };
  return { ...changes({ ...newValues(v.addressBookId), emails: [], phones: [] }, all), addressBookId: v.addressBookId };
}

export const isDirty = (before: Values, now: Values) => Object.keys(changes(before, now)).length > 0;

/** An entry list as the conflict view shows it after the user's changes. */
export function applied<T extends EntryValue | AddressValue>(there: T[], before: T[], now: T[]): T[] {
  const kept = new Map(now.filter((e) => e.id).map((e) => [e.id, e]));
  const known = new Map(before.filter((e) => e.id).map((e) => [e.id, e]));
  const existing = new Set(there.map((e) => e.id));
  const differs = (a: T, b: T) => JSON.stringify({ ...a, key: 0 }) !== JSON.stringify({ ...b, key: 0 });
  return [
    ...there.flatMap((e) => (known.has(e.id) ? (kept.has(e.id) ? [kept.get(e.id)!] : []) : [e])),
    // Changed here, but gone there: it is added again.
    ...now.filter((e) => !e.id || (!existing.has(e.id) && known.has(e.id) && differs(known.get(e.id)!, e))),
  ];
}
