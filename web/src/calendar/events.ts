// Changing events, for the form and the details.

import { notify, showDialog } from "../actions";
import { api, ApiError, type CalendarEventDetails, type User } from "../api";
import { t } from "../i18n";
import { reloadCalendar } from "../queries";
import { meKey, queryClient } from "../session";
import type { Day } from "./dates.ts";
import type { Values } from "./form.ts";

/** What the form is for. It belongs to an entry in the history. */
export type FormState = {
  /** A new event, */
  day?: Day;
  minutes?: number;
  /** or a change. */
  edit?: { id: number; key: string; only: boolean };
  /** Input that was not saved when the form was closed, see unsavedInput. */
  restore?: number;
};

/** The open event or form, stored in the history: "back" closes it. */
export type PageState = { event?: { id: number; key: string }; form?: FormState };

/** What a form was opened with, and what the user made of it. */
export type Input = { before: Values; values: Values; event?: CalendarEventDetails };

const currentUser = () => queryClient.getQueryData<User | null>(meKey)?.name;

/**
 * The input of the last form that was left without saving, for the notice that
 * offers to go on. It stays in memory because it may be private, and only the
 * same user gets it back, for example after the session has ended.
 */
let unsaved: { id: number; user?: string; input?: Input } = { id: 0 };

/** Returns a function that keeps the input for the user who is logged in now. */
export function inputKeeper() {
  const user = currentUser();
  return (input: Input): number => {
    unsaved = { id: unsaved.id + 1, user, input };
    return unsaved.id;
  };
}

export const unsavedInput = (id?: number): Input | undefined =>
  id === unsaved.id && unsaved.user === currentUser() ? unsaved.input : undefined;

/** Asks which events of a series are meant. */
export function chooseScope(title: string, repeats: boolean, run: (only: boolean) => void) {
  if (!repeats) {
    run(false);
    return;
  }
  showDialog({
    kind: "choose",
    title,
    options: [
      { label: t.form.onlyThis, run: () => run(true) },
      { label: t.form.allEvents, run: () => run(false) },
    ],
  });
}

const reason = (err: unknown) => (err instanceof Error ? err.message : "");

/** Deletes an event or one of a series, and offers to undo it. */
export async function removeEvent(e: CalendarEventDetails, only: boolean, timeZone: string): Promise<boolean> {
  try {
    const { undo } = await api.deleteEvent(e.eventId, { etag: e.etag, key: e.key, only }, timeZone);
    notify(t.form.removed, false, undo ? () => void restore(undo, timeZone) : undefined);
    return true;
  } catch (err) {
    notify(t.form.notRemoved(reason(err)), true);
    return err instanceof ApiError && err.refusal?.reason === "deleted";
  } finally {
    reloadCalendar();
  }
}

async function restore(undo: string, timeZone: string) {
  try {
    await api.undoDeleteEvent(undo, timeZone);
    notify(t.form.restored);
  } catch (err) {
    notify(t.form.notRestored(reason(err)), true);
  }
  reloadCalendar();
}
