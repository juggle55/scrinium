import type { ImportSource, ImportTarget } from "./apiTypes";
import { palette } from "./themes/data.ts";

/** What the user has chosen: a collection by its id, a new one, or nothing. */
export type Choice = number | "new" | "none";
export type Place = { id: number; name: string; readOnly: boolean };

const nowhere: ImportTarget = { collectionId: 0, newName: "", color: "" };
const into = (collectionId: number): ImportTarget => ({ ...nowhere, collectionId });

const namesake = (name: string, places: Place[]) => places.find((p) => p.name.trim().toLowerCase() === name.trim().toLowerCase());

/** A new collection with the name of the source, unless there is one already. */
export function newTarget(s: ImportSource, places: Place[], index: number, unnamed: string): ImportTarget | undefined {
  const newName = s.name || unnamed;
  if (namesake(newName, places)) {
    return undefined;
  }
  return { ...nowhere, newName, color: s.kind !== "contacts" ? s.color || palette[index % palette.length] : "" };
}

/**
 * Where a source goes. Without a choice: into what has the same name. Otherwise
 * events get a new calendar, which is easy to delete again, and contacts the
 * first address book.
 */
export function targetFor(s: ImportSource, places: Place[], choice: Choice | undefined, index: number, unnamed: string): ImportTarget {
  if (choice === "none" || s.entries === 0) {
    return nowhere;
  }
  if (typeof choice === "number" && places.some((p) => p.id === choice)) {
    return into(choice);
  }
  const same = namesake(s.name || unnamed, places);
  if (same) {
    return into(same.id);
  }
  if (choice !== "new" && s.kind === "contacts" && places.length > 0) {
    return into(places[0].id);
  }
  return newTarget(s, places, index, unnamed)!;
}
