// The page of the editor: draws the structure and reads it back. Everything is
// made node by node and never from HTML in a string.

import { getUploadUrl } from "./apiClient.ts";
import type { RichBlock, RichSize, RichSpan, RichText } from "./apiTypes.ts";
import { at, clamp, cleanLink, imageBlock, isImage, lengthOf, markers, merge, type Point, type Range } from "./richText.ts";

const tags = { bold: "strong", italic: "em", strike: "s", code: "code" } as const;

/** Which block an element shows. */
const shown = new WeakMap<Node, RichBlock>();

function draw(b: RichBlock): HTMLElement {
  const line = document.createElement("div");
  line.dataset.kind = b.kind;
  line.dataset.quote = String(b.quote ?? 0);
  line.dataset.level = String(b.level ?? 0);
  line.style.setProperty("--quote", String(b.quote ?? 0));
  line.style.setProperty("--level", String(b.level ?? 0));
  if (b.image) {
    // The browser writes nothing into it, and the caret cannot be inside.
    line.contentEditable = "false";
    line.dataset.upload = String(b.image.upload);
    line.dataset.size = b.image.size;
    const image = document.createElement("img");
    image.src = getUploadUrl(b.image.upload);
    image.alt = b.image.alt ?? "";
    image.draggable = false;
    line.append(image);
    shown.set(line, b);
    return line;
  }
  for (const s of b.spans) {
    let node: Node = document.createTextNode(s.text);
    for (const [mark, tag] of Object.entries(tags) as [keyof typeof tags, string][]) {
      if (s[mark]) {
        const element = document.createElement(tag);
        element.append(node);
        node = element;
      }
    }
    if (s.link) {
      const link = document.createElement("a");
      link.dataset.link = s.link;
      if (cleanLink(s.link)) {
        link.href = s.link;
        link.title = s.link;
        link.target = "_blank";
        link.rel = "noopener noreferrer";
      }
      link.append(node);
      node = link;
    }
    line.append(node);
  }
  const last = b.spans[b.spans.length - 1]?.text;
  if (!last || last.endsWith("\n")) {
    line.append(document.createElement("br")); // keeps an empty line open; it is no text
  }
  shown.set(line, b);
  return line;
}

/** Makes the page show the text. Lines that are right already stay as they are. */
export function render(root: HTMLElement, doc: RichText) {
  const numbers = markers(doc);
  doc.forEach((b, i) => {
    const here = root.childNodes[i];
    let line = here as HTMLElement | undefined;
    if (!here || shown.get(here) !== b) {
      // After a line was added or removed above, the right one is next to it.
      const next = here?.nextSibling;
      if (next && shown.get(next) === b) {
        here.remove();
        line = next as HTMLElement;
      } else {
        line = draw(b);
        if (here && doc.length > root.childNodes.length) {
          root.insertBefore(line, here);
        } else if (here) {
          here.replaceWith(line);
        } else {
          root.append(line);
        }
      }
    }
    if (line!.dataset.marker !== numbers[i]) {
      line!.dataset.marker = numbers[i];
    }
  });
  while (root.childNodes.length > doc.length) {
    root.lastChild!.remove();
  }
}

/** Forgets what a line shows, because the browser has changed it. */
export function touch(root: HTMLElement, node: Node) {
  let line: Node | null = node;
  while (line && line.parentNode !== root) {
    line = line.parentNode;
  }
  if (line) {
    shown.delete(line);
  }
}

/** Reads the text from the page, after the browser has changed something in it. */
export function read(root: HTMLElement): RichText {
  const doc: RichText = [];
  let before: RichBlock | undefined;
  for (const node of root.childNodes) {
    const b: RichBlock = shown.get(node) ?? readLine(node, before);
    shown.set(node, b);
    doc.push(b);
    before = b;
  }
  return doc.length > 0 ? doc : [{ kind: "text", spans: [] }];
}

function readLine(node: Node, before?: RichBlock): RichBlock {
  if (node instanceof HTMLElement && node.dataset.kind === "image") {
    const b = imageBlock(Number(node.dataset.upload), { kind: "text", quote: Number(node.dataset.quote), spans: [] });
    const alt = node.querySelector("img")?.alt;
    return { ...b, image: { ...b.image!, size: (node.dataset.size as RichSize | undefined) ?? "medium", ...(alt && { alt }) } };
  }
  const spans: RichSpan[] = [];
  const walk = (n: Node, looks: Omit<RichSpan, "text">) => {
    if (n.nodeType === Node.TEXT_NODE) {
      spans.push({ ...looks, text: (n as Text).data.replaceAll("\u00a0", " ").replaceAll("\r", "") });
    } else if (n instanceof HTMLElement) {
      const tag = n.tagName;
      const next = {
        ...looks,
        ...(/^(B|STRONG)$/.test(tag) && { bold: true }), ...(/^(I|EM)$/.test(tag) && { italic: true }),
        ...(/^(S|STRIKE|DEL)$/.test(tag) && { strike: true }), ...(tag === "CODE" && { code: true }),
        ...(n.dataset.link && { link: n.dataset.link }),
      };
      if (tag === "BR" && n.nextSibling) {
        spans.push({ ...looks, text: "\n" });
      }
      n.childNodes.forEach((c) => walk(c, next));
    }
  };
  walk(node, {});
  // A line that the browser has made is a copy of the one it was in.
  const data = node instanceof HTMLElement ? node.dataset : {};
  const like = data.kind ? { kind: data.kind as RichBlock["kind"], quote: Number(data.quote), level: Number(data.level) } : { kind: "text" as const, quote: before?.quote ?? 0, level: 0 };
  return {
    kind: like.kind,
    ...(like.quote && { quote: like.quote }),
    ...(like.level && { level: like.level }),
    spans: merge(like.kind === "code" ? spans.map(({ text }) => ({ text })) : spans),
  };
}

