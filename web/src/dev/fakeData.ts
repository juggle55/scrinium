// The made-up data, and what all parts of the made-up API need. See fakeApi.ts.

import { readFileSync } from "node:fs";
import type { ContactDetails, ContactKind, Message, ServerText } from "../apiTypes.ts";
import type { MadeUpTask } from "./fakeTasks.ts";

const read = (path: string): unknown => JSON.parse(readFileSync(new URL(path, import.meta.url), "utf8"));
export const sample = read("./sample.json") as {
  accounts: { name: string; address: string; color: number }[];
  messages: { from: string; subject: string; preview: string; account: number; unread?: boolean; starred?: boolean; attachment?: boolean }[];
  folders: Record<string, string>;
  body: string[];
  address: string;
  file: string;
};

export const more = read("./madeUp.json") as {
  word: string;
  me: string;
  newsletter: { from: string; subject: string; snippet: string };
  ownFolders: string[];
  more: { account: number; folder: string; days: number; fromName: string; subject: string; snippet: string; seen?: boolean; flagged?: boolean; hasAttachments?: boolean; together?: boolean; to?: string[] }[];
  to: [string, string][];
  cc: [string, string][];
  greeting: string;
  html: string;
  htmlLine: string;
  quoted: string;
  contacts: (Partial<Pick<ContactDetails, "firstName" | "lastName" | "nickname" | "organization" | "title" | "birthday" | "note">> & {
    emails: [ContactKind, string][];
    phones: [ContactKind, string][];
    /** Its address book, the first one unless it says otherwise. */
    book?: number;
    street?: string; code?: string; city?: string; country?: string; website?: string;
  })[];
  calendars: string[];
  taskLists: string[];
  sharedTaskList: string;
  tasks: MadeUpTask[];
  addressBooks: string[];
  events: {
    eventId: number; calendarId: number; start: string; end: string; title: string; location?: string; description?: string; cancelled?: boolean;
    /** How many weeks it repeats, before and after. */
    weeks?: number;
    /** In seconds before the start. */
    reminders?: number[]; organizer?: [string, string]; attendees?: [string, string, string][]; mine?: string;
  }[];
  waiting: { to: string; subject: string };
  signature: string;
  moreAddresses: string[];
  passkeys: string[];
};

/** An answer that is an error. */
export class Refused {
  readonly status: number;
  readonly body: unknown;
  constructor(status: number, body: unknown) {
    this.status = status;
    this.body = body;
  }
}
export const refused = (status: number, body: unknown) => new Refused(status, body);

/** An answer that says "null". Without an answer, there is a status for it. */
export const asNull = Symbol();

/** The day of the pictures in docs/ui. The browser gets the same clock, see the tests. */
export const now = Date.parse("2026-12-24T09:00:00+01:00");
export const hour = 3_600_000;
export const day = 24 * hour;

export type Stored = Message & { html?: string; to?: string[] };

/** An error as the server says it. */
export const text = (code: ServerText[number]["code"], text: string) => [{ code, text }] as ServerText;
