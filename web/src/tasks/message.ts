// A task that was made of a message leads back to it by its Message-ID, wherever it is by then.

const start = "/message/";

/** The address of a message for a task. Empty if it has no id. */
export const linkTo = (ref: string) => (ref ? `${window.location.origin}${start}${encodeURIComponent(ref)}` : "");

/** The path here that an address leads to, if it is that of a message. */
export function messageOf(url: string): string | undefined {
  try {
    const { pathname, origin } = new URL(url);
    return origin === window.location.origin && refOf(pathname) ? pathname : undefined;
  } catch {
    return undefined;
  }
}

export function refOf(path: string): string | undefined {
  try {
    return path.startsWith(start) ? decodeURIComponent(path.slice(start.length)) || undefined : undefined;
  } catch {
    return undefined;
  }
}
