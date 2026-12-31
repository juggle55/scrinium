// Opening, deleting and restoring contacts.

import { notify } from "../actions";
import { api, ApiError, type Address, type ContactDetails } from "../api";
import { t } from "../i18n";
import { contactKey, contactsQuery, reloadContacts } from "../queries";
import { navigate } from "../router";
import { queryClient } from "../session";
import { createKeeper } from "../unsaved";
import { findByAddress, splitName } from "./contacts.ts";
import type { Values } from "./form.ts";
import { photoChanged } from "./known";

/** What the form is for. It belongs to an entry in the history: "back" closes it. */
export type FormState = {
  /** Fills a new contact in, */
  prefill?: { firstName: string; lastName: string; email: string };
  /** into this address book, */
  book?: number;
  /** or this one is changed. */
  edit?: number;
  /** Input that was not saved when the form was closed, see contactKeeper. */
  restore?: number;
};
export type PageState = {
  form?: FormState;
  /** The contact was opened from the search, where closing it leads back to. */
  back?: boolean;
};

/** What a form was opened with, and what the user made of it. */
export type Input = { before: Values; values: Values; contact?: ContactDetails };

/** What a form was opened with. */
export const contactFormKey = ["contactForm"];

export const contactKeeper = createKeeper<Input>();

export const contactPath = (id: number) => `/contacts/${id}`;

export const openForm = (form: FormState, replace = false) =>
  navigate(form.edit === undefined ? "/contacts" : contactPath(form.edit), { replace, state: { form } satisfies PageState });

/** After a change, the page shows the result at once and not the old contact. */
export function changed(contact: ContactDetails) {
  queryClient.setQueryData([...contactKey, contact.id], contact);
  queryClient.removeQueries({ queryKey: [...contactFormKey, contact.id] }); // or a form that is opened right now begins with the old one
  photoChanged(contact);
  reloadContacts();
}

/** Shows the contact with this address, or the form for a new one. */
export async function showSender({ name, addr }: Address) {
  try {
    // Asks the server again if something has changed since the list was loaded.
    const contact = findByAddress(await queryClient.fetchQuery(contactsQuery), addr);
    if (contact) {
      navigate(contactPath(contact.id));
    } else {
      openForm({ prefill: { ...splitName(name.toLowerCase() === addr.toLowerCase() ? "" : name), email: addr } });
    }
  } catch (err) {
    notify(t.contacts.failed({ reason: reason(err) }), true);
  }
}

const reason = (err: unknown) => (err instanceof Error ? err.message : "");

/** Deletes a contact, and offers to undo it. Returns whether it is gone. */
export async function removeContact(c: ContactDetails): Promise<boolean> {
  try {
    const { undo } = await api.deleteContact(c.id, { etag: c.etag });
    notify(t.contactForm.removed, false, undo ? () => void restore(undo) : undefined);
    return true;
  } catch (err) {
    notify(t.form.notRemoved({ reason: reason(err) }), true);
    return err instanceof ApiError && err.refusal?.reason === "deleted";
  } finally {
    reloadContacts();
  }
}

async function restore(undo: string) {
  try {
    changed((await api.undoDeleteContact({ undo })).contact);
    notify(t.contactForm.restored);
  } catch (err) {
    notify(t.form.notRestored({ reason: reason(err) }), true);
    reloadContacts();
  }
}
