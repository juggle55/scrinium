// What happens when something is dropped, or why nothing does. This file needs nothing of the browser.

import { canPutAway, obstacle } from "./accounts.ts";
import type { Account, AddressBook, Contact, ContactGroup, Mailbox, Message, Tag, View } from "./apiTypes.ts";
import { canChange } from "./contacts/groups.ts";

export type DraggedMessage = Pick<Message, "id" | "mailboxId" | "accountId" | "seen" | "seenOnServer" | "flagged" | "keywords">;
export type DraggedContact = Pick<Contact, "id" | "addressBookId" | "name">;
export type Dragged = { messages: DraggedMessage[] } | { contact: DraggedContact };

export type DropTarget =
  | { mailbox: number }
  /** A kind of folder of all accounts together. */
  | { view: View }
  /** What is put away, of all accounts. */
  | { later: true }
  | { tag: Tag }
  | { addressBook: number }
  | { group: ContactGroup };

/** What the browser knows of where things are. */
export type World = { accounts?: Account[]; mailboxes?: Mailbox[]; addressBooks?: AddressBook[] };

/** Messages, and the folder that they go to. */
export type Move = { mailboxId: number; messages: DraggedMessage[] };

/** Those that are there already are left out. */
export type Outcome =
  | { does: "move"; moves: Move[] }
  | { does: "archive" | "junk" | "trash" | "flag" | "putAway"; messages: DraggedMessage[] }
  | { does: "tag"; messages: DraggedMessage[]; tag: Tag }
  | { does: "changeBook"; contact: DraggedContact; from: AddressBook; to: AddressBook }
  | { does: "addMember"; contact: DraggedContact; group: ContactGroup }
  | { does: "nothing"; because: Reason };

export type Reason =
  /** Everything is there already. */
  | "there"
  | "otherAccount"
  /** The messages are of several accounts, and the folder is of one. */
  | "severalAccounts"
  /** Nothing may change where it is, or where it would go. */
  | "readOnly"
  /** An account has no such folder, or none that the user sees. */
  | "noFolder"
  /** It never takes this. */
  | "never";

const nothing = (because: Reason): Outcome => ({ does: "nothing", because });

export function outcomeOf(what: Dragged, target: DropTarget, world: World): Outcome {
  if ("contact" in what) {
    return "addressBook" in target ? intoBook(what.contact, target.addressBook, world) : "group" in target ? intoGroup(what.contact, target.group, world) : nothing("never");
  }
  const { messages } = what;
  if (messages.length === 0 || "addressBook" in target || "group" in target) {
    return nothing("never");
  }
  // As for the buttons: it is enough if some of them can change. The server says what happened to the others.
  if (obstacle(messages, world.accounts, false, world.mailboxes)) {
    return nothing("readOnly");
  }
  if ("tag" in target) {
    const rest = messages.filter((m) => !m.keywords?.includes(target.tag.keyword));
    return rest.length > 0 ? { does: "tag", messages: rest, tag: target.tag } : nothing("there");
  }
  return "mailbox" in target ? intoFolder(messages, target.mailbox, world) : "later" in target ? intoLater(messages, world) : intoView(messages, target.view, world);
}

const roleOf = (m: DraggedMessage, { mailboxes }: World) => mailboxes?.find((b) => b.id === m.mailboxId)?.role;

function intoFolder(messages: DraggedMessage[], id: number, world: World): Outcome {
  const box = world.mailboxes?.find((b) => b.id === id);
  if (!box) {
    return nothing("noFolder");
  }
  if (messages.some((m) => m.accountId !== box.accountId)) {
    return nothing(messages.some((m) => m.accountId !== messages[0].accountId) ? "severalAccounts" : "otherAccount");
  }
  if (box.onlyRead) {
    return nothing("readOnly");
  }
  const rest = messages.filter((m) => m.mailboxId !== id);
  if (rest.length === 0) {
    return nothing("there");
  }
  switch (box.role) {
    case "trash":
    case "junk":
      return { does: box.role, messages: rest };
    case "later":
      return intoLater(messages, world);
    default:
      return { does: "move", moves: [{ mailboxId: id, messages: rest }] };
  }
}

/** Without a time, nothing would ever come back from there, so it asks for one. */
function intoLater(messages: DraggedMessage[], world: World): Outcome {
  const rest = messages.filter((m) => roleOf(m, world) !== "later");
  if (rest.length === 0) {
    return nothing("there");
  }
  return canPutAway(rest, world.accounts, world.mailboxes) ? { does: "putAway", messages: rest } : nothing("never");
}

/** Each message goes to the folder of its own account. */
function intoView(messages: DraggedMessage[], view: View, world: World): Outcome {
  if (view === "starred") {
    const rest = messages.filter((m) => !m.flagged);
    return rest.length > 0 ? { does: "flag", messages: rest } : nothing("there");
  }
  if (view !== "inbox" && view !== "archive") {
    return nothing("never");
  }
  const rest = messages.filter((m) => roleOf(m, world) !== view);
  if (rest.length === 0) {
    return nothing("there");
  }
  if (view === "archive") {
    return { does: "archive", messages: rest }; // asks for the folder if there is none
  }
  const moves = new Map<number, Move>();
  for (const m of rest) {
    const inbox = world.mailboxes?.find((b) => b.accountId === m.accountId && b.role === "inbox");
    if (!inbox) {
      return nothing("noFolder"); // someone shares a single folder
    }
    const move = moves.get(inbox.id) ?? { mailboxId: inbox.id, messages: [] };
    move.messages.push(m);
    moves.set(inbox.id, move);
  }
  return { does: "move", moves: [...moves.values()] };
}

function intoBook(contact: DraggedContact, id: number, { addressBooks }: World): Outcome {
  const from = addressBooks?.find((b) => b.id === contact.addressBookId);
  const to = addressBooks?.find((b) => b.id === id);
  if (!from || !to) {
    return nothing("noFolder");
  }
  if (from.id === to.id) {
    return nothing("there");
  }
  if (from.accountId !== to.accountId || from.owner?.name !== to.owner?.name) {
    return nothing("otherAccount");
  }
  return from.readOnly || to.readOnly ? nothing("readOnly") : { does: "changeBook", contact, from, to };
}

function intoGroup(contact: DraggedContact, group: ContactGroup, { addressBooks = [] }: World): Outcome {
  if (group.members.includes(contact.id)) {
    return nothing("there");
  }
  if (canChange(group, contact, addressBooks)) {
    return { does: "addMember", contact, group };
  }
  const book = addressBooks.find((b) => b.id === (group.id ? group.addressBookId : contact.addressBookId));
  return nothing(book?.readOnly ? "readOnly" : "otherAccount");
}
