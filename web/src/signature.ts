// Signatures in the text of a draft. The server puts the first one there, see
// internal/mail/mime/signature.go. From then on it is part of the text.

import type { RichText } from "./apiTypes.ts";
import { paragraph, textOf } from "./richText.ts";

const separator = "-- ";

/** Exchanges the signature after another address was chosen. One that was edited stays. */
export function exchangeSignature(text: string, old: string, next: string): string {
  if (old === next) {
    return text;
  }
  if (old !== "") {
    const block = `${separator}\n${old}`;
    const at = findLines(text, block);
    if (at < 0) {
      return text;
    }
    const after = text.slice(at + block.length);
    if (next !== "") {
      return `${text.slice(0, at)}${separator}\n${next}${after}`;
    }
    return text.slice(0, at).replace(/\n{1,2}$/, "") + after;
  }
  const at = quotationStart(text);
  if (text.slice(0, at).split("\n").includes(separator)) {
    return text; // the user has written one
  }
  return `${text.slice(0, at)}\n\n${separator}\n${next}${text.slice(at)}`;
}

/** The same for a formatted text. Only the lines of the signature change. */
export function exchangeInRich(doc: RichText, old: string, next: string): RichText {
  // One line of text for each block, in the form that exchangeSignature knows.
  const lines = (d: RichText) => d.map((b) => ">".repeat(b.quote ?? 0) + (b.quote ? " " : "") + textOf(b).replaceAll("\n", "\u2028"));
  const before = lines(doc);
  const text = before.join("\n");
  const changed = exchangeSignature(text, old, next);
  if (changed === text) {
    return doc;
  }
  const after = changed.split("\n");
  let start = 0;
  while (start < Math.min(before.length, after.length) && before[start] === after[start]) {
    start++;
  }
  let end = 0;
  while (end < Math.min(before.length, after.length) - start && before[before.length - 1 - end] === after[after.length - 1 - end]) {
    end++;
  }
  return [...doc.slice(0, start), ...after.slice(start, after.length - end).map((line) => paragraph(line)), ...doc.slice(doc.length - end)];
}

/** The position of whole lines, or -1. */
function findLines(text: string, lines: string): number {
  for (let at = text.indexOf(lines); at >= 0; at = text.indexOf(lines, at + 1)) {
    const end = at + lines.length;
    if ((at === 0 || text[at - 1] === "\n") && (end === text.length || text[end] === "\n")) {
      return at;
    }
  }
  return -1;
}

/** Where the quoted or forwarded message starts, with the empty lines above it, or the end of the text. */
function quotationStart(text: string): number {
  const lines = text.split("\n");
  let first = lines.findIndex((line) => line.startsWith(">") || /^-{10} .+ -{10}$/.test(line));
  if (first < 0) {
    return text.length;
  }
  if (lines[first].startsWith(">") && first > 0 && lines[first - 1].endsWith(":")) {
    first--; // "On Monday, Bob wrote:"
  }
  let start = lines.slice(0, first).join("\n").length + (first > 0 ? 1 : 0);
  while (start > 0 && text[start - 1] === "\n") {
    start--;
  }
  return start;
}
