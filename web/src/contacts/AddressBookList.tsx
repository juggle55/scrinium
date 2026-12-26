import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api } from "../api";
import { useFold } from "../closedLists";
import CollectionList from "../CollectionList";
import { SharedCollections } from "../SharedCollections";
import { t } from "../i18n";
import { addressBooksQuery, updateNow } from "../queries";

/** The address books in the sidebar. */
export default function AddressBookList() {
  const { data } = useQuery(addressBooksQuery);
  const fold = useFold("addressbook");
  if (!data) {
    return null;
  }
  /** Shows it at once, and what the server says later. */
  const hideNow = (id: number, hidden: boolean, save: () => Promise<unknown>) =>
    updateNow(addressBooksQuery.queryKey, (old) => ({ ...old, addressBooks: old.addressBooks.map((b) => (b.id === id ? { ...b, hidden } : b)) }), save);
  return (
    <>
      {/* Without a login, there are none of one's own. */}
      {data.status && (
        <CollectionList
          title={t.addressBook.addressBooks}
          texts={t.addressBook}
          items={data.addressBooks.filter((b) => !b.owner)}
          onHide={({ id }, hidden) => hideNow(id, hidden, () => api.updateAddressBook(id, { hidden }))}
          fold={fold()}
          onCreate={() => showDialog({ kind: "addressBook" })}
          onChange={(addressBook) => showDialog({ kind: "addressBook", addressBook })}
        />
      )}
      <SharedCollections kind="addressbook" texts={t.addressBook} items={data.addressBooks} hideNow={({ id }, hidden, save) => hideNow(id, hidden, save)} />
    </>
  );
}
