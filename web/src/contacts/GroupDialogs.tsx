import { useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { closeDialog, showDialog } from "../actions";
import { api, type Contact, type ContactGroup } from "../api";
import { locale, t } from "../i18n";
import { Buttons, Modal } from "../Modal";
import { Failure } from "../parts";
import { contactsQuery, groupsQuery, reloadContacts } from "../queries";
import { queryClient } from "../session";
import { useCollectionLabel } from "../davStatus";
import { Button } from "../ui/Button";
import { Check, Field, Input, Select } from "../ui/Field";
import { SearchField } from "../ui/SearchField";
import { chooseGroup, useBooks, useMembership } from "./changeGroups";
import { filterContacts, searchable, secondLine, sortContacts } from "./contacts.ts";
import { canChange, groupKey, sortGroups } from "./groups.ts";

/** Creates a group, and goes on with its members. Or gives one another name. */
export function GroupDialog({ group }: { group?: ContactGroup }) {
  const label = useCollectionLabel();
  const books = useBooks().filter((b) => !b.readOnly);
  const [name, setName] = useState(group?.name ?? "");
  const [book, setBook] = useState<number>();
  const addressBookId = book ?? (books.find((b) => !b.hidden) ?? books[0])?.id;
  const save = useMutation({
    mutationFn: async () => {
      if (group) {
        await api.updateContactGroup(group.id, { name });
        return undefined;
      }
      return (await api.createContactGroup({ addressBookId, name, members: [] })).id;
    },
    onSuccess: async (id) => {
      if (id !== undefined) {
        // The list has to know it before it can be chosen.
        await queryClient.invalidateQueries({ queryKey: groupsQuery.queryKey });
        const created = queryClient.getQueryData(groupsQuery.queryKey)?.find((g) => g.id === id);
        closeDialog();
        if (created) {
          chooseGroup(created);
          showDialog({ kind: "groupMembers", group: created });
        }
      } else {
        closeDialog();
      }
      reloadContacts();
    },
  });
  return (
    <Modal title={group ? t.groups.rename : t.groups.create}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (group && name.trim() === group.name) {
            closeDialog();
          } else {
            save.mutate();
          }
        }}
      >
        <Field label={t.groups.name}>
          <Input required autoFocus maxLength={250} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        {!group && books.length > 1 && (
          <Field label={t.groups.book}>
            <Select value={addressBookId} onChange={(e) => setBook(Number(e.target.value))}>
              {books.map((b) => (
                <option key={b.id} value={b.id}>
                  {label(b)}
                </option>
              ))}
            </Select>
          </Field>
        )}
        {save.isError && <Failure>{save.error.message}</Failure>}
        <Buttons>
          <Button type="submit" kind="main" disabled={save.isPending || !name.trim() || (!group && addressBookId === undefined)}>
            {group ? t.save : t.groups.createButton}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}

const shownAtOnce = 100;

/** All contacts that can be in a group, with a box for each. Every click counts at once. */
export function GroupMembers({ group: given }: { group: ContactGroup }) {
  const group = useQuery(groupsQuery).data?.find((g) => groupKey(g) === groupKey(given)) ?? { ...given, members: [] };
  const contacts = useQuery(contactsQuery).data;
  const books = useBooks();
  const [filter, setFilter] = useState("");
  const change = useMembership();
  // Members come first, as they were when the dialog was opened: nothing jumps away under the mouse.
  const [first] = useState(() => new Set(given.members));
  const all = useMemo(() => {
    const possible = sortContacts(contacts?.filter((c) => first.has(c.id) || canChange(given, c, books)) ?? [], "last", locale);
    return [...possible.filter((c) => first.has(c.id)), ...possible.filter((c) => !first.has(c.id))].map(searchable);
  }, [contacts, books]);
  const found = useMemo(() => filterContacts(all, filter), [all, filter]);
  return (
    <Modal title={t.groups.membersOf({ name: given.name })}>
      <SearchField label={t.groups.find} placeholder={t.groups.find} autoFocus autoComplete="off" maxLength={200} value={filter} onChange={(e) => setFilter(e.target.value)} />
      <ul aria-label={t.contacts.title} className="-mx-2 h-80 max-h-[45vh] overflow-y-auto">
        {found.slice(0, shownAtOnce).map((c) => (
          <li key={c.id} className="rounded-row px-2 hover:bg-selected/40">
            <Check checked={group.members.includes(c.id)} disabled={!canChange(group, c, books)} onChange={(e) => change.mutate({ group, contact: c, member: e.target.checked })}>
              <span className="min-w-0">
                <span className="block truncate">{c.name || t.contacts.noName}</span>
                {secondLine(c) && <span className="block truncate text-13 text-muted">{secondLine(c)}</span>}
              </span>
            </Check>
          </li>
        ))}
        {contacts && found.length === 0 && <li className="p-2 text-14 text-muted">{t.groups.noMatch}</li>}
      </ul>
      {found.length > shownAtOnce && <p className="text-13 text-muted">{t.groups.tooMany({ n: found.length - shownAtOnce })}</p>}
      <Buttons close={t.close} />
    </Modal>
  );
}

/** The same the other way round: the groups of one contact. */
export function GroupsOf({ contact }: { contact: Contact }) {
  const groups = sortGroups(useQuery(groupsQuery).data ?? [], locale);
  const books = useBooks();
  const change = useMembership();
  const possible = groups.filter((g) => canChange(g, contact, books));
  return (
    <Modal title={t.groups.changeOf({ name: contact.name || t.contacts.noName })}>
      {possible.length === 0 && <p className="text-14 text-muted">{t.groups.none}</p>}
      <ul className="max-h-[50vh] overflow-y-auto">
        {possible.map((group) => (
          <li key={groupKey(group)}>
            <Check checked={group.members.includes(contact.id)} onChange={(e) => change.mutate({ group, contact, member: e.target.checked })}>
              <span className="min-w-0 break-words">{group.name}</span>
            </Check>
          </li>
        ))}
      </ul>
      <Buttons close={t.close} />
    </Modal>
  );
}
