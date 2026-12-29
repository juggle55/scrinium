import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { AccountSections, inAccount } from "../AccountSections";
import { showDialog } from "../actions";
import { api, type AddressBook } from "../api";
import { DropRow } from "../DropRow";
import { t } from "../i18n";
import { Lock } from "../parts";
import { addressBooksQuery, reloadShares, updateNow } from "../queries";
import { navigate } from "../router";
import { FolderRow } from "../ui/FolderRow";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { chooseAll, chooseBook, useChosenBook, useChosenGroup } from "./changeGroups";

const sum = (books: AddressBook[]) => books.reduce((n, b) => n + b.contacts, 0);

type Props = {
  /** Something else of the column is open, and no list. */
  elsewhere?: boolean;
  /** The groups, between one's own address books and those of others. */
  children?: ReactNode;
};

/** All contacts, and below that the address books by account. One that is chosen shows only its own. */
export default function AddressBookList({ elsewhere = false, children }: Props) {
  const { data } = useQuery(addressBooksQuery);
  const book = useChosenBook();
  const group = useChosenGroup();
  const choose = (what: () => void) => () => {
    what();
    if (elsewhere) {
      navigate("/contacts");
    }
  };
  if (!data) {
    return null;
  }
  const all = sum(data.addressBooks.filter((b) => !b.hidden));
  return (
    <>
      <FolderRow
        name={t.groups.all}
        icon="contacts"
        tone="contacts"
        count={all}
        countKind="quiet"
        countLabel={t.contacts.count({ n: all })}
        current={!book && !group && !elsewhere}
        onSelect={choose(chooseAll)}
        menu={null}
      />
      <div className="mt-3 border-t border-line pt-3">
        <AccountSections
          kind="addressbook"
          items={data.addressBooks}
          statuses={data.statuses}
          row={(b) => <BookRow key={b.id} book={b} current={!elsewhere && book?.id === b.id} onSelect={choose(() => chooseBook(b.id))} />}
          create={{ label: t.addressBook.create, run: (accountId) => showDialog({ kind: "addressBook", accountId }) }}
          count={{ of: sum, label: (n) => t.contacts.count({ n }) }}
        >
          {children}
        </AccountSections>
      </div>
    </>
  );
}

function BookRow({ book: b, current, onSelect }: { book: AddressBook; current: boolean; onSelect: () => void }) {
  /** Whether "All contacts" has its contacts, and the calendar their birthdays. Shows at once, and what the server says later. */
  const hide = () =>
    void updateNow(
      addressBooksQuery.queryKey,
      (old) => ({ ...old, addressBooks: old.addressBooks.map((x) => (x.id === b.id ? { ...x, hidden: !b.hidden } : x)) }),
      () => (b.owner ? api.changeReceived(b.owner.shareId, { hidden: !b.hidden }).finally(reloadShares) : api.updateAddressBook(b.id, { hidden: !b.hidden })),
    );
  return (
    <DropRow
      target={{ addressBook: b.id }}
      name={b.name}
      icon="addressBook"
      tone="contacts"
      depth={inAccount}
      count={b.contacts}
      countKind="quiet"
      countLabel={t.contacts.count({ n: b.contacts })}
      current={current}
      onSelect={onSelect}
      menu={
        <Menu
          narrow
          label={t.addressBook.more({ name: b.name })}
          items={[
            ...(b.owner ? [] : [{ label: t.addressBook.change, icon: "drafts" as const, onSelect: () => showDialog({ kind: "addressBook", addressBook: b }) }]),
            { label: b.hidden ? t.addressBook.show : t.addressBook.hide, icon: "contacts" as const, onSelect: hide },
          ]}
        >
          {(trigger) => <IconButton icon="more" iconSize={16} label={t.addressBook.more({ name: b.name })} {...trigger} />}
        </Menu>
      }
    >
      {b.readOnly && <Lock label={t.collections.readOnly} />}
      {b.hidden && <span className="shrink-0 text-12 font-normal text-muted">{t.addressBook.hidden}</span>}
    </DropRow>
  );
}
