// Changing formatted text. The structure is the one of internal/mail/rich: a
// list of lines, each with pieces that look the same. Nothing here knows the
// page. Blocks that stay the same stay the same objects, so that only the
// others have to be drawn again.

import type { RichBlock, RichImage, RichKind, RichSpan, RichText } from "./apiTypes.ts";

export type Point = { block: number; offset: number };
/** In order. */
export type Range = { from: Point; to: Point };
export type State = { doc: RichText; range: Range };
export type Mark = "bold" | "italic" | "strike" | "code";
export type Looks = Omit<RichSpan, "text">;

export const at = (block: number, offset: number): Range => ({ from: { block, offset }, to: { block, offset } });
export const isCaret = ({ from, to }: Range) => from.block === to.block && from.offset === to.offset;
export const textOf = (b: RichBlock) => b.spans.map((s) => s.text).join("");
export const lengthOf = (b: RichBlock) => b.spans.reduce((n, s) => n + s.text.length, 0);
export const isItem = (kind: RichKind) => kind === "bullet" || kind === "number";

const looksOf = ({ bold, italic, strike, code, link }: RichSpan): Looks => ({
  ...(bold && { bold }), ...(italic && { italic }), ...(strike && { strike }), ...(code && { code }), ...(link && { link }),
});
const same = (a: Looks, b: Looks) =>
  !a.bold === !b.bold && !a.italic === !b.italic && !a.strike === !b.strike && !a.code === !b.code && (a.link ?? "") === (b.link ?? "");

/** Joins neighbours that look the same. */
export function merge(spans: RichSpan[]): RichSpan[] {
  const out: RichSpan[] = [];
  for (const s of spans) {
    const last = out[out.length - 1];
    if (s.text === "") {
      continue;
    }
    if (last && same(last, s)) {
      out[out.length - 1] = { ...last, text: last.text + s.text };
    } else {
      out.push({ text: s.text, ...looksOf(s) });
    }
  }
  return out;
}

/** The pieces between two places of a line. */
export function cut(b: RichBlock, from: number, to = Infinity): RichSpan[] {
  const out: RichSpan[] = [];
  let start = 0;
  for (const s of b.spans) {
    const text = s.text.slice(Math.max(0, from - start), Math.max(0, to - start));
    if (text) {
      out.push({ ...s, text });
    }
    start += s.text.length;
  }
  return out;
}

/** A line with other text. Not for images, which have none. */
const make = (like: RichBlock, spans: RichSpan[], kind = like.kind): RichBlock => ({
  kind,
  ...(like.quote && { quote: like.quote }),
  ...(like.level && isItem(kind) && { level: like.level }),
  spans: merge(kind === "code" ? spans.map(({ text }) => ({ text })) : spans),
});

const replace = (doc: RichText, first: number, last: number, by: RichText): RichText => [...doc.slice(0, first), ...by, ...doc.slice(last + 1)];

/** Changes each block that the range touches. */
const change = (doc: RichText, { from, to }: Range, f: (b: RichBlock, i: number) => RichBlock) =>
  doc.map((b, i) => (i < from.block || i > to.block ? b : f(b, i)));

export const paragraph = (text = ""): RichBlock => ({ kind: "text", spans: text ? [{ text }] : [] });

export const isImage = (b: RichBlock | undefined) => b?.kind === "image";
export const imageBlock = (upload: number, like?: RichBlock): RichBlock => ({ kind: "image", ...(like?.quote && { quote: like.quote }), spans: [], image: { upload, size: "medium" } });

/** The image that is chosen: the caret is on it, and nothing else is selected. */
export const chosenImage = (doc: RichText, range: Range): RichImage | undefined => (isCaret(range) ? doc[range.from.block]?.image : undefined);

export const changeImage = ({ doc, range }: State, block: number, patch: Partial<RichImage>): State => ({
  doc: doc.map((b, i) => (i === block && b.image ? { ...b, image: { ...b.image, ...patch } } : b)),
  range,
});

/** The end of a line, or an image. */
const endOf = (doc: RichText, block: number) => at(block, lengthOf(doc[block]));

/** Removes the chosen image with its line. */
export function deleteImage({ doc, range }: State): State {
  const { block } = range.from;
  if (!isImage(doc[block])) {
    return { doc, range };
  }
  const rest = replace(doc, block, block, []);
  return rest.length === 0 ? { doc: [paragraph()], range: at(0, 0) } : { doc: rest, range: block > 0 ? endOf(rest, block - 1) : at(0, 0) };
}

