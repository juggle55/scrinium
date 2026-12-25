import type { ReceivedShare, ShareKind, ShareLogEntry } from "./api";
import { t } from "./i18n";

/** Something of the user that others can get. */
export type ShareTarget = { kind: ShareKind; id: number; name: string };

/** Servers call the inbox "INBOX", in every language. */
export const nameOf = (name: string) => (name.toUpperCase() === "INBOX" ? t.folders.inbox : name);

/** What is shared, and by whom: "Inbox, shared by anna". */
export const shareLabel = (s: ReceivedShare) => t.received.label({ name: nameOf(s.name), owner: s.owner });

/** A line of the log, without its time. */
export function describeEntry(kind: ShareKind, { who, action, count, name }: ShareLogEntry): string {
  const what = (kind === "calendar" ? t.sharing.events : kind === "addressbook" ? t.sharing.contacts : t.sharing.messages)({ n: count });
  const line = { who, what, action: t.sharing.actions[action] };
  return kind === "account" ? t.sharing.entryIn({ ...line, folder: nameOf(name) }) : t.sharing.entry(line);
}
