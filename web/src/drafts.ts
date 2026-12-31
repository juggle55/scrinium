import { notify } from "./actions";
import { api, ApiError, isBadRequest, isNotFound, isUnauthorized, sendFile, type Address, type Draft, type DraftContent, type NewDraft, type Template, type Upload, type User } from "./api";
import { language, t } from "./i18n";
import { shrink } from "./images.ts";
import { besideForm, draftPath, readPlace } from "./place.ts";
import { draftsQuery, outboxQuery } from "./queries";
import type { Range } from "./richText.ts";
import { drawerOpen, navigate, pageState } from "./router";
import { meKey, queryClient, setUser } from "./session";
import { createStore } from "./store";
import { createStoring } from "./storing.ts";

/**
 * What the entry of a form in the history remembers: the page it was opened from. Next to it
 * is the state of that page, so that the list stays as it is.
 */
export type PageState = { writing?: { path: string; /** That page is the entry before this one. */ below: boolean } };

/** Creates a draft, or goes on with one from elsewhere, and opens it. */
export async function compose(what: NewDraft) {
  openDraft((await api.createDraft({ ...what, language })).id);
}

/** The template that a new message starts with, until its form is there. */
const starts = new Map<number, Template>();
export function takeTemplate(id: number): Template | undefined {
  const template = starts.get(id);
  starts.delete(id);
  return template;
}

/** Creates a draft, and has its form insert a template. */
export async function composeWith(what: NewDraft, template: Template) {
  const { id } = await api.createDraft({ ...what, language });
  starts.set(id, template);
  openDraft(id);
}

/** Creates a draft to some people and opens it. If they are hidden, they do not see each other. */
export async function composeTo(accountId: number, people: Address[], hidden = false) {
  const draft = await api.createDraft({ mode: "new", accountId, language });
  await api.updateDraft(draft.id, { ...contentOf(draft), [hidden ? "bcc" : "to"]: people.map((p) => `${formatAddress(p)}, `).join("") });
  openDraft(draft.id);
}

