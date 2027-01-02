// Marking all messages of folders as read, and taking that back.

import { notify, notifyLater, reloadMail } from "./actions";
import { api, type FolderMarked } from "./api";
import { t } from "./i18n";

/** One part of what was marked, for taking it back. */
type Part = Pick<FolderMarked, "uidValidity" | "uids"> & { id: number };

/**
 * Marks everything in the folders as read, also what this browser has not loaded. The server does a part
 * with each request. All folders start at once, so that in none of them something is marked that came later.
 */
export async function markAll(ids: number[]) {
  const parts: Part[] = [];
  const left = new Map<number, number>();
  let reason = "";
  const marked = () => parts.reduce((n, p) => n + p.uids.length, 0);
  const remaining = () => [...left.values()].reduce((n, l) => n + l, 0);
  await Promise.all(
    ids.map(async (id) => {
      let limit = { uidValidity: 0, uidNext: 0 };
      try {
        do {
          const { uids, left: more, ...answer } = await api.markFolder(id, limit);
          limit = answer;
          left.set(id, more);
          if (uids.length > 0) {
            parts.push({ id, uidValidity: answer.uidValidity, uids });
          }
          if (more > 0) {
            notify(t.actions.marking({ done: marked(), all: marked() + remaining() }));
          }
        } while (left.get(id)! > 0);
      } catch (err) {
        reason = (err as Error).message;
      }
    }),
  );
  await reloadMail();
  const undo = parts.length > 0 ? () => void unmark(parts) : undefined;
  const text = parts.length > 0 ? t.actions.markedRead({ n: marked() }) : "";
  if (reason) {
    notify([text && `${text}.`, remaining() > 0 ? t.actions.notMarked({ n: remaining(), reason }) : t.actions.markingFailed({ reason })].filter(Boolean).join(" "), true, undo);
  } else {
    notify(text || t.actions.noneUnread, false, undo);
  }
}

async function unmark(parts: Part[]) {
  const tell = notifyLater();
  const all = parts.reduce((n, p) => n + p.uids.length, 0);
  let done = 0;
  let reason = "";
  for (const { id, ...part } of parts) {
    try {
      await api.unmarkFolder(id, part);
      done += part.uids.length;
    } catch (err) {
      reason = (err as Error).message;
    }
  }
  await reloadMail();
  if (reason) {
    tell(t.actions.notChanged({ n: all - done, reason }), true);
  } else {
    tell(t.actions.markedUnread({ n: all }));
  }
}
