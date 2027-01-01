// Keeps what the user has written until the server has it, whatever happens to the page
// that it was written on. This file needs nothing of the browser.

import { createStore } from "./store.ts";

export type Status = {
  state:
    | "saved"
    /** Not stored yet, and will be in a moment. */
    | "changed"
    /** The server could not be reached. It is tried again. */
    | "failed"
    /** The server does not want it as it is. The next change is tried again. */
    | "refused"
    /** There is nothing left to change: it was sent or deleted elsewhere. */
    | "gone";
  /** What the server or the browser has said. */
  reason?: string;
};

/** What outlives a reload of the page. */
export type Shelf<Text> = { user: string; texts: [id: number, text: Text][] };

type Options<Text> = {
  put: (id: number, text: Text) => Promise<unknown>;
  /** Tells the server that nobody writes there any more. */
  close: (id: number) => Promise<unknown>;
  /** What an error of put means. */
  judge: (err: unknown) => "failed" | "refused" | "gone";
  /** Who is logged in. Only they get back what is theirs. */
  user: () => string | undefined;
  /** How long to wait after a change, in ms. */
  delay: () => number;
  readShelf: () => Shelf<Text> | undefined;
  writeShelf: (shelf: Shelf<Text> | undefined) => void;
  /** After something has changed on the server. */
  onStored?: () => void;
};

const saved: Status = { state: "saved" };

export function createStoring<Text extends object>({ put, close, judge, user, delay, readShelf, writeShelf, onStored }: Options<Text>) {
  const unsaved = new Map<number, { text: Text; user: string }>();
  const statuses = createStore<ReadonlyMap<number, Status>>(new Map());
  const timers = new Map<number, ReturnType<typeof setTimeout>>();
  const closing = new Set<number>();
  /** Those that are to be tried at once, whatever becomes of a request that is still on its way. */
  const soon = new Set<number>();
  let running: Promise<unknown> = Promise.resolve();
  let shelved = false;

  const statusOf = (id: number) => statuses.get().get(id) ?? saved;
  function say(id: number, status: Status) {
    const next = new Map(statuses.get());
    if (status.state === "saved") {
      next.delete(id);
    } else {
      next.set(id, status);
    }
    statuses.set(next);
  }
  const own = (id: number) => {
    const entry = unsaved.get(id);
    return entry && entry.user === user() ? entry : undefined;
  };
  function drop(id: number) {
    clearTimeout(timers.get(id));
    timers.delete(id);
    soon.delete(id);
    unsaved.delete(id);
    if (shelved) {
      shelve();
    }
  }
  function plan(id: number, wait: number) {
    clearTimeout(timers.get(id));
    timers.set(id, setTimeout(() => void store(id).catch(() => {}), wait));
  }

  /** Stores one text, one request at a time. With all, also what is written meanwhile. */
  function store(id: number, all = false): Promise<void> {
    clearTimeout(timers.get(id));
    soon.delete(id);
    const next = running.then(async () => {
      for (let entry = own(id); entry; entry = all ? own(id) : undefined) {
        try {
          await put(id, entry.text);
        } catch (err) {
          if (unsaved.has(id)) {
            const state = judge(err);
            say(id, { state, reason: err instanceof Error ? err.message : undefined });
            if (state === "failed") {
              shelve();
              plan(id, soon.has(id) ? 0 : 2 * delay());
            }
          }
          throw err;
        }
        if (unsaved.get(id) === entry) {
          drop(id);
          say(id, saved);
        } else if (unsaved.has(id)) {
          say(id, { state: "changed" }); // it was reached, and there is more
        }
        onStored?.();
      }
      if (!unsaved.has(id) && closing.delete(id)) {
        await close(id).catch(() => {}); // the server does it by itself a little later
        onStored?.();
      }
    });
    running = next.catch(() => {});
    return next;
  }

  /** Keeps everything over a reload. Nothing of someone who is logged out stays on the device. */
  function shelve() {
    const name = user();
    const texts = name === undefined ? [] : [...unsaved].filter(([, e]) => e.user === name).map(([id, e]): [number, Text] => [id, e.text]);
    shelved = texts.length > 0;
    writeShelf(shelved ? { user: name!, texts } : undefined);
  }

  function takeShelf() {
    const shelf = readShelf();
    shelf?.texts.forEach(([id, text]) => {
      if (!unsaved.has(id)) {
        unsaved.set(id, { text, user: shelf.user });
        say(id, { state: "changed" });
      }
    });
    shelved ||= !!shelf;
  }

  return {
    status: statusOf,
    useStatus: (id: number) => statuses.use().get(id) ?? saved,
    /** A text has changed. It is stored a moment after the last change. */
    remember(id: number, text: Text) {
      const name = user();
      if (name === undefined) {
        return;
      }
      unsaved.set(id, { text, user: name });
      const { state } = statusOf(id);
      if (state === "gone") {
        return;
      }
      if (state !== "failed") {
        say(id, { state: "changed" });
      }
      plan(id, delay());
    },
    /** What the server does not have yet. */
    unsavedOf: (id: number) => own(id)?.text,
    isUnsaved: (id: number) => own(id) !== undefined,
    /** Whether closing the window would lose something, also of someone who was logged out a moment ago. */
    anyUnsaved: () => [...unsaved.values()].some((e) => user() === undefined || e.user === user()),
    /** Stores a text now, with everything that is written meanwhile. */
    store: (id: number) => store(id, true),
    /** Stores all of them. Fails if one of them could not be stored. */
    async storeAll() {
      await Promise.all([...unsaved.keys()].filter((id) => statusOf(id).state !== "gone").map((id) => store(id, true)));
    },
    /** Waits for what is being stored right now. */
    idle: () => running,
    /** The text is no longer needed: it was sent or discarded. */
    forget(id: number) {
      closing.delete(id);
      drop(id);
      say(id, saved);
    },
    /** It was sent or deleted elsewhere. */
    lose(id: number) {
      clearTimeout(timers.get(id));
      say(id, { state: "gone" });
    },
    /** It is there again: someone has taken it back. */
    find(id: number) {
      if (statusOf(id).state === "gone") {
        say(id, own(id) ? { state: "changed" } : saved);
        plan(id, 0);
      }
    },
    opened: (id: number) => void closing.delete(id),
    /** Nobody writes there any more. The server hears of it as soon as it has everything. */
    closed(id: number): Promise<void> {
      closing.add(id);
      return store(id, true);
    },
    shelve,
    /** After logging in or loading the page: goes on with what could not be stored. */
    resume() {
      takeShelf();
      for (const id of unsaved.keys()) {
        if (own(id) && statusOf(id).state !== "gone") {
          soon.add(id);
          plan(id, 0);
        }
      }
    },
    /** Nobody is logged in any more. What is left stays in memory, for the same user. */
    clearShelf() {
      takeShelf();
      shelved = false;
      writeShelf(undefined);
    },
  };
}
