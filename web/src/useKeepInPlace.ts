import { useLayoutEffect, useRef, type RefObject } from "react";
import type { Message } from "./api";

/**
 * While active, messages that appear further up do not move what the user is
 * looking at. Returns what to do when the user scrolls.
 */
export function useKeepInPlace(
  scroller: RefObject<HTMLDivElement | null>,
  messages: Message[],
  { list, rowHeight, active, messageOpen }: { list: string; rowHeight: number; active: boolean; messageOpen: boolean },
): () => void {
  const top = useRef<{ list: string; id: number; offset: number }>(undefined);
  useLayoutEffect(() => {
    const before = top.current;
    const index = before?.list === list ? messages.findIndex((m) => m.id === before.id) : -1;
    // The top of the list is the exception: new messages simply appear there,
    // as long as none is open.
    if (active && scroller.current && before && index >= 0 && (before.offset > 0 || messageOpen)) {
      const wanted = index * rowHeight + (before.offset % rowHeight);
      if (wanted !== before.offset) {
        // The list may have been too short to scroll there.
        scroller.current.scrollTop = wanted;
      }
    }
    remember();
  }, [messages]);

  function remember() {
    const offset = scroller.current?.scrollTop ?? 0;
    const first = messages[Math.floor(offset / rowHeight)];
    top.current = first && { list, id: first.id, offset };
  }
  return remember;
}
