// Stores that an event was moved, with the questions of the form.

import { notify, notifyLater, showDialog } from "../actions";
import { api, ApiError, type CalendarEvent, type CalendarEventDetails, type EventRefusal, type SavedEvent } from "../api";
import { language, say, t } from "../i18n";
import { eventsKey, outboxQuery, reloadCalendar } from "../queries";
import { queryClient } from "../session";
import { chooseScope, type Scope } from "./events.ts";
import { changes, toValues, type Values } from "./form.ts";
import { pullValues, type Pull } from "./move.ts";

/** An answer from a dialog, or undefined if there is none. */
const ask = <T>(show: (answer: (value: T) => void, cancel: () => void) => void) => new Promise<T | undefined>((resolve) => show(resolve, () => resolve(undefined)));

type Request = Parameters<typeof api.updateEvent>[1];
/** What was stored, and whether the participants were told and occurrences were dropped for it. */
type Stored = SavedEvent & { request: Request };

/** Stores a change, and asks what the server wants to know. Undefined means that the user gave up. */
async function store(id: number, request: Request, timeZone: string): Promise<Stored | undefined> {
  try {
    return { ...(await api.updateEvent(id, request, { timeZone, language })), request };
  } catch (err) {
    const refusal = err instanceof ApiError ? (err.refusal as EventRefusal | undefined) : undefined;
    let more: Partial<Request> | undefined;
    if (refusal?.notices) {
      const { notices, onlySilent } = refusal;
      more = await ask<Partial<Request>>((answer, onCancel) =>
        showDialog({ kind: "notices", notices, removing: false, onSend: onlySilent ? undefined : () => answer({ notify: "send" }), onSilent: () => answer({ notify: "silent" }), onCancel }),
      );
    } else if (refusal?.reason === "misfits") {
      more = await ask<Partial<Request>>((answer, onCancel) =>
        showDialog({ kind: "confirm", title: say(refusal.error), text: t.form.misfits, button: t.form.saveAnyway, run: () => answer({ dropMisfits: true }), onCancel }),
      );
    } else {
      throw err;
    }
    return more && store(id, { ...request, ...more }, timeZone);
  }
}

/** Moves an event as far as it was pulled. Ends when the lists are new, with the event if it was moved. */
export async function moveEvent(event: CalendarEvent, pull: Pull, timeZone: string): Promise<CalendarEventDetails | undefined> {
  try {
    const seen = await api.getEvent(event.eventId, { key: event.key, timeZone });
    if (seen.start !== event.start || seen.end !== event.end) {
      throw new Error(t.form.changedMeanwhile);
    }
    const scope = await ask<Scope>((answer, cancel) => chooseScope(t.form.editWhich, seen, answer, cancel));
    if (!scope) {
      return undefined;
    }
    const key = scope.only || scope.following ? event.key : "";
    const meant = scope.only || !seen.repeats ? seen : await api.getEvent(event.eventId, { key, timeZone, following: scope.following });
    if (meant.etag !== seen.etag) {
      throw new Error(t.form.changedMeanwhile);
    }
    const before = toValues(meant, timeZone);
    const now = pullValues(before, pull);
    if (!scope.only && before.unit === "keep" && before.startDay !== now.startDay) {
      throw new Error(t.form.fixedRule);
    }
    const request = (from: Values, to: Values, etag: string): Request => {
      const change = changes(from, to);
      // One event of a series has no repetition of its own.
      return { ...change, ...(scope.only && { repeat: undefined }), senderId: from.senderId, etag, key, only: scope.only, following: !!scope.following, dropMisfits: false, notify: "" };
    };
    const saved = await store(event.eventId, request(before, now, meant.etag), timeZone);
    if (!saved) {
      return undefined;
    }
    // Two series do not become one again, and what was dropped is gone.
    const final = scope.following || saved.request.dropMisfits;
    const undo = async () => {
      const tell = notifyLater();
      // It says so when the event is there again. Pulled before that, it would count as changed by someone else.
      try {
        const back = await store(event.eventId, request(now, before, saved.event.etag), timeZone);
        await reload();
        if (back) {
          tell(back.warning ? say(back.warning) : t.form.movedBack, !!back.warning);
        }
      } catch (err) {
        await reload();
        tell(t.form.notMovedBack({ reason: reason(err) }), true);
      }
    };
    notify(saved.warning ? say(saved.warning) : saved.request.notify === "send" ? t.notices.savedAndSent : t.form.moved, !!saved.warning, final ? undefined : () => void undo());
    return saved.event;
  } catch (err) {
    notify(t.form.notMoved({ reason: reason(err) }), true);
    return undefined;
  } finally {
    await reload();
  }
}

const reason = (err: unknown) => (err instanceof Error ? err.message : "");

/** Loads what a change concerns, and waits for the events. */
async function reload() {
  reloadCalendar();
  void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
  await queryClient.invalidateQueries({ queryKey: eventsKey }, { cancelRefetch: false });
}
