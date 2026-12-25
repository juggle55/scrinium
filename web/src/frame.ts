// The page around the HTML of a message, without React.

import { paper } from "./themes/paper.ts";

/** How earlier messages begin in the HTML, see internal/mail/mime/quotation.go. */
const folded = "<details><summary data-earlier></summary>";

/** Image addresses as the server writes them, see internal/mail/mime. */
export const placeholder = /src="((?:part|remote|missing):[^"]*)"/g;

/** Grey, small unless the message gives a size. */
const blank = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='24' height='24'%3E%3Crect width='100%25' height='100%25' fill='${encodeURIComponent(paper.blank)}'/%3E%3C/svg%3E`;

export const escapeHtml = (text: string) =>
  text.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);

export const hasEarlier = (html: string) => html.includes(folded);

/** Puts in the images that are loaded, and the label of what is folded. Functions keep "$" from meaning something. */
export const fill = (html: string, images: Map<string, string> | undefined, label: string) =>
  html.replace(placeholder, (_, name: string) => `src="${images?.get(name) ?? blank}"`).replace(folded, () => `<details><summary>${escapeHtml(label)}</summary>`);

/**
 * Replaces heights that depend on the frame ("100vh") by those of an ordinary
 * window. In a frame that is as high as its content, they would grow forever.
 */
export const fixHeights = (html: string) =>
  html.replace(/ style="[^"]*"/g, (style) =>
    style.replace(/(\d*\.?\d+)[sld]?v(?:h|b|min|max)\b/gi, (_, n: string) => `${Math.round(Number(n) * 6)}px`),
  );

/** The page inside a frame. Its policy blocks whatever slips through. */
export const page = (body: string, style = "") => `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<base target="_blank">
<style>
body { margin: 16px 24px; font: 14px/1.5 system-ui, sans-serif; color: ${paper.text}; background: ${paper.background}; overflow-wrap: break-word }
img { max-width: 100% }
blockquote { margin: 8px 0; padding-left: 12px; border-left: 2px solid ${paper.quotation} }
summary { cursor: pointer; margin: 12px 0; font: 13px system-ui, sans-serif; color: ${paper.muted} }
${style}</style></head><body>${body}</body></html>`;

/** What is printed above the text. All of it comes from strangers. */
export type PrintHead = { subject: string; lines: [label: string, value: string][] };

/** The page for printing. body is HTML from the server, or text that was escaped. */
export function printPage({ subject, lines }: PrintHead, body: string): string {
  const rows = lines
    .filter(([, value]) => value)
    .map(([label, value]) => `<tr><th>${escapeHtml(label)}</th><td>${escapeHtml(value)}</td></tr>`)
    .join("");
  return page(
    `<h1 id="scrinium-subject">${escapeHtml(subject)}</h1><table id="scrinium-head">${rows}</table>${body}`,
    `@page { margin: 18mm 16mm }
body { margin: 0 }
#scrinium-subject { font-size: 18px; margin: 0 0 8px }
#scrinium-head { border-collapse: collapse; margin: 0 0 16px; padding: 0 0 8px; width: 100%; border-bottom: 1px solid ${paper.line}; font-size: 12px }
#scrinium-head th { text-align: left; vertical-align: top; font-weight: normal; color: ${paper.muted}; padding: 0 12px 2px 0; white-space: nowrap }
#scrinium-head td { width: 100%; padding: 0 0 2px }
.scrinium-text { white-space: pre-wrap; margin: 0; font: inherit }
`,
  );
}

export const printText = (text: string) => `<pre class="scrinium-text">${escapeHtml(text)}</pre>`;

/** Leaves out what is folded, or shows it without the button to fold it. */
export function printEarlier(html: string, include: boolean): string {
  const at = html.indexOf(folded);
  if (at < 0) {
    return html;
  }
  if (include) {
    return html.replace(folded, "<div>").replace(/<\/details>(?![\s\S]*<\/details>)/, "</div>");
  }
  return html.replace(folded, () => '<details hidden style="display: none"><summary></summary>');
}
