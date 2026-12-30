// Makes the HTML of a message fit into its frame, for phones and tablets. Most newsletters are made for a column of 600 pixels,
// and what they say about phones is in style sheets, which the server takes out.

/** Smaller than that, nobody can read it. Then the rest scrolls sideways. */
const smallest = 0.4;
/** Columns that only keep a distance stay as they are. */
const gap = 40;

const fixedLength = /^[\d.]+(px|pt|pc|cm|mm|in|em|rem)$/;

/** What was done with a message, to take it back. */
export type Fitting = {
  /** Makes it fit, if it does not. Returns whether anything of it is different from how it came. */
  fit: () => boolean;
  undo: () => void;
};

/**
 * First, what has a fixed width gets no wider than the room there is, so that the text wraps and stays as large as it is.
 * What is still too wide after that gets smaller as a whole.
 */
export function fitting(page: Document): Fitting {
  const { body, documentElement: root } = page;
  /** Attributes named style, as they came. */
  const before = new Map<HTMLElement, string | null>();
  const change = (element: HTMLElement, style: Record<string, string>) => {
    if (!before.has(element)) {
      before.set(element, element.getAttribute("style"));
    }
    for (const [name, value] of Object.entries(style)) {
      element.style.setProperty(name, value, "important");
    }
  };
  const tooWide = () => root.scrollWidth > root.clientWidth + 1;
  /** Once something is changed, the margin at the end counts, too. */
  const missing = () => body.scrollWidth - body.clientWidth;

  /** Images do not wrap, and what is around them takes room, too: each gives way by what is still missing. */
  function smallerImages(images: HTMLElement[]) {
    for (let i = 0; i < 3 && missing() > 1; i++) {
      const less = missing();
      const boxes = images.map((image) => image.getBoundingClientRect());
      const largest = Math.max(...boxes.map((box) => box.width));
      if (largest <= less * 2) {
        return; // it is something else
      }
      images.forEach((image, n) => {
        const { width, height } = boxes[n];
        const next = Math.min(width, largest - less);
        change(image, { width: `${next}px`, height: `${(height * next) / width}px` });
      });
    }
  }

  function wrap() {
    const { marginLeft, marginRight } = getComputedStyle(body);
    const room = root.clientWidth - parseFloat(marginLeft) - parseFloat(marginRight);
    const all = [...body.querySelectorAll<HTMLElement>("*")].map((element) => ({ element, box: element.getBoundingClientRect() }));
    const wide = new Set(all.filter(({ box }) => box.width > room + 1).map(({ element }) => element));
    const images: HTMLElement[] = [];
    // All of it is measured before anything changes.
    for (const { element, box } of all) {
      const { style, tagName: tag } = element;
      if (tag === "IMG") {
        if (wide.has(element)) {
          images.push(element);
          change(element, { width: `${room}px`, height: `${(box.height * room) / box.width}px`, "max-width": "none" });
        }
        continue;
      }
      const inWide = wide.has(element) || wide.has(element.closest("table") ?? element);
      const width = element.getAttribute("width") ?? "";
      const fixed = fixedLength.test(style.width) || /^\s*\d+(px)?\s*$/.test(width) || (fixedLength.test(style.minWidth) && parseFloat(style.minWidth) > 0);
      if (!inWide || !fixed) {
        continue;
      }
      if (/^(TD|TH|COL|COLGROUP)$/.test(tag)) {
        if (box.width > gap) {
          change(element, { width: "auto", "min-width": "0" });
        }
      } else if (box.width > gap) {
        change(element, { width: "100%", "min-width": "0", "max-width": "100%", "box-sizing": "border-box" });
      }
    }
    if (images.length > 0) {
      smallerImages(images);
    }
    // Images that got narrower with what is around them keep their shape.
    for (const { element, box } of all) {
      const { width, height } = element.getBoundingClientRect();
      if (element.tagName === "IMG" && box.height > 0 && width < box.width - 1 && Math.abs(height - (width * box.height) / box.width) > 1) {
        change(element, { height: `${(width * box.height) / box.width}px` });
      }
    }
  }

  function shrink() {
    let size = Number(body.style.zoom) || 1;
    for (let i = 0; i < 4 && missing() > 1 && size > smallest; i++) {
      size = Math.max(smallest, (size * body.clientWidth) / body.scrollWidth);
      change(body, { zoom: String(Math.floor(size * 1000) / 1000) }); // older browsers do not know it, and scroll
    }
  }

  return {
    fit() {
      if (tooWide()) {
        wrap();
        shrink();
      }
      return before.size > 0;
    },
    undo() {
      for (const [element, style] of before) {
        if (style === null) {
          element.removeAttribute("style");
        } else {
          element.setAttribute("style", style);
        }
      }
      before.clear();
    },
  };
}