/** As it is written in a field for recipients. */
export function formatAddress({ name, addr }: Address): string {
  if (!name) {
    return addr;
  }
  return /^[\p{L}\p{N}\p{M} '-]*$/u.test(name) ? `${name} <${addr}>` : `"${name.replace(/["\\]/g, "\\$&")}" <${addr}>`;
}

/** The state of the page without what the form needs. */
export function stateBesideForm(): object | null {
  const { writing: _, ...state } = (pageState() ?? {}) as PageState;
  return Object.keys(state).length > 0 ? state : null;
}

/** Opens the form on the page that is open, in the place of a message or a contact. There is one form at a time. */
export function openDraft(id: number) {
  const here = window.location.pathname;
  const path = draftPath(here, id);
  if (readPlace(here).draft === undefined) {
    navigate(path, { state: { ...stateBesideForm(), writing: { path: here, below: true } } satisfies PageState });
  } else {
    navigate(path, { replace: true, over: drawerOpen() ? 1 : 0, state: pageState() ?? {} });
  }
}

/** Shows again what was open before. */
export function closeDraft() {
  const { writing } = (pageState() ?? {}) as PageState;
  navigate(writing?.path ?? besideForm(window.location.pathname), {
    replace: true,
    over: (writing?.below ? 1 : 0) + (drawerOpen() ? 1 : 0),
    state: stateBesideForm(),
  });
}

/** For navigate, to open something else of the same list in the place of the form, and of what was open before it. */
export function insteadOfForm() {
  const { writing } = (pageState() ?? {}) as PageState;
  const { message, contact } = readPlace(writing?.path ?? "/");
  return { replace: true, over: writing?.below && (message ?? contact) !== undefined ? 1 : 0, state: stateBesideForm() };
}

/** Where the cursor was in a text that was just left or sent: in plain or in formatted text. */
export type Place = { plain?: [from: number, to: number]; rich?: Range };
const places = new Map<number, Place>();
export const rememberPlace = (id: number, place: Place) => places.set(id, place);

/** The place, for the draft that comes back. It is used once. */
export function takePlace(id: number): Place | undefined {
  const place = places.get(id);
  places.delete(id);
  return place;
}

/** Makes a draft again of a message that was just sent. */
export async function takeBack(outboxId: number) {
  try {
    openDraft((await api.editOutbox(outboxId)).draftId);
  } catch (err) {
    // The server has sent it a moment ago, or does it right now.
    const tooLate = err instanceof ApiError && (err.status === 404 || err.status === 409);
    notify(tooLate ? t.compose.tooLate : (err as Error).message, true);
  }
  void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
  void queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
}

// --- storing -----------------------------------------------------------------------

/** In ms. Tests set it, to store at once or never by itself. */
declare global {
  interface Window {
    scriniumSaveDelay?: number;
  }
}
const saveDelay = () => (import.meta.env.DEV ? window.scriniumSaveDelay : undefined) ?? 2000;

/** What the user edits. */
export const contentOf = ({ accountId, senderId, to, cc, bcc, subject, text, rich, remind, encrypt, sign }: Draft): DraftContent => ({ accountId, senderId, to, cc, bcc, subject, text, rich, remind, encrypt, sign });

const shelfName = "scrinium-unsaved";

/**
 * What is not stored on the server yet. It outlives the form, so that leaving it loses nothing.
 * If the server cannot be reached, it also outlives a reload, but not the window.
 */
export const storing = createStoring<Draft>({
  put: async (id, draft) => {
    try {
      // Whatever takes too long is sent again. Long texts may need more on a slow line.
      await api.updateDraft(id, contentOf(draft), AbortSignal.timeout(30_000 + (draft.rich ? 5 : 1) * draft.text.length));
    } catch (err) {
      if (isUnauthorized(err)) {
        setUser(null); // logged out elsewhere; the text waits for the same user
      }
      throw err;
    }
  },
  close: (id) => api.closeDraft(id),
  judge: (err) => (isNotFound(err) ? "gone" : isBadRequest(err) ? "refused" : "failed"),
  user: () => queryClient.getQueryData<User | null>(meKey)?.name,
  delay: saveDelay,
  readShelf() {
    try {
      return JSON.parse(sessionStorage.getItem(shelfName) ?? "null") ?? undefined;
    } catch {
      return undefined; // the browser allows no storage
    }
  },
  writeShelf(shelf) {
    try {
      if (shelf) {
        sessionStorage.setItem(shelfName, JSON.stringify(shelf));
      } else {
        sessionStorage.removeItem(shelfName);
      }
    } catch {
      // Too large, or not allowed. The browser asks before it closes the window.
    }
  },
  onStored: () => void queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey }),
});

/** Once, before anything is rendered: what the window does while something is not stored. */
export function keepWriting() {
  const store = () => {
    if (storing.anyUnsaved()) {
      storing.shelve();
      void storing.storeAll().catch(() => {}); // it is tried again
    }
  };
  window.addEventListener("beforeunload", (e) => {
    if (storing.anyUnsaved() || uploads.get().length > 0) {
      store();
      e.preventDefault();
    }
  });
  window.addEventListener("pagehide", store);
  // Switching to another app may be the last thing a phone lets us notice.
  document.addEventListener("visibilitychange", () => document.visibilityState === "hidden" && store());
  window.addEventListener("online", () => storing.resume());
}

/** How long whoever leaves the form waits for an answer of the server. */
const patience = 8000;

/** Stores a draft that is about to be left. Fails if that takes too long, or if nobody is logged in any more. */
export async function storeInTime(id: number): Promise<void> {
  let timer: number | undefined;
  const tooLong = new Promise<never>((_, reject) => {
    timer = window.setTimeout(() => reject(new Error(t.noServer)), patience);
  });
  try {
    await Promise.race([storing.store(id), tooLong]);
    if (!queryClient.getQueryData(meKey)) {
      throw new Error(t.noServer); // another request has noticed it first, and nothing was stored
    }
  } finally {
    window.clearTimeout(timer);
  }
}

/** Loads a draft, with changes that could not be stored. */
export async function loadDraft(id: number): Promise<Draft> {
  storing.resume();
  // First what is here, so that the answer has it. If another program has changed the draft
  // meanwhile, there are two from now on.
  if (storing.isUnsaved(id)) {
    await storing.store(id).catch(() => {});
  }
  await storing.idle();
  // It may be stored while the answer is on its way, and still be missing in it.
  const mine = storing.unsavedOf(id);
  let draft: Draft;
  try {
    draft = await api.getDraft(id);
  } catch (err) {
    if (!mine) {
      throw err;
    }
    if (isNotFound(err)) {
      storing.lose(id);
    }
    return mine;
  }
  return mine && draft.id === id ? { ...draft, ...contentOf(mine) } : draft;
}

