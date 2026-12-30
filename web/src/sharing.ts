import { buttonOf } from "./accounts.ts";
import { initials } from "./contacts/contacts.ts";
import type { Origin } from "./shared.ts";
import type { CollectionOwner, ReceivedShare, ShareKind, ShareLogEntry } from "./api";
import { t } from "./i18n/index.ts";

/** Something of the user that others can get. */
export type ShareTarget = { kind: ShareKind; id: number; name: string };

/** Servers call the inbox "INBOX", in every language. */
export const nameOf = (name: string) => (name.toUpperCase() === "INBOX" ? t.folders.inbox : name);

/** What the small button of an account shows in a list, or that of whoever shares the message. */
export const markOf = ({ name, color, icon, picture, shared }: Origin) =>
  shared ? { name: shareLabel(shared), initials: initials({ name: shared.owner, firstName: "", lastName: "" }), symbol: icon, picture, color } : { name, ...buttonOf({ name, color, icon }), picture };

/** What is shared, and by whom: "Inbox, shared by anna". */
export const shareLabel = (s: ReceivedShare) => t.received.label({ name: nameOf(s.name), owner: s.owner });

/** The name of a calendar or an address book, and whose it is if someone else shares it. */
export const collectionLabel = ({ name, owner }: { name: string; owner?: CollectionOwner }) => (owner ? t.received.label({ name, owner: owner.name }) : name);

/** A line of the log, without its time. */
export function describeEntry(kind: ShareKind, { who, action, count, name }: ShareLogEntry): string {
  const what = (kind === "calendar" ? t.sharing.events : kind === "addressbook" ? t.sharing.contacts : t.sharing.messages)({ n: count });
  const line = { who, what, action: t.sharing.actions[action] };
  return kind === "account" ? t.sharing.entryIn({ ...line, folder: nameOf(name) }) : t.sharing.entry(line);
}
