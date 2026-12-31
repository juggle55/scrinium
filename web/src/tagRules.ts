// What tags mean for lists and searches. This file needs nothing of the browser.

import type { Tag } from "./apiTypes.ts";

/** Those of some keywords, in the order of the user. */
export const shownTags = <T extends Pick<Tag, "keyword">>(keywords: string[] | undefined, tags: T[]): T[] => (keywords?.length ? tags.filter((x) => keywords.includes(x.keyword)) : []);

/** A search for one. Names cannot be searched with quotes in them, but how they begin is enough. */
export const filterFor = (name: string) => `tag:"${name.split('"')[0].trim()}"`;

/** Whether all of some messages have a tag, or only some of them. */
export function haveTag(messages: { keywords?: string[] }[], keyword: string): "all" | "some" | "none" {
  const n = messages.filter((m) => m.keywords?.includes(keyword)).length;
  return n === 0 ? "none" : n === messages.length ? "all" : "some";
}