/** Puts images in front of a line, or below the last one. */
export function insertBefore({ doc }: State, insert: RichText, block: number): State {
  const next = [...doc.slice(0, block), ...insert, ...doc.slice(block)];
  return withLastLine({ doc: next, range: endOf(next, block + insert.length - 1) });
}

/** Below an image at the end, there has to be a line to go on writing. */
const withLastLine = ({ doc, range }: State): State => ({ doc: isImage(doc[doc.length - 1]) ? [...doc, paragraph()] : doc, range });

/** Keeps a place inside of the text. */
export function clamp(doc: RichText, { block, offset }: Point): Point {
  const b = Math.min(Math.max(block, 0), doc.length - 1);
  return { block: b, offset: Math.min(Math.max(offset, 0), lengthOf(doc[b])) };
}

/** Removes the range. What is left of the last line comes to the first one. */
export function removeRange({ doc, range }: State): State {
  const { from, to } = range;
  if (isCaret(range)) {
    return { doc, range };
  }
  const [first, last] = [doc[from.block], doc[to.block]];
  // An image at either end goes as well.
  const joined = make(isImage(first) ? (isImage(last) ? paragraph() : last) : first, [...cut(first, 0, from.offset), ...cut(last, to.offset)]);
  return { doc: replace(doc, from.block, to.block, [joined]), range: at(from.block, from.offset) };
}

/** How new text looks at a place: like the character before. A link does not go on at its end. */
export function looksAt(doc: RichText, { block, offset }: Point): Looks {
  const b = doc[block];
  const [before] = cut(b, offset - 1, offset);
  const [after] = cut(b, offset, offset + 1);
  const looks = looksOf(offset > 0 && before ? before : (after ?? { text: "" }));
  if (looks.link && looks.link !== (offset > 0 ? after?.link : before?.link)) {
    delete looks.link;
  }
  return looks;
}

/** Writes text in place of the range. Line feeds stay in the same block. */
export function insertText(state: State, text: string, looks?: Looks): State {
  const style = looks ?? looksAt(state.doc, isCaret(state.range) ? state.range.from : { ...state.range.from, offset: state.range.from.offset + 1 });
  const { doc, range } = removeRange(state);
  const { block, offset } = range.from;
  const b = doc[block];
  if (isImage(b)) {
    return insertText(splitBlock({ doc, range }), text, style);
  }
  const next = make(b, [...cut(b, 0, offset), { text, ...style }, ...cut(b, offset)]);
  return { doc: replace(doc, block, block, [next]), range: at(block, offset + text.length) };
}

/** Enter. In an empty item or quotation, it leads out of it. Next to an image, it makes a line below it, or above. */
export function splitBlock(state: State, above = false): State {
  const { doc, range } = removeRange(state);
  const { block, offset } = range.from;
  const b = doc[block];
  if (isImage(b)) {
    const next = doc[block + 1] as RichBlock | undefined;
    if (!above && next?.kind === "text" && !next.quote === !b.quote && lengthOf(next) === 0) {
      return { doc, range: at(block + 1, 0) }; // there is an empty one already
    }
    const line = { ...paragraph(), ...(b.quote && { quote: b.quote }) };
    return { doc: replace(doc, block, block, above ? [line, b] : [b, line]), range: at(above ? block : block + 1, 0) };
  }
  if (lengthOf(b) === 0 && (b.kind !== "text" || b.quote)) {
    return { doc: replace(doc, block, block, [lessOf(b)]), range };
  }
  const rest = cut(b, offset);
  const kind = b.kind === "heading" && rest.length === 0 ? "text" : b.kind;
  return { doc: replace(doc, block, block, [make(b, cut(b, 0, offset)), make(b, rest, kind)]), range: at(block + 1, 0) };
}

/** One step towards an ordinary line. */
function lessOf(b: RichBlock): RichBlock {
  if (isItem(b.kind) && b.level) {
    return { ...make(b, b.spans), level: b.level - 1 };
  }
  if (b.kind !== "text") {
    return make(b, b.spans, "text");
  }
  return b.quote ? { ...b, quote: b.quote - 1 } : b;
}

/** Deletes backwards from a caret, if that is more than removing characters. */
export function deleteAtStart({ doc, range }: State): State {
  const { block } = range.from;
  if (isImage(doc[block])) {
    return deleteImage({ doc, range });
  }
  const less = lessOf(doc[block]);
  if (less !== doc[block]) {
    return { doc: replace(doc, block, block, [less]), range };
  }
  if (block === 0) {
    return { doc, range };
  }
  const before = lengthOf(doc[block - 1]);
  if (isImage(doc[block - 1])) { // once more removes it
    return { doc: lengthOf(doc[block]) === 0 ? replace(doc, block, block, []) : doc, range: at(block - 1, 0) };
  }
  if (before === 0) {
    return { doc: replace(doc, block - 1, block - 1, []), range: at(block - 1, 0) };
  }
  return removeRange({ doc, range: { from: { block: block - 1, offset: before }, to: range.from } });
}

