// Swiping sideways through the days, without React.

export type Point = { x: number; y: number };

/** At both edges of the screen, the phone has gestures of its own, such as the one for going back. */
export const edge = 32;
const least = 60;

/** Where a finger leads that went from one place to another: to the next period (1), the previous one (-1), or nowhere (0). */
export function swiped(from: Point, to: Point, width: number): 1 | -1 | 0 {
  const [dx, dy] = [to.x - from.x, to.y - from.y];
  if (from.x < edge || from.x > width - edge || Math.abs(dx) < least || Math.abs(dx) < 2 * Math.abs(dy)) {
    return 0;
  }
  return dx < 0 ? 1 : -1;
}
