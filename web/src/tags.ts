// The tags of the user, and what messages have of them.

import { useQuery } from "@tanstack/react-query";
import { api, type Tag } from "./api";
import { t } from "./i18n";
import { tagsQuery } from "./queries";
import { queryClient } from "./session";
import { palette } from "./themes/data.ts";
import { filterFor, shownTags } from "./tagRules.ts";

export const useTags = () => useQuery(tagsQuery).data?.tags ?? [];

/** Finds the tags of a message, or of all in a conversation, in the order of the user. Keywords without a tag are left out. */
export function useTagsOf() {
  const tags = useTags();
  return (m: { keywords?: string[] }): Tag[] => shownTags(m.keywords, tags);
}

export const tagFilter = filterFor;

export const reloadTags = () => queryClient.invalidateQueries({ queryKey: tagsQuery.queryKey });

/** The five that Thunderbird and others have from the start, with colours like theirs. */
export const standardTags: Record<string, { name: () => string; color: string }> = {
  $label1: { name: () => t.tags.standard.label1, color: palette[0] },
  $label2: { name: () => t.tags.standard.label2, color: palette[2] },
  $label3: { name: () => t.tags.standard.label3, color: palette[4] },
  $label4: { name: () => t.tags.standard.label4, color: palette[1] },
  $label5: { name: () => t.tags.standard.label5, color: palette[3] },
};

let adding = false;
/** Adds the standard ones that are on messages. Once deleted, the server does not name them any more. */
export async function addStandardTags(found: string[]) {
  const mine = found.filter((k) => Object.hasOwn(standardTags, k)).sort();
  if (adding || mine.length === 0) {
    return;
  }
  adding = true;
  for (const keyword of mine) {
    const { name, color } = standardTags[keyword];
    // Another window may have been faster, or the user has a tag with this name. It is in the settings then.
    await api.createTag({ name: name(), color, keyword }).catch(() => {});
  }
  await reloadTags();
  adding = false;
}
