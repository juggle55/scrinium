import { notify } from "./actions";
import { t } from "./i18n";

/** Copies a text, and says in the status line whether that worked. */
export async function copy(text: string) {
  const done = await write(text);
  notify(done ? t.copied({ text }) : t.notCopied, !done);
}

async function write(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return writeOld(text); // without HTTPS, browsers have no clipboard, and some ask first
  }
}

/** The way from before there was a clipboard, which works everywhere. */
function writeOld(text: string): boolean {
  let done = false;
  const onCopy = (e: ClipboardEvent) => {
    e.preventDefault();
    e.stopPropagation(); // the editor for messages listens, too
    e.clipboardData?.setData("text/plain", text);
    done = true;
  };
  document.addEventListener("copy", onCopy, true);
  try {
    return document.execCommand("copy") && done;
  } catch {
    return false;
  } finally {
    document.removeEventListener("copy", onCopy, true);
  }
}
