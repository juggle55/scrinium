import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api } from "../api";
import CollectionList from "../CollectionList";
import { t } from "../i18n";
import { addressBooksQuery, updateNow } from "../queries";

/** The address books in the sidebar. */
export default function AddressBookList() {
  const { data } = useQuery(addressBooksQuery);
  if (!data?.status) {
    return null; // no login
  }
  return (
    <CollectionList
      title={t.addressBook.addressBooks}
      texts={t.addressBook}
      items={data.addressBooks}
      onHide={({ id }, hidden) =>
        updateNow(
          addressBooksQuery.queryKey,
          (old) => ({ ...old, addressBooks: old.addressBooks.map((b) => (b.id === id ? { ...b, hidden } : b)) }),
          () => api.updateAddressBook(id, { hidden }),
        )
      }
      onCreate={() => showDialog({ kind: "addressBook" })}
      onChange={(addressBook) => showDialog({ kind: "addressBook", addressBook })}
    />
  );
}
