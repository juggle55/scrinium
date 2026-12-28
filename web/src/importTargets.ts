import type { ImportSource, ImportTarget } from "./apiTypes";
import { palette } from "./themes/data.ts";

/** What the user has chosen: a collection by its id, a new one in an account, or nothing. */
export type Choice = number | `new:${number}` | "none";
export type Place = { id: number; accountId: number | null; name: string; readOnly: boolean };

const nowhere: ImportTarget = { collectionId: 0, newName: "", color: "", accountId: 0 };
const into = (collectionId: number): ImportTarget => ({ ...nowhere, collectionId });

const namesake = (name: string, places: Place[]) => places.find((p) => p.name.trim().toLowerCase() === name.trim().toLowerCase());

/** The account of a choice for a new collection. */
const accountOf = (choice: Choice | undefined): number | undefined => (typeof choice === "string" && choice.startsWith("new:") ? Number(choice.slice(4)) : undefined);

/** What a target is in the list to choose from. */
export const choiceOf = (target: ImportTarget): Choice => target.collectionId || (target.newName ? `new:${target.accountId}` : "none");

/** A new collection in an account with the name of the source, unless there is one already. */
export function newTarget(s: ImportSource, places: Place[], accountId: number, index: number, unnamed: string): ImportTarget | undefined {
  const newName = s.name || unnamed;
  if (namesake(newName, places.filter((p) => p.accountId === accountId))) {
    return undefined;
  }
  return { collectionId: 0, newName, color: s.kind !== "contacts" ? s.color || palette[index % palette.length] : "", accountId };
}

/**
 * Where a source goes. Without a choice: into what has the same name. Otherwise
 * events get a new calendar, which is easy to delete again, and contacts the
 * first address book. accounts are those that can get something new.
 */
export function targetFor(s: ImportSource, places: Place[], accounts: number[], choice: Choice | undefined, index: number, unnamed: string): ImportTarget {
  if (choice === "none" || s.entries === 0) {
    return nowhere;
  }
  if (typeof choice === "number" && places.some((p) => p.id === choice)) {
    return into(choice);
  }
  const chosen = accountOf(choice);
  const same = namesake(s.name || unnamed, chosen === undefined ? places : places.filter((p) => p.accountId === chosen));
  if (same) {
    return into(same.id);
  }
  if (chosen === undefined && s.kind === "contacts" && places.length > 0) {
    return into(places[0].id);
  }
  // The account can be gone meanwhile.
  const account = chosen !== undefined && accounts.includes(chosen) ? chosen : accounts[0];
  return (account !== undefined && newTarget(s, places, account, index, unnamed)) || nowhere;
}
