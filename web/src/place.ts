// What an address shows, and what has its place where. This file needs nothing of the browser.

import type { Mailbox, Role, View } from "./apiTypes.ts";
import { readTasks, viewPath as taskViewPath } from "./tasks/tasks.ts";
import { areaPath, areas, type Area, type AreaId } from "./settings/areas.ts";

/** The parts of Scrinium. */
export type Part = "mail" | "calendar" | "tasks" | "contacts" | "settings";

/** The kinds of folders that a page can show of all accounts together. */
export const views: View[] = ["inbox", "starred", "drafts", "sent", "archive", "junk", "trash"];
/** Those in the column, in this order. Junk and trash are in the folders of each account. */
export const together: View[] = ["inbox", "starred", "drafts", "sent", "archive"];

/** A list of messages. */
export type List =
  /** One kind of folder, of all accounts or of the one with this id. */
  | { view: View; account: number }
  | { mailbox: number }
  /** What has a tag, in all accounts. */
  | { tag: number }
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
  /** Contacts that look the same are open. */
  duplicates?: true;
  /** The open task. */
  task?: number;
  /** The open area of the settings. */
  area?: AreaId;
  /** The account that is open there, or a new one. 0 is one that cannot exist. */
  account?: number | "new";
  /** The same for the user that is open there. */
  user?: number | "new";
  /** What is open of the account instead of its form: its addresses, or its rules. */
  detail?: "senders" | "rules";
  /** The draft that is being written, in the place of what is open otherwise. */
  draft?: number;
};

export const viewPath = (view: View, account = 0) => (view === "inbox" && !account ? "/" : `/all/${view}${account ? `/${account}` : ""}`);
export const tagPath = (id: number) => `/tag/${id}`;
export const mailboxPath = (id: number) => `/mailbox/${id}`;

const id = (text: string | undefined) => (text ? Number(text) : undefined);
/** Pages of the mail without a list of messages, or with one of their own. */
const pages = /^\/(search|drafts|outbox|later)(\/|$)/;

const written = /\/compose\/(\d+)\/?$/;
/** The address of the page that a form for writing is on: "/mailbox/5" for "/mailbox/5/compose/7". */
export const besideForm = (address: string) => address.replace(written, "") || "/";
/** The address for writing a draft on a page. An open message makes room for it. */
export const draftPath = (address: string, draft: number) => `${besideForm(address).replace(/\/m\/\d+\/?$/, "").replace(/\/$/, "")}/compose/${draft}`;

/** The areas are those that the user sees. */
export function readPlace(address: string, seen = areas): Place {
  const draft = id(written.exec(address)?.[1]);
  return draft ? { ...readPage(besideForm(address), seen), draft } : readPage(address, seen);
}

function readPage(address: string, seen: Area[]): Place {
  const part = /^\/(calendar|tasks|contacts|settings)(\/|$)/.exec(address)?.[1] as Part | undefined;
  if (part === "settings") {
    const [, name, one, detail] = /^\/settings\/([\w-]+)(?:\/([\w-]+)(?:\/(senders|rules))?)?\/?$/.exec(address) ?? [];
    const area = seen.find((a) => a.id === name)?.id;
    const whom = one === "new" ? one : Number(one) || 0;
    return {
      part,
      path: area ? areaPath(area) : "/settings",
      ...(area && { area }),
      ...(area === "users" && one && !detail && { user: whom }),
      ...(area === "accounts" && one && { account: whom, ...(detail && { detail: detail as Place["detail"] }) }),
    };
  }
  if (part === "tasks") {
    const { view, task } = readTasks(address);
    return { part, path: taskViewPath(view), ...(task && { task }) };
  }
  if (part) {
    const contact = id(/^\/contacts\/(\d+)\/?$/.exec(address)?.[1]);
    return { part, path: `/${part}`, ...(contact && { contact }), ...(/^\/contacts\/duplicates\/?$/.test(address) && { duplicates: true }) };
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
  const tag = id(/^\/tag\/(\d+)$/.exec(before)?.[1]);
  if (tag) {
    return { part: "mail", list: { tag }, path: tagPath(tag), message };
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

/** The account whose folder is open, or 0 for all of them. */
export function chosenAccount(list: List | undefined, mailboxes: Mailbox[] | undefined): number {
  if (!list || "view" in list || "tag" in list) {
    return 0;
  }
  return "waiting" in list ? list.waiting : (mailboxes?.find((m) => m.id === list.mailbox)?.accountId ?? 0);
}

/** Where an account in the column leads: to its inbox, if it has one already. */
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
export type Open = "message" | "event" | "task" | "contact" | "form" | "area";

export type Layout = {
  /** The narrow bar on the left. */
  rail: boolean;
  /** The folders, calendars, address books or areas of the settings beside it. */
  column: boolean;
  /** Whether these can be opened over the page instead. */
  drawer: boolean;
  /** List and message are next to each other. Otherwise there is one of them. */
  both: boolean;
  /** An open event is next to the calendar, and an open contact next to the list, as are their forms. Otherwise they take its place. */
  beside: boolean;
  /** Today's events are next to the open message, or to the one that is being written. */
  today: boolean;
  /** The parts at the bottom. */
  bottom: boolean;
};

/** What shows where. On phones, what is open needs the bottom for itself. */
export function layoutOf(screen: Screen, part: Part, open?: Open): Layout {
  const phone = screen === "phone";
  const roomy = screen === "wide" || screen === "widest";
  // The areas of the settings are few, and there is nothing beside the open one.
  const areas = part === "settings";
  return {
    rail: !phone,
    column: roomy || (areas && !phone),
    drawer: phone || (!areas && !roomy),
    both: !phone,
    beside: roomy || screen === "large",
    today: screen === "widest" && part === "mail" && (open === "message" || open === "form"),
    bottom: phone && !open,
  };
}

/** The list of messages or contacts has at least so much, in rem. */
export const leastList = 18;
/** What is next to it needs this for its buttons, which are further apart where there is a lot of room. */
export const besideList = (screen: Screen) => (screen === "wide" || screen === "widest" ? 28 : 25.5);

/** How wide a list can be next to what is open, and is if this is wanted. room is for both of them. The list never disappears. */
export function listWidth(screen: Screen, room: number, wanted: number): { most: number; now: number } {
  const most = Math.max(leastList, room - besideList(screen));
  return { most, now: Math.min(most, Math.max(leastList, wanted)) };
}
