import { useEffect, useRef, useState } from "react";
import type { Message } from "./api";

/** Which messages are checked. It starts over with another list. */
export function useSelection(messages: Message[], list: string) {
  const [checked, setChecked] = useState<ReadonlySet<number>>(new Set());
  const last = useRef<number>(undefined);
  const chosen = messages.filter((m) => checked.has(m.id));
  const clear = () => setChecked(new Set());
  useEffect(clear, [list]);

  /** With range, everything since the last change gets the same state. */
  function toggle(id: number, range = false) {
    const next = new Set(chosen.map((m) => m.id)); // forgets what is gone
    const value = !next.has(id);
    const index = messages.findIndex((m) => m.id === id);
    const from = range ? messages.findIndex((m) => m.id === last.current) : -1;
    const [first, end] = from < 0 ? [index, index] : [Math.min(from, index), Math.max(from, index)];
    for (const m of messages.slice(first, end + 1)) {
      if (value) {
        next.add(m.id);
      } else {
        next.delete(m.id);
      }
    }
    last.current = id;
    setChecked(next);
  }

  return {
    chosen,
    has: (id: number) => checked.has(id),
    toggle,
    clear,
    toggleAll: () => setChecked(new Set(chosen.length > 0 ? [] : messages.map((m) => m.id))),
  };
}
