import { useEffect, useRef, useState } from "react";
import { notify } from "./actions";
import { t } from "./i18n";

/** So many lines are loaded to select all between two of them. */
const most = 2000;

/**
 * Which messages are checked. It starts over with another list. In lines, nothing is where a message is not loaded; fill
 * loads those between two lines.
 */
export function useSelection<T extends { id: number }>(lines: (T | undefined)[], list: string, fill: (from: number, to: number) => Promise<void>) {
  const [checked, setChecked] = useState<ReadonlySet<number>>(new Set());
  const last = useRef<number>(undefined);
  const chosen = lines.filter((m) => m !== undefined).filter((m) => checked.has(m.id));
  const clear = () => setChecked(new Set());
  useEffect(clear, [list]);

  /** Someone has chosen all until this one, and not all of them are there yet. */
  const [waiting, setWaiting] = useState<number>();
  useEffect(() => setWaiting(undefined), [list]);

  /** With range, everything since the last change gets the same state. */
  function toggle(id: number, range = false) {
    const next = new Set(chosen.map((m) => m.id)); // forgets what is gone
    const value = !next.has(id);
    const indexOf = (id: number | undefined) => (id === undefined ? -1 : lines.findIndex((m) => m?.id === id));
    const index = indexOf(id);
    const from = range ? indexOf(last.current) : -1;
    const [first, end] = from < 0 ? [index, index] : [Math.min(from, index), Math.max(from, index)];
    const between = lines.slice(first, end + 1);
    if (between.includes(undefined)) {
      // Half of them would look like all.
      if (between.length > most) {
        notify(t.list.tooMany({ n: most }), true);
      } else {
        fill(first, end).then(() => setWaiting(id), (err: Error) => notify(t.list.failed({ reason: err.message }), true));
      }
      return;
    }
    for (const m of between) {
      if (value) {
        next.add(m!.id);
      } else {
        next.delete(m!.id);
      }
    }
    last.current = id;
    setChecked(next);
  }
  useEffect(() => {
    if (waiting !== undefined) {
      setWaiting(undefined);
      toggle(waiting, true);
    }
  }, [waiting]);

  return {
    chosen,
    has: (id: number) => checked.has(id),
    toggle,
    clear,
    toggleAll: () => setChecked(new Set(chosen.length > 0 ? [] : lines.flatMap((m) => m?.id ?? []))),
  };
}