/** Makes a new draft of a text whose own is gone, and opens it. Files have to be attached again. */
export async function keepAsNew(draft: Draft) {
  const { id } = await api.createDraft({ mode: "new", accountId: draft.accountId, language });
  await api.updateDraft(id, contentOf(draft));
  storing.forget(draft.id);
  openDraft(id);
}

// --- files -------------------------------------------------------------------------

/** A file on its way to the server. */
type Uploading = { key: number; draftId: number; name: string; size: number; /** 0 to 1. */ progress: number; cancel: () => void };

/** They go on when the form is left. */
export const uploads = createStore<Uploading[]>([]);
let lastKey = 0;

export const draftKey = (id: number) => ["draft", id];

/** What an open form shows as attached. */
export const changeFiles = (draftId: number, change: (files: Upload[]) => Upload[]) =>
  queryClient.setQueryData<Draft>(draftKey(draftId), (old) => old && { ...old, attachments: change(old.attachments) });

export const changeImages = (draftId: number, change: (images: Upload[]) => Upload[]) =>
  queryClient.setQueryData<Draft>(draftKey(draftId), (old) => old && { ...old, images: change(old.images) });

/** The files that images were made of, by their uploads, until the page is loaded again. */
const originals = new Map<number, File>();
export const originalOf = (upload: number) => originals.get(upload);

/** Stores an image for the text of a draft, smaller than it was. */
export async function addImage(draftId: number, file: File, onError: (text: string) => void): Promise<Upload | undefined> {
  const key = ++lastKey;
  const controller = new AbortController();
  const remove = () => uploads.set(uploads.get().filter((u) => u.key !== key));
  const cancel = () => {
    controller.abort();
    remove();
  };
  uploads.set([...uploads.get(), { key, draftId, name: file.name, size: file.size, progress: 0, cancel }]);
  try {
    const small = await shrink(file).catch(() => {
      throw new Error(t.editor.noImage);
    });
    controller.signal.throwIfAborted();
    const form = new FormData();
    form.append("draftId", String(draftId));
    form.append("image", small, "image"); // the name could say more than the picture
    const upload = await sendFile<Upload>(api.uploadUrl(), form, (progress) => uploads.set(uploads.get().map((u) => (u.key === key ? { ...u, progress } : u))), controller.signal);
    originals.set(upload.id, file);
    changeImages(draftId, (old) => [...old, upload]);
    return upload;
  } catch (err) {
    if (!controller.signal.aborted) {
      onError(`${file.name}: ${(err as Error).message}`);
    }
  } finally {
    remove();
  }
}

/** Attaches files to a draft, one after the other. */
export async function attachFiles(draftId: number, files: File[], onError: (text: string) => void) {
  const list = files.map((file) => ({ file, controller: new AbortController(), key: ++lastKey }));
  const patch = (key: number, progress: number) => uploads.set(uploads.get().map((u) => (u.key === key ? { ...u, progress } : u)));
  const remove = (key: number) => uploads.set(uploads.get().filter((u) => u.key !== key));
  uploads.set([
    ...uploads.get(),
    ...list.map(({ file, controller, key }) => ({
      key, draftId, name: file.name, size: file.size, progress: 0,
      cancel: () => {
        controller.abort();
        remove(key);
      },
    })),
  ]);
  for (const { file, controller, key } of list) {
    if (controller.signal.aborted) {
      continue;
    }
    const form = new FormData();
    form.append("draftId", String(draftId)); // the server expects it first
    form.append("file", file);
    try {
      const upload = await sendFile<Upload>(api.uploadUrl(), form, (progress) => patch(key, progress), controller.signal);
      changeFiles(draftId, (old) => [...old, upload]);
    } catch (err) {
      if (!controller.signal.aborted) {
        onError(`${file.name}: ${(err as Error).message}`);
      }
    }
    remove(key);
  }
  void queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
}
