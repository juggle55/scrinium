import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import { showDialog } from "../actions";
import type { DraftContent, RichText, Template } from "../api";
import { takeTemplate } from "../drafts";
import { t } from "../i18n";
import { paragraph } from "../richText.ts";
import type { MenuItem } from "../ui/Menu";

type Options = {
  id: number;
  content: DraftContent;
  latest: RefObject<DraftContent>;
  change: (patch: Partial<DraftContent>) => void;
  /** The field for plain text. */
  text: RefObject<HTMLTextAreaElement | null>;
  disabled: boolean;
  /** The draft is no longer there. */
  gone: boolean;
};

/** Puts templates into the message, and makes one of it. richEditor is the field for formatted text. */
export function useTemplates({ id, content, latest, change, text, disabled, gone }: Options) {
  const richEditor = useRef<{ insert: (doc: RichText) => void }>(null);
  function insertTemplate(template: Template) {
    const { subject, rich, text: plain } = latest.current;
    if (!subject.trim() && template.subject) {
      change({ subject: template.subject });
    }
    if (rich) {
      richEditor.current?.insert(template.rich ?? template.text.split("\n").map((line) => paragraph(line)));
      return;
    }
    const at = text.current?.selectionEnd ?? 0;
    change({ text: plain.slice(0, at) + template.text + plain.slice(at) });
    afterInsert.current = at + template.text.length;
  }
  const afterInsert = useRef<number>(undefined);
  useLayoutEffect(() => {
    if (afterInsert.current !== undefined) {
      text.current?.focus({ preventScroll: true });
      text.current?.setSelectionRange(afterInsert.current, afterInsert.current);
      afterInsert.current = undefined;
    }
  }, [content.text]);
  const insertLatest = useRef(insertTemplate);
  insertLatest.current = insertTemplate;
  useEffect(() => {
    const template = takeTemplate(id);
    if (template) {
      insertLatest.current(template);
    }
  }, [id]);
  const items: MenuItem[] = [
    { label: t.templates.insert, icon: "template", disabled: disabled || gone, group: true, onSelect: () => showDialog({ kind: "pickTemplate", onPick: (template) => insertLatest.current(template) }) },
    { label: t.templates.save, icon: "copy", disabled, onSelect: () => showDialog({ kind: "saveTemplate", content: { subject: content.subject, text: content.text, rich: content.rich } }) },
  ];
  return { richEditor, items };
}
