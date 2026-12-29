import { notify } from "../actions";
import { api, type AddressBook, type Contact } from "../api";
import { say, t } from "../i18n";
import { contactsQuery, reloadContacts } from "../queries";
import { navigate, pageState } from "../router";
import { queryClient } from "../session";
import { changed, contactPath } from "./edit.ts";

/** Moves a contact to another address book. It shows at once, and can be undone by moving it back. */
export async function moveContact({ id, name }: Pick<Contact, "id" | "name">, to: AddressBook, from?: AddressBook) {
  const shown = name || t.contacts.noName;
  await queryClient.cancelQueries({ queryKey: contactsQuery.queryKey });
  queryClient.setQueryData(contactsQuery.queryKey, (old) => old?.map((c) => (c.id === id ? { ...c, addressBookId: to.id } : c)));
  try {
    const { etag } = await api.getContact(id);
    const { contact, warning } = await api.updateContact(id, { etag, addressBookId: to.id });
    changed(contact);
    // It is another one for the server. If it is open, it stays so.
    if (window.location.pathname === contactPath(id)) {
      navigate(contactPath(contact.id), { replace: true, state: pageState() });
    }
    // With a warning, it is in both.
    notify(warning ? say(warning) : t.contacts.nowIn({ name: shown, place: to.name }), !!warning, warning || !from ? undefined : () => void moveContact(contact, from));
  } catch (err) {
    notify(t.contacts.notMoved({ name: shown, reason: (err as Error).message }), true);
    reloadContacts();
  }
}
