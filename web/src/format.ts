/** The date and time of something. */
export const dateTime = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });

/** The time for today, otherwise the date; the year only if it is another. */
export function shortDate(iso: string): string {
  const date = new Date(iso);
  const now = new Date();
  if (date.toDateString() === now.toDateString()) {
    return date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  }
  return date.toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: date.getFullYear() === now.getFullYear() ? undefined : "numeric",
  });
}

export function fileSize(bytes: number): string {
  if (bytes < 1000) {
    return `${bytes} B`;
  }
  const units = ["kB", "MB"];
  const large = bytes >= 999_500;
  return `${(bytes / (large ? 1e6 : 1e3)).toLocaleString(undefined, { maximumFractionDigits: large ? 1 : 0 })} ${units[Number(large)]}`;
}
