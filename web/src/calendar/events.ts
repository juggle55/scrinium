// Changing events, for the form and the details.

import { notify, notifyLater, showDialog } from "../actions";
import { api, ApiError, type CalendarEventDetails, type EventRefusal, type Notify } from "../api";
import { language, say, t } from "../i18n";
import { outboxQuery, reloadCalendar } from "../queries";
import { queryClient } from "../session";
import { createKeeper } from "../unsaved";
import type { Day } from "./dates.ts";
import type { Values } from "./form.ts";
import type { Draft } from "./move.ts";

/** Which events of a series a change is for. Without both, all of them. */
export type Scope = { only: boolean; following?: boolean };

/** What the form is for. It belongs to an entry in the history. */
export type FormState = {
  /** A new event, */
  day?: Day;
  minutes?: number;
  /** or one that begins and ends as it was pulled, */
  draft?: Draft;
  /** or a change. */
  edit?: { id: number; key: string } & Scope;
  /** Input that was not saved when the form was closed, see eventKeeper. */
  restore?: number;
};

/** The open event or form, stored in the history: "back" closes it. */
export type PageState = { event?: { id: number; key: string }; form?: FormState };

/** What a form was opened with, and what the user made of it. */
export type Input = { before: Values; values: Values; event?: CalendarEventDetails };

export const eventKeeper = createKeeper<Input>();

/** Asks which events of a series are meant. canFollow offers this one and all after it. */
export function chooseScope(title: string, { repeats, canFollow }: { repeats: boolean; canFollow: boolean }, run: (scope: Scope) => void, onCancel?: () => void) {
  if (!repeats) {
    run({ only: false });
    return;
  }
  showDialog({
    kind: "choose",
    title,
    options: [
      { label: t.form.onlyThis, run: () => run({ only: true }) },
      ...(canFollow ? [{ label: t.form.following, run: () => run({ only: false, following: true }) }] : []),
      { label: t.form.allEvents, run: () => run({ only: false }) },
    ],
    onCancel,
  });
}

const reason = (err: unknown) => (err instanceof Error ? err.message : "");

/** Deletes an event or one of a series, and offers to undo it. Calls onGone if it does not exist any more. */
export async function removeEvent(e: CalendarEventDetails, scope: Scope, timeZone: string, onGone: () => void, tell: Notify = ""): Promise<void> {
  try {
    const { undo, warning } = await api.deleteEvent(e.eventId, { etag: e.etag, key: e.key, only: scope.only, following: !!scope.following, notify: tell }, { timeZone, language });
    onGone();
    const text = warning ? say(warning) : tell === "send" ? (scope.following ? t.notices.sent : t.notices.removed) : t.form.removed;
    notify(text, !!warning, undo ? () => void restoreEvent(undo, timeZone) : undefined);
  } catch (err) {
    const refusal = err instanceof ApiError ? (err.refusal as EventRefusal | undefined) : undefined;
    if (refusal?.notices) {
      const again = (tell: Notify) => () => void removeEvent(e, scope, timeZone, onGone, tell);
      showDialog({ kind: "notices", notices: refusal.notices, removing: true, onSend: refusal.onlySilent ? undefined : again("send"), onSilent: again("silent") });
      return;
    }
    notify(t.form.notRemoved({ reason: reason(err) }), true);
    if (refusal?.reason === "deleted") {
      onGone();
    }
  } finally {
    reloadCalendar();
    void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
  }
}

/** Brings a removed event back. */
export async function restoreEvent(undo: string, timeZone: string) {
  const tell = notifyLater();
  try {
    await api.undoDeleteEvent({ undo }, { timeZone });
    tell(t.form.restored);
  } catch (err) {
    tell(t.form.notRestored({ reason: reason(err) }), true);
  }
  reloadCalendar();
}
