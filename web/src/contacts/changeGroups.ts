// Changing groups of contacts, and writing to them.

import { MutationObserver, mutationOptions, useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender } from "../accounts.ts";
import { notify, notifyLater, showDialog } from "../actions";
import { api, type Address, type AddressBook, type Contact, type ContactGroup } from "../api";
import { composeTo } from "../drafts";
import { nameList } from "../format";
import { t } from "../i18n";
import { accountsQuery, addressBooksQuery, contactsQuery, groupsQuery, reloadContacts } from "../queries";
import { closeDrawer } from "../router";
import { queryClient } from "../session";
import { createStore } from "../store";
import { groupKey, many, peopleOf, withMember } from "./groups.ts";

/** The group or the address book that the list shows, until the page is loaded again. Without one, it shows all contacts. */
const chosen = createStore<{ group?: string; book?: number }>({});

export function chooseGroup(group: Pick<ContactGroup, "id" | "name">) {
  chosen.set({ group: groupKey(group) });
  closeDrawer();
}

export function chooseBook(book: number) {
  chosen.set({ book });
  closeDrawer();
}

export function chooseAll() {
  chosen.set({});
  closeDrawer();
}

/** The address book that is chosen, as it is now. */
export function useChosenBook(): AddressBook | undefined {
  const { book } = chosen.use();
  const books = useQuery({ ...addressBooksQuery, enabled: book !== undefined }).data?.addressBooks;
  return book === undefined ? undefined : books?.find((b) => b.id === book);
}

/** The group that is chosen, as it is now. */
export function useChosenGroup(): ContactGroup | undefined {
  const key = chosen.use().group;
  const groups = useQuery({ ...groupsQuery, enabled: key !== undefined }).data;
  return key === undefined ? undefined : groups?.find((g) => groupKey(g) === key);
}

type Membership = { group: ContactGroup; contact: Pick<Contact, "id">; member: boolean };

const mutationKey = ["membership"];
const membership = mutationOptions({
  mutationKey,
  scope: { id: "membership" },
  onMutate: async ({ group, contact, member }: Membership) => {
    await queryClient.cancelQueries({ queryKey: groupsQuery.queryKey });
    queryClient.setQueryData(groupsQuery.queryKey, (old) => old?.map((g) => (groupKey(g) === groupKey(group) ? withMember(g, contact.id, member) : g)));
  },
  mutationFn: ({ group, contact, member }: Membership) =>
    group.id ? api.updateContactGroup(group.id, member ? { add: [contact.id] } : { remove: [contact.id] }) : api.setContactCategory(contact.id, { name: group.name, member }),
  onError: (err) => notify(t.thatFailed({ reason: err.message }), true),
  onSettled: () => {
    if (queryClient.isMutating({ mutationKey }) === 1) { // only this one
      reloadContacts();
    }
  },
});

/** Puts a contact into a group, or takes it out. It shows at once, and one change follows the other. */
export const useMembership = () => useMutation(membership);

/** The same for one that was dropped on the group. Says so, and offers to undo it. */
export async function putInto(group: ContactGroup, contact: Pick<Contact, "id" | "name">) {
  const change = new MutationObserver(queryClient, membership);
  const texts = { name: contact.name || t.contacts.noName, place: group.name };
  const takeOut = () => change.mutate({ group, contact, member: false }).then(() => notify(t.contacts.notIn(texts)), said);
  await change.mutate({ group, contact, member: true }).then(() => notify(t.contacts.nowIn(texts), false, () => void takeOut()), said);
}

/** The mutation has a notice for what went wrong. */
const said = () => {};

/** Deletes a group, and offers to undo it. */
export function askToDelete(group: ContactGroup) {
  const run = async () => {
    try {
      const { undo } = await api.deleteContactGroup(group.id);
      notify(t.groups.deleted({ name: group.name }), false, () => void restore(undo));
    } catch (err) {
      notify(t.form.notRemoved({ reason: (err as Error).message }), true);
    }
    reloadContacts();
  };
  showDialog({ kind: "confirm", title: t.groups.deleteTitle({ name: group.name }), text: t.groups.deleteText, button: t.groups.delete, run: () => void run() });
}

async function restore(undo: string) {
  const tell = notifyLater();
  try {
    await api.undoDeleteContactGroup({ undo });
    tell(t.groups.restored);
  } catch (err) {
    tell(t.form.notRestored({ reason: (err as Error).message }), true);
  }
  reloadContacts();
}

export function askToForget(group: ContactGroup) {
  const run = () =>
    api.updateContactGroup(group.id, { forgetUnknown: true }).catch((err: Error) => notify(t.thatFailed({ reason: err.message }), true)).finally(reloadContacts);
  showDialog({ kind: "confirm", title: t.groups.forgetTitle, text: t.groups.forgetText, button: t.groups.forgetUnknown, run: () => void run() });
}

/** Finds the people of a group, and says who has no address. */
export async function loadPeople(group: ContactGroup): Promise<Address[]> {
  const { people, without } = peopleOf(group, await queryClient.fetchQuery(contactsQuery));
  if (people.length === 0) {
    notify(t.groups.noAddresses, true);
  } else if (without.length > 0) {
    notify(t.groups.without({ names: nameList(without) }));
  }
  return people;
}

/** Whether they should see each other. With a few, nobody asks. */
export function askWhoSees(people: Address[], write: (hidden: boolean) => void) {
  if (people.length < many) {
    write(false);
    return;
  }
  showDialog({
    kind: "choose",
    title: t.groups.manyTitle({ n: people.length }),
    options: [
      { label: t.groups.hidden, run: () => write(true) },
      { label: t.groups.visible, run: () => write(false) },
    ],
  });
}

/** Opens the form for a message to everyone in a group. */
export function useWriteToGroup() {
  useQuery(accountsQuery); // so that they are there when someone writes
  return useMutation({
    mutationFn: async (group: ContactGroup) => {
      const sender = defaultSender(await queryClient.ensureQueryData(accountsQuery));
      if (sender === undefined) {
        throw new Error(t.contacts.noAccount);
      }
      const people = await loadPeople(group);
      if (people.length > 0) {
        askWhoSees(people, (hidden) => void composeTo(sender, people, hidden).catch(failed));
      }
    },
    onError: failed,
  });
}

const failed = (err: Error) => notify(t.contacts.writeFailed({ reason: err.message }), true);

/** The address books that groups and contacts are in. */
export const useBooks = () => useQuery(addressBooksQuery).data?.addressBooks ?? [];
