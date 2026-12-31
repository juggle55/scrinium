/** What a browser calls itself, in a form that people recognise. */
export function deviceName(userAgent: string, touchPoints: number): string {
  const first = (names: [string, RegExp][]) => names.find(([, pattern]) => pattern.test(userAgent))?.[0];
  const browser = first([
    ["Edge", /Edg(e|A|iOS)?\//],
    ["Opera", /OPR\//],
    ["Samsung Internet", /SamsungBrowser\//],
    ["Firefox", /Firefox\/|FxiOS\//],
    ["Chrome", /Chrom(e|ium)\/|CriOS\//],
    ["Safari", /Safari\//],
  ]);
  const system = first([
    ["iPhone", /iPhone/],
    ["iPad", /iPad/],
    ["Android", /Android/],
    [touchPoints > 1 ? "iPad" : "Mac", /Macintosh/],
    ["Windows", /Windows/],
    ["ChromeOS", /CrOS/],
    ["Linux", /Linux/],
  ]);
  return [browser, system].filter(Boolean).join(", ");
}

/** What a passkey or a login of this browser is called. */
export const thisBrowser = () => deviceName(navigator.userAgent, navigator.maxTouchPoints);
