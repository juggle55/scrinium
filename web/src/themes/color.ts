// Calculating with colours: how well one can be read on another, and shades of a
// colour that somebody chose. Without React and without the browser, for the tests.

type RGB = [number, number, number];

/** The colour of a "#rrggbb", also of one with transparency at its end. Undefined for anything else. */
export function parse(color: string): RGB | undefined {
  const hex = /^#([\da-f]{6})([\da-f]{2})?$/i.exec(color)?.[1];
  return hex ? [0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16)) as RGB : undefined;
}

const format = (rgb: number[]) => `#${rgb.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`;

/** From 0 for black to 1 for white, as WCAG defines it. */
export function luminance(color: string): number {
  const [r, g, b] = (parse(color) ?? [0, 0, 0]).map((v) => {
    const c = v / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** From 1 for the same colour to 21 for black on white. */
export function contrast(a: string, b: string): number {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y);
  return (high + 0.05) / (low + 0.05);
}

/** So much of one colour (0 to 1) on top of another, as "bg-accent/15" paints it. */
export function over(color: string, share: number, below: string): string {
  const [top, bottom] = [parse(color) ?? [0, 0, 0], parse(below) ?? [0, 0, 0]];
  return format(top.map((v, i) => v * share + bottom[i] * (1 - share)));
}

/** Black or white, whichever reads better on a colour. */
export const readableOn = (color: string) => (luminance(color) > 0.179 ? "#000000" : "#ffffff");

/** The same hue with another lightness, from 0 for black to 1 for white, and fuller or not. */
function withLightness(color: string, change: (lightness: number) => number, fuller: number): string {
  const [r, g, b] = parse(color)!.map((v) => v / 255);
  const [max, min] = [Math.max(r, g, b), Math.min(r, g, b)];
  const range = max - min;
  const before = (max + min) / 2;
  const saturation = range === 0 ? 0 : Math.min(1, (fuller * range) / (1 - Math.abs(2 * before - 1)));
  const hue = range === 0 ? 0 : max === r ? (g - b) / range + 6 : max === g ? (b - r) / range + 2 : (r - g) / range + 4; // in sixths
  const lightness = change(before);
  const width = saturation * Math.min(lightness, 1 - lightness);
  return format([0, 8, 4].map((n) => {
    const k = (n + hue * 2) % 12;
    return 255 * (lightness - width * Math.max(-1, Math.min(k - 3, 9 - k, 1)));
  }));
}

/**
 * The colour itself if it has at least this contrast to all of the others.
 * Otherwise the closest shade of it that has: darker on light ones, lighter on
 * dark ones.
 */
export function shade(color: string, on: string[], least: number): string {
  const start = parse(color) ? color.slice(0, 7).toLowerCase() : "#808080";
  const worst = (c: string) => Math.min(...on.map((o) => contrast(c, o)));
  const end = worst("#000000") > worst("#ffffff") ? 0 : 1;
  for (let share = 0; share < 1; share += 0.01) {
    // Light shades look pale otherwise.
    const candidate = share === 0 ? start : withLightness(start, (l) => l + (end - l) * share, end ? 1.35 : 1);
    if (worst(candidate) >= least) {
      return candidate;
    }
  }
  return end === 0 ? "#000000" : "#ffffff";
}
