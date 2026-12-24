// Signatures in the text of a draft. The server puts the first one there, see
// internal/mail/mime/signature.go. From then on it is part of the text.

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
