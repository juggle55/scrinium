import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api } from "../api";
import { useFold } from "../closedLists";
import CollectionList from "../CollectionList";
import { SharedCollections } from "../SharedCollections";
import { useCollectionLabel } from "../davStatus";
import { t } from "../i18n";
import { addressBooksQuery, updateNow } from "../queries";
import { useCanCreate } from "../useShares";

/** The address books in the sidebar. */
export default function AddressBookList() {
  const { data } = useQuery(addressBooksQuery);
  const fold = useFold("addressbook");
  const canCreate = useCanCreate();
  const label = useCollectionLabel();
  if (!data) {
    return null;
  }
  const own = data.addressBooks.filter((b) => !b.owner);
  /** Shows it at once, and what the server says later. */
  const hideNow = (id: number, hidden: boolean, save: () => Promise<unknown>) =>
    updateNow(addressBooksQuery.queryKey, (old) => ({ ...old, addressBooks: old.addressBooks.map((b) => (b.id === id ? { ...b, hidden } : b)) }), save);
  return (
    <>
      {/* Without an account, there are none of one's own. */}
      {(canCreate || own.length > 0) && (
        <CollectionList
          title={t.addressBook.addressBooks}
          texts={t.addressBook}
          items={own}
          label={label}
          onHide={({ id }, hidden) => hideNow(id, hidden, () => api.updateAddressBook(id, { hidden }))}
          fold={fold()}
          onCreate={canCreate ? () => showDialog({ kind: "addressBook" }) : undefined}
          onChange={(addressBook) => showDialog({ kind: "addressBook", addressBook })}
        />
      )}
      <SharedCollections kind="addressbook" texts={t.addressBook} items={data.addressBooks} hideNow={({ id }, hidden, save) => hideNow(id, hidden, save)} />
    </>
  );
}
