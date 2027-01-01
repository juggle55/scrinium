import { useLayoutEffect, useRef, type RefObject } from "react";

/** So many lines from the top, nobody waits for new messages. */
const far = 100;

type Options = {
  list: string;
  rowHeight: number;
  /** The height of what is above the first message and scrolls with them. */
  head: number;
  active: boolean;
  messageOpen: boolean;
};

/**
 * While active, messages that appear further up do not move what the user is
 * looking at. Returns what to do when the user scrolls.
 */
export function useKeepInPlace(
  scroller: RefObject<HTMLDivElement | null>,
  /** With nothing where a message is not loaded. */
  messages: ({ id: number } | undefined)[],
  { list, rowHeight, head, active, messageOpen }: Options,
): () => void {
  // The offset is the one from the first message, negative above it.
  const top = useRef<{ list: string; id: number; offset: number; scrolled: number }>(undefined);
  useLayoutEffect(() => {
    const before = top.current;
    const index = before?.list === list ? messages.findIndex((m) => m?.id === before.id) : -1;
    // The top of the list is the exception: new messages simply appear there,
    // as long as none is open. What is above the messages always stays.
    // Far down, nothing moves either: what is loaded above can have other lines than was expected.
    // Whoever has scrolled since, which the browser tells a moment later, wants to be there. But a list that has become too short
    // was scrolled by the browser.
    const now = scroller.current?.scrollTop ?? 0;
    const moved = before && now !== before.scrolled && !(now < before.scrolled && now >= scroller.current!.scrollHeight - scroller.current!.clientHeight - 1);
    if (!moved && (active || (before && before.offset >= far * rowHeight)) && scroller.current && before && index >= 0 && (before.offset > 0 || (before.offset === 0 && messageOpen))) {
      const wanted = head + index * rowHeight + (before.offset % rowHeight);
      if (wanted !== scroller.current.scrollTop) {
        // The list may have been too short to scroll there.
        scroller.current.scrollTop = wanted;
      }
    }
    remember();
  }, [messages, head]);

  function remember() {
    const offset = (scroller.current?.scrollTop ?? 0) - head;
    const first = messages[Math.floor(Math.max(0, offset) / rowHeight)];
    top.current = first && { list, id: first.id, offset, scrolled: scroller.current?.scrollTop ?? 0 };
  }
  return remember;
}
