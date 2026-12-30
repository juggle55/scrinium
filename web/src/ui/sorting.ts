// Where something goes in a list that is sorted by hand, without React.

/** The list with one entry at another place. */
export function moved(ids: number[], id: number, to: number): number[] {
  const others = ids.filter((o) => o !== id);
  return [...others.slice(0, Math.max(0, to)), id, ...others.slice(Math.max(0, to))];
}

/** How many of the others are above the pointer, by their middles. */
export const placeOf = (y: number, middles: number[]): number => middles.filter((m) => m < y).length;
