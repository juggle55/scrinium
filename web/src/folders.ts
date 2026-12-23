import type { Mailbox } from "./api";

const roles: Record<string, string> = {
  inbox: "Inbox",
  drafts: "Drafts",
  sent: "Sent",
  archive: "Archive",
  junk: "Junk",
  trash: "Trash",
};
const order = Object.keys(roles);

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

export function folderLabel(m: Mailbox): string {
  return roles[m.role] ?? folderPath(m).join(" / ");
}

/** Many servers put every folder below the inbox, which says nothing. */
function folderPath(m: Mailbox): string[] {
  const path = m.delimiter ? m.name.split(m.delimiter) : [m.name];
  return path.length > 1 && path[0].toUpperCase() === "INBOX" ? path.slice(1) : path;
}
