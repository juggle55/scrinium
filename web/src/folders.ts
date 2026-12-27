import type { Mailbox } from "./api";
import { t } from "./i18n/index.ts";

const order = ["inbox", "drafts", "sent", "later", "archive", "junk", "trash"];

export type Folder = { mailbox: Mailbox; label: string; depth: number };

/** Folders with a role first, then the others as a tree. */
export function sortFolders(mailboxes: Mailbox[]): Folder[] {
  const known = mailboxes
    .filter((m) => m.role)
    .sort((a, b) => order.indexOf(a.role) - order.indexOf(b.role))
    .map((mailbox) => ({ mailbox, label: folderLabel(mailbox), depth: 0 }));
  const others = mailboxes
    .filter((m) => !m.role)
    .map((mailbox) => ({ mailbox, path: folderPath(mailbox) }))
    .sort((a, b) => a.path.join("\0").localeCompare(b.path.join("\0")))
    .map(({ mailbox, path }) => ({ mailbox, label: path[path.length - 1], depth: path.length - 1 }));
  return [...known, ...others];
}

/** What Scrinium calls the folder for later when it creates it. */
const laterName = "Later";

export function folderLabel(m: Mailbox): string {
  // The only one with a purpose that can be renamed.
  const renamed = m.role === "later" && leafName(m) !== laterName;
  return m.role && !renamed ? t.folders[m.role] : folderPath(m).join(" / ");
}

/** The name of a folder without those around it. */
export const leafName = (m: Mailbox) => folderPath(m).at(-1)!;

/** The id of what a folder is inside of, 0 for the top, or undefined if the server only has a name there, and no folder. */
export function parentOf(m: Mailbox, mailboxes: Mailbox[]): number | undefined {
  if (folderPath(m).length === 1) {
    return 0;
  }
  const around = m.name.slice(0, m.name.lastIndexOf(m.delimiter));
  return mailboxes.find((b) => b.accountId === m.accountId && b.name === around)?.id;
}

/** What a folder can be inside of: not itself, nor the trash and others that are emptied or that programs fill. */
export function possibleParents(mailboxes: Mailbox[], folder?: Mailbox): Folder[] {
  const now = folder && parentOf(folder, mailboxes);
  const within = (b: Mailbox) => !!folder && (b.id === folder.id || b.name.startsWith(folder.name + folder.delimiter));
  return sortFolders(mailboxes.filter((b) => b.delimiter && !within(b) && (!b.role || b.role === "archive" || b.id === now)));
}

/** Many servers put every folder below the inbox, which says nothing. */
function folderPath(m: Mailbox): string[] {
  const path = m.delimiter ? m.name.split(m.delimiter) : [m.name];
  return path.length > 1 && path[0].toUpperCase() === "INBOX" ? path.slice(1) : path;
}
