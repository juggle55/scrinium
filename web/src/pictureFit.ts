// How a picture goes into the round button of an account. This file needs nothing of the browser.

export type Fit = {
  /** The part of the picture that the button shows, as a circle in its pixels. */
  x: number;
  y: number;
  radius: number;
  /** What is around the picture, if it has a ground of its own. Otherwise that is the colour of the account. */
  ground?: string;
};

/** Below this, nobody sees anything. */
const faint = 8;
/** Colours that differ less are the same, as files such as JPEG change them a little. */
const near = 14;
/** What has corners gets some room around it. */
const room = 1.08;

/**
 * Finds what is drawn in a picture (RGBA, line by line), and the smallest circle around it, so that nothing of a logo is cut
 * off. A photo fills the button with its middle. Undefined if there is nothing to see.
 */
export function fitOf(data: ArrayLike<number>, width: number, height: number): Fit | undefined {
  const at = (x: number, y: number) => (y * width + x) * 4;
  let clear = false;
  for (let i = 3; i < data.length && !clear; i += 4) {
    clear = data[i] < 250;
  }
  const corners = [at(0, 0), at(width - 1, 0), at(0, height - 1), at(width - 1, height - 1)];
  const like = (i: number, j: number) => [0, 1, 2].every((c) => Math.abs(data[i + c] - data[j + c]) <= near);
  const [first] = corners;
  if (!clear && !corners.every((c) => like(c, first))) {
    return { x: width / 2, y: height / 2, radius: Math.min(width, height) / 2 }; // a photo
  }
  const drawn = clear ? (i: number) => data[i + 3] > faint : (i: number) => !like(i, first);

  let [left, right, top, bottom, count] = [width, -1, height, -1, 0];
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if (drawn(at(x, y))) {
        [left, right, top, bottom] = [Math.min(left, x), Math.max(right, x), Math.min(top, y), Math.max(bottom, y)];
        count++;
      }
    }
  }
  const ground = clear ? undefined : `#${[0, 1, 2].map((c) => data[first + c].toString(16).padStart(2, "0")).join("")}`;
  if (count === 0) {
    return clear ? undefined : { x: width / 2, y: height / 2, radius: Math.min(width, height) / 2, ground };
  }
  const [x, y] = [(left + right + 1) / 2, (top + bottom + 1) / 2];
  let far = 0;
  for (let py = top; py <= bottom; py++) {
    for (let px = left; px <= right; px++) {
      if (drawn(at(px, py))) {
        far = Math.max(far, Math.hypot(px + 0.5 - x, py + 0.5 - y));
      }
    }
  }
  const round = clear && count > 0.95 * Math.PI * far ** 2;
  return { x, y, radius: Math.max(1, far * (round ? 1 : room)), ground };
}
