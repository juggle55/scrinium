import type { RefObject } from "react";
import { useMutation } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, type Draft, type DraftContent } from "../api";
import { changeFiles, changeImages, draftKey } from "../drafts";
import { t } from "../i18n";
import { queryClient } from "../session";

/** Switches between formatted and plain text, and asks first if something would be lost. */
export function useFormat(id: number, latest: RefObject<DraftContent>, change: (patch: Partial<DraftContent>) => void) {
  return useMutation({
    mutationFn: async () => {
      const { text, rich } = latest.current;
      if (!rich) {
        const converted = (await api.convertText({ text })).rich;
        if (latest.current.text === text) {
          change({ rich: converted });
        }
        return;
      }
      const converted = await api.convertText({ rich });
      // The server does the same with the uploads when it gets the text.
      const shown = new Set(rich.flatMap((b) => (b.image ? [b.image.upload] : [])));
      const turnOff = () => {
        const files = queryClient.getQueryData<Draft>(draftKey(id))?.images.filter((u) => shown.has(u.id)) ?? [];
        change({ text: converted.text, rich: null });
        changeImages(id, (old) => old.filter((u) => !shown.has(u.id)));
        changeFiles(id, (old) => [...old, ...files]);
      };
      if (latest.current.rich !== rich) {
        return; // something was typed meanwhile
      }
      if (converted.plain) {
        turnOff();
      } else {
        showDialog({ kind: "confirm", title: t.editor.turnOffTitle, text: `${t.editor.turnOffText}${shown.size > 0 ? ` ${t.editor.turnOffImages}` : ""}`, button: t.editor.turnOff, run: turnOff });
      }
    },
  });
}