const inside = ({ from, to }: Range, i: number): [number, number] => [i === from.block ? from.offset : 0, i === to.block ? to.offset : Infinity];

/** The pieces in a range that can look different. */
const touched = (doc: RichText, range: Range) =>
  doc.slice(range.from.block, range.to.block + 1).flatMap((b, i) => (b.kind === "code" ? [] : cut(b, ...inside(range, i + range.from.block))));

export function hasMark(doc: RichText, range: Range, mark: Mark): boolean {
  const spans = touched(doc, range);
  return isCaret(range) ? !!looksAt(doc, range.from)[mark] : spans.length > 0 && spans.every((s) => s[mark]);
}

function restyle({ doc, range }: State, edit: (s: RichSpan) => RichSpan): State {
  return {
    doc: change(doc, range, (b, i) => {
      const [from, to] = inside(range, i);
      return b.kind === "code" || isImage(b) ? b : make(b, [...cut(b, 0, from), ...cut(b, from, to).map(edit), ...cut(b, to)]);
    }),
    range,
  };
}

export function toggleMark(state: State, mark: Mark): State {
  const on = !hasMark(state.doc, state.range, mark);
  return restyle(state, (s) => ({ ...s, [mark]: on }));
}

/** The address of the link at the range, or "". */
export const linkAt = (doc: RichText, range: Range): string =>
  (isCaret(range) ? [...cut(doc[range.from.block], range.from.offset - 1, range.from.offset), ...cut(doc[range.from.block], range.from.offset, range.from.offset + 1)] : touched(doc, range)).find((s) => s.link)?.link ?? "";

/** With an empty address, removes links. At a caret, this concerns the whole link, or writes the address. */
export function setLink(state: State, link: string): State {
  const { doc, range } = state;
  const old = linkAt(doc, range);
  if (isCaret(range) && !old) {
    return link ? insertText(state, link.replace(/^mailto:/, ""), { link }) : state;
  }
  if (!isCaret(range)) {
    return restyle(state, (s) => ({ ...s, link: link || undefined }));
  }
  return { doc: change(doc, range, (b) => isImage(b) ? b : make(b, b.spans.map((s) => (s.link === old ? { ...s, link: link || undefined } : s)))), range };
}

/** Gives the lines this kind, or makes them ordinary if all have it. */
export function toggleKind({ doc, range }: State, kind: RichKind): State {
  const all = doc.slice(range.from.block, range.to.block + 1).every((b) => b.kind === kind || isImage(b));
  return { doc: change(doc, range, (b) => (isImage(b) ? b : make(b, b.spans, all ? "text" : kind))), range };
}

export function toggleQuote({ doc, range }: State): State {
  const all = doc.slice(range.from.block, range.to.block + 1).every((b) => b.quote);
  return { doc: change(doc, range, (b) => ({ ...b, quote: Math.max(0, (b.quote ?? 0) + (all ? -1 : 1)) || undefined })), range };
}

/** Moves items inside of the one above, or out again. */
export function indent({ doc, range }: State, by: 1 | -1): State {
  return {
    doc: change(doc, range, (b, i) => {
      const above = doc[i - 1];
      const most = above && isItem(above.kind) && (above.quote ?? 0) === (b.quote ?? 0) ? Math.min((above.level ?? 0) + 1, 5) : 0;
      return isItem(b.kind) ? { ...b, level: Math.min(Math.max((b.level ?? 0) + by, 0), most) || undefined } : b;
    }),
    range,
  };
}

