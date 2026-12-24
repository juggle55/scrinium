import { notify } from "./actions";
import { api, ApiError, requestForm, type Account, type Address, type Draft, type DraftContent, type NewDraft, type Sender, type Upload } from "./api";
import { language, t } from "./i18n";
import { draftsQuery, outboxQuery } from "./queries";
import type { Range } from "./richText.ts";
import { navigate } from "./router";
import { queryClient } from "./session";

let origin = "/";

/** Creates a draft, or goes on with one from elsewhere, and opens it. */
export async function compose(what: NewDraft) {
  openDraft((await api.createDraft({ ...what, language })).id);
}

/** Creates a draft to somebody and opens it. */
export async function composeTo(accountId: number, to: Address) {
  const { id, senderId, cc, bcc, subject, text, rich } = await api.createDraft({ mode: "new", accountId, language });
  await api.updateDraft(id, { accountId, senderId, to: `${formatAddress(to)}, `, cc, bcc, subject, text, rich });
  openDraft(id);
}

/** As it is written in a field for recipients. */
export function formatAddress({ name, addr }: Address): string {
  if (!name) {
    return addr;
  }
  return /^[\p{L}\p{N}\p{M} '-]*$/u.test(name) ? `${name} <${addr}>` : `"${name.replace(/["\\]/g, "\\$&")}" <${addr}>`;
}

/** The addresses to choose from: those of accounts in use, and the one a draft already has. */
export const possibleSenders = (accounts: Account[] | undefined, current: number): (Sender & { accountId: number })[] =>
  (accounts ?? []).flatMap((a) =>
    a.senders.filter((s) => a.enabled || s.id === current).map((s) => ({ ...s, accountId: a.id })),
  );

/** How the field "From" shows an address. */
export const senderLabel = ({ name, address }: Sender) => (name ? `${name} <${address}>` : address);

/** The account to send from if nothing else decides: the first one in use. */
export const defaultSender = (accounts?: Account[]) => (accounts?.find((a) => a.enabled) ?? accounts?.[0])?.id;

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

/** Where the cursor was in a text that was just sent: in plain or in formatted text. */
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

/** Attaches a file to a draft. */
export function attachFile(draftId: number, file: File): Promise<Upload> {
  const form = new FormData();
  form.append("draftId", String(draftId)); // the server expects it first
  form.append("file", file);
  return requestForm(api.uploadUrl(), form);
}

/** Loads a draft, with changes that could not be stored. */
export async function loadDraft(id: number): Promise<Draft> {
  await running;
  let draft = await api.getDraft(id);
  if (draft.id !== id && unsaved.has(id)) {
    // Another program has changed it, but there is something here, too. Then there are two.
    await saveDraft(id);
    draft = await api.getDraft(id);
  }
  return { ...draft, ...unsaved.get(draft.id) };
}
