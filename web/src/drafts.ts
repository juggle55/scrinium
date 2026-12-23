import { api, type Draft, type DraftContent, type NewDraft } from "./api";
import { language } from "./i18n";
import { navigate } from "./router";

let origin = "/";

/** Creates a draft and opens it. */
export async function compose(what: NewDraft) {
  openDraft((await api.createDraft({ ...what, language })).id);
}

export function openDraft(id: number) {
  if (!window.location.pathname.startsWith("/compose/")) {
    origin = window.location.pathname;
  }
  navigate(`/compose/${id}`);
}

/** Goes back to where the user started to write. */
export function closeDraft() {
  navigate(origin, { replace: true });
}

// What is not stored on the server yet outlives the page that edits it, so
// that leaving while the server cannot be reached loses nothing.
const unsaved = new Map<number, DraftContent>();
let running: Promise<unknown> = Promise.resolve();

export function remember(id: number, content: DraftContent) {
  unsaved.set(id, content);
}

export function forget(id: number) {
  unsaved.delete(id);
}

export const isUnsaved = (id: number) => unsaved.has(id);

/** Stores what is remembered of a draft, one request at a time. */
export function saveDraft(id: number): Promise<void> {
  const next = running.then(async () => {
    const content = unsaved.get(id);
    if (content) {
      await api.updateDraft(id, content);
      if (unsaved.get(id) === content) {
        unsaved.delete(id); // otherwise there are newer changes
      }
    }
  });
  running = next.catch(() => {});
  return next;
}

/** Loads a draft, with changes that could not be stored. */
export async function loadDraft(id: number): Promise<Draft> {
  await running;
  const draft = await api.draft(id);
  return { ...draft, ...unsaved.get(id) };
}
