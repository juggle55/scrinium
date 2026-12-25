// What an address shows, and what has its place where. This file needs nothing of the browser.

import type { Mailbox, Role, View } from "./apiTypes.ts";

/** The parts of Scrinium. */
export type Part = "mail" | "calendar" | "contacts" | "settings";

/** The kinds of folders, in the order of the menu. */
export const views: View[] = ["inbox", "starred", "sent", "drafts", "archive", "junk", "trash"];

/** A list of messages. */
export type List =
  /** One kind of folder, of all accounts or of the one with this id. */
  | { view: View; account: number }
  | { mailbox: number }
  /** An account that has no inbox yet. */
  | { waiting: number };

export type Place = {
  part: Part;
  /** Missing for pages that show no list, such as the outbox. */
  list?: List;
  /** The address without the open message. */
  path: string;
  /** The open message. */
  message?: number;
  /** The open contact. */
  contact?: number;
};

export const viewPath = (view: View, account = 0) => (view === "inbox" && !account ? "/" : `/all/${view}${account ? `/${account}` : ""}`);
export const mailboxPath = (id: number) => `/mailbox/${id}`;

const id = (text: string | undefined) => (text ? Number(text) : undefined);
/** Pages of the mail without a list of messages, or with one of their own. */
const pages = /^\/(search|drafts|outbox|compose)(\/|$)/;

export function readPlace(address: string): Place {
  const part = /^\/(calendar|contacts|settings)(\/|$)/.exec(address)?.[1] as Part | undefined;
  if (part) {
    const contact = id(/^\/contacts\/(\d+)\/?$/.exec(address)?.[1]);
    return { part, path: `/${part}`, ...(contact && { contact }) };
  }
  const [, before, opened] = /^(.*?)(?:\/m\/(\d+))?\/?$/.exec(address)!;
  const message = id(opened);
  if (pages.test(before)) {
    return { part: "mail", path: before, message };
  }
  const mailbox = id(/^\/mailbox\/(\d+)$/.exec(before)?.[1]);
  if (mailbox) {
    return { part: "mail", list: { mailbox }, path: mailboxPath(mailbox), message };
  }
  const waiting = id(/^\/account\/(\d+)$/.exec(before)?.[1]);
  if (waiting) {
    return { part: "mail", list: { waiting }, path: before, message };
  }
  const [, name, only] = /^\/all\/(\w+)(?:\/(\d+))?$/.exec(before) ?? [];
  // Everything else shows all inboxes.
  const view = views.find((v) => v === name) ?? "inbox";
  const account = view === name ? (id(only) ?? 0) : 0;
  return { part: "mail", list: { view, account }, path: viewPath(view, account), message };
}

/** The account that is chosen in the rail, or 0 for all of them. */
export function chosenAccount(list: List | undefined, mailboxes: Mailbox[] | undefined): number {
  if (!list || "view" in list) {
    return 0;
  }
  return "waiting" in list ? list.waiting : (mailboxes?.find((m) => m.id === list.mailbox)?.accountId ?? 0);
}

/** Where an account in the rail leads: to its inbox, if it has one already. */
export function accountPath(account: number, mailboxes: Mailbox[] | undefined): string {
  const inbox = mailboxes?.find((m) => m.accountId === account && m.role === "inbox");
  return inbox ? mailboxPath(inbox.id) : `/account/${account}`;
}

/** Whether a view across accounts can show what has changed in folders with these roles. An unknown folder may have any. */
export const showsChange = (view: View, roles: (Role | undefined)[]) =>
  roles.some((role) => role === undefined || role === view || (view === "starred" && role !== "junk" && role !== "trash"));

// --- how much room there is ------------------------------------------------------

export type Screen = "phone" | "medium" | "large" | "wide" | "widest";

/** Where they begin, in rem, so that they follow the size of the text. As in index.css. */
export const breakpoints = { medium: 48, large: 64, wide: 75, widest: 100 };

/** What is open on a page and needs all of a phone. */
export type Open = "message" | "event" | "contact" | "form";

export type Layout = {
  /** The narrow bar on the left. */
  rail: boolean;
  /** The folders, calendars or address books beside it. */
  column: boolean;
  /** Whether these can be opened over the page instead. */
  drawer: boolean;
  /** List and message are next to each other. Otherwise there is one of them. */
  both: boolean;
  /** An open event is next to the calendar, and an open contact next to the list, as are their forms. Otherwise they take its place. */
  beside: boolean;
  /** Today's events are next to the open message. */
  today: boolean;
  /** The parts at the bottom. */
  bottom: boolean;
};

/** What shows where. On phones, what is open needs the bottom for itself. */
export function layoutOf(screen: Screen, part: Part, open?: Open): Layout {
  const phone = screen === "phone";
  const roomy = screen === "wide" || screen === "widest";
  // The settings have no column yet.
  const column = part !== "settings";
  return {
    rail: !phone,
    column: column && roomy,
    drawer: phone || (column && !roomy),
    both: !phone,
    beside: roomy || screen === "large",
    today: screen === "widest" && part === "mail" && open === "message",
    bottom: phone && !open,
  };
}