/** Puts formatted text in place of the range. Its first and last line join those around it. */
export function insertDoc(state: State, insert: RichText): State {
  if (insert.length === 0) {
    return state;
  }
  const { doc, range } = removeRange(state);
  const { block, offset } = range.from;
  const b = doc[block];
  const empty = lengthOf(b) === 0;
  const [first, last] = [insert[0], insert[insert.length - 1]];
  const quoted = insert.map((x) => (b.quote ? { ...x, quote: b.quote + (x.quote ?? 0) } : x));
  if (isImage(b) || isImage(first) || isImage(last)) {
    // What does not join a line stays below or above it.
    const before = isImage(b) ? [b] : isImage(first) ? (offset > 0 ? [make(b, cut(b, 0, offset))] : []) : [make(empty && b.kind === "text" ? quoted[0] : b, [...cut(b, 0, offset), ...first.spans])];
    const rest = isImage(b) ? [] : cut(b, offset);
    const joinsEnd = !isImage(last) && (insert.length > 1 || isImage(b));
    const middle = quoted.slice(isImage(b) || isImage(first) ? 0 : 1, joinsEnd ? -1 : undefined);
    const after = joinsEnd ? [make(quoted[quoted.length - 1], [...last.spans, ...rest])] : rest.length > 0 ? [make(b, rest)] : [];
    const all = [...before, ...middle, ...after];
    const end = before.length + middle.length - (joinsEnd ? 0 : 1);
    return withLastLine({ doc: replace(doc, block, block, all), range: at(block + end, isImage(last) ? 0 : lengthOf(last)) });
  }
  if (insert.length === 1) {
    const only = make(empty && b.kind === "text" ? quoted[0] : b, [...cut(b, 0, offset), ...first.spans, ...cut(b, offset)]);
    return { doc: replace(doc, block, block, [only]), range: at(block, offset + lengthOf(first)) };
  }
  const start = make(empty && b.kind === "text" ? quoted[0] : b, [...cut(b, 0, offset), ...first.spans]);
  const end = make(quoted[quoted.length - 1], [...last.spans, ...cut(b, offset)]);
  return { doc: replace(doc, block, block, [start, ...quoted.slice(1, -1), end]), range: at(block + insert.length - 1, lengthOf(last)) };
}

/** The part of a text in a range, as a text of its own. */
export function copyRange(doc: RichText, range: Range): RichText {
  return doc.slice(range.from.block, range.to.block + 1).map((b, i) => (isImage(b) ? b : make(b, cut(b, ...inside(range, i + range.from.block)))));
}

/** Numbers and bullets in front of items. */
export function markers(doc: RichText): string[] {
  let counts: number[] = [];
  return doc.map((b, i) => {
    const level = b.level ?? 0;
    if (!isItem(b.kind)) {
      return "";
    }
    if (i === 0 || !isItem(doc[i - 1].kind) || (doc[i - 1].quote ?? 0) !== (b.quote ?? 0)) {
      counts = [];
    }
    counts = counts.slice(0, level + 1);
    counts[level] = b.kind === "number" ? (counts[level] ?? 0) + 1 : 0;
    return b.kind === "number" ? `${counts[level]}.` : "•";
  });
}

/** An address that a link may have, or "". Completes what people type. The server checks it again. */
export function cleanLink(input: string): string {
  let link = input.trim();
  if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/.test(link)) {
    link = `mailto:${link}`;
  } else if (/^[^\s/:@]+\.[^\s/:@]{2,}(:\d+)?([/?#]\S*)?$/.test(link)) {
    link = `https://${link}`;
  }
  return /^(https?:\/\/[^\s/]\S*|mailto:\S+)$/i.test(link) && link.length <= 2000 && URL.canParse(link) ? link : "";
}

/** Takes from elsewhere only what the structure has, and only images that are uploads of this draft. */
export function cleanDoc(value: unknown, images: ReadonlySet<number> = new Set()): RichText {
  const kinds: RichKind[] = ["text", "heading", "code", "bullet", "number"];
  const number = (x: unknown, most: number) => (Number.isInteger(x) && (x as number) > 0 ? Math.min(x as number, most) : 0);
  return (Array.isArray(value) ? value : []).slice(0, 5000).flatMap((b: Partial<RichBlock> | null) => {
    if (b?.kind === "image") {
      const { upload, alt, size } = b.image ?? {};
      return typeof upload === "number" && images.has(upload)
        ? { ...imageBlock(upload, { ...paragraph(), quote: number(b.quote, 10) }), image: { upload, ...(typeof alt === "string" && { alt }), size: size === "small" || size === "full" ? size : ("medium" as const) } }
        : [];
    }
    const like = { kind: kinds.find((k) => k === b?.kind) ?? "text", quote: number(b?.quote, 10), level: number(b?.level, 5), spans: [] };
    const spans = (Array.isArray(b?.spans) ? b.spans : []).map((s: Partial<RichSpan> | null) => ({
      text: typeof s?.text === "string" ? s.text : "", bold: s?.bold === true, italic: s?.italic === true, strike: s?.strike === true, code: s?.code === true,
      link: typeof s?.link === "string" ? cleanLink(s.link) : "",
    }));
    return make(like, spans);
  });
}
