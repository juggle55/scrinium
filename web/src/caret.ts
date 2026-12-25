// Keeps the line with the cursor in view. Browsers do that while someone types, but not when
// the keyboard of a phone comes up, or when Scrinium changes the text.

/** A plain text field that grows with its text has a hidden copy of it before it, because it does not say where its cursor is. */
function placeInField(field: HTMLTextAreaElement): DOMRect | undefined {
  const copy = field.previousElementSibling?.firstChild;
  if (!(copy instanceof Text)) {
    return undefined;
  }
  const at = Math.min(field.selectionEnd, copy.length - 1);
  const range = document.createRange();
  range.setStart(copy, at);
  range.setEnd(copy, at + 1);
  return range.getClientRects()[0];
}

function placeInEditor(): DOMRect | undefined {
  const selection = window.getSelection();
  if (!selection?.focusNode) {
    return undefined;
  }
  const range = document.createRange();
  range.setStart(selection.focusNode, selection.focusOffset);
  const [rect] = range.getClientRects();
  // An empty line has no place for a cursor, but a height.
  const { focusNode: node } = selection;
  return rect ?? (node instanceof Element ? (node.childNodes[selection.focusOffset] instanceof HTMLDivElement ? (node.childNodes[selection.focusOffset] as Element) : node) : node.parentElement)?.getBoundingClientRect();
}

const space = 12;

/** Scrolls the box until what has the focus in it can be seen: the line with the cursor, or a whole field. */
export function showCaret(box: HTMLElement) {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement) || !box.contains(active)) {
    return;
  }
  const place = active instanceof HTMLTextAreaElement ? placeInField(active) : active.isContentEditable ? placeInEditor() : active.getBoundingClientRect();
  if (!place) {
    return;
  }
  const { top, bottom } = box.getBoundingClientRect();
  if (place.bottom + space > bottom) {
    box.scrollTop += place.bottom + space - bottom;
  } else if (place.top - space < top) {
    box.scrollTop -= top - place.top + space;
  }
}