/** Whether a line looks the way draw makes it. Otherwise it should be drawn again. */
export function isTidy(line: Node): boolean {
  const b = shown.get(line);
  if (!b || !(line instanceof HTMLElement)) {
    return false;
  }
  const wanted = draw(b);
  shown.delete(wanted);
  if (line.dataset.marker !== undefined) {
    wanted.dataset.marker = line.dataset.marker;
  }
  line.normalize();
  return line.innerHTML === wanted.innerHTML;
}

export function redraw(line: Node) {
  shown.delete(line);
}

// --- places --------------------------------------------------------------------------

/** Where a place of the page is in the text. */
export function pointAt(root: HTMLElement, node: Node, offset: number, doc: RichText): Point {
  if (node === root) {
    const last = offset >= doc.length;
    return last ? { block: doc.length - 1, offset: lengthOf(doc[doc.length - 1]) } : { block: offset, offset: 0 };
  }
  let line = node;
  while (line.parentNode && line.parentNode !== root) {
    line = line.parentNode;
  }
  const block = [...root.childNodes].indexOf(line as ChildNode);
  if (block < 0) {
    return { block: 0, offset: 0 };
  }
  const range = document.createRange();
  range.setStart(line, 0);
  range.setEnd(node, offset);
  return clamp(doc, { block, offset: range.toString().length });
}

export function selection(root: HTMLElement, doc: RichText): Range | null {
  const s = window.getSelection();
  if (!s?.anchorNode || !s.focusNode || !root.contains(s.anchorNode) || !root.contains(s.focusNode)) {
    return null;
  }
  // An image is chosen by selecting its line as a whole, see select.
  const first = Math.min(s.anchorOffset, s.focusOffset);
  if (s.anchorNode === root && s.focusNode === root && Math.abs(s.anchorOffset - s.focusOffset) === 1 && isImage(doc[first])) {
    return at(first, 0);
  }
  return order(pointAt(root, s.anchorNode, s.anchorOffset, doc), pointAt(root, s.focusNode, s.focusOffset, doc));
}

export const order = (a: Point, b: Point): Range => (a.block < b.block || (a.block === b.block && a.offset <= b.offset) ? { from: a, to: b } : { from: b, to: a });

function place(root: HTMLElement, { block, offset }: Point): [Node, number] {
  const line = root.childNodes[block];
  const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
  let last: Text | null = null;
  for (let n = walker.nextNode() as Text | null; n; n = walker.nextNode() as Text | null) {
    if (offset <= n.length) {
      return [n, offset];
    }
    offset -= n.length;
    last = n;
  }
  return last ? [last, last.length] : [line, 0];
}

export function select(root: HTMLElement, { from, to }: Range) {
  const { kind } = (root.childNodes[from.block] as HTMLElement | undefined)?.dataset ?? {};
  if (kind === "image" && from.block === to.block) {
    // With the caret inside of it, browsers would not say what is typed.
    window.getSelection()?.setBaseAndExtent(root, from.block, root, from.block + 1);
    return;
  }
  window.getSelection()?.setBaseAndExtent(...place(root, from), ...place(root, to));
}

/** Shows which image is chosen. */
export function markImage(root: HTMLElement, block: number) {
  root.childNodes.forEach((line, i) => {
    if (line instanceof HTMLElement && line.dataset.kind === "image") {
      line.toggleAttribute("data-chosen", i === block);
    }
  });
}

/** Whether the caret is in the first or in the last row of its line, so that an arrow key leads out of it. */
export function atEdge(line: HTMLElement, up: boolean): boolean {
  const range = window.getSelection()?.rangeCount ? window.getSelection()!.getRangeAt(0) : undefined;
  const caret = range?.getClientRects()[0];
  if (!caret) {
    return true; // an empty line
  }
  const box = line.getBoundingClientRect();
  return up ? caret.top - box.top < caret.height : box.bottom - caret.bottom < caret.height;
}

/** The line that something would be dropped in front of, and how high that is within root. */
export function gapAt(root: HTMLElement, y: number): { block: number; top: number } {
  const lines = [...root.children] as HTMLElement[];
  const top = root.getBoundingClientRect().top;
  const below = lines.findIndex((line) => {
    const box = line.getBoundingClientRect();
    return y < box.top + box.height / 2;
  });
  const block = below < 0 ? lines.length : below;
  const edge = below < 0 ? lines[lines.length - 1].getBoundingClientRect().bottom : lines[below].getBoundingClientRect().top;
  return { block, top: edge - top };
}
