import { useEffect, useRef, type RefObject } from "react";
import { canTakeBack, notify } from "../actions";
import type { DraftContent } from "../api";
import { closeDraft, openDraft, storing } from "../drafts";
import { t } from "../i18n";
import { meKey, queryClient } from "../session";

type Files = { id: number }[];

/** To find out whether anything was changed. */
const whatCounts = (content: DraftContent, files: Files) => JSON.stringify([content, files.map((f) => f.id)]);

/**
 * Stores the draft when its form goes, and says so if the user has not closed it. latest and files are
 * those of the form. stuck means that it stays, because the draft could not be stored.
 */
export function useLeaving(id: number, latest: RefObject<DraftContent>, files: RefObject<Files>, stuck: boolean) {
  const open = useRef(true);
  /** Sent or discarded, or on the way: there is nothing to store or to say when the form goes. */
  const finished = useRef(false);
  /** The user has closed it with its button. */
  const closing = useRef(false);
  useEffect(() => {
    const before = whatCounts(latest.current, files.current);
    open.current = true;
    storing.opened(id);
    return () => {
      open.current = false;
      if (finished.current) {
        return;
      }
      const stored = storing.closed(id);
      const changed = whatCounts(latest.current, files.current) !== before;
      const { state } = storing.status(id);
      if ((state === "failed" || (changed && !closing.current)) && state !== "gone" && queryClient.getQueryData(meKey)) {
        const say = (failed: boolean) => {
          if (failed || !canTakeBack()) {
            notify(failed ? t.compose.keptHere : t.compose.stored, failed, () => openDraft(id), t.compose.goOn);
          }
        };
        if (state === "failed") {
          say(true);
        } else if (storing.isUnsaved(id)) {
          stored.then(() => say(false), () => say(true));
        } else {
          say(false);
        }
      }
      stored.catch(() => {}); // it is tried again
    };
  }, [id]);
  function close() {
    closing.current = true;
    closeDraft();
  }
  useEffect(() => {
    if (stuck) {
      closing.current = false;
    }
  }, [stuck]);
  return { open, finished, close };
}
