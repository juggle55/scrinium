// Asking for the passphrase of the user's key, and files with keys.

import { showDialog } from "./actions";
import { ApiError } from "./api";

export const needsPassphrase = (err: unknown): boolean => err instanceof ApiError && err.code === "unlockFirst";

/** Asks for the passphrase, if that is what is missing, and then does something again. */
export function unlockFirst(err: unknown, run: () => void): boolean {
  if (!needsPassphrase(err)) {
    return false;
  }
  showDialog({ kind: "passphrase", run });
  return true;
}

/** Offers a file for saving. It is only in this page until then. */
export function saveFile(name: string, text: string) {
  const link = document.createElement("a");
  link.href = `data:application/octet-stream;charset=utf-8,${encodeURIComponent(text)}`;
  link.download = name;
  link.click();
}
