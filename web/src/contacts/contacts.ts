// Sorting, filtering and showing contacts, without React.

import type { Contact, ContactDetails, ContactOrder, PostalAddress } from "../apiTypes.ts";

/** Ada Muster is found under M, a company under its name. */
const sortKey = (c: Contact, order: ContactOrder) =>
  (order === "last" ? [c.lastName, c.firstName] : [c.firstName, c.lastName]).filter(Boolean).join(" ") || c.name;

export function sortContacts(list: Contact[], order: ContactOrder, locale: string): Contact[] {
  const { compare } = new Intl.Collator(locale, { numeric: true, ignorePunctuation: true });
  return list
    .map((c) => [sortKey(c, order), c] as const)
    .sort(([a, one], [b, other]) => compare(a, b) || compare(one.name, other.name) || one.id - other.id)
    .map(([, c]) => c);
}

/**
 * Without case and accents. Upper case writes some letters as two, so both ways
 * of writing them are the same. Letters with a stroke are letters of their own, as
 * in the suggestions.
 */
export const plain = (s: string) => s.toLowerCase().toUpperCase().toLowerCase().normalize("NFD").replace(/\p{M}/gu, "");
const digits = (s: string) => s.replace(/\D/g, "");

/** A contact with what the filter compares. */
export type Searchable = { contact: Contact; text: string; phones: string[] };

export const searchable = (contact: Contact): Searchable => ({
  contact,
  text: plain(
    [contact.name, contact.firstName, contact.lastName, contact.nickname, contact.organization, ...contact.emails, ...contact.phones].join("\n"),
  ),
  phones: contact.phones.map(digits),
});

/**
 * All words have to occur. Phone numbers are compared by their digits, without
 * zeros at the start: 0170 1 finds +49 170 1.
 */
export function filterContacts(list: Searchable[], query: string): Contact[] {
  const words = plain(query).split(/\s+/).filter(Boolean);
  const number = /^[\d\s+()/.-]+$/.test(query) ? digits(query).replace(/^0+/, "") : "";
  return list
    .filter(({ text, phones }) => words.every((w) => text.includes(w)) || (number.length > 1 && phones.some((p) => p.includes(number))))
    .map(({ contact }) => contact);
}

/** What stands below the name in lists. */
export const secondLine = (c: Contact) =>
  c.organization && c.organization !== c.name ? c.organization : (c.emails.find((e) => e !== c.name) ?? c.phones.find((p) => p !== c.name));

/** One or two letters in place of a photo. */
export function initials(c: Pick<Contact, "name" | "firstName" | "lastName">): string {
  const words = c.firstName || c.lastName ? [c.firstName, c.lastName] : c.name.split(/\s+/).slice(0, 2);
  const letters = words.map((w) => /[\p{L}\p{N}]/u.exec(w)?.[0] ?? "").join("");
  return letters.toUpperCase() || "?";
}

/** Only http and https become links. */
export const websiteLink = (url: string) => (/^https?:\/\/[^\s/]/i.test(url) && URL.canParse(url) ? url : undefined);

/** A link for calling, if there is a number to call. */
export function phoneLink(phone: string): string | undefined {
  const number = phone.replace(/[^\d+*#,;]/g, "");
  return /\d/.test(number) ? `tel:${encodeURIComponent(number).replaceAll("%2B", "+")}` : undefined;
}

/** The lines of an address on a letter. */
export const addressLines = (a: Pick<PostalAddress, "street" | "city" | "region" | "code" | "country">) =>
  [a.street, [a.code, a.city].filter(Boolean).join(" "), a.region, a.country].filter(Boolean).join("\n");

/** Splits the name of a sender: "Muster, Ada" or "Ada Maria Muster". */
export function splitName(name: string): { firstName: string; lastName: string } {
  const clean = name.trim().replace(/^["']+|["']+$/g, "").trim();
  const comma = /^([^,]+),\s*([^,]+)$/.exec(clean);
  if (comma) {
    return { firstName: comma[2].trim(), lastName: comma[1].trim() };
  }
  const at = clean.lastIndexOf(" ");
  return at < 0 ? { firstName: clean, lastName: "" } : { firstName: clean.slice(0, at).trim(), lastName: clean.slice(at + 1) };
}

export const findByAddress = (list: Contact[], addr: string) =>
  list.find((c) => c.emails.some((e) => e.toLowerCase() === addr.toLowerCase()));

/** The addresses that someone can write to, as the server sees it, the preferred one first. */
export const mailAddresses = (c: Pick<ContactDetails, "emails">) => c.emails.map((e) => e.value).filter((addr) => /^[^\s<>,;]+@[^\s<>,;@]+$/.test(addr));

/** An address for the search, where a sign at the start would leave out what has it. */
export const asWord = (addr: string) => (addr.startsWith("-") ? `"${addr}"` : addr);

/** What stands below the name in the details. */
export const position = (c: ContactDetails) => [c.title, c.department, c.organization].filter(Boolean).join(", ");
