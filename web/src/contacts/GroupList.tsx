import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import type { ContactGroup } from "../api";
import { useFold } from "../closedLists";
import { locale, t } from "../i18n";
import { Lock } from "../parts";
import { groupsQuery } from "../queries";
import { navigate } from "../router";
import { errorText } from "../ui/classes";
import { FolderRow } from "../ui/FolderRow";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { Menu, type MenuItem } from "../ui/Menu";
import { useCollections } from "../useShares";
import { askToDelete, askToForget, chooseGroup, useBooks, useChosenGroup } from "./changeGroups";
import { groupKey, sortGroups } from "./groups.ts";

/** What can be done with a group besides writing to it. Without the right to, nothing. */
export function useGroupItems() {
  const books = useBooks();
  return (group: ContactGroup): MenuItem[] => {
    const members: MenuItem = { label: t.groups.members, icon: "users", onSelect: () => showDialog({ kind: "groupMembers", group }) };
    if (!group.id) {
      return books.some((b) => !b.readOnly) ? [members] : [];
    }
    if (books.find((b) => b.id === group.addressBookId)?.readOnly !== false) {
      return [];
    }
    return [
      members,
      { label: t.groups.rename, icon: "drafts", onSelect: () => showDialog({ kind: "group", group }) },
      ...(group.unknown > 0 ? [{ label: t.groups.forgetUnknown, onSelect: () => askToForget(group) }] : []),
      { label: t.groups.delete, icon: "trash", tone: "danger", group: true, onSelect: () => askToDelete(group) },
    ];
  };
}

/** The groups in the column, below the address books. */
export default function GroupList({ elsewhere = false }: { /** Something else of the column is open, and no list. */ elsewhere?: boolean }) {
  const usable = useCollections("addressbook");
  const { data, error } = useQuery({ ...groupsQuery, enabled: usable });
  const { open, onToggle } = useFold("groups")();
  const books = useBooks();
  const chosen = useChosenGroup();
  const itemsOf = useGroupItems();
  const hidden = new Set(books.filter((b) => b.hidden).map((b) => b.id));
  const groups = sortGroups(data?.filter((g) => !hidden.has(g.addressBookId)) ?? [], locale);
  const showGroup = (g: ContactGroup | undefined) => {
    chooseGroup(g);
    if (elsewhere) {
      navigate("/contacts");
    }
  };
  const canCreate = books.some((b) => !b.readOnly);
  if (!usable || (groups.length === 0 && !canCreate && !error)) {
    return null;
  }
  return (
    <section aria-label={t.groups.title} className="pt-2">
      <div className="flex items-center justify-between">
        <h2 className="min-w-0 flex-1 text-13 font-semibold text-muted">
          <button type="button" aria-expanded={open} onClick={onToggle} className="flex min-h-11 w-full items-center gap-2 rounded-row px-2.5 text-left hover:bg-selected/50 max-md:min-h-12">
            <span className="min-w-0 flex-1 truncate">{t.groups.title}</span>
            <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
          </button>
        </h2>
        {canCreate && <IconButton icon="add" iconSize={18} label={t.groups.create} tone="plain" onClick={() => showDialog({ kind: "group" })} />}
      </div>
      {error && <p className={`px-2.5 pb-1 text-12 ${errorText}`}>{t.groups.failed({ reason: error.message })}</p>}
      {open && groups.length > 0 && (
        <>
          <FolderRow name={t.groups.all} icon="contacts" tone="contacts" current={!chosen && !elsewhere} onSelect={() => showGroup(undefined)} menu={null} />
          {groups.map((g) => {
            const items = itemsOf(g);
            const n = g.members.length + g.addresses.length;
            const book = books.find((b) => b.id === g.addressBookId);
            return (
              <FolderRow
                key={groupKey(g)}
                name={g.name}
                icon="users"
                tone="plain"
                count={n}
                countKind="quiet"
                countLabel={t.groups.count({ n })}
                current={!elsewhere && !!chosen && groupKey(chosen) === groupKey(g)}
                onSelect={() => showGroup(g)}
                menu={
                  items.length > 0 ? (
                    <Menu narrow items={items} label={t.groups.menu({ name: g.name })}>
                      {(trigger) => <IconButton icon="more" label={t.groups.menu({ name: g.name })} iconSize={16} {...trigger} />}
                    </Menu>
                  ) : null
                }
              >
                {book?.readOnly && <Lock label={t.collections.readOnly} />}
              </FolderRow>
            );
          })}
        </>
      )}
    </section>
  );
}
