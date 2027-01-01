// What the browser and the keys want from the text editor, see RichEditor.tsx.

import type { RichText } from "./api";
import { atEdge, order, pointAt, render, selection } from "./richDom.ts";
import * as rich from "./richText.ts";
import type { Looks, Range, State } from "./richText.ts";

/** For copying within Scrinium. Other programs get text and HTML. */
export const ownType = "application/x-scrinium-text+json";

type Wanted = { change: (s: State) => State; typing?: boolean } | "undo" | "redo" | "nothing";

/** Goes on in a new line of the same paragraph. In front of a chosen image, there is a new one. */
export const breakLine = (s: State): State => (rich.chosenImage(s.doc, s.range) ? rich.splitBlock(s, true) : rich.insertText(s, "\n"));

/** What a beforeinput event is about. Undefined is left to the browser, and nothing means that it must not happen. */
export function wantedBy(e: InputEvent, page: HTMLElement, { doc, range }: State, looks: Looks | undefined): Wanted | undefined {
  // A chosen image is selected as a whole, but what is written goes below it. If something is selected, that is what is
  // deleted: Firefox would take the end of the line below along, too.
  const now = selection(page, doc);
  const selected = now && (rich.chosenImage(doc, now) || (!rich.isCaret(now) && e.inputType.startsWith("delete")));
  const [target] = selected ? [] : e.getTargetRanges();
  const where = target
    ? order(pointAt(page, target.startContainer, target.startOffset, doc), pointAt(page, target.endContainer, target.endOffset, doc))
    : (now ?? range);
  const at = (s: State): State => ({ ...s, range: where });
  const text = e.data ?? e.dataTransfer?.getData("text/plain") ?? "";
  switch (e.inputType) {
    case "insertText": {
      const inLink = rich.linkAt(doc, where) !== "";
      const line = doc[where.from.block];
      if (!looks && !inLink && rich.isCaret(where) && !rich.isImage(line) && rich.lengthOf(line) > 0) {
        return undefined;
      }
      return { change: (s) => rich.insertText(at(s), text, looks), typing: true };
    }
    case "insertReplacementText":
      return { change: (s) => rich.insertText(at(s), text) };
    case "insertParagraph":
      return { change: (s) => rich.splitBlock(s) };
    case "insertLineBreak":
      return { change: breakLine };
    case "formatBold":
      return { change: (s) => rich.toggleMark(s, "bold") };
    case "formatItalic":
      return { change: (s) => rich.toggleMark(s, "italic") };
    case "formatStrikeThrough":
      return { change: (s) => rich.toggleMark(s, "strike") };
    case "historyUndo":
      return "undo";
    case "historyRedo":
      return "redo";
    case "insertCompositionText":
      return undefined;
  }
  if (!e.inputType.startsWith("delete")) {
    return "nothing"; // underlining, colours, dropping and whatever else there is
  }
  if (now && rich.chosenImage(doc, now)) {
    return { change: (s) => rich.deleteImage(s) };
  }
  if (now && rich.isCaret(now)) {
    const { block, offset } = now.from;
    if (/Forward$/.test(e.inputType) && offset === rich.lengthOf(doc[block]) && rich.isImage(doc[block + 1])) {
      return { change: (s) => ({ ...rich.deleteImage({ ...s, range: rich.at(block + 1, 0) }), range: now }) };
    }
    if (/Backward$/.test(e.inputType) && offset === 0) {
      return { change: (s) => rich.deleteAtStart(s) };
    }
  }
  return { change: (s) => rich.removeRange(at(s)), typing: true };
}

/** Arrow keys choose an image on their way, because browsers jump over it. */
export function step(page: HTMLElement, { doc, range }: State, key: string): Range | undefined {
  const now = selection(page, doc) ?? range;
  if (!rich.isCaret(now) || !/^Arrow/.test(key)) {
    return undefined;
  }
  const { block, offset } = now.from;
  const back = key === "ArrowLeft" || key === "ArrowUp";
  const next = block + (back ? -1 : 1);
  const target = doc[next] as RichText[number] | undefined;
  if (rich.isImage(doc[block])) {
    return target ? rich.at(next, back ? rich.lengthOf(target) : 0) : now;
  }
  if (!rich.isImage(target)) {
    return undefined;
  }
  const leaves = key === "ArrowLeft" ? offset === 0 : key === "ArrowRight" ? offset === rich.lengthOf(doc[block]) : atEdge(page.childNodes[block] as HTMLElement, back);
  return leaves ? rich.at(next, 0) : undefined;
}

/** Copies a part of the text, for Scrinium and for other programs. */
export function toClipboard(data: DataTransfer, part: RichText) {
  const page = document.createElement("div");
  render(page, part);
  page.querySelectorAll("img").forEach((image) => image.replaceWith(image.alt)); // the file is only here
  data.setData("text/plain", part.map((b) => b.image?.alt ?? rich.textOf(b)).join("\n"));
  data.setData("text/html", page.innerHTML);
  data.setData(ownType, JSON.stringify(part));
}
