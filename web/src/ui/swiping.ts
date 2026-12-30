// Where a row goes that a finger moves aside, without React.

/** Where the actions are: at the beginning of the row, or at its end. */
export type Side = "start" | "end";

/** How wide an action is. */
export const size = 80;
const least = 10;
/** Of the width of the row. */
const farShare = 0.6;

/** What a finger is up to, once that can be said. */
export function direction(dx: number, dy: number): "aside" | "scroll" | undefined {
  if (Math.hypot(dx, dy) < least) {
    return undefined;
  }
  return Math.abs(dx) > Math.abs(dy) ? "aside" : "scroll";
}

/** Of the width of a drawer: from there on it closes. */
const closingShare = 1 / 3;
/** In pixels per millisecond. So fast, a short way is enough. */
const fast = 0.3;

/** Whether a drawer at the left closes that a finger has moved by x, and that it leaves at this speed. To the right is more than 0. */
export const closes = (x: number, width: number, speed: number): boolean => x < -width * closingShare ? speed < fast : x < -least && speed < -fast;

/** Where the row stays when it is let go: back where it was (undefined), next to its actions, or so far that the outermost one is meant. */
export function settled(x: number, width: number, actions: Record<Side, number>): { side: Side; at: "open" | "far" } | undefined {
  const side = x < 0 ? "end" : "start";
  const room = actions[side] * size;
  if (room === 0 || Math.abs(x) < room / 2) {
    return undefined;
  }
  return { side, at: Math.abs(x) > Math.max(width * farShare, room + size / 2) ? "far" : "open" };
}
