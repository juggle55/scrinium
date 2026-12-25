import { notify } from "./actions";
import { t } from "./i18n";

/** Copies a text, and says in the status line whether that worked. said is for a text that should not show there. */
export async function copy(text: string, said = t.copied({ text })) {
  const done = await write(text);
  notify(done ? said : t.notCopied, !done);
}

async function write(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return writeOld(text); // without HTTPS, browsers have no clipboard, and some ask first
  }
}

/** The way from before there was a clipboard: it copies what is selected in a field. */
function writeOld(text: string): boolean {
  const before = document.activeElement;
  const field = document.createElement("textarea");
  field.value = text;
  field.readOnly = true; // phones would show their keyboard
  field.className = "fixed top-0 left-0 opacity-0";
  document.body.append(field);
  try {
    field.select();
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    field.remove();
    if (before instanceof HTMLElement) {
      before.focus({ preventScroll: true });
    }
  }
}
